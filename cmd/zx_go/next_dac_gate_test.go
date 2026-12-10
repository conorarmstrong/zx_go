package main

import (
	"testing"

	"github.com/conorarmstrong/zx_go/pkg/next/dac"
	"github.com/conorarmstrong/zx_go/pkg/roms"
)

// The Next's DAC ports are decoded under NR$08 bit 3 (DAC enable) and NR$84
// (the mode enables), as zxnext.vhd:2429-2435, 2658-2664 and 2775-2778 have it,
// so a guest's OUT to $1F reaches channel A only while both allow it.
func TestNextDACPortsFollowNR08AndNR84(t *testing.T) {
	emu, err := newEmulator(roms.ModelNext)
	if err != nil {
		t.Skipf("Next core unavailable: %v", err)
	}
	if emu.nextRegs == nil || emu.nextDAC == nil {
		t.Skip("Next DAC not wired on this build")
	}
	const rest = 0x80

	emu.nextRegs.WriteReg(0x08, 0x10) // DAC off
	emu.ula.WritePort(0x001F, 0x20)
	if got := emu.nextDAC.Level(dac.ChannelA); got != rest {
		t.Errorf("channel A = %#02x with NR$08 bit 3 clear, want it untouched", got)
	}

	emu.nextRegs.WriteReg(0x08, 0x18) // DAC on
	emu.nextRegs.WriteReg(0x84, 0x04) // mode 2 only: $1F is mode 1
	emu.ula.WritePort(0x001F, 0x30)
	if got := emu.nextDAC.Level(dac.ChannelA); got != rest {
		t.Errorf("channel A = %#02x with mode 1 off, want it untouched", got)
	}

	emu.nextRegs.WriteReg(0x84, 0xFF)
	emu.ula.WritePort(0x001F, 0x40)
	if got := emu.nextDAC.Level(dac.ChannelA); got != 0x40 {
		t.Errorf("channel A = %#02x with the DAC and mode 1 on, want $40", got)
	}
}
