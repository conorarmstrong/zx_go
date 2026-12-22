package plus3fdc

import (
	"path/filepath"
	"testing"
)

// writeSector writes 512 bytes to C0 H0 R1 through the controller's ports.
func writeSector(t *testing.T, p *Plus3FDC) {
	t.Helper()
	dsCommand(t, p.fdc, 0x45, 0x00, 0, 0, 1, 2, 1, 0x2A, 0xFF)
	for range 512 {
		p.fdc.WriteData(0x5A)
	}
}

func loadedFDC(t *testing.T) *Plus3FDC {
	t.Helper()
	p := New()
	p.fdc.AttachDisk(0, dsDisk(t))
	return p
}

func TestDiskModifiedByWriteAndClearedBySave(t *testing.T) {
	p := loadedFDC(t)
	if p.DiskModified(0) || p.DiskModified(1) {
		t.Fatal("untouched or empty drive reports modified")
	}
	writeSector(t, p)
	if !p.DiskModified(0) {
		t.Fatal("not modified after WRITE DATA")
	}
	dir := t.TempDir()
	if err := p.SaveDisk(0, filepath.Join(dir, "missing", "a.dsk")); err == nil {
		t.Fatal("save into a missing directory succeeded")
	}
	if !p.DiskModified(0) {
		t.Error("a failed save cleared the flag")
	}
	if err := p.SaveDisk(0, filepath.Join(dir, "a.dsk")); err != nil {
		t.Fatal(err)
	}
	if p.DiskModified(0) {
		t.Error("still modified after a successful save")
	}
}

func TestDiskModifiedByFormatTrack(t *testing.T) {
	p := loadedFDC(t)
	dsCommand(t, p.fdc, 0x4D, 0x00, 2, 1, 0x2A, 0xE5)
	for _, b := range []byte{0, 0, 1, 2} {
		p.fdc.WriteData(b)
	}
	if !p.DiskModified(0) {
		t.Error("not modified after FORMAT TRACK")
	}
}

// Other disk interfaces write through the Disk and Track methods.
func TestDiskModifiedByDirectWrites(t *testing.T) {
	d := dsDisk(t)
	d.Track(1, 1).WriteData(100, []byte{1})
	if !d.Modified() {
		t.Error("not modified after Track.WriteData")
	}
	if err := d.SaveDSK(filepath.Join(t.TempDir(), "a.dsk")); err != nil {
		t.Fatal(err)
	}
	if d.Modified() {
		t.Error("still modified after SaveDSK")
	}
	if err := d.FormatTrack(0, 0, []Sector{{R: 1, N: 2, Data: make([]byte, 512)}}); err != nil {
		t.Fatal(err)
	}
	if !d.Modified() {
		t.Error("not modified after Disk.FormatTrack")
	}
}
