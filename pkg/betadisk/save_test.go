package betadisk

import (
	"bytes"
	"testing"
)

func TestImageTracksGuestWrites(t *testing.T) {
	img, err := LoadImage(make([]byte, 80*2*trackBytes))
	if err != nil {
		t.Fatal(err)
	}
	f := NewFDC()
	f.Mount(1, img)
	if f.Disk(1) != img || f.Disk(0) != nil || f.Disk(9) != nil {
		t.Fatal("Disk does not report what is mounted")
	}
	if img.Modified() {
		t.Fatal("a freshly loaded image is reported modified")
	}
	f.SelectDrive(1)
	f.WriteSectorReg(3)
	f.WriteCommand(0xA0) // Write Sector
	for i := 0; i < SectorSize; i++ {
		f.WriteData(0x5A)
	}
	if !img.Modified() {
		t.Fatal("a sector was written but the image is not modified")
	}
	out := img.Bytes()
	if !bytes.Equal(out[2*SectorSize:3*SectorSize], bytes.Repeat([]byte{0x5A}, SectorSize)) {
		t.Error("Bytes does not carry the written sector")
	}
	img.MarkSaved()
	if img.Modified() {
		t.Error("still modified after MarkSaved")
	}
}
