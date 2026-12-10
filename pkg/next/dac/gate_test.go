package dac

import "testing"

// NR$84 bits as zxnext.vhd:2429-2435 assigns them from internal_port_enable.
const (
	nr84SD1      = 0x02
	nr84SD2      = 0x04
	nr84StereoAD = 0x08
	nr84StereoBC = 0x10
	nr84MonoFB   = 0x20
	nr84MonoBC   = 0x40
	nr84MonoDF   = 0x80
)

// gated returns a bank whose port decode follows the given NR$08 bit 3 and
// NR$84, as the FPGA's does.
func gated(dacEnabled bool, nr84 byte) *Bank {
	b := New()
	b.SetPortGate(func() (bool, byte) { return dacEnabled, nr84 })
	return b
}

// The DAC channels are written only while NR$08 bit 3 enables them
// (port_dac_x_wr = iowr and port_dac_x and dac_hw_en, zxnext.vhd:2775-2778).
func TestGatedWriteNeedsTheDACEnable(t *testing.T) {
	b := gated(false, 0xFF)
	b.WritePort(0x1F, 0x20)
	if got := b.Level(ChannelA); got != restLevel {
		t.Errorf("channel A = %#02x with the DAC disabled, want it left at rest", got)
	}
	b = gated(true, 0xFF)
	b.WritePort(0x1F, 0x20)
	if got := b.Level(ChannelA); got != 0x20 {
		t.Errorf("channel A = %#02x with the DAC enabled, want $20", got)
	}
}

// A port only reaches a channel in a mode NR$84 leaves enabled
// (zxnext.vhd:2658-2664): $F1 is SounDrive mode 2 only.
func TestGatedPortNeedsItsMode(t *testing.T) {
	b := gated(true, nr84SD1) // mode 1 alone
	b.WritePort(0xF1, 0x20)
	if got := b.Level(ChannelA); got != restLevel {
		t.Errorf("$F1 reached channel A (%#02x) with mode 2 off", got)
	}
	b.WritePort(0x1F, 0x30)
	if got := b.Level(ChannelA); got != 0x30 {
		t.Errorf("$1F did not reach channel A in mode 1: %#02x", got)
	}
}

// With mode 2 on, $FB is channel D alone; the Pentagon/ATM mono pair on $FB
// only exists when mode 2 is off (zxnext.vhd:2433).
func TestGatedFBIsMonoOnlyWithoutMode2(t *testing.T) {
	b := gated(true, nr84SD2|nr84MonoFB)
	b.WritePort(0xFB, 0x40)
	if b.Level(ChannelD) != 0x40 || b.Level(ChannelA) != restLevel {
		t.Errorf("mode 2 on: A=%#02x D=%#02x, want D only", b.Level(ChannelA), b.Level(ChannelD))
	}
	b = gated(true, nr84MonoFB)
	b.WritePort(0xFB, 0x40)
	if b.Level(ChannelD) != 0x40 || b.Level(ChannelA) != 0x40 {
		t.Errorf("mode 2 off: A=%#02x D=%#02x, want both", b.Level(ChannelA), b.Level(ChannelD))
	}
}

// A port no enabled mode decodes is not a DAC port: the write falls through to
// whatever else lives there.
func TestGatedUndecodedPortIsNotClaimed(t *testing.T) {
	b := gated(true, 0x00)
	if b.WritePort(0x1F, 0x20) {
		t.Error("$1F claimed with every DAC mode off")
	}
}
