package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/conorarmstrong/zx_go/pkg/betadisk"
	"github.com/conorarmstrong/zx_go/pkg/roms"
)

// blankTRD writes a zero-filled 640 KB (80-track double-sided) TR-DOS image to a
// temp file and returns its path.
func blankTRD(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "blank.trd")
	if err := os.WriteFile(path, make([]byte, 80*2*16*256), 0o644); err != nil {
		t.Fatalf("write blank TRD: %v", err)
	}
	return path
}

// Mounting a .TRD on the Pentagon enables the Beta interface, installs the
// TR-DOS ROM (so $3Dxx auto-paging works), and wires the FDC into the ULA.
func TestMountTRDOnPentagon(t *testing.T) {
	emu, err := newEmulator(roms.ModelPentagon)
	if err != nil {
		t.Fatalf("newEmulator(Pentagon): %v", err)
	}
	if err := emu.mountTRD(0, blankTRD(t)); err != nil {
		t.Fatalf("mountTRD: %v", err)
	}
	if emu.betaDisk == nil {
		t.Fatal("betaDisk still nil after mount")
	}
	// The TR-DOS ROM auto-pages in on a $3Dxx fetch once 48 BASIC is selected.
	emu.mem.PageMemory(0x10) // select 48 BASIC ROM
	emu.mem.BetaPreFetch(0x3D13)
	if !emu.mem.IsBetaActive() {
		t.Error("TR-DOS ROM did not page in on a $3Dxx fetch")
	}
	// A Restore command through the FDC completes and raises INTRQ.
	emu.betaDisk.FDC.WriteCommand(0x00)
	if !emu.betaDisk.FDC.Intrq() {
		t.Error("FDC Restore did not raise INTRQ")
	}
}

// TR-DOS is rejected on machines that don't support the Beta interface.
func TestMountTRDRejectedOnNext(t *testing.T) {
	emu, err := newEmulator(roms.ModelNext)
	if err != nil {
		t.Fatalf("newEmulator(Next): %v", err)
	}
	if err := emu.mountTRD(0, blankTRD(t)); err == nil {
		t.Error("mountTRD on the Next should be rejected")
	}
}

// A malformed (wrong-size) image is rejected with a clear error.
func TestMountTRDBadImage(t *testing.T) {
	emu, err := newEmulator(roms.Model48K)
	if err != nil {
		t.Fatalf("newEmulator(48K): %v", err)
	}
	bad := filepath.Join(t.TempDir(), "bad.trd")
	if err := os.WriteFile(bad, make([]byte, 123), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := emu.mountTRD(0, bad); err == nil {
		t.Error("mountTRD of a non-TRD-sized file should error")
	}
}

// TR-DOS tells a disk from an empty drive by running a drive-ready check
// (ROM $3DAD) after a Restore: it waits up to 65536 pairs of status reads for
// the Type I index bit to change, and falls through to $3EE7, the "No disk"
// error, if it never does. This drives the real ROM from 48 BASIC into
// TR-DOS and types RUN, and fails if the ROM reaches that error with a disk in
// the drive.
func TestTRDOSFindsAMountedDisk(t *testing.T) {
	const noDiskError = 0x3EE7
	emu, err := newEmulator(roms.ModelPentagon)
	if err != nil {
		t.Fatalf("newEmulator(Pentagon): %v", err)
	}
	if err := emu.mountTRD(0, blankTRD(t)); err != nil {
		t.Fatalf("mountTRD: %v", err)
	}
	sawNoDisk, sawReadyCheck := false, false
	emu.cpu.AddPreFetchHook("test-nodisk", func(pc uint16) {
		if emu.mem.IsBetaActive() {
			sawNoDisk = sawNoDisk || pc == noDiskError
			sawReadyCheck = sawReadyCheck || pc == 0x3DAD
		}
	})
	frame := 0
	run := func(n int) {
		for i := 0; i < n; i++ {
			emu.cpu.ExecuteFrame(frameTStatesForModel(roms.ModelPentagon))
			frame++
		}
	}
	tap := func(keys ...[2]int) { // {row, mask}
		for _, k := range keys {
			emu.kbd.PressMatrixKey(k[0], byte(k[1]), true)
		}
		run(30)
		for _, k := range keys {
			emu.kbd.PressMatrixKey(k[0], byte(k[1]), false)
		}
		run(30)
	}
	// 48 BASIC, then what RANDOMIZE USR 15616 does: enter TR-DOS at $3D00.
	emu.mem.PageMemory(0x10)
	emu.cpu.PC = 0
	run(100)
	for i, b := range []byte{0xCD, 0x00, 0x3D, 0x18, 0xFE} { // CALL $3D00; JR $
		emu.mem.Write(uint16(0x8000+i), b)
	}
	emu.cpu.PC = 0x8000
	run(100)
	tap([2]int{2, 0x08}) // R: RUN
	tap([2]int{6, 0x01}) // ENTER
	run(400)
	if !sawReadyCheck {
		t.Fatal("never reached the TR-DOS drive-ready check: the key sequence no longer gets to RUN")
	}
	if sawNoDisk {
		t.Error("TR-DOS reported \"No disk\" with a disk in the drive")
	}
}

// Sanity: a blank image is the size LoadImage expects (guards the test helper).
func TestBlankTRDSize(t *testing.T) {
	data, err := os.ReadFile(blankTRD(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := betadisk.LoadImage(data); err != nil {
		t.Errorf("blank TRD not a valid image: %v", err)
	}
}

// Inserting a disk in drive A of a 128K-class machine boots it into TR-DOS, as
// the Beta's boot switch does on a reset: the machine resets with 48 BASIC
// selected and the TR-DOS ROM paged over $0000. TR-DOS then sits in its
// command loop, paging itself in and out through the $3Dxx entry. Without the
// boot the Pentagon stays in its 128 menu and the TR-DOS ROM never pages in.
func TestMountTRDBootsTRDOS(t *testing.T) {
	for _, model := range []roms.SpectrumModel{roms.ModelPentagon, roms.Model128K, roms.Model48K} {
		emu, err := newEmulator(model)
		if err != nil {
			t.Fatalf("newEmulator(%v): %v", model, err)
		}
		for i := 0; i < 50; i++ {
			emu.cpu.ExecuteFrame(frameTStatesForModel(model))
		}
		if err := emu.mountTRD(0, blankTRD(t)); err != nil {
			t.Fatalf("mountTRD: %v", err)
		}
		if !emu.mem.IsBetaActive() || emu.cpu.PC != 0 {
			t.Errorf("%v: after mount beta active=%v PC=%04X, want TR-DOS paged at PC 0000",
				model, emu.mem.IsBetaActive(), emu.cpu.PC)
		}
		pageIns, wasActive := 0, emu.mem.IsBetaActive()
		emu.cpu.AddPreFetchHook("test-boot", func(uint16) {
			now := emu.mem.IsBetaActive()
			if now && !wasActive {
				pageIns++
			}
			wasActive = now
		})
		for i := 0; i < 300; i++ {
			emu.cpu.ExecuteFrame(frameTStatesForModel(model))
		}
		if pageIns == 0 {
			t.Errorf("%v: TR-DOS never paged back in through $3Dxx after boot", model)
		}
	}
}

// A disk in drive B is just inserted: only drive A boots.
func TestMountTRDDriveBDoesNotBoot(t *testing.T) {
	emu, err := newEmulator(roms.ModelPentagon)
	if err != nil {
		t.Fatal(err)
	}
	emu.cpu.PC = 0x1234
	if err := emu.mountTRD(1, blankTRD(t)); err != nil {
		t.Fatal(err)
	}
	if emu.cpu.PC != 0x1234 || emu.mem.IsBetaActive() {
		t.Errorf("drive B mount rebooted: PC=%04X beta active=%v", emu.cpu.PC, emu.mem.IsBetaActive())
	}
}
