package memory

import (
	"bytes"
	"encoding/gob"
	"testing"
)

// mutatedState captures a good state, lets edit change it, and re-encodes it.
func mutatedState(t *testing.T, m *Memory, edit func(*memState)) []byte {
	t.Helper()
	var s memState
	if err := gob.NewDecoder(bytes.NewReader(m.SaveState())).Decode(&s); err != nil {
		t.Fatalf("decoding our own state: %v", err)
	}
	edit(&s)
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(s); err != nil {
		t.Fatalf("re-encoding: %v", err)
	}
	return buf.Bytes()
}

// The screen renderer slices GetPage(ScreenPage) directly, so a state naming a
// bank outside the pool, or one the model never allocated, panics on the next
// frame. It has to be refused on load.
func TestMemoryLoadStateRejectsAnImpossibleScreenPage(t *testing.T) {
	for _, page := range []int{-1, 128, 999, 100} {
		var ts uint64
		m := primedPlus3Memory(t, &ts)
		blob := mutatedState(t, m, func(s *memState) { s.ScreenPage = page })
		if err := m.LoadState(blob); err == nil {
			t.Errorf("ScreenPage %d must be refused", page)
		}
	}
}

// A page-map entry in range of the pool can still name a bank this model never
// allocated (a nil slice), or a ROM index past the four ROM banks; either one
// panics on the first read or write through that slot.
func TestMemoryLoadStateRejectsMapsThatNameNoBank(t *testing.T) {
	cases := map[string]func(*memState){
		"read map to an unallocated RAM bank":  func(s *memState) { s.ReadMap[1] = 100 },
		"read map to a ROM index past the end": func(s *memState) { s.ReadMap[0] = 16 + 4 },
		"write map to an unallocated RAM bank": func(s *memState) { s.WriteMap[2] = 100 },
		"MMU slot over an unallocated bank":    func(s *memState) { s.MMUOverride[3], s.SlotBank[3] = true, 200 },
	}
	for name, edit := range cases {
		var ts uint64
		m := primedPlus3Memory(t, &ts)
		if err := m.LoadState(mutatedState(t, m, edit)); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
}
