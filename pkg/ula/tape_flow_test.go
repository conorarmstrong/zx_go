package ula

import (
	"slices"
	"testing"
)

// TZX: a block with pause 0 is followed immediately by the next one. TAP has no
// pause field, so its loader supplies the 1 s gap itself.
func TestTZXPauseZeroAddsNoSilence(t *testing.T) {
	b := newTZXBuilder()
	b.raw(0x10, 0x00, 0x00, 0x01, 0x00, 0xFF) // pause 0, 1 byte
	tp := loadTZXBytes(t, b)

	pulses, data := tp.generatePulsesData(tp.blocks[0])
	if len(pulses) != data {
		t.Errorf("pause 0 appended %d pulses of silence", len(pulses)-data)
	}
}

func TestTAPBlocksKeepOneSecondGap(t *testing.T) {
	tp := NewTapePlayer()
	if err := tp.LoadTAPBytes([]byte{0x01, 0x00, 0xFF}); err != nil {
		t.Fatal(err)
	}
	pulses := tp.generatePulses(tp.blocks[0])
	if got := pulses[len(pulses)-1]; got != 3500000 {
		t.Errorf("trailing gap = %d T-states, want 3500000", got)
	}
}

// With no trailing pause, the tape's last edge must still reach the EAR line.
func TestTZXPauseZeroLastEdgeIsSeen(t *testing.T) {
	b := newTZXBuilder()
	b.raw(0x13, 0x03, 0x64, 0x00, 0x64, 0x00, 0x64, 0x00) // 3 pulses of 100 T
	tp := loadTZXBytes(t, b)
	tp.Play()

	edges, last := 0, false
	for i := 0; i < 3; i++ {
		if v := tp.Update(100); v != last {
			edges, last = edges+1, v
		}
	}
	if edges != 3 {
		t.Errorf("edges seen = %d, want 3", edges)
	}
}

// Blocks with their own length layouts must not swallow the rest of the tape.
func TestTZXInfoBlocksAreSkippedByTheirOwnLength(t *testing.T) {
	for name, blk := range map[string][]byte{
		"select":    {0x28, 0x05, 0x00, 0x01, 0x01, 0x00, 0x01, 'A'},
		"emulation": {0x34, 1, 2, 3, 4, 5, 6, 7, 8},
		"snapshot":  {0x40, 0x00, 0x02, 0x00, 0x00, 0xAA, 0xBB},
	} {
		t.Run(name, func(t *testing.T) {
			b := newTZXBuilder()
			b.standardBlock([]byte{0xAA}).raw(blk...).standardBlock([]byte{0xBB})
			if got := loadTZXBytes(t, b).DataBlockCount(); got != 2 {
				t.Errorf("data blocks = %d, want 2", got)
			}
		})
	}
}

// Jump offsets count every block in the file, including ones the player does
// not keep, such as text descriptions.
func TestTZXJumpCountsUnstoredBlocks(t *testing.T) {
	b := newTZXBuilder()
	b.standardBlock([]byte{0xAA}) // file 0, stored 0
	b.raw(0x23, 0x03, 0x00)       // file 1, stored 1: jump to file 4
	b.raw(0x30, 0x01, 'x')        // file 2, not stored
	b.standardBlock([]byte{0xBB}) // file 3, stored 2
	b.standardBlock([]byte{0xCC}) // file 4, stored 3
	tp := loadTZXBytes(t, b)

	if got := playbackOrder(tp, 8); !slices.Equal(got, []int{0, 3}) {
		t.Errorf("playback order = %v, want [0 3]", got)
	}
}

// 0x26 plays each called sequence in turn, 0x27 returns to the call, and
// playback then carries on after the call block.
func TestTZXCallSequence(t *testing.T) {
	b := newTZXBuilder()
	b.raw(0x26, 0x02, 0x00, 0x03, 0x00, 0x06, 0x00) // file 0: call +3, +6
	b.standardBlock([]byte{0xAA})                   // file 1, stored 1: after the calls
	b.raw(0x23, 0x07, 0x00)                         // file 2: jump to the end
	b.standardBlock([]byte{0xBB})                   // file 3, stored 3
	b.raw(0x27)                                     // file 4
	b.raw(0x30, 0x01, 'x')                          // file 5, not stored
	b.standardBlock([]byte{0xCC})                   // file 6, stored 5
	b.raw(0x27)                                     // file 7
	tp := loadTZXBytes(t, b)

	if got := playbackOrder(tp, 8); !slices.Equal(got, []int{3, 5, 1}) {
		t.Errorf("playback order = %v, want [3 5 1]", got)
	}
}

// A call open when the state is captured must still return afterwards.
func TestTapeStateCarriesOpenCall(t *testing.T) {
	b := newTZXBuilder()
	b.raw(0x26, 0x01, 0x00, 0x03, 0x00) // 0: call +3
	b.standardBlock([]byte{0xAA})       // 1
	b.raw(0x23, 0x03, 0x00)             // 2: jump to the end
	b.standardBlock([]byte{0xBB})       // 3
	b.raw(0x27)                         // 4
	tp := loadTZXBytes(t, b)

	if !tp.advance() || tp.blockIdx != 3 {
		t.Fatalf("call landed on block %d, want 3", tp.blockIdx)
	}
	st := tp.SaveState()
	tp.Rewind()
	if err := tp.LoadState(st); err != nil {
		t.Fatal(err)
	}
	tp.blockIdx++
	if got := playbackOrder(tp, 4); !slices.Equal(got, []int{1}) {
		t.Errorf("after restore = %v, want [1]", got)
	}
}

// Rewinding abandons any open loop or call.
func TestRewindForgetsOpenFlowControl(t *testing.T) {
	b := newTZXBuilder()
	b.raw(0x24, 0x02, 0x00).standardBlock([]byte{0xAA}).raw(0x25)
	tp := loadTZXBytes(t, b)
	for range 3 {
		tp.advance()
		tp.Rewind()
	}
	if len(tp.loopStack) != 0 {
		t.Errorf("loop frames after rewind = %d, want 0", len(tp.loopStack))
	}
}

// Flow control at the very start of the tape applies to Play too.
func TestPlayHonoursLeadingFlowControl(t *testing.T) {
	b := newTZXBuilder()
	b.raw(0x24, 0x03, 0x00)       // loop 3 times
	b.raw(0x13, 0x01, 0x64, 0x00) // one 100 T pulse
	b.raw(0x25)                   // loop end
	tp := loadTZXBytes(t, b)
	tp.Play()

	pulses := 0
	for ; tp.IsPlaying() && pulses < 10; pulses++ {
		tp.Update(100)
	}
	if pulses != 3 {
		t.Errorf("pulses played = %d, want 3", pulses)
	}
}

// Pressing play on a stopped tape carries on past the stop block.
func TestPlayResumesAfterStopBlock(t *testing.T) {
	b := newTZXBuilder()
	b.raw(0x20, 0x00, 0x00).standardBlock([]byte{0xAA})
	tp := loadTZXBytes(t, b)
	tp.Play()

	if !tp.IsPlaying() || tp.CurrentBlock() != 1 {
		t.Errorf("playing=%v block=%d, want playing block 1", tp.IsPlaying(), tp.CurrentBlock())
	}
}
