package disciple

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/conorarmstrong/zx_go/pkg/plus3fdc"
)

// guestWrite writes one 512-byte sector through the controller's ports.
func guestWrite(d *Disciple, sector, fill byte) {
	d.HandlePortWrite(portControl, 0x01) // drive 1, side 0
	d.HandlePortWrite(portFDCSector, sector)
	d.HandlePortWrite(portFDCCmdStatus, 0xA0)
	for i := 0; i < 512; i++ {
		d.HandlePortWrite(portFDCData, fill)
	}
}

func newTestDisciple(t *testing.T) *Disciple {
	t.Helper()
	dir := createTestROMDir(t)
	d, err := NewDisciple(dir, newTestMemory(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestSaveDiskKeepsGuestWrites(t *testing.T) {
	d := newTestDisciple(t)
	if d.DiskModified(0) || d.DiskModified(-1) || d.DiskModified(2) {
		t.Error("an empty drive is reported modified")
	}
	if err := d.SaveDisk(0, filepath.Join(t.TempDir(), "x.mgt")); err == nil {
		t.Error("saving an empty drive succeeded")
	}
	if err := d.LoadDisk(0, patternMGT(t)); err != nil {
		t.Fatal(err)
	}
	if d.DiskModified(0) {
		t.Fatal("a freshly loaded disk is reported modified")
	}
	for i, name := range []string{"out.mgt", "out.dsk"} {
		fill := byte(0xA1 + i)
		guestWrite(d, 5, fill)
		if !d.DiskModified(0) {
			t.Fatalf("%s: the write did not mark the disk", name)
		}
		path := filepath.Join(t.TempDir(), name)
		if err := d.SaveDisk(0, path); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if d.DiskModified(0) {
			t.Errorf("%s: still modified after saving", name)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		back, err := parseDiskImage(path, data)
		if err != nil {
			t.Fatalf("%s does not load back: %v", name, err)
		}
		sec := back.Track(0, 0).FindSector(5)
		if sec == nil || !bytes.Equal(sec.Data, bytes.Repeat([]byte{fill}, 512)) {
			t.Errorf("%s does not hold the written sector", name)
		}
	}
}

// A written sector whose CRC was left stale was saved to a .dsk as damaged.
func TestGuestWriteLeavesNoErrorFlagsInADSK(t *testing.T) {
	d := newTestDisciple(t)
	if err := d.LoadDisk(0, patternMGT(t)); err != nil {
		t.Fatal(err)
	}
	guestWrite(d, 5, 0x3C)
	dsk, err := d.disks[0].SerializeDSK()
	if err != nil {
		t.Fatal(err)
	}
	const trackInfo, sectorInfo = 256, 0x18
	for s := 0; s < 10; s++ {
		e := dsk[trackInfo+sectorInfo+8*s:]
		if e[4] != 0 || e[5] != 0 {
			t.Errorf("sector %d carries ST1=%02X ST2=%02X", e[2], e[4], e[5])
		}
	}
	if _, err := plus3fdc.ParseDSK(dsk); err != nil {
		t.Error(err)
	}
}
