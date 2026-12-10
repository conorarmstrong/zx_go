package main

import "testing"

// A file named after the flags is opened by the GUI only. In --headless it
// must be refused with a message, not dropped: the run would otherwise go
// ahead with no tape and no word of why.
func TestHeadlessRefusesAPositionalFile(t *testing.T) {
	if err := headlessOpenError(""); err != nil {
		t.Fatalf("no file named, got %v", err)
	}
	if err := headlessOpenError("game.tap"); err == nil {
		t.Fatal("a positional file was accepted in headless mode")
	}
}
