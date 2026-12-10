// Package web is the browser front end's machine driver. It holds everything
// the WebAssembly build needs that does not touch syscall/js: building a
// classic Spectrum from the embedded ROMs, running a frame at a time, mapping
// DOM key codes to the Spectrum matrix, and loading snapshots and tapes from
// bytes. It has no build tag, so it is tested natively; the syscall/js glue
// lives in cmd/zx_go_web.
package web

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
)

// codeKeys maps a DOM KeyboardEvent.code (the physical key, independent of the
// host layout) to the key name pkg/keyboard already understands. Letters and
// digits come from here so a game can hold them; punctuation comes from the
// typed character instead (see SymbolRune), exactly as in the desktop GUI.
//
// Meta is deliberately absent: the browser keeps those chords for itself.
var codeKeys = map[string]fyne.KeyName{
	"Enter":        fyne.KeyReturn,
	"NumpadEnter":  fyne.KeyReturn,
	"Space":        fyne.KeySpace,
	"Backspace":    fyne.KeyBackspace,
	"ArrowLeft":    fyne.KeyLeft,
	"ArrowRight":   fyne.KeyRight,
	"ArrowUp":      fyne.KeyUp,
	"ArrowDown":    fyne.KeyDown,
	"Escape":       fyne.KeyEscape,
	"Tab":          fyne.KeyTab,
	"ShiftLeft":    desktop.KeyShiftLeft,
	"ShiftRight":   desktop.KeyShiftRight,
	"ControlLeft":  desktop.KeyControlLeft,
	"ControlRight": desktop.KeyControlRight,
	"AltLeft":      desktop.KeyAltLeft,
	"AltRight":     desktop.KeyAltRight,
}

// KeyFromCode returns the key name for a DOM KeyboardEvent.code, or false when
// the key has no Spectrum meaning.
func KeyFromCode(code string) (fyne.KeyName, bool) {
	if len(code) == 4 && strings.HasPrefix(code, "Key") && code[3] >= 'A' && code[3] <= 'Z' {
		return fyne.KeyName(code[3:]), true
	}
	if len(code) == 6 && strings.HasPrefix(code, "Digit") && code[5] >= '0' && code[5] <= '9' {
		return fyne.KeyName(code[5:]), true
	}
	k, ok := codeKeys[code]
	return k, ok
}

// SymbolRune returns the character a key event typed when it is a single
// printable character, which is how the desktop app feeds pkg/keyboard's
// symbol table. Whether the Spectrum has that symbol is for TypeRune to say.
func SymbolRune(key string) (rune, bool) {
	r := []rune(key)
	if len(r) != 1 || r[0] <= ' ' {
		return 0, false
	}
	return r[0], true
}
