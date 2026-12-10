package touch

// Joystick directions, numbered as the emulator's dispatchJoystick takes them.
const (
	DirUp = iota
	DirDown
	DirLeft
	DirRight
	DirFire
)

// PadCell returns the directions held by the cell at (col, row) of the 3x3
// touch pad: edges hold one direction, corners the two diagonal ones, and the
// centre none.
func PadCell(col, row int) []int {
	var dirs []int
	switch row {
	case 0:
		dirs = append(dirs, DirUp)
	case 2:
		dirs = append(dirs, DirDown)
	}
	switch col {
	case 0:
		dirs = append(dirs, DirLeft)
	case 2:
		dirs = append(dirs, DirRight)
	}
	return dirs
}
