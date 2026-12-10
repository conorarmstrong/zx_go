package testharness

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/conorarmstrong/zx_go/pkg/roms"
)

// TestRenderCharacterisation pins the exact pixels the ULA renders for a
// pseudo-random screen and attribute page (flash, bright and border mixes) on
// frames either side of a flash toggle, so the render loop can be optimised
// without changing its output.
func TestRenderCharacterisation(t *testing.T) {
	h, err := New(roms.Model48K)
	if err != nil {
		t.Fatal(err)
	}
	h.RunFrames(5)
	mem := h.MemoryBus()
	seed := uint32(12345)
	for a := uint16(0x4000); a < 0x5B00; a++ {
		seed = seed*1664525 + 1013904223
		mem.Write(a, byte(seed>>24))
	}
	// A guest that only spins, so the screen RAM above is what gets drawn.
	mem.Write(0x8000, 0x18)
	mem.Write(0x8001, 0xFE)
	h.CPU().PC = 0x8000
	h.CPU().IFF1 = false
	var got string
	for _, n := range []int{1, 20} {
		h.RunFrames(n)
		got += fmt.Sprintf("%x\n", sha256.Sum256(h.ScreenImage().Pix))
	}
	const want = "c8ba225611b0f98a0e1f4ff0750028c29428ab9dd2101c1704ccad8ed24414e2\n" +
		"340f8fd4f1bbc039b1486ce6f7c2a12d297008b5ed9237f7c82d2c707db30420\n"
	if got != want {
		t.Errorf("render hashes:\n%s", got)
	}
}
