package main

import (
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/conorarmstrong/zx_go/pkg/microdrive"
	"github.com/conorarmstrong/zx_go/pkg/opus"
	"github.com/conorarmstrong/zx_go/pkg/roms"
)

// The guest runs on while a file picker is open, so what it writes then has to
// be asked about once a file is chosen.
func TestReplacingAWrittenDiskAsksOnceTheFileIsChosen(t *testing.T) {
	app := test.NewApp()
	t.Cleanup(app.Quit)
	w := app.NewWindow("t")
	w.Resize(fyne.NewSize(800, 600))
	answer := func(t *testing.T, label string) {
		t.Helper()
		top := w.Canvas().Overlays().Top()
		if top == nil {
			t.Fatal("nothing asked before the unsaved disk was replaced")
		}
		for _, o := range test.LaidOutObjects(top) {
			if b, ok := o.(*widget.Button); ok && b.Text == label {
				test.Tap(b)
				return
			}
		}
		t.Fatalf("no %s button", label)
	}

	check := func(t *testing.T, insert func(), modified func() bool) {
		t.Helper()
		if !modified() {
			t.Fatal("the test did not dirty the disk")
		}
		insert()
		answer(t, "No")
		if !modified() {
			t.Fatal("answering No lost the disk")
		}
		insert()
		answer(t, "Yes")
		if modified() {
			t.Error("answering Yes did not replace the disk")
		}
		for o := w.Canvas().Overlays(); o.Top() != nil; {
			o.Remove(o.Top()) // the "Disk Loaded" message
		}
	}

	t.Run("Opus", func(t *testing.T) {
		emu := silentMobileEmulator(t, roms.Model48K)
		path := blankOPD(t)
		if _, err := emu.mountOPD(1, path); err != nil {
			t.Fatal(err)
		}
		if err := emu.opus.Dev.Disk(1).WriteSector(0, 0, make([]byte, opus.SectorSize)); err != nil {
			t.Fatal(err)
		}
		check(t, func() { insertOPDDisk(emu, w, 1, path) }, func() bool { return emu.opusDiskModified(1) })
	})

	t.Run("Microdrive", func(t *testing.T) {
		emu := silentMobileEmulator(t, roms.Model48K)
		if err := emu.enableInterface1(); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "c.mdr")
		if err := microdrive.New(20).WriteFile(path); err != nil {
			t.Fatal(err)
		}
		if err := emu.peripherals.LoadMicrodrive(2, path); err != nil {
			t.Fatal(err)
		}
		emu.peripherals.IF1().ULA.Bus.Drive(2).Modified = true
		check(t, func() { insertMicrodrive(emu, w, 2, path) }, func() bool { return emu.peripherals.MicrodriveModified(2) })
	})

	t.Run("+3", func(t *testing.T) {
		emu := silentMobileEmulator(t, roms.ModelPlus3)
		path := blankMGTFile(t)
		if err := emu.peripherals.LoadPlus3Disk(0, path); err != nil {
			t.Fatal(err)
		}
		writePlus3Sector(emu)
		check(t, func() { insertPlus3Disk(emu, w, 0, path) }, func() bool { return emu.peripherals.Plus3DiskModified(0) })
	})
}

// writePlus3Sector writes C0 H0 R1 of drive A through the controller's ports.
func writePlus3Sector(emu *emulator) {
	fdc := emu.peripherals.Plus3FDC()
	for _, b := range []byte{0x45, 0, 0, 0, 1, 2, 1, 0x2A, 0xFF} {
		fdc.HandlePortWrite(0x3FFD, b)
	}
	for i := 0; i < 512; i++ {
		fdc.HandlePortWrite(0x3FFD, 0x55)
	}
}
