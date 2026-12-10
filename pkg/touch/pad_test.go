package touch

import "testing"

func TestPadCellDirections(t *testing.T) {
	cases := []struct {
		col, row int
		want     []int
	}{
		{0, 0, []int{DirUp, DirLeft}},
		{1, 0, []int{DirUp}},
		{2, 0, []int{DirUp, DirRight}},
		{0, 1, []int{DirLeft}},
		{1, 1, nil},
		{2, 1, []int{DirRight}},
		{0, 2, []int{DirDown, DirLeft}},
		{1, 2, []int{DirDown}},
		{2, 2, []int{DirDown, DirRight}},
	}
	for _, c := range cases {
		got := PadCell(c.col, c.row)
		if len(got) != len(c.want) {
			t.Errorf("cell (%d,%d): got %v, want %v", c.col, c.row, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("cell (%d,%d): got %v, want %v", c.col, c.row, got, c.want)
			}
		}
	}
}

// The direction numbers are the emulator's dispatchJoystick indices
// (0=up, 1=down, 2=left, 3=right, 4=fire); a renumbering would send the
// pad's presses to the wrong joystick line.
func TestDirectionIndicesMatchDispatchJoystick(t *testing.T) {
	if DirUp != 0 || DirDown != 1 || DirLeft != 2 || DirRight != 3 || DirFire != 4 {
		t.Fatalf("got up=%d down=%d left=%d right=%d fire=%d", DirUp, DirDown, DirLeft, DirRight, DirFire)
	}
}
