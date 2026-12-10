package ula

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"testing"
)

// A Z-RLE CSW block is a zlib stream, and a few kilobytes of it can inflate to
// gigabytes. The inflate must be bounded, as the snapshot and RZX readers
// already are, so a hostile tape is rejected rather than exhausting memory.
func TestTZXCSWZRLEInflateIsBounded(t *testing.T) {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	chunk := bytes.Repeat([]byte{1}, 1<<20)
	for i := 0; i < maxCSWStreamBytes>>20+8; i++ {
		if _, err := w.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	payload := cswBlock(44100, 0x02, 0, z.Bytes(), 0)[5:] // drop id + length

	if _, _, err := decodeCSW(payload); err == nil {
		t.Fatal("a Z-RLE stream inflating past the ceiling must be rejected")
	}
}

// A generalised block's pilot entry is three bytes but can repeat a symbol of
// up to 255 pulses 65535 times, so a tiny block can ask for gigabytes of
// pulses. The emitted count must be capped.
func TestTZXGeneralisedPulseCountIsBounded(t *testing.T) {
	const npp = 255
	p := new(bytes.Buffer)
	_ = binary.Write(p, binary.LittleEndian, uint16(0)) // pause
	_ = binary.Write(p, binary.LittleEndian, uint32(4)) // TOTP
	p.WriteByte(npp)
	p.WriteByte(1)                                      // ASP
	_ = binary.Write(p, binary.LittleEndian, uint32(0)) // TOTD
	p.WriteByte(0)                                      // NPD
	p.WriteByte(0)                                      // ASD
	p.WriteByte(0)                                      // symbol flag
	for i := 0; i < npp; i++ {
		// Alternate widths so the merge step cannot collapse the run.
		_ = binary.Write(p, binary.LittleEndian, uint16(100+i%2))
	}
	for i := 0; i < 4; i++ {
		p.WriteByte(0)
		_ = binary.Write(p, binary.LittleEndian, uint16(0xFFFF))
	}

	if _, _, err := decodeGeneralisedData(p.Bytes()); err == nil {
		t.Fatal("a pilot stream asking for ~67 million pulses must be rejected")
	}
}
