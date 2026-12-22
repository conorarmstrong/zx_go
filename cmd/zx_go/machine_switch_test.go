package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/conorarmstrong/zx_go/pkg/config"
	"github.com/conorarmstrong/zx_go/pkg/next/sdcard"
	"github.com/conorarmstrong/zx_go/pkg/opus"
	"github.com/conorarmstrong/zx_go/pkg/roms"
	"github.com/conorarmstrong/zx_go/pkg/rzx"
	"github.com/conorarmstrong/zx_go/pkg/snapshot"
)

func blankOPD(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "blank.opd")
	if err := os.WriteFile(path, make([]byte, 184320), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// adopt switches emu to a freshly built machine, as the Machine menu does when
// it crosses the ZX80/ZX81 or SAM boundary.
func adopt(t *testing.T, emu *emulator, model roms.SpectrumModel) {
	t.Helper()
	emu.adoptCore(silentMobileEmulator(t, model))
	if emu.model != model {
		t.Fatalf("model = %v, want %v", emu.model, model)
	}
}

func switchInPlace(t *testing.T, emu *emulator, model roms.SpectrumModel) {
	t.Helper()
	if err := emu.mem.SwitchModel(model); err != nil {
		t.Fatal(err)
	}
	emu.model = model
	emu.refitClassicInterfaces()
	emu.rebootLocked()
}

func TestAdoptCoreKeepsTheJoystickAndTapeTrap(t *testing.T) {
	emu := silentMobileEmulator(t, roms.Model48K)
	emu.joystickType = JoystickKempston
	adopt(t, emu, roms.ModelZX81)
	adopt(t, emu, roms.Model48K)
	if !emu.ula.KempstonEnabled {
		t.Error("Kempston is selected but the new ULA does not answer it")
	}
	if emu.cpu.TrapCheck == nil {
		t.Error("the new CPU has no fast tape load trap")
	}
}

// The disk interfaces are wired to one memory and CPU. Kept across a rebuild,
// the next mount reused them and reached neither.
func TestDiskInterfacesAreRefittedAfterACoreRebuild(t *testing.T) {
	emu := silentMobileEmulator(t, roms.Model48K)
	if _, err := emu.mountOPD(0, blankOPD(t)); err != nil {
		t.Fatal(err)
	}
	if err := emu.mountTRD(1, blankTRD(t)); err != nil {
		t.Fatal(err)
	}
	adopt(t, emu, roms.ModelZX81)
	adopt(t, emu, roms.Model48K)
	fresh, err := emu.mountOPD(0, blankOPD(t))
	if err != nil {
		t.Fatal(err)
	}
	if !fresh {
		t.Error("the Opus was reported fitted to a machine it was never wired to")
	}
	if emu.betaDisk != nil {
		t.Error("the Beta Disk of the old core survived")
	}
}

func TestOpusAndInterface1LeaveThe48K(t *testing.T) {
	emu := silentMobileEmulator(t, roms.Model48K)
	if err := emu.enableInterface1(); err != nil {
		t.Skipf("Interface 1: %v", err)
	}
	if _, err := emu.mountOPD(0, blankOPD(t)); err != nil {
		t.Fatal(err)
	}
	switchInPlace(t, emu, roms.Model128K)
	if emu.opus != nil {
		t.Error("the Opus still overlays the 128K's ROM")
	}
	if emu.peripherals.IsInterface1Enabled() || emu.cpu.PreFetchHook != nil {
		t.Error("the Interface 1 still pages over the 128K's ROM")
	}
}

// Which page holds 48 BASIC differs between the 48K and the 128K. A Beta Disk
// fitted on the 48K kept looking for it in the 128K's editor ROM.
func TestBetaDiskFollowsTheModel(t *testing.T) {
	emu := silentMobileEmulator(t, roms.Model48K)
	if err := emu.mountTRD(0, blankTRD(t)); err != nil {
		t.Fatal(err)
	}
	switchInPlace(t, emu, roms.Model128K)
	emu.mem.BetaPreFetch(0x3D00) // ROM 0, the editor
	if emu.mem.IsBetaActive() {
		t.Error("TR-DOS paged in over the 128K's editor ROM")
	}
	emu.mem.PageMemory(0x10) // ROM 1, 48 BASIC
	emu.mem.BetaPreFetch(0x3D00)
	if !emu.mem.IsBetaActive() {
		t.Error("TR-DOS did not page in from 48 BASIC on the 128K")
	}

	switchInPlace(t, emu, roms.ModelPlus3)
	if emu.betaDisk != nil {
		t.Error("the Beta Disk stayed on a +3, which cannot take one")
	}
}

func TestPeripheralSettingsSurviveOtherMachines(t *testing.T) {
	emu := silentMobileEmulator(t, roms.Model48K)
	cfg := &config.Config{SpecDrum: true, KempstonMouse: true, ZXPrinter: true}
	emu.restorePeripherals(cfg)
	adopt(t, emu, roms.ModelZX81)
	emu.restorePeripherals(cfg)
	if emu.peripherals.IsKempstonMouseEnabled() {
		t.Error("a ZX81 was given a Kempston mouse")
	}
	adopt(t, emu, roms.Model48K)
	emu.restorePeripherals(cfg)
	if !emu.speccyDAC.SpecDrumEnabled() || !emu.peripherals.IsKempstonMouseEnabled() || !emu.peripherals.IsZXPrinterEnabled() {
		t.Error("the peripherals were not restored on the way back")
	}
}

func TestUnsavedMediaNamesModifiedDisks(t *testing.T) {
	emu := silentMobileEmulator(t, roms.Model48K)
	path := blankOPD(t)
	if _, err := emu.mountOPD(0, path); err != nil {
		t.Fatal(err)
	}
	if got := emu.unsavedMedia(); len(got) != 0 {
		t.Fatalf("a disk nobody wrote to is unsaved: %v", got)
	}
	buf := make([]byte, opus.SectorSize)
	if err := emu.opus.Dev.Disk(0).WriteSector(0, 0, buf); err != nil {
		t.Fatal(err)
	}
	if got := emu.unsavedMedia(); len(got) != 1 {
		t.Fatalf("unsavedMedia = %v, want the Opus disk", got)
	}
	if got := emu.unsavedOnSwitch(roms.Model128K); len(got) != 1 {
		t.Errorf("a switch to 128K loses the disk but unsavedOnSwitch = %v", got)
	}
	if err := emu.saveOPD(0, path); err != nil {
		t.Fatal(err)
	}
	if got := emu.unsavedMedia(); len(got) != 0 {
		t.Errorf("still unsaved after saving: %v", got)
	}
}

func TestSAMReleasesKeysOnFocusLoss(t *testing.T) {
	emu := silentMobileEmulator(t, roms.ModelSAM)
	idle := emu.sam.Kbd.Scan(0xFE)
	for name, release := range map[string]func(){"focus loss": emu.releaseAllInput, "reboot": emu.reboot} {
		emu.sam.Kbd.SetKey(0, 1, true)
		release()
		if got := emu.sam.Kbd.Scan(0xFE); got != idle {
			t.Errorf("after %s the key is still down: %#02x, want %#02x", name, got, idle)
		}
	}
}

func TestRebootEndsAnRZXRecording(t *testing.T) {
	emu := silentMobileEmulator(t, roms.Model48K)
	path := filepath.Join(t.TempDir(), "r.rzx")
	if err := emu.startRZXRecording(path, false); err != nil {
		t.Fatal(err)
	}
	if err := emu.rzxRecord.Load().StoreFrame(1); err != nil {
		t.Fatal(err)
	}
	emu.reboot()
	if emu.rzxRecord.Load() != nil {
		t.Error("still recording across a reset")
	}
	file, err := rzx.ReadFile(path)
	if err != nil {
		t.Fatalf("the recording was not saved: %v", err)
	}
	if err := emu.startRZXPlayback(file); err != nil {
		t.Fatal(err)
	}
	emu.reboot()
	if emu.rzxPlayback.Load() != nil {
		t.Error("playback goes on feeding its input to the reset machine")
	}
}

func TestRZXModelComesFromItsSnapshot(t *testing.T) {
	emu := silentMobileEmulator(t, roms.ModelPlus3)
	path := filepath.Join(t.TempDir(), "r.rzx")
	if err := emu.startRZXRecording(path, false); err != nil {
		t.Fatal(err)
	}
	if err := emu.rzxRecord.Load().StoreFrame(1); err != nil {
		t.Fatal(err)
	}
	if err := emu.stopRZXRecording(); err != nil {
		t.Fatal(err)
	}
	file, err := rzx.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := rzxModel(file, roms.Model48K); got != roms.ModelPlus3 {
		t.Errorf("a +3 recording on a 48K asks for %v", got)
	}
}

func TestQuickLoadRefusesAnotherMachinesState(t *testing.T) {
	quickSaveSlotOverride = filepath.Join(t.TempDir(), "q.szx")
	t.Cleanup(func() { quickSaveSlotOverride = "" })
	if err := silentMobileEmulator(t, roms.Model128K).quickSaveState(); err != nil {
		t.Fatal(err)
	}
	emu := silentMobileEmulator(t, roms.Model48K)
	emu.cpu.PC = 0x1234
	if err := emu.quickLoadState(); err == nil {
		t.Error("a 128K state loaded into a 48K")
	}
	if emu.cpu.PC != 0x1234 {
		t.Error("the refused load changed the machine")
	}
	if err := silentMobileEmulator(t, roms.ModelPlus2).quickLoadState(); err != nil {
		t.Errorf("a +2 can run a 128K state: %v", err)
	}
}

func TestSnapshotCarriesTheAY(t *testing.T) {
	src := silentMobileEmulator(t, roms.Model128K)
	src.ula.AY().WriteRegister(8, 15)
	src.ula.AY().SelectRegister(8)
	snap, err := createSnapshotFromEmulator(src)
	if err != nil {
		t.Fatal(err)
	}
	dst := silentMobileEmulator(t, roms.Model128K)
	if err := applySnapshotToEmulator(dst, snap); err != nil {
		t.Fatal(err)
	}
	if sel, regs := dst.ula.AY().Registers(); sel != 8 || regs[8] != 15 {
		t.Errorf("AY after restore: selected %d, volume A %d", sel, regs[8])
	}
	// One with no sound state silences the previous program.
	if err := applySnapshotToEmulator(dst, snapshot.New()); err != nil {
		t.Fatal(err)
	}
	if _, regs := dst.ula.AY().Registers(); regs[8] != 0 {
		t.Error("the previous program's note is still sounding")
	}
}

// A 48K snapshot must reach bank 0 at $C000 even when the running 128K title
// has locked paging with another bank there.
func TestApply48KSnapshotThroughALockedLatch(t *testing.T) {
	for _, model := range []roms.SpectrumModel{roms.Model128K, roms.ModelPlus3} {
		emu := silentMobileEmulator(t, model)
		emu.mem.PageMemory(0x23) // bank 3, locked
		snap := snapshot.New()
		snap.Memory.RAM[0][0] = 0xA5
		if err := applySnapshotToEmulator(emu, snap); err != nil {
			t.Fatal(err)
		}
		if got := emu.mem.Read(0xC000); got != 0xA5 {
			t.Errorf("%s: $C000 = %#02x, want bank 0's $a5", roms.GetModelName(model), got)
		}
	}
}

func TestWrittenSDCardSurvivesLeavingTheNext(t *testing.T) {
	card := func() *sdcard.ImageSource {
		src, err := sdcard.NewImageSource(make([]byte, 1024), false)
		if err != nil {
			t.Fatal(err)
		}
		return src
	}
	e := &emulator{}
	first := card()
	e.sdImageSrc = e.keepWrittenSD("a.img", first)
	if second := card(); e.keepWrittenSD("a.img", second) != second {
		t.Error("an untouched card was kept instead of re-read from the host")
	}
	if err := e.sdImageSrc.WriteBlock(0, make([]byte, 512)); err != nil {
		t.Fatal(err)
	}
	if e.keepWrittenSD("a.img", card()) != first {
		t.Error("the guest's writes were dropped")
	}
	if other := card(); e.keepWrittenSD("b.img", other) != other {
		t.Error("another card was asked for and the old one stayed in")
	}
}

func TestWindowTitle(t *testing.T) {
	base := windowTitle(roms.Model48K, false, "")
	if got := windowTitle(roms.Model48K, true, "State saved"); got != base+" (Paused) - State saved" {
		t.Errorf("title = %q", got)
	}
}

// Earlier versions recorded a +3's quick save as a 128K. With $1FFD at zero
// nothing in the file says otherwise, and F4 must still load it.
func TestQuickLoadAcceptsAnOldPlus3State(t *testing.T) {
	quickSaveSlotOverride = filepath.Join(t.TempDir(), "q.szx")
	t.Cleanup(func() { quickSaveSlotOverride = "" })
	old := snapshot.New()
	old.Memory.Is128K, old.Memory.Machine = true, snapshot.Machine128K
	old.CPU.PC = 0x1234
	if err := old.Save(quickSaveSlotOverride); err != nil {
		t.Fatal(err)
	}
	emu := silentMobileEmulator(t, roms.ModelPlus3)
	if err := emu.quickLoadState(); err != nil {
		t.Fatal(err)
	}
	if emu.cpu.PC != 0x1234 {
		t.Errorf("PC = %#04x, want $1234", emu.cpu.PC)
	}
}

// The DISCiPLE and the Beta Disk both want the ROM area and the same FDC
// ports, so a TR-DOS boot has to press the DISCiPLE's inhibit button.
func TestTRDOSBootsWithADiscipleFitted(t *testing.T) {
	emu := silentMobileEmulator(t, roms.Model48K)
	if !emu.restorePeripherals(&config.Config{Disciple: true}) {
		t.Skip("no DISCiPLE ROM")
	}
	emu.reboot()
	if err := emu.mountTRD(0, blankTRD(t)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 300; i++ {
		emu.cpu.ExecuteFrame(frameTStatesForModel(emu.model))
	}
	if emu.peripherals.GetDisciple().IsROMPaged() {
		t.Error("GDOS is paged over TR-DOS")
	}
	lit := 0
	for addr := 0x4000; addr < 0x5800; addr++ {
		if emu.mem.Read(uint16(addr)) != 0 {
			lit++
		}
	}
	if lit == 0 {
		t.Error("TR-DOS drew nothing")
	}
	emu.reboot()
	if !emu.peripherals.IsDiscipleEnabled() || !emu.peripherals.GetDisciple().IsROMPaged() {
		t.Error("an ordinary reset did not bring the DISCiPLE back")
	}
}

// Something refused must leave a recording in progress alone.
func TestRefusedLoadsKeepTheRecording(t *testing.T) {
	quickSaveSlotOverride = filepath.Join(t.TempDir(), "q.szx")
	t.Cleanup(func() { quickSaveSlotOverride = "" })
	if err := silentMobileEmulator(t, roms.ModelPentagon).quickSaveState(); err != nil {
		t.Fatal(err)
	}
	emu := silentMobileEmulator(t, roms.ModelPlus3)
	if err := emu.startRZXRecording(filepath.Join(t.TempDir(), "r.rzx"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := emu.mountOPD(0, blankOPD(t)); err == nil {
		t.Error("a +3 took an Opus")
	}
	if err := emu.mountTRD(0, blankTRD(t)); err == nil {
		t.Error("a +3 took a Beta Disk")
	}
	if err := emu.quickLoadState(); err == nil {
		t.Error("a +3 took a Pentagon state")
	}
	if emu.rzxRecord.Load() == nil {
		t.Error("a refused load ended the recording")
	}
}
