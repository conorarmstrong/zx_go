package sam

import (
	"bytes"
	"strings"
	"testing"
)

func pattern(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*5 + i/512)
	}
	return b
}

func sadImage(heads, cyls, sectors, size int) []byte {
	hdr := append([]byte(sadSignature), byte(heads), byte(cyls), byte(sectors), byte(size/sadSizeDivisor))
	return append(hdr, pattern(heads*cyls*sectors*size)...)
}

func TestSaveDiskRoundTrips(t *testing.T) {
	for _, c := range []struct {
		name string
		img  []byte
		ext  string
	}{
		{"MGT 800K", pattern(mgt800KSize), ".mgt"},
		{"MGT 720K", pattern(mgt720KSize), ".mgt"},
		{"SAD", sadImage(2, 80, 10, 512), ".sad"},
		{"odd SAD", sadImage(1, 40, 5, 1024), ".sad"},
	} {
		d, err := LoadDisk(c.img)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		got, err := d.Serialize(c.ext)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !bytes.Equal(got, c.img) {
			t.Errorf("%s changed on the way through", c.name)
		}
	}
}

// SAD lays tracks out side by side and MGT cylinder by cylinder, so saving
// one as the other has to move them.
func TestSaveDiskConvertsBetweenLayouts(t *testing.T) {
	src, err := LoadDisk(sadImage(2, 80, 10, 512))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := src.Serialize(".mgt")
	if err != nil {
		t.Fatal(err)
	}
	got, err := LoadDisk(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range [][3]int{{0, 0, 1}, {0, 1, 1}, {41, 1, 7}, {79, 1, 10}} {
		want, _ := src.ReadSector(a[0], a[1], a[2])
		have, _ := got.ReadSector(a[0], a[1], a[2])
		if !bytes.Equal(want, have) {
			t.Errorf("sector %v moved", a)
		}
	}
	odd, err := LoadDisk(sadImage(1, 40, 5, 1024))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := odd.Serialize(".mgt"); err == nil || !strings.Contains(err.Error(), ".sad") {
		t.Errorf("err = %v, want a refusal naming .sad", err)
	}
	if odd.FitsMGT() || !src.FitsMGT() {
		t.Error("FitsMGT disagrees with Serialize")
	}
}

func TestDiskTracksGuestWrites(t *testing.T) {
	d := blankMGT()
	if d.Modified() {
		t.Fatal("a fresh disk is reported modified")
	}
	d.WriteSector(5, 0, 1, make([]byte, 512))
	if !d.Modified() {
		t.Fatal("a write did not mark the disk")
	}
	d.MarkSaved()
	if d.Modified() {
		t.Error("still modified after MarkSaved")
	}

	content := make([]byte, 600)
	copy(content[sbtSigOffset:], "BOOT")
	sbt, err := LoadSBT(content, "x.sbt")
	if err != nil {
		t.Fatal(err)
	}
	if sbt.Modified() {
		t.Error("building a disk around an SBT is not a guest write")
	}
}
