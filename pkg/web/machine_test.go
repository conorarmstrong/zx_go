package web

import (
	"strings"
	"testing"
	"time"

	"github.com/conorarmstrong/zx_go/pkg/roms"
	"github.com/conorarmstrong/zx_go/pkg/snapshot"
	"github.com/conorarmstrong/zx_go/pkg/z80"
)

const (
	lastK    = 0x5C08 // LAST_K system variable: the last key the ROM scan saw
	frames48 = 150    // comfortably past the 48K boot to the copyright screen
)

func newMachine(t *testing.T, model roms.SpectrumModel) *Machine {
	t.Helper()
	m, err := New(model, false)
	if err != nil {
		t.Fatalf("New(%v): %v", model, err)
	}
	return m
}

func run(m *Machine, n int) {
	for i := 0; i < n; i++ {
		m.RunFrame()
	}
}

func TestFramePeriod(t *testing.T) {
	cases := []struct {
		model roms.SpectrumModel
		want  time.Duration
	}{
		{roms.Model48K, 19968 * time.Microsecond},
		{roms.Model128K, 19992 * time.Microsecond},
		{roms.ModelPentagon, 20480 * time.Microsecond},
	}
	for _, c := range cases {
		m := newMachine(t, c.model)
		got := m.FramePeriod().Round(time.Microsecond)
		if got != c.want {
			t.Errorf("model %v: FramePeriod = %v, want %v", c.model, got, c.want)
		}
	}
}

func TestBoot48KDrawsCopyrightScreen(t *testing.T) {
	m := newMachine(t, roms.Model48K)
	run(m, frames48)
	// The copyright message is drawn into the lower screen third.
	lit := 0
	for a := uint16(0x4000 + 0x1000); a < 0x5800; a++ {
		if m.mem.Read(a) != 0 {
			lit++
		}
	}
	if lit < 100 {
		t.Fatalf("lower screen third has %d non-zero bytes after boot, want the copyright text", lit)
	}
	if m.cpu.PC >= 0x4000 {
		t.Errorf("PC = %04X, want the ROM idling in BASIC", m.cpu.PC)
	}
}

func TestBoot128KDrawsMenu(t *testing.T) {
	m := newMachine(t, roms.Model128K)
	run(m, 200)
	lit := 0
	for a := uint16(0x4000); a < 0x5800; a++ {
		if m.mem.Read(a) != 0 {
			lit++
		}
	}
	if lit < 500 {
		t.Fatalf("screen has %d non-zero bytes after 128K boot, want the menu", lit)
	}
}

func TestKeyDownReachesROMKeyScan(t *testing.T) {
	m := newMachine(t, roms.Model48K)
	run(m, frames48)
	m.KeyDown("KeyP", "p")
	run(m, 5)
	m.KeyUp("KeyP")
	// In K mode the ROM turns P into the PRINT token.
	if got := m.mem.Read(lastK); got != 0xF5 {
		t.Fatalf("LAST_K = %#x after pressing P, want 0xF5 (PRINT)", got)
	}
}

func TestTypedSymbolReachesROMKeyScan(t *testing.T) {
	m := newMachine(t, roms.Model48K)
	run(m, frames48)
	// A US layout full stop is the physical Period key with the typed
	// character ".": there is no code mapping, only the symbol.
	m.KeyDown("Period", ".")
	run(m, 5)
	m.KeyUp("Period")
	if got := m.mem.Read(lastK); got != '.' {
		t.Fatalf("LAST_K = %#x after typing '.', want %#x", got, '.')
	}
}

func TestReleaseAllLiftsHeldKeys(t *testing.T) {
	m := newMachine(t, roms.Model48K)
	m.KeyDown("KeyA", "a")
	if m.kbd.Scan(0xFDFE)&0x01 != 0 {
		t.Fatal("A not held in the matrix")
	}
	m.ReleaseAll()
	if m.kbd.Scan(0xFDFE)&0x01 == 0 {
		t.Fatal("A still held after ReleaseAll")
	}
}

// sna48 builds a 48K SNA whose program sets the border and spins with
// interrupts off: LD A,5 / OUT (0xFE),A / JR $.
func sna48() []byte {
	b := make([]byte, 27+49152)
	b[19] = 0                 // IFF2 off
	b[23], b[24] = 0x00, 0x70 // SP = $7000
	b[25] = 1                 // IM 1
	ram := b[27:]
	ram[0x7000-0x4000], ram[0x7001-0x4000] = 0x00, 0x80 // return address $8000
	copy(ram[0x8000-0x4000:], []byte{0x3E, 0x05, 0xD3, 0xFE, 0x18, 0xFE})
	return b
}

func TestLoadSnapshotRuns(t *testing.T) {
	m := newMachine(t, roms.Model48K)
	run(m, frames48)
	if err := m.LoadFile("test.sna", sna48()); err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	run(m, 3)
	if m.ula.BorderColour != 5 {
		t.Fatalf("border = %d, want 5 from the snapshot's program", m.ula.BorderColour)
	}
}

func TestLoadFileRejectsUnknownExtension(t *testing.T) {
	m := newMachine(t, roms.Model48K)
	if err := m.LoadFile("game.exe", []byte{1, 2, 3}); err == nil {
		t.Fatal("want an error for an unsupported file type")
	}
}

// tap1 is one standard block: flag $FF, bytes 1 2 3, checksum.
func tap1() []byte {
	block := []byte{0xFF, 1, 2, 3, 0xFF ^ 1 ^ 2 ^ 3}
	return append([]byte{byte(len(block)), 0}, block...)
}

func TestLoadTapeFastLoadsThroughLDBytes(t *testing.T) {
	m := newMachine(t, roms.Model48K)
	if err := m.LoadFile("t.tap", tap1()); err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	c := m.cpu
	c.A, c.F = 0xFF, z80.FLAG_C // data block, LOAD
	c.IX = 0x8000
	c.D, c.E = 0, 3
	c.SP = 0x7000
	m.mem.Write(0x7000, 0x34)
	m.mem.Write(0x7001, 0x12)
	if !c.TrapCheck(0x0556) {
		t.Fatal("trap did not fire at LD-BYTES")
	}
	for i, want := range []byte{1, 2, 3} {
		if got := m.mem.Read(0x8000 + uint16(i)); got != want {
			t.Errorf("byte %d = %d, want %d", i, got, want)
		}
	}
	if c.PC != 0x1234 || c.SP != 0x7002 {
		t.Errorf("PC=%04X SP=%04X, want a RET to 1234", c.PC, c.SP)
	}
	if c.F&z80.FLAG_C == 0 {
		t.Error("carry clear, want success")
	}
}

func TestResetRestartsROM(t *testing.T) {
	m := newMachine(t, roms.Model48K)
	run(m, frames48)
	m.Reset()
	if m.cpu.PC != 0 {
		t.Fatalf("PC = %04X after Reset, want 0", m.cpu.PC)
	}
}

// spinSNA is a 48K SNA that runs code at $8000 with interrupts off.
func spinSNA(code ...byte) []byte {
	b := sna48()
	copy(b[27+0x8000-0x4000:], code)
	return b
}

func tapeLoaderMachine(t *testing.T, code ...byte) *Machine {
	t.Helper()
	m := newMachine(t, roms.Model48K)
	run(m, frames48)
	if err := m.LoadFile("loader.sna", spinSNA(code...)); err != nil {
		t.Fatal(err)
	}
	// Two blocks, so the tape still has more to play after the first.
	tape := append(tap1(), tap1()...)
	if err := m.LoadFile("t.tap", tape); err != nil {
		t.Fatal(err)
	}
	return m
}

func insns(m *Machine) uint64 {
	before := m.cpu.InstructionCount()
	m.RunFrame()
	return m.cpu.InstructionCount() - before
}

func TestFastTapeTurboWhileLoaderPollsEar(t *testing.T) {
	// IN A,($FE) / JR -4: a loader's edge-timing loop, thousands of reads a frame.
	m := tapeLoaderMachine(t, 0xDB, 0xFE, 0x18, 0xFC)
	normal := insns(m) // sees the heavy reads
	turbo := insns(m)
	if turbo < normal*8 {
		t.Fatalf("frame after a polling frame ran %d instructions vs %d: want turbo", turbo, normal)
	}
}

func TestFastTapeNoTurboWhenProgramIgnoresEar(t *testing.T) {
	m := tapeLoaderMachine(t, 0x18, 0xFE) // JR $: never reads the port
	normal := insns(m)
	for i := 0; i < 5; i++ {
		if got := insns(m); got > normal*2 {
			t.Fatalf("frame %d ran %d instructions vs %d: turbo without a loader", i, got, normal)
		}
	}
}

func TestTapeAutoPausesWhenLoaderIdle(t *testing.T) {
	m := tapeLoaderMachine(t, 0x18, 0xFE)
	run(m, 150)
	if m.ula.GetTapePlayer().IsPlaying() {
		t.Fatal("tape still playing after the program stopped reading it")
	}
}

// The 48 ROM's loader waits about a second (50 frames) between finding one
// block and listening for the next, without reading the port. Pausing the tape
// in that gap left the real Renegade tape unable to finish loading.
func TestTapeKeepsPlayingThroughTheROMLoadersWait(t *testing.T) {
	m := tapeLoaderMachine(t, 0x18, 0xFE)
	run(m, 60)
	if !m.ula.GetTapePlayer().IsPlaying() {
		t.Fatal("tape paused during a one second gap in the loader's reads")
	}
}

// A 128K snapshot cannot run on the 48K: its banks and paging latches have
// nowhere to go. It must be refused, not loaded into a machine that then runs
// garbage.
func TestLoad128KSnapshotOn48KIsRefused(t *testing.T) {
	m := newMachine(t, roms.Model48K)
	run(m, frames48)
	b := append(sna48(), make([]byte, snapshot.SNA128K_SIZE-len(sna48()))...)
	if err := m.LoadFile("test.sna", b); err == nil {
		t.Fatal("a 128K snapshot loaded on a 48K machine without an error")
	}
}

// A +3 snapshot pages through $1FFD, which a 128K does not have.
func TestLoadPlus3SnapshotOn128KIsRefused(t *testing.T) {
	s := snapshot.New()
	s.Memory.Is128K, s.Memory.Machine = true, snapshot.MachinePlus3
	b, err := s.SaveBytes(snapshot.FormatSZX)
	if err != nil {
		t.Fatal(err)
	}
	err = newMachine(t, roms.Model128K).LoadFile("test.szx", b)
	if err == nil || !strings.Contains(err.Error(), "+3") {
		t.Errorf("err = %v, want one naming the +3", err)
	}
	if err := newMachine(t, roms.ModelPlus3).LoadFile("test.szx", b); err != nil {
		t.Errorf("on a +3: %v", err)
	}
}
