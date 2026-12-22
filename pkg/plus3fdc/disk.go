// Package plus3fdc implements the floppy disk controller for the Spectrum
// +3 / +2A: a NEC µPD765A FDC plus disk image parsers for DSK / EDSK,
// UDI, MGT / IMG, SAD, TRD, and D40 / D80. The internal disk
// representation is a track byte stream with parallel clock, FM, and
// weak-data bitmaps — see track.go for the model.
package plus3fdc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// Sector is a logical view of a single sector recovered by walking a
// track's byte stream. The Data slice is fresh — it's NOT a slice
// into the underlying track storage — so callers can keep references
// across disk swaps. Used by test helpers only; the FDC walks tracks
// directly via Track.idAt / Track.dataAt.
type Sector struct {
	C    byte
	H    byte
	R    byte
	N    byte
	Data []byte
}

// FindSector locates a sector by R on the track by walking the byte
// stream for matching IDAMs. Returns nil if not present. Used by tests
// for verification; the production FDC walks track.idAt directly.
func (t *Track) FindSector(r byte) *Sector {
	if t == nil {
		return nil
	}
	pos := 0
	for {
		c, h, rid, n, idEnd, ok := t.idAt(pos)
		if !ok {
			return nil
		}
		if rid == r {
			ds, _, dok := t.dataAt(idEnd)
			if !dok {
				return nil
			}
			length := sectorLength(n)
			if ds+length > t.bpt {
				length = t.bpt - ds
			}
			data := make([]byte, length)
			for i := 0; i < length; i++ {
				data[i] = t.readByte(ds + i)
			}
			return &Sector{C: c, H: h, R: r, N: n, Data: data}
		}
		pos = idEnd
	}
}

// Disk is a parsed DSK disk image — a 2D grid of Tracks indexed by
// [head][cylinder]. Tracks may be nil for absent tracks in EDSK images.
type Disk struct {
	Sides     int
	Cylinders int
	Tracks    [][]*Track // [head][cylinder]; nil entry = no such track

	formatted bool // a track has been replaced since the last save
}

// Modified reports whether the disk has been written or formatted since it
// was loaded or last saved.
func (d *Disk) Modified() bool {
	if d.formatted {
		return true
	}
	for _, side := range d.Tracks {
		for _, t := range side {
			if t != nil && t.modified {
				return true
			}
		}
	}
	return false
}

func (d *Disk) clearModified() {
	d.formatted = false
	for _, side := range d.Tracks {
		for _, t := range side {
			if t != nil {
				t.modified = false
			}
		}
	}
}

// Track returns the track at the given head/cylinder, or nil if absent.
func (d *Disk) Track(head, cylinder int) *Track {
	if head < 0 || head >= len(d.Tracks) {
		return nil
	}
	if cylinder < 0 || cylinder >= len(d.Tracks[head]) {
		return nil
	}
	return d.Tracks[head][cylinder]
}

// FormatTrack rebuilds the track at (head, cylinder) from the given
// sectors, replacing whatever was there — the WD177x Write Track (format)
// operation. Each sector's C/H/R/N becomes its ID field and Data its
// formatted (filler) contents.
func (d *Disk) FormatTrack(head, cylinder int, sectors []Sector) error {
	if head < 0 || head >= len(d.Tracks) {
		return fmt.Errorf("plus3fdc: FormatTrack: head %d out of range", head)
	}
	if cylinder < 0 || cylinder >= len(d.Tracks[head]) {
		return fmt.Errorf("plus3fdc: FormatTrack: cylinder %d out of range", cylinder)
	}
	var c, h, n byte
	if len(sectors) > 0 {
		c, h, n = sectors[0].C, sectors[0].H, sectors[0].N
	}
	tr := newTrack(bytesPerTrackDD, gapByteMFM, c, h, n)
	b := newTrackBuilder(tr, gapMFM)
	if !b.preindexAdd() {
		return fmt.Errorf("plus3fdc: FormatTrack: track too small for pre-index gap")
	}
	if !b.postindexAdd() {
		return fmt.Errorf("plus3fdc: FormatTrack: track too small for post-index gap")
	}
	for j, s := range sectors {
		if !b.idAdd(s.C, s.H, s.R, s.N, false) {
			return fmt.Errorf("plus3fdc: FormatTrack: track full at sector %d of %d", j, len(sectors))
		}
		if _, ok := b.dataAdd(s.Data, false, false); !ok {
			return fmt.Errorf("plus3fdc: FormatTrack: track full writing data for sector %d of %d", j, len(sectors))
		}
	}
	b.gap4Add()
	d.Tracks[head][cylinder] = tr
	d.formatted = true
	return nil
}

const (
	dskHeaderSize    = 256
	trackHeaderSize  = 256
	sectorInfoSize   = 8
	sectorInfoOffset = 0x18
)

// errUnknownSignature marks "no format claimed this image", which is the only
// case where falling through to the extension-based loaders is right.
var errUnknownSignature = errors.New("unrecognised disk image")

var (
	// Only the first eight bytes are the standard DSK signature. The rest of
	// the 0x00-0x21 description field is free text chosen by whichever tool
	// wrote the image: CPCEMU itself wrote "MV - CPCEMU Disk-File\r\n
	// Disk-Info\r\n", but real images in circulation carry things like
	// "MV - CPCEMU / 27 Sep 97 14:45" (Batman - The Movie, Ocean 1989).
	// Matching the longer string rejects valid disks.
	dskSignatureStd    = []byte("MV - CPC")
	dskSignatureExt    = []byte("EXTENDED CPC DSK File")
	trackInfoSignature = []byte("Track-Info\r\n")
)

// ParseDiskImage parses an in-memory disk image of any supported format,
// dispatching by signature. Headerless formats (MGT / IMG / TRD /
// D40 / D80) have no magic bytes — the caller resolves those via
// loadDiskByPath's file-extension fallback.
func ParseDiskImage(data []byte) (*Disk, error) {
	switch {
	case bytes.HasPrefix(data, dskSignatureStd),
		bytes.HasPrefix(data, dskSignatureExt):
		return ParseDSK(data)
	case bytes.HasPrefix(data, udiSignature):
		return ParseUDI(data)
	case bytes.HasPrefix(data, sadSignature):
		return ParseSAD(data)
	}
	return nil, fmt.Errorf("%w: first 16 bytes %x", errUnknownSignature, data[:min(16, len(data))])
}

// ParseDSK parses a DSK image from a byte slice. Both the original
// CPCEMU "MV - CPCEMU Disk-File" format and the EXTENDED CPC DSK
// variant are supported. The bytes are parsed into the track byte
// stream model — sector data is laid out as if read from a spinning
// floppy, with sync fields, address marks, CRCs, and gaps.
func ParseDSK(data []byte) (*Disk, error) {
	if len(data) < dskHeaderSize {
		return nil, fmt.Errorf("DSK too short: %d bytes", len(data))
	}

	var extended bool
	switch {
	case bytes.HasPrefix(data, dskSignatureStd):
		extended = false
	case bytes.HasPrefix(data, dskSignatureExt):
		extended = true
	default:
		return nil, fmt.Errorf("not a DSK image: signature %q", data[:21])
	}

	cylinders := int(data[0x30])
	sides := int(data[0x31])
	if sides < 1 || sides > 2 {
		return nil, fmt.Errorf("DSK: invalid side count %d", sides)
	}
	if cylinders < 1 || cylinders > 84 {
		return nil, fmt.Errorf("DSK: invalid cylinder count %d", cylinders)
	}

	var trackLen []int
	if !extended {
		fixed := int(binary.LittleEndian.Uint16(data[0x32:0x34]))
		if fixed < trackHeaderSize {
			return nil, fmt.Errorf("DSK: track size %d below header size", fixed)
		}
		trackLen = make([]int, sides*cylinders)
		for i := range trackLen {
			trackLen[i] = fixed
		}
	} else {
		need := 0x34 + sides*cylinders
		if len(data) < need {
			return nil, fmt.Errorf("EDSK: header too short for %d tracks", sides*cylinders)
		}
		trackLen = make([]int, sides*cylinders)
		for i := range trackLen {
			trackLen[i] = int(data[0x34+i]) * 256
		}
	}

	d := &Disk{
		Sides:     sides,
		Cylinders: cylinders,
		Tracks:    make([][]*Track, sides),
	}
	for h := 0; h < sides; h++ {
		d.Tracks[h] = make([]*Track, cylinders)
	}

	offset := dskHeaderSize
	for i, tlen := range trackLen {
		if tlen == 0 {
			continue // EDSK: missing track
		}
		if offset+tlen > len(data) {
			return nil, fmt.Errorf("DSK: track %d (length %d) runs past end of file", i, tlen)
		}
		if tlen < trackHeaderSize {
			return nil, fmt.Errorf("DSK: track %d shorter than header (%d bytes)", i, tlen)
		}
		trackData := data[offset : offset+tlen]

		track, err := buildTrackFromDSK(trackData, extended)
		if err != nil {
			return nil, fmt.Errorf("track %d: %w", i, err)
		}
		// The track-size table IS the physical order: block i is
		// cylinder i/sides, head i%sides. The Track-Info C/H labels are
		// the IDs written into the format, which the FDC matches against
		// a command's cylinder — they are not a position, and copy
		// protection and bad dumps both mislabel them freely. Indexing
		// by the labels whenever they happened to be in range piled
		// every track of a disk tagged C=0 into one slot and left the
		// rest of the image empty.
		h := i % sides
		c := i / sides
		d.Tracks[h][c] = track

		offset += tlen
	}

	return d, nil
}

// buildTrackFromDSK reads one Track-Info block from a DSK file and
// constructs a track-level Track byte stream from its sectors. trackData
// must include the 256-byte Track-Info header. The output uses the
// IBM34 MFM gap layout, matching what the +3 hardware emits when
// formatting a fresh disk.
func buildTrackFromDSK(trackData []byte, extended bool) (*Track, error) {
	if len(trackData) < trackHeaderSize {
		return nil, fmt.Errorf("track shorter than header")
	}
	if !bytes.HasPrefix(trackData, trackInfoSignature) {
		return nil, fmt.Errorf("missing Track-Info signature")
	}

	cyl := trackData[0x10]
	head := trackData[0x11]
	sectorN := trackData[0x14]
	numSectors := int(trackData[0x15])
	filler := trackData[0x17]

	if sectorInfoOffset+numSectors*sectorInfoSize > trackHeaderSize {
		return nil, fmt.Errorf("sector info table overflows track header (%d sectors)", numSectors)
	}

	// Scan the sector table first: the track size and the gap plan both need
	// to know how much data this track actually carries.
	totalData, maxSectorLen := 0, 0
	for j := 0; j < numSectors; j++ {
		base := sectorInfoOffset + j*sectorInfoSize
		idLen := sectorLength(trackData[base+3])
		emit := idLen
		if extended {
			// Only the ID-length-worth is emitted; see the weak-sector note
			// below, where a longer stored length means multiple copies.
			if stored := int(binary.LittleEndian.Uint16(trackData[base+6 : base+8])); stored < emit {
				emit = stored
			}
		}
		totalData += emit
		if idLen > maxSectorLen {
			maxSectorLen = idLen
		}
	}
	// Size the track to what this image actually describes, not to the
	// nominal double-density figure.
	//
	// A copy-protection track packs more sector data than a physical track
	// holds by OVERLAPPING sectors: one oversized ID covers the region the
	// ordinary sectors occupy, read back through a different ID. A flat
	// byte-stream model cannot overlap them, but the guest only ever reads by
	// sector ID, so laying them out end to end in a longer track returns the
	// right bytes for every read — where refusing the disk returns none.
	//
	// The nominal size is still the floor, so ordinary disks are laid out
	// exactly as before.
	bpt := bytesPerTrackDD
	if need := requiredTrackBytes(gapMFM, numSectors, totalData); need > bpt {
		bpt = need
	}
	t := newTrack(bpt, filler, cyl, head, sectorN)
	b := newTrackBuilder(t, gapMFM)

	if !b.preindexAdd() {
		return nil, fmt.Errorf("track too small for pre-index gap")
	}
	if !b.postindexAdd() {
		return nil, fmt.Errorf("track too small for post-index gap")
	}

	if !b.planSectors(numSectors, totalData) {
		// The declared sectors cannot fit a physical double-density track even
		// with the gaps at their minimum. That is the signature of a
		// copy-protection track: an over-large sector size code (N=6 claims
		// 8192 bytes) padding out a track that physically holds ~6250. Say so,
		// rather than failing later with an opaque "track too small".
		return nil, fmt.Errorf("%d sectors of up to %d bytes exceed a double-density track; "+
			"looks like a copy-protection layout, which is not modelled",
			numSectors, maxSectorLen)
	}

	// Walk the sector info table; for each sector emit ID + data.
	pos := trackHeaderSize
	for j := 0; j < numSectors; j++ {
		base := sectorInfoOffset + j*sectorInfoSize
		c := trackData[base+0]
		h := trackData[base+1]
		r := trackData[base+2]
		n := trackData[base+3]
		st1 := trackData[base+4]
		st2 := trackData[base+5]
		var dataBytes int
		if extended {
			dataBytes = int(binary.LittleEndian.Uint16(trackData[base+6 : base+8]))
		} else {
			dataBytes = sectorLength(n)
		}
		if pos+dataBytes > len(trackData) {
			return nil, fmt.Errorf("sector %d data extends past track end", j)
		}
		sectorData := trackData[pos : pos+dataBytes]

		// EDSK ST1/ST2 bits propagate to CRC error markings.
		//
		// ST1.DE reports only that a CRC error occurred; ST2.DD reports
		// that it was in the DATA field. So DE with DD set describes an
		// intact ID over a bad data field, and DE alone is an ID-field
		// error. Reading every DE as an ID error corrupted the ID of
		// exactly the sectors copy protection flags this way, so READ
		// DATA could not find sectors READ ID was still returning, and
		// five +3 titles never got past a black screen.
		dataCRCErr := st2&0x20 != 0                // ST2 bit 5: data error in data field
		idCRCError := st1&0x20 != 0 && !dataCRCErr // ST1 bit 5, only when not attributed to the data field
		deleted := st2&0x40 != 0                   // ST2 bit 6: control mark (deleted DAM)

		if !b.idAdd(c, h, r, n, idCRCError) {
			return nil, fmt.Errorf("track too small to write sector %d ID", j)
		}
		// EDSK encodes "no data field" with a stored length of 0 —
		// see extractTrackSectors in save.go for the symmetric save
		// path. Skip dataAdd entirely so a subsequent READ DATA on
		// this sector reports ST1.MA / ST1.ND instead of streaming
		// the bytes that physically follow the IDAM (which would be
		// the next sector's sync field or GAP IV).
		if dataBytes == 0 {
			continue
		}
		// EDSK can record more data bytes than the sector ID claims
		// (e.g. for weak sectors that store multiple copies). Emit only
		// the ID-length-worth and mark that range weak, so each read
		// returns different data the way a real weak/copy-protected
		// sector does.
		idLen := sectorLength(n)
		emitLen := dataBytes
		if emitLen > idLen {
			emitLen = idLen
		}
		dataStart, ok := b.dataAdd(sectorData[:emitLen], deleted, dataCRCErr)
		if !ok {
			return nil, fmt.Errorf("track too small to write sector %d data", j)
		}
		if dataBytes > idLen {
			b.markWeakRange(dataStart, emitLen)
		}

		pos += dataBytes
	}

	if !b.gap4Add() {
		return nil, fmt.Errorf("track too small for GAP IV")
	}

	return t, nil
}
