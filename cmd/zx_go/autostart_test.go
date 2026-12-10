package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/conorarmstrong/zx_go/pkg/config"
	"github.com/conorarmstrong/zx_go/pkg/roms"
	"github.com/conorarmstrong/zx_go/pkg/snapshot"
)

// Autostart is on until the user turns it off: an absent setting means on.
func TestAutostartTapesEnabledDefaultsOn(t *testing.T) {
	if !autostartTapesEnabled(&config.Config{}) {
		t.Error("absent setting should mean on")
	}
	off, on := false, true
	if autostartTapesEnabled(&config.Config{AutoStartTapes: &off}) {
		t.Error("explicit off was ignored")
	}
	if !autostartTapesEnabled(&config.Config{AutoStartTapes: &on}) {
		t.Error("explicit on was ignored")
	}
}

// tapBlock frames one tape block: the 2-byte length, the flag, the data and
// the XOR checksum.
func tapBlock(flag byte, data []byte) []byte {
	body := append([]byte{flag}, data...)
	var csum byte
	for _, b := range body {
		csum ^= b
	}
	body = append(body, csum)
	return append([]byte{byte(len(body)), byte(len(body) >> 8)}, body...)
}

// writeAutostartTAP writes a tape holding the BASIC program
// `10 POKE 32768,42`, saved with LINE 10 so it runs as soon as it loads. A
// load is proved by the byte appearing at 32768.
func writeAutostartTAP(t *testing.T) string {
	t.Helper()
	// Line 10: POKE 32768,42 with the ROM's hidden 5-byte number forms.
	stmt := []byte{0xF4} // POKE
	stmt = append(stmt, []byte("32768")...)
	stmt = append(stmt, 0x0E, 0x00, 0x00, 0x00, 0x80, 0x00)
	stmt = append(stmt, ',')
	stmt = append(stmt, []byte("42")...)
	stmt = append(stmt, 0x0E, 0x00, 0x00, 42, 0x00, 0x00)
	stmt = append(stmt, 0x0D)
	prog := []byte{0x00, 10, byte(len(stmt)), byte(len(stmt) >> 8)}
	prog = append(prog, stmt...)

	hdr := []byte{0x00} // Program
	hdr = append(hdr, []byte("autostart ")...)
	hdr = append(hdr, byte(len(prog)), byte(len(prog)>>8)) // data length
	hdr = append(hdr, 10, 0)                               // LINE 10
	hdr = append(hdr, byte(len(prog)), byte(len(prog)>>8)) // program length, no variables

	out := append(tapBlock(0x00, hdr), tapBlock(0xFF, prog)...)
	p := filepath.Join(t.TempDir(), "autostart.tap")
	if err := os.WriteFile(p, out, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestTapeAutostartModels: the models whose ROM reads a tape get an autostart
// sequence; the Next, the SAM and the ZX80/ZX81 do not.
func TestTapeAutostartModels(t *testing.T) {
	for _, m := range []roms.SpectrumModel{
		roms.Model48K, roms.Model128K, roms.ModelPlus2, roms.ModelPlus2A,
		roms.ModelPlus3, roms.ModelPentagon,
	} {
		if len(tapeAutostartSteps(m)) == 0 {
			t.Errorf("%s: no autostart sequence", roms.GetModelName(m))
		}
	}
	for _, m := range []roms.SpectrumModel{roms.ModelNext, roms.ModelSAM, roms.ModelZX81, roms.ModelZX80} {
		if steps := tapeAutostartSteps(m); steps != nil {
			t.Errorf("%s: unexpected autostart sequence", roms.GetModelName(m))
		}
	}
}

// TestTapeAutostartLoadsAndRuns resets each tape-capable model, types its
// loading command through the keyboard matrix and checks the program on the
// tape loaded and ran. The keystrokes go through the same matrix a person
// types on; nothing in the machine is bypassed except by the fast-load trap
// the GUI always installs.
func TestTapeAutostartLoadsAndRuns(t *testing.T) {
	for _, m := range []roms.SpectrumModel{
		roms.Model48K, roms.Model128K, roms.ModelPlus2, roms.ModelPlus2A,
		roms.ModelPlus3, roms.ModelPentagon,
	} {
		t.Run(roms.GetModelName(m), func(t *testing.T) {
			emu, err := newEmulator(m)
			if err != nil {
				t.Skipf("emulator construction failed: %v", err)
			}
			installTapeTrap(emu)
			if err := loadTapeFile(emu, writeAutostartTAP(t)); err != nil {
				t.Fatal(err)
			}
			// Let the machine run a while first, as it would have before the
			// user opened the tape.
			for i := 0; i < 50; i++ {
				emu.runGUIFrame(nil)
			}
			if !emu.autostartTape() {
				t.Fatal("autostartTape refused a tape-capable model")
			}
			for i := 0; i < 1500 && emu.mem.Read(32768) != 42; i++ {
				emu.runGUIFrame(nil)
			}
			if got := emu.mem.Read(32768); got != 42 {
				t.Fatalf("program did not load and run: (32768) = %d, PC=$%04X", got, emu.cpu.PC)
			}
		})
	}
}

// TestTapeAutostartRefusedWithoutTape: with no tape in the deck there is
// nothing to start, so the machine is not reset.
func TestTapeAutostartRefusedWithoutTape(t *testing.T) {
	emu, err := newEmulator(roms.Model48K)
	if err != nil {
		t.Skipf("emulator construction failed: %v", err)
	}
	if emu.autostartTape() {
		t.Fatal("autostartTape started with an empty deck")
	}
	if emu.nexloadMacro != nil {
		t.Fatal("a keystroke macro was armed with an empty deck")
	}
}

// TestRebootCancelsTapeAutostart: the autostart keystrokes belong to the boot
// they were armed for. A reset before they finish must drop them, or they are
// typed into whatever runs next.
func TestRebootCancelsTapeAutostart(t *testing.T) {
	emu, err := newEmulator(roms.Model48K)
	if err != nil {
		t.Skipf("emulator construction failed: %v", err)
	}
	if err := loadTapeFile(emu, writeAutostartTAP(t)); err != nil {
		t.Fatal(err)
	}
	if !emu.autostartTape() {
		t.Fatal("autostartTape refused the 48K")
	}
	emu.coreMu.Lock()
	emu.rebootLocked()
	emu.coreMu.Unlock()
	if emu.nexloadMacro != nil {
		t.Fatal("the autostart keystrokes survived a reset")
	}
}

// TestSnapshotLoadCancelsTapeAutostart: a snapshot loaded while the autostart
// is still typing replaces the machine state, so the keystrokes must stop.
func TestSnapshotLoadCancelsTapeAutostart(t *testing.T) {
	emu, err := newEmulator(roms.Model48K)
	if err != nil {
		t.Skipf("emulator construction failed: %v", err)
	}
	if err := loadTapeFile(emu, writeAutostartTAP(t)); err != nil {
		t.Fatal(err)
	}
	if !emu.autostartTape() {
		t.Fatal("autostartTape refused the 48K")
	}
	emu.coreMu.Lock()
	err = applySnapshotToEmulatorLocked(emu, snapshot.New())
	emu.coreMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if emu.nexloadMacro != nil {
		t.Fatal("the autostart keystrokes survived a snapshot load")
	}
}
