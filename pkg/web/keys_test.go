package web

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
)

func TestKeyFromCode(t *testing.T) {
	cases := []struct {
		code string
		want fyne.KeyName
	}{
		{"KeyA", fyne.KeyA},
		{"KeyZ", fyne.KeyZ},
		{"Digit0", fyne.Key0},
		{"Digit9", fyne.Key9},
		{"Enter", fyne.KeyReturn},
		{"NumpadEnter", fyne.KeyReturn},
		{"Space", fyne.KeySpace},
		{"Backspace", fyne.KeyBackspace},
		{"ArrowLeft", fyne.KeyLeft},
		{"ArrowRight", fyne.KeyRight},
		{"ArrowUp", fyne.KeyUp},
		{"ArrowDown", fyne.KeyDown},
		{"Escape", fyne.KeyEscape},
		{"Tab", fyne.KeyTab},
		{"ShiftLeft", desktop.KeyShiftLeft},
		{"ShiftRight", desktop.KeyShiftRight},
		{"ControlLeft", desktop.KeyControlLeft},
		{"ControlRight", desktop.KeyControlRight},
		{"AltLeft", desktop.KeyAltLeft},
		{"AltRight", desktop.KeyAltRight},
	}
	for _, c := range cases {
		got, ok := KeyFromCode(c.code)
		if !ok || got != c.want {
			t.Errorf("KeyFromCode(%q) = %q, %v; want %q", c.code, got, ok, c.want)
		}
	}
	for _, code := range []string{"", "F5", "MetaLeft", "Semicolon", "KeyAA"} {
		if got, ok := KeyFromCode(code); ok {
			t.Errorf("KeyFromCode(%q) = %q, true; want unmapped", code, got)
		}
	}
}
