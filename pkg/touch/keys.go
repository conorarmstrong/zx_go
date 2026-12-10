// Package touch holds the host-independent pieces of the mobile (Android/iOS)
// front end: the on-screen keyboard layout, the touch joystick pad and the
// staging of picker files for the path-based loaders. The Fyne widgets that use
// them live in cmd/zx_go/mobile.go, behind the android/ios build tags.
package touch

// Key is one on-screen key: its label and its position in the Spectrum's
// 8x5 keyboard matrix (row 0..7, mask 0x01..0x10), as taken by
// keyboard.PressMatrixKey.
type Key struct {
	Label string
	Row   int
	Mask  byte
}

// SpectrumLayout is the 40-key Spectrum keyboard in its physical order, top
// row first. The ZX80/ZX81 share the matrix positions, so the same layout
// drives them (their SYMBOL SHIFT position is the full stop).
var SpectrumLayout = [4][10]Key{
	{{"1", 3, 0x01}, {"2", 3, 0x02}, {"3", 3, 0x04}, {"4", 3, 0x08}, {"5", 3, 0x10},
		{"6", 4, 0x10}, {"7", 4, 0x08}, {"8", 4, 0x04}, {"9", 4, 0x02}, {"0", 4, 0x01}},
	{{"Q", 2, 0x01}, {"W", 2, 0x02}, {"E", 2, 0x04}, {"R", 2, 0x08}, {"T", 2, 0x10},
		{"Y", 5, 0x10}, {"U", 5, 0x08}, {"I", 5, 0x04}, {"O", 5, 0x02}, {"P", 5, 0x01}},
	{{"A", 1, 0x01}, {"S", 1, 0x02}, {"D", 1, 0x04}, {"F", 1, 0x08}, {"G", 1, 0x10},
		{"H", 6, 0x10}, {"J", 6, 0x08}, {"K", 6, 0x04}, {"L", 6, 0x02}, {"ENTER", 6, 0x01}},
	{{"CAPS", 0, 0x01}, {"Z", 0, 0x02}, {"X", 0, 0x04}, {"C", 0, 0x08}, {"V", 0, 0x10},
		{"B", 7, 0x10}, {"N", 7, 0x08}, {"M", 7, 0x04}, {"SYM", 7, 0x02}, {"SPACE", 7, 0x01}},
}
