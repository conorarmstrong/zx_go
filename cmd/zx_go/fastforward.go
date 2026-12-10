package main

import (
	"time"

	"fyne.io/fyne/v2"
)

// Fast-forward runs the machine as fast as the host allows, up to
// tapeTurboFramesPerTick frames per tick, with the sound muted. It changes
// how many emulated frames run per real one, never what a frame does.

// fastForwardKey is held to fast-forward.
const fastForwardKey = fyne.KeyF9

// fastForwarding reports whether fast-forward is on: F9 held, or the
// Emulator menu toggle set. It waits while a keystroke macro types (tape
// autostart, the .nex loader): the macro steps once per tick, so a burst
// would hold each key long enough for the ROM to auto-repeat it.
func (e *emulator) fastForwarding() bool {
	if e.nexloadMacro != nil {
		return false
	}
	return e.fastForwardHeld.Load() || e.fastForwardLatched.Load()
}

// burstShouldStop reports whether a burst of frames in one tick should stop
// before running frame k. The tape turbo burst runs all its frames. A
// fast-forward burst stops once three quarters of the tick has gone, leaving
// the rest for the window, but always runs its first frame.
func burstShouldStop(ff bool, k int, elapsed, period time.Duration) bool {
	if !ff || k == 0 {
		return false
	}
	return elapsed >= period*3/4
}
