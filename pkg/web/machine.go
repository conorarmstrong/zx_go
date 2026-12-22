package web

import (
	"fmt"
	"image"
	"path"
	"strings"
	"time"

	"fyne.io/fyne/v2"

	"github.com/conorarmstrong/zx_go/pkg/keyboard"
	"github.com/conorarmstrong/zx_go/pkg/memory"
	"github.com/conorarmstrong/zx_go/pkg/next"
	"github.com/conorarmstrong/zx_go/pkg/peripherals"
	"github.com/conorarmstrong/zx_go/pkg/roms"
	"github.com/conorarmstrong/zx_go/pkg/snapshot"
	"github.com/conorarmstrong/zx_go/pkg/ula"
	"github.com/conorarmstrong/zx_go/pkg/z80"
)

// CPU clock rates in Hz: the 48K and Pentagon run at 3.5 MHz, the rest of the
// 128K family at 3.5469 MHz. Mirrors cmd/zx_go/framepacing.go.
const (
	cpuHz48K  = 3_500_000
	cpuHz128K = 3_546_900
)

const (
	// tapeTurboFrames is the frames run per call while a tape is loading. The
	// desktop app runs 64; a browser tab has to keep painting and answering
	// input, and at about 5 ms a frame 16 is roughly 80 ms.
	tapeTurboFrames = 16
	// tapeAutoPauseFrames is how many frames the program may go without
	// reading the tape before it is paused. It must outlast the 48 ROM loader's
	// own wait of about a second (50 frames) between blocks, which reads
	// nothing. The desktop app does pause in that gap and resumes on the
	// loader's next read; here the tape is left playing through it.
	tapeAutoPauseFrames = 100
)

// ldBytes is the 48 BASIC ROM's tape-load routine, where the fast-load trap
// intercepts.
const ldBytes = 0x0556

// Machine is one classic Spectrum (48K, 128K, +2, +2A, +3 or Pentagon) built
// from the embedded ROMs, driven a frame at a time by the host. It is not safe
// for concurrent use; the browser calls it from one event loop.
type Machine struct {
	model roms.SpectrumModel
	cpu   *z80.CPU
	mem   *memory.Memory
	ula   *ula.ULA
	kbd   *keyboard.Keyboard
	pm    *peripherals.PeripheralManager

	// held is the keys currently down, by DOM code, so a key-up releases the
	// key its key-down pressed even if the typed character has changed.
	held map[string]fyne.KeyName

	// tapeReadActive is whether the last frame polled the tape at a loader's
	// rate; turbo only engages while it holds. tapeIdleFrames counts frames since.
	tapeReadActive bool
	tapeIdleFrames int
}

// New builds a machine. With audio set it opens the host audio output through
// the ULA exactly as the desktop app does; tests leave it off.
func New(model roms.SpectrumModel, audio bool) (*Machine, error) {
	mem, err := memory.New("", model)
	if err != nil {
		return nil, fmt.Errorf("web: memory init: %w", err)
	}
	kbd := keyboard.New()
	u := ula.New(mem, kbd)
	cpu := z80.New(mem, u)
	// The narrow frame-INT pulse the 128K family runs with; the 48K keeps the
	// legacy held-INT model. Same as cmd/zx_go's configureClassicIntTiming.
	if nr03, ok := next.MachineTimingFor(model); ok {
		assert, pulse := next.FrameIntTiming(nr03, false)
		cpu.IntAssertTstate, cpu.IntPulseTstates = uint64(assert), uint64(pulse)
	} else {
		cpu.IntAssertTstate, cpu.IntPulseTstates = 0, 0
	}
	if audio {
		u.EnableAudio()
	}
	pm := peripherals.NewPeripheralManager(mem, "")
	u.SetPeripherals(pm)
	mem.PeripheralRead = pm.HandleMemoryRead
	mem.PeripheralWrite = pm.HandleMemoryWrite

	m := &Machine{model: model, cpu: cpu, mem: mem, ula: u, kbd: kbd, pm: pm,
		held: make(map[string]fyne.KeyName)}
	cpu.TrapCheck = m.tapeTrap
	return m, nil
}

// Close releases the machine's audio output.
func (m *Machine) Close() { m.ula.Close() }

// FramePeriod is the real wall-clock length of one video frame on this model:
// 69888 T at 3.5 MHz on the 48K (50.08 Hz), 70908 T at 3.5469 MHz on the 128K
// family, 71680 T on the Pentagon.
func (m *Machine) FramePeriod() time.Duration {
	hz := cpuHz128K
	if m.model == roms.Model48K || m.model == roms.ModelPentagon {
		hz = cpuHz48K
	}
	return time.Duration(roms.FrameTStatesFor(m.model, false)) * time.Second / time.Duration(hz)
}

// RunFrame executes one video frame and returns the rendered picture. The
// returned image is the ULA's own buffer and is overwritten by the next frame.
// It must be called once per emulated frame: rendering also hands the frame's
// audio to the output.
//
// While a tape is loading and the program is polling the EAR bit, one call
// runs tapeTurboFrames frames (the desktop app's fast-tape turbo), so a
// custom loader that the LD-BYTES trap cannot shortcut finishes in seconds
// rather than minutes. The tape is paused whenever the program stops reading
// it, so a multi-load game's menu does not run the tape past the next part.
func (m *Machine) RunFrame() *image.RGBA {
	m.ula.SetAudioFrameRate(float64(time.Second) / float64(m.FramePeriod()))
	tp := m.ula.GetTapePlayer()
	loading := tp != nil && tp.IsPlaying() && tp.HasMoreBlocks()
	n := 1
	if loading && m.tapeReadActive {
		n = tapeTurboFrames
	}
	// Frames are collapsed into one audio frame under turbo, so it is silent.
	m.ula.SetFastLoad(loading)
	heavyReads := false
	for k := 0; k < n; k++ {
		before := m.ula.FEReadCount()
		m.cpu.ExecuteFrame(roms.FrameTStatesFor(m.model, false))
		if m.ula.FEReadCount()-before > ula.LoadReadThreshold {
			heavyReads = true
		}
		if k+1 < n {
			m.pm.Frame()
		}
	}
	m.tapeReadActive = heavyReads
	m.tapeAutoPause(tp, heavyReads, n)
	m.kbd.Tick()
	m.pm.Frame()
	return m.ula.Render()
}

// tapeAutoPause pauses the tape once the program has not read it for
// tapeAutoPauseFrames frames, and resumes it the moment it does. n is the
// frames the call just ran.
func (m *Machine) tapeAutoPause(tp *ula.TapePlayer, heavyReads bool, n int) {
	if tp == nil || !tp.HasMoreBlocks() {
		return
	}
	if heavyReads {
		m.tapeIdleFrames = 0
		if !tp.IsPlaying() {
			tp.Resume()
		}
	} else if tp.IsPlaying() {
		m.tapeIdleFrames += n
		if m.tapeIdleFrames > tapeAutoPauseFrames {
			tp.Stop()
		}
	}
}

// Reset is a hard reset: the CPU, ULA and paging return to power-on. RAM and
// any loaded tape stay, as on a real machine's reset button.
func (m *Machine) Reset() {
	m.cpu.Reset()
	m.ula.Reset()
	_ = m.mem.Reset()
	m.ReleaseAll()
}

// KeyDown presses the Spectrum key for a DOM key event. code is the physical
// key (KeyboardEvent.code) and key the character it typed (KeyboardEvent.key).
// Letters, digits and the named keys come from code so games can hold them;
// punctuation comes from the typed character, which is correct on every host
// layout. It reports whether the event meant anything to the Spectrum.
func (m *Machine) KeyDown(code, key string) bool {
	handled := false
	if name, ok := KeyFromCode(code); ok {
		if _, down := m.held[code]; !down {
			m.held[code] = name
			m.kbd.HandleKeyWithModifiers(name, true, false, false, false, false)
		}
		handled = true
	}
	if r, ok := SymbolRune(key); ok && m.kbd.TypeRune(r) {
		handled = true
	}
	return handled
}

// KeyUp releases the key a KeyDown with the same code pressed.
func (m *Machine) KeyUp(code string) {
	if name, down := m.held[code]; down {
		delete(m.held, code)
		m.kbd.HandleKeyWithModifiers(name, false, false, false, false, false)
	}
}

// ReleaseAll lifts every held key. The browser stops sending key-ups when the
// page loses focus, so anything held would otherwise stick.
func (m *Machine) ReleaseAll() {
	m.held = make(map[string]fyne.KeyName)
	m.kbd.ReleaseAll()
}

// LoadFile loads a user-chosen file by extension: a .sna, .z80 or .szx
// snapshot takes effect at once; a .tap or .tzx tape is mounted and played
// through the ROM loader (type LOAD "" on a 48K, or pick Tape Loader on a 128K).
func (m *Machine) LoadFile(name string, data []byte) error {
	ext := strings.ToLower(path.Ext(name))
	switch ext {
	case ".sna", ".z80", ".szx":
		return m.loadSnapshot(ext, data)
	case ".tap", ".tzx":
		tp := ula.NewTapePlayer()
		var err error
		if ext == ".tap" {
			err = tp.LoadTAPBytes(data)
		} else {
			err = tp.LoadTZXBytes(data)
		}
		if err != nil {
			return fmt.Errorf("load %s: %w", ext, err)
		}
		m.ula.SetTapePlayer(tp)
		tp.Play()
		return nil
	}
	return fmt.Errorf("unsupported file type %q: want .sna, .z80, .szx, .tap or .tzx", ext)
}

// loadSnapshot applies a snapshot to the CPU, memory and border the way the
// desktop app's applySnapshotToEmulatorLocked does.
func (m *Machine) loadSnapshot(ext string, data []byte) error {
	format := map[string]snapshot.SnapshotFormat{
		".sna": snapshot.FormatSNA, ".z80": snapshot.FormatZ80, ".szx": snapshot.FormatSZX,
	}[ext]
	s := snapshot.New()
	if err := s.LoadBytes(data, format); err != nil {
		return fmt.Errorf("load %s: %w", ext, err)
	}
	if want := s.ModelFor(m.model); want != m.model {
		return fmt.Errorf("load %s: this snapshot needs the %s", ext, roms.GetModelName(want))
	}
	c := m.cpu
	c.A, c.F, c.B, c.C, c.D, c.E, c.H, c.L = s.CPU.A, s.CPU.F, s.CPU.B, s.CPU.C, s.CPU.D, s.CPU.E, s.CPU.H, s.CPU.L
	c.A_, c.F_, c.B_, c.C_, c.D_, c.E_, c.H_, c.L_ = s.CPU.A_, s.CPU.F_, s.CPU.B_, s.CPU.C_, s.CPU.D_, s.CPU.E_, s.CPU.H_, s.CPU.L_
	c.IX, c.IY, c.SP, c.PC, c.I, c.R = s.CPU.IX, s.CPU.IY, s.CPU.SP, s.CPU.PC, s.CPU.I, s.CPU.R
	c.IFF1, c.IFF2, c.IM, c.Halted = s.CPU.IFF1, s.CPU.IFF2, s.CPU.IM, s.CPU.Halted
	for i := 0; i < 8; i++ {
		copy(m.mem.GetPage(i), s.Memory.RAM[i])
	}
	if s.Memory.Is128K {
		m.mem.RestorePagingLatches(s.Memory.Port7FFD, s.Memory.Port1FFD)
	} else {
		// A 48K snapshot on a 128K-family machine needs the 48 BASIC ROM paged
		// in and paging locked. No-op on the 48K itself.
		m.mem.Restore48KPagingState()
	}
	m.ula.BorderColour = s.CPU.BorderColor
	if chip := m.ula.AY(); chip != nil {
		if s.AY.Present {
			chip.Restore(s.AY.Selected, s.AY.Regs)
		} else {
			chip.Reset()
		}
	}
	return nil
}

// tapeROMActive reports whether the 48 BASIC ROM, which holds LD-BYTES at
// $0556, is the ROM paged at $0000: always on the 48K, ROM bank 1 on the
// 128K/+2/Pentagon and bank 3 on the +2A/+3.
func (m *Machine) tapeROMActive() bool {
	switch m.model {
	case roms.Model48K:
		return true
	case roms.Model128K, roms.ModelPlus2, roms.ModelPentagon:
		return m.mem.GetROMBank() == 1
	case roms.ModelPlus2A, roms.ModelPlus3:
		return m.mem.GetROMBank() == 3
	}
	return false
}

// tapeTrap is the fast-load trap, the same one the desktop app installs: when
// the ROM enters LD-BYTES it is handed the next tape block directly instead of
// decoding it edge by edge in real time. Loaders that bypass LD-BYTES never
// reach it and read the tape's signal in real time instead.
func (m *Machine) tapeTrap(pc uint16) bool {
	if pc != ldBytes || !m.tapeROMActive() {
		return false
	}
	tp := m.ula.GetTapePlayer()
	if tp == nil || !tp.HasMoreBlocks() {
		return false
	}
	block := tp.NextBlock()
	if block == nil {
		return false
	}
	c := m.cpu
	flag := c.A
	isLoad := c.F&z80.FLAG_C != 0
	dst := c.IX
	count := int(c.D)<<8 | int(c.E)

	// A block is flag, data..., checksum.
	ok := len(block) > 0 && block[0] == flag
	if ok {
		data := block[1:]
		if len(data) > 0 {
			data = data[:len(data)-1]
		}
		n := count
		if n > len(data) {
			n, ok = len(data), false
		}
		if isLoad {
			for i := 0; i < n; i++ {
				m.mem.Write(dst+uint16(i), data[i])
			}
		}
		c.IX = dst + uint16(n)
		c.D, c.E = 0, 0
	}
	if ok {
		c.F |= z80.FLAG_C
	} else {
		c.F &^= z80.FLAG_C
	}
	// Return from LD-BYTES: pop the caller's address into PC.
	lo, hi := m.mem.Read(c.SP), m.mem.Read(c.SP+1)
	c.SP += 2
	c.PC = uint16(hi)<<8 | uint16(lo)
	return true
}
