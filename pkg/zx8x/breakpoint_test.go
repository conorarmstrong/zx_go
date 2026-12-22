package zx8x

import (
	"bytes"
	"testing"

	"github.com/conorarmstrong/zx_go/pkg/roms"
)

func booted(t *testing.T) *Machine {
	t.Helper()
	m, err := NewMachine(roms.ModelZX81, "")
	if err != nil {
		t.Fatalf("NewMachine: %v", err)
	}
	for i := 0; i < 150; i++ {
		m.RunFrame()
	}
	return m
}

// Stopping at breakpoints and resuming must run the same machine as never
// stopping: no scanline or T-state lost or counted twice. $0038 is the display
// routine's interrupt entry and $0066 its NMI entry.
func TestRunFrameStopsAtBreakpointsAndResumes(t *testing.T) {
	for _, bp := range []uint16{0x0038, 0x0066, 0x0229} {
		plain, m := booted(t), booted(t)
		if bp == 0x0229 {
			bp = m.CPU.PC // wherever the machine is now
		}
		hits, skip := 0, false
		m.CPU.BreakpointCheck = func(pc uint16) bool {
			if pc != bp {
				return false
			}
			if skip {
				skip = false
				return false
			}
			hits++
			return true
		}
		for frames := 0; frames < 5; {
			before := hits
			m.RunFrame()
			if hits == before {
				frames++
				continue
			}
			if m.CPU.PC != bp {
				t.Fatalf("$%04X: stopped at $%04X", bp, m.CPU.PC)
			}
			if hits%2 == 0 {
				m.Step() // debugger step off
			} else {
				skip = true // RunFrame resumes and passes this one
			}
			if hits > 100000 {
				t.Fatalf("$%04X: no progress", bp)
			}
		}
		for i := 0; i < 5; i++ {
			plain.RunFrame()
		}
		if hits == 0 {
			t.Errorf("$%04X: never fired", bp)
		}
		if !bytes.Equal(m.CPU.SaveState(), plain.CPU.SaveState()) || !bytes.Equal(m.SaveState(), plain.SaveState()) {
			t.Errorf("$%04X: stopping changed the run", bp)
		}
	}
}
