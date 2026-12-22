package plus3fdc

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func patternImage(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*7 + i/512)
	}
	return b
}

func TestSaveMGTRoundTrips(t *testing.T) {
	for _, size := range []int{2 * 80 * 10 * 512, 80 * 10 * 512, 40 * 10 * 512, 2 * 80 * 18 * 256} {
		want := patternImage(size)
		d, err := ParseMGT(want)
		if err != nil {
			t.Fatal(err)
		}
		d.formatted = true
		path := filepath.Join(t.TempDir(), "out.mgt")
		if err := d.SaveMGT(path); err != nil {
			t.Fatalf("%d bytes: %v", size, err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%d bytes: the image changed on the way through", size)
		}
		if d.Modified() {
			t.Error("still modified after saving")
		}
	}
}

// An MGT has no header, so a disk whose size reads back as another shape must
// not be written as one.
func TestSerializeMGTRefusesOtherShapes(t *testing.T) {
	img, err := ParseIMG(patternImage(2 * 80 * 10 * 512))
	if err != nil {
		t.Fatal(err)
	}
	if err := img.FormatTrack(1, 79, []Sector{{C: 79, H: 1, R: 1, N: 2, Data: make([]byte, 512)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := img.SerializeMGT(); err == nil || !strings.Contains(err.Error(), ".dsk") {
		t.Errorf("short track: err = %v, want a refusal naming .dsk", err)
	}

	fortyDS := &Disk{Sides: 2, Cylinders: 40, Tracks: make([][]*Track, 2)}
	eighty, err := ParseMGT(patternImage(2 * 80 * 10 * 512))
	if err != nil {
		t.Fatal(err)
	}
	for h := range fortyDS.Tracks {
		fortyDS.Tracks[h] = eighty.Tracks[h][:40]
	}
	if _, err := fortyDS.SerializeMGT(); err == nil {
		t.Error("a 40-track double-sided disk would read back as 80-track single-sided")
	}
}

func TestWriteSectorDataKeepsTheCRCGood(t *testing.T) {
	d, err := ParseMGT(patternImage(2 * 80 * 10 * 512))
	if err != nil {
		t.Fatal(err)
	}
	tr := d.Track(0, 3)
	if !tr.WriteSectorData(4, bytes.Repeat([]byte{0xE1}, 512)) {
		t.Fatal("sector 4 not found")
	}
	if tr.WriteSectorData(99, nil) {
		t.Error("wrote a sector that is not there")
	}
	if !d.Modified() {
		t.Error("the write did not mark the disk modified")
	}
	secs, err := extractTrackSectors(tr)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range secs {
		if s.st1 != 0 || s.st2 != 0 {
			t.Errorf("sector %d saved with error flags ST1=%02X ST2=%02X", s.r, s.st1, s.st2)
		}
		if s.r == 4 && s.data[0] != 0xE1 {
			t.Error("sector 4 does not hold the written data")
		}
	}
}

func TestSerializeMGTRefusesDamagedSectors(t *testing.T) {
	d, err := ParseMGT(patternImage(2 * 80 * 10 * 512))
	if err != nil {
		t.Fatal(err)
	}
	tr := d.Track(1, 7)
	_, _, _, _, idEnd, _ := tr.IdAt(0)
	start, _, _ := tr.DataAt(idEnd)
	tr.WriteData(start, []byte{0xFF, 0x00, 0xFF}) // leaves the CRC wrong
	if _, err := d.SerializeMGT(); err == nil {
		t.Error("the CRC error would be lost without a word")
	}
}
