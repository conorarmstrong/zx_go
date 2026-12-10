package main

import (
	"bytes"
	"testing"

	"github.com/conorarmstrong/zx_go/pkg/roms"
)

// A capture restored into a different machine must go on to behave exactly as
// the machine it was taken from. Re-capturing straight after the restore (the
// round-trip test next door) cannot show a field that is missing from the
// capture, because a missing field is missing from both sides. Running both
// machines on and comparing them can.
func TestRestoredMachineRunsOnIdenticallyToTheOriginal(t *testing.T) {
	for _, model := range []roms.SpectrumModel{roms.Model48K, roms.Model128K, roms.ModelPlus3} {
		t.Run(roms.GetModelName(model), func(t *testing.T) {
			a := quietEmulator(t, model)
			a.paused.Store(false)
			for i := 0; i < 80; i++ {
				runOneFrameHeadless(a, model)
			}
			if ay := a.ula.AY(); ay != nil {
				// Leave the chip mid-note: tone, volume, envelope.
				for _, rv := range [][2]byte{{0, 0x40}, {1, 0x01}, {7, 0x3E}, {8, 0x10}, {11, 0x30}, {12, 0x08}, {13, 0x0A}} {
					a.ula.WritePort(0xFFFD, rv[0])
					a.ula.WritePort(0xBFFD, rv[1])
				}
			}
			a.ula.WritePort(0x00FE, 0x03)
			runOneFrameHeadless(a, model)

			captured := a.stateRegistry().Capture()

			b := quietEmulator(t, model)
			b.paused.Store(false)
			for i := 0; i < 3; i++ {
				runOneFrameHeadless(b, model)
			}
			if err := b.stateRegistry().Restore(captured); err != nil {
				t.Fatalf("restore: %v", err)
			}

			for i := 0; i < 40; i++ {
				runOneFrameHeadless(a, model)
				runOneFrameHeadless(b, model)
				ia, ib := a.renderFrame(), b.renderFrame()
				if !bytes.Equal(ia.Pix, ib.Pix) {
					t.Fatalf("framebuffers diverge %d frames after the restore", i+1)
				}
			}
			sa, sb := a.stateRegistry().Capture(), b.stateRegistry().Capture()
			if !bytes.Equal(sa.Bytes(), sb.Bytes()) {
				t.Errorf("captures diverge 40 frames after the restore (devices %v)", sa.Devices())
			}
		})
	}
}
