package testharness

import (
	"path/filepath"
	"testing"

	"github.com/conorarmstrong/zx_go/pkg/next/install/installtest"
	"github.com/conorarmstrong/zx_go/pkg/roms"
)

// The frame benchmarks run whole emulated frames headless: ns/op is the host
// cost of one 50 Hz frame, so 20e6 ns/op is exactly real time. They use only
// embedded ROMs and the vendored corpus, so they run anywhere.

func benchFrames(b *testing.B, h *Harness) {
	b.Helper()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.RunFrames(1)
	}
	b.StopTimer()
	b.ReportMetric(20e6/(float64(b.Elapsed().Nanoseconds())/float64(b.N)), "x_realtime")
}

func BenchmarkFrame48KIdle(b *testing.B) {
	h, err := New(roms.Model48K)
	if err != nil {
		b.Fatal(err)
	}
	h.RunFrames(200) // boot to the BASIC prompt
	benchFrames(b, h)
}

// BenchmarkFrame128KAY runs a guest that keeps three AY tone channels, noise
// and the envelope sounding while it waits on HALT.
func BenchmarkFrame128KAY(b *testing.B) {
	h, err := New(roms.Model128K)
	if err != nil {
		b.Fatal(err)
	}
	h.RunFrames(200)
	regs := []byte{0, 0x40, 2, 0x55, 4, 0x70, 6, 0x08, 7, 0x38, 8, 0x0F, 9, 0x0C, 10, 0x0A}
	mem := h.MemoryBus()
	addr := uint16(0x8000)
	emit := func(bs ...byte) {
		for _, v := range bs {
			mem.Write(addr, v)
			addr++
		}
	}
	for i := 0; i < len(regs); i += 2 {
		emit(0x01, 0xFD, 0xFF) // LD BC,$FFFD
		emit(0x3E, regs[i])    // LD A,reg
		emit(0xED, 0x79)       // OUT (C),A
		emit(0x01, 0xFD, 0xBF) // LD BC,$BFFD
		emit(0x3E, regs[i+1])  // LD A,val
		emit(0xED, 0x79)       // OUT (C),A
	}
	emit(0xFB, 0x76, 0x18, 0xFC) // EI; HALT; JR -4
	h.CPU().PC = 0x8000
	h.CPU().SP = 0xBFF0
	h.RunFrames(5)
	benchFrames(b, h)
}

func benchNEX(b *testing.B, file string, speed byte) {
	installtest.RedirectConfig(b)
	installOpenBottomROM(b)
	h, err := New(roms.ModelNext)
	if err != nil {
		b.Fatal(err)
	}
	if err := h.LoadNEX(filepath.Join("testdata", "corpus", "bin", file)); err != nil {
		b.Fatal(err)
	}
	h.NextRegs().WriteReg(0x07, speed)
	h.RunFrames(100)
	benchFrames(b, h)
}

func BenchmarkFrameNextLayer2Tilemap3_5MHz(b *testing.B) { benchNEX(b, "zxnext_layer2_tilemap.nex", 0) }
func BenchmarkFrameNextLayer2Tilemap28MHz(b *testing.B)  { benchNEX(b, "zxnext_layer2_tilemap.nex", 3) }
func BenchmarkFrameNextSpecBong28MHz(b *testing.B)       { benchNEX(b, "SpecBong.nex", 3) }

// BenchmarkNewNext is machine construction, the dominant fixed cost of a
// machine switch or a cold start.
func BenchmarkNewNext(b *testing.B) {
	installtest.RedirectConfig(b)
	installOpenBottomROM(b)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := New(roms.ModelNext); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkNew128K(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := New(roms.Model128K); err != nil {
			b.Fatal(err)
		}
	}
}
