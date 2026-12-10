package ula

import (
	"os"
	"path/filepath"
	"testing"
)

// A save that fails part way (here a block too large for the TAP format, which
// a turbo TZX block can be) must not destroy the file it was meant to replace.
func TestSaveTAPFailureKeepsTheExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tape.tap")
	if err := os.WriteFile(path, []byte("precious"), 0o644); err != nil {
		t.Fatal(err)
	}
	tp := NewTapePlayer()
	tp.blocks = []tapeBlock{
		{kind: kindData, data: []byte{1, 2, 3}},
		{kind: kindData, data: make([]byte, 0x10001)},
	}
	if err := tp.SaveTAP(path); err == nil {
		t.Fatal("SaveTAP of an oversize block must fail")
	}
	if got, _ := os.ReadFile(path); string(got) != "precious" {
		t.Errorf("existing file now %d bytes, want the original 8", len(got))
	}
}

func TestSaveTZXFailureKeepsTheExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tape.tzx")
	if err := os.WriteFile(path, []byte("precious"), 0o644); err != nil {
		t.Fatal(err)
	}
	tp := NewTapePlayer()
	tp.blocks = []tapeBlock{
		{kind: kindData, data: []byte{1, 2, 3}},
		{kind: kindData, data: make([]byte, 0x10001)}, // standard-speed: over the 0x10 limit
	}
	if err := tp.SaveTZX(path); err == nil {
		t.Fatal("SaveTZX of an oversize standard block must fail")
	}
	if got, _ := os.ReadFile(path); string(got) != "precious" {
		t.Errorf("existing file now %d bytes, want the original 8", len(got))
	}
}
