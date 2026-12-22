package snapshot

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func roundTrip(t *testing.T, s *Snapshot, format SnapshotFormat) *Snapshot {
	t.Helper()
	data, err := s.SaveBytes(format)
	if err != nil {
		t.Fatalf("SaveBytes: %v", err)
	}
	got := New()
	if err := got.LoadBytes(data, format); err != nil {
		t.Fatalf("LoadBytes: %v", err)
	}
	return got
}

// A +3 snapshot reloaded as a plain 128K resumes on the wrong ROM set, so the
// formats that can name the machine have to.
func TestMachineSurvivesRoundTrip(t *testing.T) {
	for _, format := range []SnapshotFormat{FormatZ80, FormatSZX} {
		for _, m := range []Machine{Machine48K, Machine128K, MachinePlus2, MachinePlus2A, MachinePlus3, MachinePentagon} {
			s := New()
			s.Memory.Machine = m
			s.Memory.Is128K = m != Machine48K
			if m == MachinePlus2A || m == MachinePlus3 {
				s.Memory.Port1FFD = 0x04
			}
			got := roundTrip(t, s, format)
			if got.Memory.Machine != m || got.Memory.Is128K != s.Memory.Is128K || got.Memory.Port1FFD != s.Memory.Port1FFD {
				t.Errorf("format %d machine %d: got machine %d, 128K %v, $1FFD %#02x",
					format, m, got.Memory.Machine, got.Memory.Is128K, got.Memory.Port1FFD)
			}
		}
	}
}

// Earlier zx_go releases tagged a +3 SZX as a 128K. $1FFD exists only on the
// +2A/+3, so a non-zero value identifies one.
func TestSZXWith1FFDTaggedAs128KIsAPlus3(t *testing.T) {
	s := New()
	s.Memory.Is128K = true
	s.Memory.Machine = MachinePlus3
	s.Memory.Port1FFD = 0x04
	data, err := s.SaveBytes(FormatSZX)
	if err != nil {
		t.Fatal(err)
	}
	data[6] = ZXSTMID_128K
	got := New()
	if err := got.LoadBytes(data, FormatSZX); err != nil {
		t.Fatal(err)
	}
	if got.Memory.Machine != MachinePlus3 {
		t.Errorf("machine = %d, want +3", got.Memory.Machine)
	}
}

func TestAYSurvivesRoundTrip(t *testing.T) {
	for _, format := range []SnapshotFormat{FormatZ80, FormatSZX} {
		s := New()
		s.Memory.Is128K = true
		s.AY.Present = true
		s.AY.Selected = 7
		for i := range s.AY.Regs {
			s.AY.Regs[i] = byte(i + 1)
		}
		if got := roundTrip(t, s, format); got.AY != s.AY {
			t.Errorf("format %d: AY = %+v, want %+v", format, got.AY, s.AY)
		}
	}
}

func TestAYAbsentWhenTheFileHasNone(t *testing.T) {
	for _, format := range []SnapshotFormat{FormatSNA, FormatZ80, FormatSZX} {
		if got := roundTrip(t, New(), format); got.AY.Present {
			t.Errorf("format %d: a 48K snapshot with no AY came back with one", format)
		}
	}
}

// z80v2 builds a version-2 file (23-byte extended header) with no memory blocks.
func z80v2(hw, flags37 byte) []byte {
	data := make([]byte, 30+2+23)
	binary.LittleEndian.PutUint16(data[30:], 23)
	binary.LittleEndian.PutUint16(data[32:], 0x8000)
	data[34] = hw
	data[37] = flags37
	return data
}

// Codes 7 and up mean the same machine in both header versions. A version-2
// file using one loaded as a 48K, which dropped five of its eight banks.
func TestZ80V2HardwareModes(t *testing.T) {
	cases := []struct {
		hw, flags byte
		want      Machine
		is128     bool
	}{
		{0, 0, Machine48K, false},
		{3, 0, Machine128K, true},
		{4, 0, Machine128K, true},
		{3, 0x80, MachinePlus2, true},
		{7, 0, MachinePlus3, true},
		{7, 0x80, MachinePlus2A, true},
		{9, 0, MachinePentagon, true},
		{12, 0, MachinePlus2, true},
		{13, 0, MachinePlus2A, true},
	}
	for _, c := range cases {
		s := New()
		if err := s.LoadBytes(z80v2(c.hw, c.flags), FormatZ80); err != nil {
			t.Fatalf("hw %d: %v", c.hw, err)
		}
		if s.Memory.Machine != c.want || s.Memory.Is128K != c.is128 {
			t.Errorf("hw %d flags %#02x: machine %d 128K %v, want %d %v",
				c.hw, c.flags, s.Memory.Machine, s.Memory.Is128K, c.want, c.is128)
		}
	}
}

// Bit 2 of byte 37 marks a 48K machine with an AY attached.
func TestZ8048KWithAYFlag(t *testing.T) {
	data := z80v2(0, 0x04)
	data[38] = 8
	data[39+8] = 15
	s := New()
	if err := s.LoadBytes(data, FormatZ80); err != nil {
		t.Fatal(err)
	}
	if !s.AY.Present || s.AY.Selected != 8 || s.AY.Regs[8] != 15 {
		t.Errorf("AY = %+v, want register 8 selected and holding 15", s.AY)
	}
}

func TestSaveRecordsTheFormat(t *testing.T) {
	s := New()
	if err := s.Save(filepath.Join(t.TempDir(), "x.szx")); err != nil {
		t.Fatal(err)
	}
	if s.Format != FormatSZX {
		t.Errorf("Format = %d after saving .szx, want %d", s.Format, FormatSZX)
	}
}

// A save that fails must not destroy the snapshot it was replacing.
func TestFailedSaveKeepsThePreviousFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.szx")
	if err := os.WriteFile(path, []byte("previous"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := New()
	s.Memory.RAM[5] = nil
	s.Memory.RAM[2] = make([]byte, 1) // a short bank makes the save invalid
	if err := s.Save(path); err == nil {
		t.Fatal("Save accepted a snapshot whose banks are not 16K")
	}
	if got, _ := os.ReadFile(path); string(got) != "previous" {
		t.Errorf("file now holds %d bytes, want the previous contents", len(got))
	}
}
