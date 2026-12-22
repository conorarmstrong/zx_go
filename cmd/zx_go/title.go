package main

import (
	"fmt"
	"time"

	"fyne.io/fyne/v2"

	"github.com/conorarmstrong/zx_go/pkg/roms"
	"github.com/conorarmstrong/zx_go/pkg/version"
)

// statusDuration is how long a status message stays in the title bar.
const statusDuration = 2 * time.Second

// statusMessage is a short notice shown in the title bar until it expires.
type statusMessage struct {
	text  string
	until time.Time
}

// setStatus shows text in the title bar for a moment. The hotkeys use it: a
// dialog would take the keyboard away from the running program.
func (e *emulator) setStatus(text string) {
	e.status.Store(&statusMessage{text: text, until: time.Now().Add(statusDuration)})
}

// windowTitle is the title bar's text.
func windowTitle(model roms.SpectrumModel, paused bool, status string) string {
	s := fmt.Sprintf("ZX Spectrum Emulator %s - %s", version.Version, roms.GetModelName(model))
	if paused {
		s += " (Paused)"
	}
	if status != "" {
		s += " - " + status
	}
	return s
}

// stopped reports whether the machine is held, by the emulator's own pause or
// by the telnet debugger's.
func (e *emulator) stopped() bool {
	return e.paused.Load() || (e.rdbg != nil && e.rdbg.paused.Load())
}

// syncTitle brings the title bar up to date. The frame loop calls it every
// tick, paused or not, so a pause shows whichever way it was made: the menu,
// the debugger or a breakpoint.
func (e *emulator) syncTitle(now time.Time) {
	if e.window == nil {
		return
	}
	status := ""
	if m := e.status.Load(); m != nil && now.Before(m.until) {
		status = m.text
	}
	title := windowTitle(e.currentModel(), e.stopped(), status)
	if title == e.lastTitle {
		return
	}
	e.lastTitle = title
	fyne.Do(func() { e.window.SetTitle(title) })
}
