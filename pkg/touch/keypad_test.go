package touch

import (
	"reflect"
	"testing"
)

type pressLog []string

func (l *pressLog) press(k Key, down bool) {
	s := "-" + k.Label
	if down {
		s = "+" + k.Label
	}
	*l = append(*l, s)
}

func key(label string) Key {
	for _, row := range SpectrumLayout {
		for _, k := range row {
			if k.Label == label {
				return k
			}
		}
	}
	panic(label)
}

func TestKeypadPlainKeyFollowsFinger(t *testing.T) {
	var log pressLog
	kp := NewKeypad(log.press)
	kp.Down(key("A"))
	kp.Up(key("A"))
	if want := (pressLog{"+A", "-A"}); !reflect.DeepEqual(log, want) {
		t.Fatalf("got %v, want %v", log, want)
	}
}

// One finger can type a shifted key: CAPS SHIFT latches on its tap and lets
// go after the next key is released.
func TestKeypadShiftLatchesUntilNextKey(t *testing.T) {
	var log pressLog
	kp := NewKeypad(log.press)
	kp.Down(key("CAPS"))
	kp.Up(key("CAPS"))
	if !kp.Latched(key("CAPS")) {
		t.Fatal("CAPS not latched after a tap")
	}
	kp.Down(key("5"))
	kp.Up(key("5"))
	if want := (pressLog{"+CAPS", "+5", "-5", "-CAPS"}); !reflect.DeepEqual(log, want) {
		t.Fatalf("got %v, want %v", log, want)
	}
	if kp.Latched(key("CAPS")) {
		t.Fatal("CAPS still latched after the shifted key")
	}
}

// CAPS + SYM together selects extended mode; both latch and both let go.
func TestKeypadBothShiftsLatch(t *testing.T) {
	var log pressLog
	kp := NewKeypad(log.press)
	kp.Down(key("CAPS"))
	kp.Up(key("CAPS"))
	kp.Down(key("SYM"))
	kp.Up(key("SYM"))
	kp.Down(key("P"))
	kp.Up(key("P"))
	if want := (pressLog{"+CAPS", "+SYM", "+P", "-P", "-CAPS", "-SYM"}); !reflect.DeepEqual(log, want) {
		t.Fatalf("got %v, want %v", log, want)
	}
}

// A second tap on a latched shift cancels it.
func TestKeypadSecondTapUnlatches(t *testing.T) {
	var log pressLog
	kp := NewKeypad(log.press)
	kp.Down(key("SYM"))
	kp.Up(key("SYM"))
	kp.Down(key("SYM"))
	kp.Up(key("SYM"))
	if want := (pressLog{"+SYM", "-SYM"}); !reflect.DeepEqual(log, want) {
		t.Fatalf("got %v, want %v", log, want)
	}
	if kp.Latched(key("SYM")) {
		t.Fatal("SYM still latched")
	}
}

func TestKeypadReleaseAllDropsLatches(t *testing.T) {
	var log pressLog
	kp := NewKeypad(log.press)
	kp.Down(key("CAPS"))
	kp.ReleaseAll()
	if kp.Latched(key("CAPS")) {
		t.Fatal("CAPS still latched")
	}
}

// A shift held under one finger stays down while another finger taps several
// keys, and lets go when the holding finger lifts.
func TestKeypadHeldShiftSurvivesSeveralKeys(t *testing.T) {
	var log pressLog
	kp := NewKeypad(log.press)
	kp.Down(key("SYM"))
	kp.Down(key("X"))
	kp.Up(key("X"))
	kp.Down(key("Z"))
	kp.Up(key("Z"))
	kp.Up(key("SYM"))
	if want := (pressLog{"+SYM", "+X", "-X", "+Z", "-Z", "-SYM"}); !reflect.DeepEqual(log, want) {
		t.Fatalf("got %v, want %v", log, want)
	}
	if kp.Latched(key("SYM")) {
		t.Fatal("SYM still latched after the holding finger lifted")
	}
}
