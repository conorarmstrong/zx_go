package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/conorarmstrong/zx_go/pkg/roms"
	"github.com/conorarmstrong/zx_go/pkg/sam"
)

func blankMGTFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "blank.mgt")
	if err := os.WriteFile(path, make([]byte, 819200), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func wantUnsaved(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("unsaved = %q, want %q", got, want)
	}
}

func TestTRDOSDiskIsProtectedAndSaved(t *testing.T) {
	emu := silentMobileEmulator(t, roms.ModelPentagon)
	if err := emu.saveMedia(mediaTRDOS, 0, "x.trd"); err == nil {
		t.Error("saved a drive that is not there")
	}
	if err := emu.mountTRD(1, blankTRD(t)); err != nil {
		t.Fatal(err)
	}
	wantUnsaved(t, emu.unsavedMedia())
	fdc := emu.betaDisk.FDC
	fdc.SelectDrive(1)
	fdc.WriteSectorReg(1)
	fdc.WriteCommand(0xA0)
	for i := 0; i < 256; i++ {
		fdc.WriteData(0x77)
	}
	wantUnsaved(t, emu.unsavedMedia(), "TR-DOS disk B")
	wantUnsaved(t, emu.unsavedOnSwitch(roms.Model128K)) // the Beta Disk stays
	for _, m := range []roms.SpectrumModel{roms.ModelPlus3, roms.ModelNext, roms.ModelSAM} {
		wantUnsaved(t, emu.unsavedOnSwitch(m), "TR-DOS disk B")
	}
	path := filepath.Join(t.TempDir(), "out.trd")
	if err := emu.saveMedia(mediaTRDOS, 1, path); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 655360 || !bytes.Equal(got[:256], bytes.Repeat([]byte{0x77}, 256)) {
		t.Error("the file does not hold the disk")
	}
	wantUnsaved(t, emu.unsavedMedia())
	emu.ejectMedia(mediaTRDOS, 1)
	if emu.mediaInserted(mediaTRDOS, 1) {
		t.Error("the disk is still in")
	}
}

func TestDiscipleDiskIsProtectedAndSaved(t *testing.T) {
	emu := silentMobileEmulator(t, roms.Model48K)
	if err := emu.peripherals.EnableDisciple("roms"); err != nil {
		t.Skip(err)
	}
	if err := emu.peripherals.LoadDiscipleDisk(0, blankMGTFile(t)); err != nil {
		t.Fatal(err)
	}
	dev := emu.peripherals.GetDisciple()
	write := func() {
		dev.HandlePortWrite(0x1F, 1)
		dev.HandlePortWrite(0x9B, 2)
		dev.HandlePortWrite(0x1B, 0xA0)
		for i := 0; i < 512; i++ {
			dev.HandlePortWrite(0xDB, 0x66)
		}
	}
	write()
	wantUnsaved(t, emu.unsavedMedia(), "DISCiPLE disk 1")
	wantUnsaved(t, emu.unsavedOnSwitch(roms.ModelPlus3)) // the DISCiPLE stays
	wantUnsaved(t, emu.unsavedOnSwitch(roms.ModelNext), "DISCiPLE disk 1")
	wantUnsaved(t, emu.unsavedOnSwitch(roms.ModelZX81), "DISCiPLE disk 1")
	if exts := emu.mediaExts(mediaDisciple, 0); exts[0] != ".mgt" {
		t.Errorf("extensions = %v, want .mgt first", exts)
	}
	path := filepath.Join(t.TempDir(), "out.mgt")
	if err := emu.saveMedia(mediaDisciple, 0, path); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if len(got) != 819200 || got[512] != 0x66 {
		t.Error("the file does not hold the disk")
	}
	wantUnsaved(t, emu.unsavedMedia())
	emu.ejectMedia(mediaDisciple, 0)
	if emu.mediaInserted(mediaDisciple, 0) {
		t.Error("the disk is still in")
	}
}

func TestSAMDiskIsProtectedAndSaved(t *testing.T) {
	emu := silentMobileEmulator(t, roms.ModelSAM)
	disk, err := sam.LoadDisk(make([]byte, 819200))
	if err != nil {
		t.Fatal(err)
	}
	emu.sam.InsertDisk(1, disk)
	wantUnsaved(t, emu.unsavedMedia())
	disk.WriteSector(0, 0, 1, bytes.Repeat([]byte{0x99}, 512))
	wantUnsaved(t, emu.unsavedMedia(), "SAM disk 2")
	wantUnsaved(t, emu.unsavedOnSwitch(roms.Model48K), "SAM disk 2")

	// A failed save keeps the disk marked.
	if err := emu.saveMedia(mediaSAM, 1, filepath.Join(t.TempDir(), "no", "dir.mgt")); err == nil {
		t.Error("saved into a folder that does not exist")
	}
	wantUnsaved(t, emu.unsavedMedia(), "SAM disk 2")

	path := filepath.Join(t.TempDir(), "out.sad")
	if err := emu.saveMedia(mediaSAM, 1, path); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if back, err := sam.LoadDisk(got); err != nil {
		t.Error(err)
	} else if sec, _ := back.ReadSector(0, 0, 1); sec[0] != 0x99 {
		t.Error("the file does not hold the disk")
	}
	wantUnsaved(t, emu.unsavedMedia())
	emu.ejectMedia(mediaSAM, 1)
	if emu.mediaInserted(mediaSAM, 1) {
		t.Error("the disk is still in")
	}
}
