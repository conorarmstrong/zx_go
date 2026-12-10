package main

import (
	"testing"
	"time"

	"fyne.io/fyne/v2"

	"github.com/conorarmstrong/zx_go/pkg/roms"
)

// Holding F9 fast-forwards; letting go stops it. The key is the emulator's,
// so it never reaches the Spectrum keyboard.
func TestFastForwardHeldKey(t *testing.T) {
	emu, err := newEmulator(roms.Model48K)
	if err != nil {
		t.Skipf("emulator construction failed: %v", err)
	}
	emu.handleKeyDown(&fyne.KeyEvent{Name: fastForwardKey})
	if !emu.fastForwarding() {
		t.Fatal("F9 down did not start fast-forward")
	}
	if len(emu.keyQueue) != 0 {
		t.Fatal("F9 was queued for the Spectrum keyboard")
	}
	emu.handleKeyUp(&fyne.KeyEvent{Name: fastForwardKey})
	if emu.fastForwarding() {
		t.Fatal("F9 up did not stop fast-forward")
	}
}

// Losing focus lifts a held F9, as it lifts every held key, but leaves the
// menu toggle alone: choosing the menu item is itself what takes the focus.
func TestFastForwardFocusLoss(t *testing.T) {
	emu, err := newEmulator(roms.Model48K)
	if err != nil {
		t.Skipf("emulator construction failed: %v", err)
	}
	emu.handleKeyDown(&fyne.KeyEvent{Name: fastForwardKey})
	emu.releaseAllInput()
	if emu.fastForwarding() {
		t.Fatal("a held F9 survived focus loss")
	}
	emu.fastForwardLatched.Store(true)
	emu.releaseAllInput()
	if !emu.fastForwarding() {
		t.Fatal("focus loss cleared the menu toggle")
	}
}

// Fast-forward waits while a keystroke macro types (tape autostart, the
// .nex loader): the macro steps once per tick, so a burst would hold each
// key long enough for the ROM to auto-repeat it.
func TestFastForwardWaitsForMacro(t *testing.T) {
	emu, err := newEmulator(roms.Model48K)
	if err != nil {
		t.Skipf("emulator construction failed: %v", err)
	}
	emu.fastForwardLatched.Store(true)
	emu.nexloadMacro = &nexloadMacro{steps: tapeAutostartSteps(roms.Model48K)}
	if emu.fastForwarding() {
		t.Fatal("fast-forward ran while a macro was typing")
	}
	emu.nexloadMacro = nil
	if !emu.fastForwarding() {
		t.Fatal("fast-forward did not resume after the macro")
	}
}

// The tape turbo burst always runs its frames; a fast-forward burst runs
// as many as fit in three quarters of the tick, so the window stays
// responsive however slow the host is, and always at least one.
func TestBurstShouldStop(t *testing.T) {
	period := 20 * time.Millisecond
	cases := []struct {
		ff      bool
		k       int
		elapsed time.Duration
		want    bool
	}{
		{false, 5, time.Second, false},
		{true, 0, time.Second, false},
		{true, 5, 10 * time.Millisecond, false},
		{true, 5, 15 * time.Millisecond, true},
		{true, 5, 30 * time.Millisecond, true},
	}
	for _, c := range cases {
		if got := burstShouldStop(c.ff, c.k, c.elapsed, period); got != c.want {
			t.Errorf("burstShouldStop(ff=%v, k=%d, elapsed=%v) = %v, want %v", c.ff, c.k, c.elapsed, got, c.want)
		}
	}
}
