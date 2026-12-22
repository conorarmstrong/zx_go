package main

import (
	"log/slog"

	"github.com/conorarmstrong/zx_go/pkg/config"
	"github.com/conorarmstrong/zx_go/pkg/roms"
)

// Tape autostart: opening a tape resets the machine and types its loading
// command, so a game starts without the user knowing LOAD "" or where the
// 48K keeps its keywords. The keys go through the keyboard matrix the same
// way a person's do, driven by the macro engine the .nex loader uses; nothing
// inside the machine is touched.

// Keyboard-matrix positions (row, mask) the autostart sequences press.
var (
	autostartKeyJ     = [][2]int{{6, 0x08}}            // J: LOAD in the 48K's K mode
	autostartKeyQuote = [][2]int{{7, 0x02}, {5, 0x01}} // SYMBOL SHIFT + P: "
	autostartKeyEnter = [][2]int{{6, 0x01}}
)

// autostartReadyScans is how many of the ROM's keyboard scans must have
// happened after the reset before the first key goes down. The ROMs scan only
// from the frame interrupt, which they enable once the RAM test and
// initialisation are over, so the scans starting is the machine's own signal
// that it is ready for a key.
const autostartReadyScans = 25

// A key is held for autostartHoldScans keyboard scans, well short of the
// ROMs' auto-repeat delay, then the matrix is left idle for
// autostartIdleScans so the ROM sees it lift before the next key.
const (
	autostartHoldScans = 4
	autostartIdleScans = 6
)

// tapeAutostartSteps returns the keystrokes that load a tape on model from a
// fresh reset, or nil when the model does not read tapes through a Sinclair
// ROM (the Next, the SAM Coupé, the ZX80/ZX81).
//
// The 48K types LOAD "" and ENTER. The 128K, +2, +2A, +3 and Pentagon boot to
// a menu whose first, highlighted entry is the tape loader, so ENTER is
// enough.
func tapeAutostartSteps(model roms.SpectrumModel) []macroStep {
	var typed [][][2]int
	switch model {
	case roms.Model48K:
		typed = [][][2]int{autostartKeyJ, autostartKeyQuote, autostartKeyQuote, autostartKeyEnter}
	case roms.Model128K, roms.ModelPlus2, roms.ModelPlus2A, roms.ModelPlus3, roms.ModelPentagon:
		typed = [][][2]int{autostartKeyEnter}
	default:
		return nil
	}
	steps := []macroStep{{frames: 600, until: nexMacroSettled(autostartReadyScans)}}
	for _, keys := range typed {
		// Hold for a few scans, then leave the matrix idle long enough for
		// the ROM to see the key lift: the two quotes are the same key
		// twice and would otherwise read as one press.
		steps = append(steps,
			macroStep{keys: keys, frames: 50, until: nexMacroSettled(autostartHoldScans)},
			macroStep{frames: 50, until: nexMacroSettled(autostartIdleScans)},
		)
	}
	return steps
}

// autostartTapesEnabled reports the user's tape-autostart setting, which is
// on until they turn it off.
func autostartTapesEnabled(cfg *config.Config) bool {
	return cfg.AutoStartTapes == nil || *cfg.AutoStartTapes
}

// autostartTape resets the machine and arms the keystrokes that load the
// mounted tape from its start. It reports false, and leaves the machine
// alone, when there is no tape or the model has no autostart sequence.
func (e *emulator) autostartTape() bool {
	if e.ula == nil || e.mem == nil {
		return false
	}
	tp := e.ula.GetTapePlayer()
	if tp == nil || tp.BlockCount() == 0 {
		return false
	}
	model := e.mem.GetCurrentModel()
	steps := tapeAutostartSteps(model)
	if steps == nil {
		return false
	}
	e.endRZXSessions()
	e.coreMu.Lock()
	defer e.coreMu.Unlock()
	e.rebootLocked()
	// Back to the first block and stopped: the loader-activity auto-pause
	// starts it when the loader reads, so it cannot run ahead during the
	// reset and the typing.
	tp.Rewind()
	e.nexloadMacro = &nexloadMacro{steps: steps}
	slog.Info("tape autostart armed", "model", roms.GetModelName(model))
	return true
}
