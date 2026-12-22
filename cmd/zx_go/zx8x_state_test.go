package main

import (
	"testing"
	"time"

	"github.com/conorarmstrong/zx_go/pkg/machinestate"
	"github.com/conorarmstrong/zx_go/pkg/roms"
)

func TestZX8xRegistryRestoreDoesNotHang(t *testing.T) {
	for _, model := range []roms.SpectrumModel{roms.ModelZX80, roms.ModelZX81} {
		emu, err := newEmulator(model)
		if err != nil {
			t.Fatalf("newEmulator: %v", err)
		}
		for i := 0; i < 20; i++ {
			emu.zx8x.RunFrame()
		}
		st := emu.stateRegistry().Capture()
		for i := 0; i < 50; i++ {
			emu.zx8x.RunFrame()
		}
		if err := emu.stateRegistry().Restore(st); err != nil {
			t.Fatalf("Restore: %v", err)
		}
		done := make(chan struct{})
		go func() { emu.zx8x.RunFrame(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: RunFrame hangs after a restore", roms.GetModelName(model))
		}
	}
}

// A state saved before the machine's own clocks were captured would hang it.
func TestZX8xRegistryRefusesAStateWithoutTheMachine(t *testing.T) {
	emu, err := newEmulator(roms.ModelZX81)
	if err != nil {
		t.Fatalf("newEmulator: %v", err)
	}
	old := machinestate.New()
	registerDevices(old, emu.cpu, emu.mem, emu.kbd, videoModeDevice{emu})
	if err := emu.stateRegistry().Restore(old.Capture()); err == nil {
		t.Fatal("state without the zx8x device was accepted")
	}
}
