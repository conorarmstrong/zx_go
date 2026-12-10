package main

import (
	"sync"
	"testing"

	"fyne.io/fyne/v2"

	"github.com/conorarmstrong/zx_go/pkg/roms"
)

// The key goroutine dispatches into e.sam or e.kbd, which the machine-switch
// path replaces under coreMu. The dispatch has to hold coreMu too, or a key
// event can land on a half-swapped core (a nil e.sam after the nil check).
//
// Only meaningful under -race.
func TestKeyProcessorIsSynchronisedWithACoreSwap(t *testing.T) {
	e, err := newEmulator(roms.Model48K)
	if err != nil {
		t.Fatalf("newEmulator: %v", err)
	}
	samEmu, err := newSamEmulator()
	if err != nil {
		t.Fatalf("newSamEmulator: %v", err)
	}
	spec, spectrumKbd := e.sam, e.kbd
	e.startKeyProcessor()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 2000; i++ {
			select {
			case e.keyQueue <- keyState{key: fyne.KeyA, pressed: i%2 == 0}:
			default:
			}
		}
	}()

	// Stands in for rebuildEmulatorCore crossing the SAM boundary.
	for i := 0; i < 500; i++ {
		e.coreMu.Lock()
		if i%2 == 0 {
			e.sam, e.kbd = samEmu.sam, nil
		} else {
			e.sam, e.kbd = spec, spectrumKbd
		}
		e.coreMu.Unlock()
	}
	wg.Wait()
	close(e.stopChan)
}
