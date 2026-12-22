package snapshot

import (
	"testing"

	"github.com/conorarmstrong/zx_go/pkg/roms"
)

func TestModelFor(t *testing.T) {
	for _, c := range []struct {
		name    string
		machine Machine
		is128K  bool
		current roms.SpectrumModel
		want    roms.SpectrumModel
	}{
		{"48K stays on a +3", Machine48K, false, roms.ModelPlus3, roms.ModelPlus3},
		{"48K leaves a ZX81", Machine48K, false, roms.ModelZX81, roms.Model48K},
		{"48K leaves a SAM", Machine48K, false, roms.ModelSAM, roms.Model48K},
		{"128K on a 48K", Machine128K, true, roms.Model48K, roms.Model128K},
		{"128K stays on a +2", Machine128K, true, roms.ModelPlus2, roms.ModelPlus2},
		{"128K leaves a +3", Machine128K, true, roms.ModelPlus3, roms.Model128K},
		{"unrecorded 128K on a 48K", MachineUnknown, true, roms.Model48K, roms.Model128K},
		{"+2 on a 48K", MachinePlus2, true, roms.Model48K, roms.ModelPlus2},
		{"+3 on a 128K", MachinePlus3, true, roms.Model128K, roms.ModelPlus3},
		{"+3 stays on a +2A", MachinePlus3, true, roms.ModelPlus2A, roms.ModelPlus2A},
		{"+2A on a 48K", MachinePlus2A, true, roms.Model48K, roms.ModelPlus2A},
		{"Pentagon on a 128K", MachinePentagon, true, roms.Model128K, roms.ModelPentagon},
		{"+3 stays on the Next", MachinePlus3, true, roms.ModelNext, roms.ModelNext},
	} {
		s := New()
		s.Memory.Machine, s.Memory.Is128K = c.machine, c.is128K
		if got := s.ModelFor(c.current); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, roms.GetModelName(got), roms.GetModelName(c.want))
		}
	}
}
