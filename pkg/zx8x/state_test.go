package zx8x

import (
	"bytes"
	"testing"

	"github.com/conorarmstrong/zx_go/pkg/roms"
)

// Loading a state has to put the machine's own clocks back: with the CPU's
// T-state counter rewound past baseT the line clock underflows and RunFrame
// never returns.
func TestStateRoundTrip(t *testing.T) {
	m, err := NewMachine(roms.ModelZX81, "")
	if err != nil {
		t.Fatalf("NewMachine: %v", err)
	}
	for i := 0; i < 150; i++ {
		m.RunFrame()
	}
	cpu, own := m.CPU.SaveState(), m.SaveState()
	mem := m.Mem.SaveState()
	img := append([]byte(nil), m.Image().Pix...)
	for i := 0; i < 3; i++ {
		m.RunFrame()
	}
	want := m.SaveState()
	for i := 0; i < 50; i++ {
		m.RunFrame()
	}

	for _, err := range []error{m.CPU.LoadState(cpu), m.Mem.LoadState(mem), m.LoadState(own)} {
		if err != nil {
			t.Fatalf("LoadState: %v", err)
		}
	}
	if !bytes.Equal(m.Image().Pix, img) {
		t.Error("presented frame not restored")
	}
	for i := 0; i < 3; i++ {
		m.RunFrame()
	}
	if !bytes.Equal(m.SaveState(), want) {
		t.Error("replay from the restored state diverged")
	}
	if err := m.LoadState([]byte("junk")); err == nil {
		t.Error("junk accepted")
	}
}
