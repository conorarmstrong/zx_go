package touch

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"

	"github.com/conorarmstrong/zx_go/pkg/keyboard"
)

// hostKeyFor names the host key the desktop build maps to each on-screen key,
// so the touch layout is checked against the keyboard package's own map rather
// than against a second hand-written table.
func hostKeyFor(label string) fyne.KeyName {
	switch label {
	case "CAPS":
		return desktop.KeyShiftLeft
	case "SYM":
		return desktop.KeyShiftRight
	case "ENTER":
		return fyne.KeyReturn
	case "SPACE":
		return fyne.KeySpace
	}
	return fyne.KeyName(label)
}

// scanAll reads every half-row with only that row's address line low.
func scanAll(k *keyboard.Keyboard) [8]byte {
	var out [8]byte
	for row := 0; row < 8; row++ {
		out[row] = k.Scan(uint16(^(byte(1)<<row))<<8 | 0xFE)
	}
	return out
}

func TestSpectrumLayoutMatchesKeyboardMatrix(t *testing.T) {
	seen := map[[2]int]string{}
	n := 0
	for _, row := range SpectrumLayout {
		for _, key := range row {
			n++
			pos := [2]int{key.Row, int(key.Mask)}
			if prev, dup := seen[pos]; dup {
				t.Fatalf("%s and %s share matrix position row %d mask %#02x", prev, key.Label, key.Row, key.Mask)
			}
			seen[pos] = key.Label

			touch := keyboard.New()
			touch.PressMatrixKey(key.Row, key.Mask, true)
			host := keyboard.New()
			host.HandleKeyWithModifiers(hostKeyFor(key.Label), true, false, false, false, false)
			if got, want := scanAll(touch), scanAll(host); got != want {
				t.Errorf("%s: touch scan %v, host-key scan %v", key.Label, got, want)
			}
			if scanAll(touch) == scanAll(keyboard.New()) {
				t.Errorf("%s: pressing it changed nothing in the matrix", key.Label)
			}
		}
	}
	if n != 40 {
		t.Fatalf("layout has %d keys, want the Spectrum's 40", n)
	}
}
