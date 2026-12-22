package main

import (
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/conorarmstrong/zx_go/pkg/debugger"
	"github.com/conorarmstrong/zx_go/pkg/roms"
)

// Everything armed in the debugger has to follow the machine across a core
// rebuild. The hooks sat on the old core, so the commands still listed them
// and they never fired again.
func TestDebuggerToolsSurviveACoreRebuild(t *testing.T) {
	memWatchPtr.Store(nil)
	readWatchPtr.Store(nil)
	t.Cleanup(func() { memWatchPtr.Store(nil); readWatchPtr.Store(nil) })

	emu := silentMobileEmulator(t, roms.Model48K)
	d := startDebugger(t, emu)
	emu.rdbg = d
	d.paused.Store(true)
	for _, cmd := range []string{
		"watch-mem ram 2 0000 00FF",
		"watch-read ram 0 0000 00FF",
		"watch-port FB",
		"crash-detect set nop-slide 5",
		"provenance on",
		"trace-writes $8000-$80FF",
		"tt-on 100 8",
	} {
		if got := d.handleCommand(cmd); !strings.HasPrefix(got, "OK") {
			t.Fatalf("%s = %q", cmd, got)
		}
	}
	d.handleCommand("tt-snap before")

	// Out through a machine with no ULA, and back.
	adopt(t, emu, roms.ModelZX81)
	adopt(t, emu, roms.Model48K)

	fires := func(name string, f func()) {
		t.Helper()
		d.paused.Store(false)
		f()
		if !d.paused.Load() {
			t.Errorf("%s does not fire after the switch", name)
		}
	}
	fires("watch-mem", func() { emu.mem.Write(0x8010, 0x42) })
	fires("watch-read", func() { emu.mem.Read(0xC010) })
	fires("watch-port", func() { emu.ula.WritePort(0x00FB, 1) })

	if r := d.provenance.lookup(0x8010); !r.valid || r.val != 0x42 {
		t.Error("provenance does not record the write")
	}
	if d.traceWrites.count.Load() == 0 {
		t.Error("trace-writes does not see the write")
	}

	d.crashDetectPause.Store(true)
	fires("crash-detect", func() {
		emu.cpu.BreakpointCheck = nil
		emu.cpu.PC = 0x9000 // blank RAM: a run of NOPs
		for i := 0; i < 8; i++ {
			emu.cpu.StepInstructionWithIRQ()
		}
	})

	if n := emu.timeTravel.Len(); n != 0 {
		t.Errorf("%d checkpoints of the old machine are still offered", n)
	}
	emu.cpu.PC = 0x9000
	for i := 0; i < 300; i++ {
		emu.cpu.StepInstructionWithIRQ()
	}
	if emu.timeTravel.Len() == 0 {
		t.Error("time travel takes no checkpoints after the switch")
	}
}

// A tool that is not armed must be armable on the new core.
func TestClearedWatchCanBeSetAgainAfterACoreRebuild(t *testing.T) {
	t.Cleanup(func() { memWatchPtr.Store(nil) })
	emu := silentMobileEmulator(t, roms.Model48K)
	d := startDebugger(t, emu)
	emu.rdbg = d
	d.paused.Store(true)
	d.handleCommand("watch-mem ram 2 0000 00FF")
	d.handleCommand("clear-watch-mem")
	adopt(t, emu, roms.ModelZX81)
	adopt(t, emu, roms.Model48K)
	d.handleCommand("watch-mem ram 2 0000 00FF")
	d.paused.Store(false)
	emu.mem.Write(0x8010, 1)
	if !d.paused.Load() {
		t.Error("watch-mem set after the switch does not fire")
	}
}

func TestStepOverACallWithABreakpointOnIt(t *testing.T) {
	for _, c := range []struct {
		name string
		op   byte
	}{
		{"CALL", 0xCD},
		{"CALL Z, not taken", 0xCC},
	} {
		emu := silentMobileEmulator(t, roms.Model48K)
		d := startDebugger(t, emu)
		runLoop(t, emu, d)
		d.handleCommand("pause")
		for i, b := range []byte{c.op, 0x00, 0x90, 0x00} {
			emu.mem.Write(0x8000+uint16(i), b)
		}
		emu.mem.Write(0x9000, 0x3C) // INC A
		emu.mem.Write(0x9001, 0xC9) // RET
		emu.cpu.PC, emu.cpu.SP, emu.cpu.A, emu.cpu.F = 0x8000, 0xBFF0, 7, 0
		emu.cpu.IFF1 = false
		d.handleCommand("set-breakpoint 8000 any-bank")
		got := d.handleCommand("step-over")
		if !strings.HasPrefix(got, "OK") || emu.cpu.PC != 0x8003 {
			t.Errorf("%s: step-over = %q, PC=$%04X, want $8003", c.name, got, emu.cpu.PC)
		}
		if want := map[byte]byte{0xCD: 8, 0xCC: 7}[c.op]; emu.cpu.A != want {
			t.Errorf("%s: A = %d, want %d", c.name, emu.cpu.A, want)
		}
	}
}

// The ZX81 makes its interrupts outside the CPU. A single step that goes
// straight to the CPU leaves a HALT asleep for good.
func TestSingleStepWakesAZX81Halt(t *testing.T) {
	emu := silentMobileEmulator(t, roms.ModelZX81)
	emu.mem.Write(0x4400, 0x76) // HALT
	emu.cpu.PC, emu.cpu.SP = 0x4400, 0x7FF0
	emu.cpu.IFF1, emu.cpu.IM = true, 1
	for i := 0; i < 400; i++ {
		emu.stepCPU()
		if !emu.cpu.Halted && i > 0 {
			return
		}
	}
	t.Error("the HALT never ended")
}

// The telnet debugger has its own pause, which holds the frame loop.
func TestTitleKnowsADebuggerPause(t *testing.T) {
	emu := silentMobileEmulator(t, roms.Model48K)
	emu.paused.Store(false)
	if emu.stopped() {
		t.Error("a running machine is reported stopped")
	}
	d := startDebugger(t, emu)
	emu.rdbg = d
	d.paused.Store(true)
	if !emu.stopped() {
		t.Error("a debugger pause is not reported")
	}
}

func TestARefusedQuickLoadKeepsTheRecording(t *testing.T) {
	quickSaveSlotOverride = filepath.Join(t.TempDir(), "q.zxgostate")
	t.Cleanup(func() { quickSaveSlotOverride = "" })
	sam := silentMobileEmulator(t, roms.ModelSAM)
	if err := sam.quickSaveState(); err != nil {
		t.Fatal(err)
	}
	emu := silentMobileEmulator(t, roms.Model48K)
	if err := emu.startRZXRecording(filepath.Join(t.TempDir(), "r.rzx"), false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(emu.endRZXSessions)
	if err := emu.loadRegistryState(quickSaveSlotOverride); err == nil {
		t.Fatal("a SAM state loaded into a 48K")
	}
	if emu.rzxRecord.Load() == nil {
		t.Error("the refused load ended the recording")
	}
}

// The visual debugger's window stays open across a switch. It went on showing
// the machine that had been thrown away, and its breakpoints never fired.
func TestVisualDebuggerFollowsACoreRebuild(t *testing.T) {
	app := test.NewApp()
	app.Settings().SetTheme(theme.DefaultTheme()) // the test theme has no bold monospace
	t.Cleanup(app.Quit)
	emu := silentMobileEmulator(t, roms.Model48K)
	dbg := debugger.NewWithBreakpoints(emu.cpu, emu.debugMemory(), app, emu.sharedBreakpoints())
	dbg.SetRegWatches(emu.sharedRegWatches())
	emu.attachVisualDebugger(dbg)
	emu.sharedBreakpoints().Add(0x9000, debugger.BPEntry{Bank: -1})

	adopt(t, emu, roms.ModelZX81)
	adopt(t, emu, roms.Model128K)
	dbg.Refresh()

	emu.paused.Store(false)
	emu.cpu.PC = 0x9000
	if !emu.cpu.BreakpointCheck(0x9000) || !emu.paused.Load() {
		t.Error("the breakpoint does not stop the new machine")
	}
	before := emu.debugHistory.Len()
	emu.cpu.StepInstructionWithIRQ()
	if emu.debugHistory.Len() == before {
		t.Error("history is not recorded from the new machine")
	}
}

func TestCommandsWaitForAMachineSwitch(t *testing.T) {
	var none *remoteDebugger
	none.holdCommands()() // no telnet debugger running

	d := &remoteDebugger{}
	release := d.holdCommands()
	if d.mu.TryLock() {
		t.Fatal("a command could run during the switch")
	}
	release()
	if !d.mu.TryLock() {
		t.Fatal("commands stay blocked after the switch")
	}
}
