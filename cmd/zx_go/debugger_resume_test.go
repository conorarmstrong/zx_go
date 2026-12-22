package main

import (
	"strings"
	"testing"
	"time"

	"github.com/conorarmstrong/zx_go/pkg/roms"
)

// runLoop stands in for the headless frame loop until the test ends.
func runLoop(t *testing.T, emu *emulator, d *remoteDebugger) {
	t.Helper()
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
			}
			d.WaitIfPaused()
			emu.coreMu.Lock()
			runOneFrameHeadless(emu, emu.model)
			emu.coreMu.Unlock()
		}
	}()
	t.Cleanup(func() {
		close(stop)
		d.stepping.Store(false)
		d.paused.Store(false)
		<-done
	})
}

// insnsAdvance reports whether the machine executes while left to run.
func insnsAdvance(d *remoteDebugger) bool {
	d.handleCommand("pause")
	before := d.emu.cpu.InstructionCount()
	d.handleCommand("continue")
	time.Sleep(100 * time.Millisecond)
	d.handleCommand("pause")
	after := d.emu.cpu.InstructionCount()
	d.handleCommand("continue")
	return after > before+1
}

func TestStepOnARunningMachine(t *testing.T) {
	for _, cmd := range []string{"step", "s", "forward 1", "f 1"} {
		emu, err := newEmulator(roms.Model48K)
		if err != nil {
			t.Fatalf("newEmulator: %v", err)
		}
		d := startDebugger(t, emu)
		runLoop(t, emu, d)
		time.Sleep(20 * time.Millisecond)
		if got := d.handleCommand(cmd); !strings.HasPrefix(got, "OK") || strings.Contains(got, "ERR") {
			t.Errorf("%s = %q", cmd, got)
		}
		if !insnsAdvance(d) {
			t.Errorf("%s: nothing executes afterwards", cmd)
		}
	}
}

// Only the loop goroutine may step a running CPU.
func TestContinueOnARunningMachineDoesNotStep(t *testing.T) {
	emu, err := newEmulator(roms.Model48K)
	if err != nil {
		t.Fatalf("newEmulator: %v", err)
	}
	d := startDebugger(t, emu)
	d.handleCommand("set-breakpoint 0000 any-bank")
	d.handleCommand("continue")
	if n := emu.cpu.InstructionCount(); n != 0 {
		t.Errorf("continue executed %d instructions from the command goroutine", n)
	}
}

// Every command that resumes must get off the breakpoint it is stopped on.
func TestResumingCommandsStepOffABreakpoint(t *testing.T) {
	for _, cmd := range []string{"continue", "cont-until a == $77", "continue-until a == $77", "bp-first-entry $9000"} {
		emu, err := newEmulator(roms.Model48K)
		if err != nil {
			t.Fatalf("newEmulator: %v", err)
		}
		d := startDebugger(t, emu)
		d.paused.Store(true)
		d.handleCommand("set-breakpoint 0000 any-bank")
		d.handleCommand(cmd)
		if emu.cpu.PC == 0 {
			t.Errorf("%s left the CPU on the breakpoint", cmd)
		}
		name, _, _ := strings.Cut(cmd, " ")
		if !commandsInvalidatingReverse[name] {
			t.Errorf("%s runs the machine but keeps the reverse cursor", name)
		}
	}
}

func TestZX81BreakpointsFireAndStepOff(t *testing.T) {
	emu, err := newEmulator(roms.ModelZX81)
	if err != nil {
		t.Fatalf("newEmulator: %v", err)
	}
	d := startDebugger(t, emu)
	runLoop(t, emu, d)
	time.Sleep(20 * time.Millisecond)
	if got := d.handleCommand("set-breakpoint 0038 any-bank"); !strings.HasPrefix(got, "OK") {
		t.Fatal(got)
	}
	stoppedAt := func(what string) {
		t.Helper()
		for i := 0; i < 200 && !d.paused.Load(); i++ {
			time.Sleep(5 * time.Millisecond)
		}
		if got := d.handleCommand("get-registers"); !d.paused.Load() || !strings.Contains(got, "PC=$0038") {
			t.Fatalf("%s: paused=%v %s", what, d.paused.Load(), got)
		}
	}
	stoppedAt("breakpoint")
	before := emu.cpu.InstructionCount()
	d.handleCommand("continue")
	stoppedAt("after continue")
	if emu.cpu.InstructionCount() == before {
		t.Error("continue did not leave the breakpoint")
	}
	if got := d.handleCommand("step"); got != "OK stepped" || emu.cpu.PC == 0x0038 {
		t.Errorf("step = %q, PC=$%04X", got, emu.cpu.PC)
	}
}
