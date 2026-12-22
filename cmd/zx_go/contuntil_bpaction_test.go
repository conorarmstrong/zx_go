package main

import (
	"strings"
	"testing"
	"time"

	"github.com/conorarmstrong/zx_go/pkg/roms"
)

// Covers cmdContUntil (arm / inspect / clear / bad-expr) plus the
// runBPAction dispatch loop and its oneLine / formatHex16 helpers.

func TestCmdContUntil(t *testing.T) {
	d := &remoteDebugger{}

	// No args, nothing armed.
	if got := d.cmdContUntil(nil); got != "OK (no cont-until armed)" {
		t.Errorf("inspect-empty = %q", got)
	}
	// Bad expression.
	if got := d.cmdContUntil([]string{"@@@"}); !strings.HasPrefix(got, "ERR condition") {
		t.Errorf("bad expr = %q", got)
	}
	// Arm a real condition — also clears paused.
	d.paused.Store(true)
	got := d.cmdContUntil([]string{"sp", "<", "$2000"})
	if !strings.HasPrefix(got, "OK cont-until") || !strings.HasSuffix(got, "running") {
		t.Errorf("arm = %q", got)
	}
	if d.paused.Load() {
		t.Error("arm should clear paused")
	}
	// Inspect while armed.
	if got := d.cmdContUntil(nil); !strings.Contains(got, "(armed)") {
		t.Errorf("inspect-armed = %q", got)
	}
	// Clear.
	if got := d.cmdContUntil([]string{"clear"}); got != "OK cont-until cleared" {
		t.Errorf("clear = %q", got)
	}
	if d.contUntilCond.Load() != nil {
		t.Error("clear should nil the condition")
	}
	if got := d.cmdContUntil([]string{"off"}); got != "OK cont-until cleared" {
		t.Errorf("off = %q", got)
	}
}

func TestRunBPAction(t *testing.T) {
	d := newRemoteWithCPU(t)
	// Empty / whitespace-only commands are skipped (no panic).
	d.runBPAction(0x1234, " ; ;  ")
	// A real command runs through handleCommand and emits a bp-action
	// log line. list-breakpoints needs only the bpsMap (nil → "no
	// breakpoints set"), so it dispatches cleanly on the fixture.
	d.runBPAction(0x4000, "list-breakpoints")
}

// The frame holds coreMu, and a machine switch takes the command lock before
// waiting for it. An action run inside the frame waited for that lock in turn.
func TestBreakpointActionWaitsForTheFrameToEnd(t *testing.T) {
	emu := silentMobileEmulator(t, roms.Model48K)
	d := startDebugger(t, emu)
	emu.rdbg = d
	d.paused.Store(true)
	for _, cmd := range []string{"tt-on 100 4", `set-breakpoint 0000 any-bank do "tt-snap hit"`} {
		if got := d.handleCommand(cmd); !strings.HasPrefix(got, "OK") {
			t.Fatalf("%s = %q", cmd, got)
		}
	}
	d.paused.Store(false)
	emu.cpu.PC = 0

	done := make(chan struct{})
	go func() {
		defer close(done)
		emu.coreMu.Lock()
		locked := make(chan struct{})
		go func() { // the machine switch
			release := d.holdCommands()
			close(locked)
			emu.coreMu.Lock()
			emu.coreMu.Unlock() //nolint:staticcheck // only the order matters
			release()
		}()
		<-locked
		emu.cpu.BreakpointCheck(0) // the frame reaches the breakpoint
		emu.coreMu.Unlock()
		d.runPendingAction()
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the frame and the machine switch are waiting for each other")
	}
	if got := d.handleCommand("tt-status"); !strings.Contains(got, "hit") {
		t.Errorf("the action did not run: %s", got)
	}
}

// TestContUntilConcurrentArmAndBreakpointCheckRead races cmdContUntil
// (as the telnet goroutine calls it) against the read pattern
// BreakpointCheck uses on every M1 fetch (as the CPU goroutine calls
// it): a single atomic Load followed by a read of the loaded spec's
// fields. Must be race-free under `go test -race`.
func TestContUntilConcurrentArmAndBreakpointCheckRead(t *testing.T) {
	d := newRemoteWithCPU(t)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 5000; i++ {
			d.cmdContUntil([]string{"sp", "<", "$2000"})
			d.cmdContUntil([]string{"clear"})
		}
	}()
	for i := 0; i < 5000; i++ {
		if specP := d.contUntilCond.Load(); specP != nil {
			_ = specP.expr
		}
	}
	<-done
}
