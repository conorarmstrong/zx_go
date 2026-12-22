package ula

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"sync"

	"github.com/conorarmstrong/zx_go/pkg/atomicfile"
)

// TapePlayer handles TAP file playback by toggling the EAR bit.
type TapePlayer struct {
	mu       sync.Mutex
	blocks   []tapeBlock
	blockIdx int
	playing  bool

	// Timing state (in T-states)
	tstate     uint64
	lastToggle uint64
	earBit     bool

	// Current pulse sequence being played
	pulses   []uint32
	pulseIdx int
	// dataPulses is the number of pulses in `pulses` that make up the block's
	// pilot/sync/data (i.e. everything before the trailing inter-block pause).
	// dataConsumed becomes true once the real-time player has played past them
	// — the block's bytes are "off the tape" and only the silent gap remains.
	// The fast-load trap uses this: if the current block's data is already
	// consumed (we're mid-pause), NextBlock skips it and returns the next
	// block, so a trap firing during a real-time-loaded block's trailing pause
	// doesn't hand back the just-finished block (the cause of a spurious
	// "R Tape loading error" when the header loads real-time and the program
	// then traps).
	dataPulses   int
	dataConsumed bool
	// pulseBlock is the block index the current `pulses` were generated from,
	// or -1 if none. The fast-load trap (NextBlock) advances blockIdx without
	// touching the pulse state, so Update must detect blockIdx != pulseBlock
	// and regenerate — otherwise it replays the previous block's pulses (or
	// skips a block), which desyncs any real-time / custom (turbo) loader that
	// takes over after a trapped block and causes "R Tape loading error".
	pulseBlock int

	// loopStack tracks open TZX 0x24 loops: one frame per nested loop,
	// holding the block index just after the loop-start and the number of
	// iterations still to run.
	loopStack []tapeLoopFrame

	// The open TZX 0x26 call, if any: the call block's index and the next
	// sequence to run. callNext is zero when no call is open. The format
	// forbids nesting, so one is enough.
	callAt   int
	callNext int

	// is48K reports whether the host machine is a 48K, which is what TZX
	// block 0x2A keys off. Nil means "not a 48K", so the block is a no-op.
	is48K func() bool
}

// maxTapeWalkSteps bounds any walk over the block list that TZX flow control
// can steer. A jump or loop end moves the cursor backwards, so a malformed or
// hostile tape can describe a cycle; a real tape resolves in far fewer steps.
// LoadReadThreshold is the per-frame port-$FE read count above which the CPU
// is taken to be in a tape loader's edge-timing loop (which polls $FE
// thousands of times a frame) rather than a running game (which reads it only
// sparsely, for the keyboard).
//
// It lives here because both the GUI and the headless harness gate on it, and
// they must agree: a headless run that disagrees with the session a user gets
// about when a load is running is worse than either rule on its own. It was
// duplicated by hand in both, with a comment in each asserting they were
// identical and nothing enforcing it.
const LoadReadThreshold = 500

const maxTapeWalkSteps = 1 << 16

// tapeLoopFrame is one open TZX counted loop.
type tapeLoopFrame struct {
	bodyStart int    // index of the first block inside the loop
	remaining uint16 // iterations still to run after the current one
}

// SetIs48K installs the predicate TZX block 0x2A ("stop the tape if in 48K
// mode") consults. Without it the block is treated as a no-op.
func (tp *TapePlayer) SetIs48K(fn func() bool) {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	tp.is48K = fn
}

// tapeKind distinguishes the TZX block types the player can act on. Blocks
// that carry no playable signal and no flow control (group markers, text,
// archive info) are still skipped at parse time and never become a tapeBlock.
type tapeKind byte

const (
	kindData      tapeKind = iota // 0x10 / 0x11 / 0x14 and TAP: pilot + sync + data bytes
	kindPureTone                  // 0x12: N pulses of one length
	kindPulseSeq                  // 0x13: an explicit list of pulse lengths
	kindDirect                    // 0x15: one EAR level per sample
	kindPause                     // 0x20: silence, or "stop the tape" when zero
	kindStop48K                   // 0x2A: stop the tape, but only on a 48K machine
	kindJump                      // 0x23: relative jump to another block
	kindLoopStart                 // 0x24: begin a counted loop
	kindLoopEnd                   // 0x25: end of the counted loop
	kindSetLevel                  // 0x2B: force the EAR line to a level
	kindCall                      // 0x26: call a sequence of blocks
	kindReturn                    // 0x27: return from a called sequence
)

// playable reports whether the kind produces pulses. The rest are flow
// control, executed by advance() without generating any signal.
func (k tapeKind) playable() bool {
	switch k {
	case kindData, kindPureTone, kindPulseSeq, kindDirect, kindPause:
		return true
	}
	return false
}

type tapeBlock struct {
	kind tapeKind
	data []byte

	// Optional pause (ms) appended after this block. Used by TZX loader.
	pause uint16

	// Turbo / pure-data parameters (TZX block IDs 0x11/0x14). When turbo is
	// false the block is treated as a standard-speed (TAP-style) block.
	turbo      bool
	pilotPulse uint16
	syncFirst  uint16
	syncSecond uint16
	zeroPulse  uint16
	onePulse   uint16
	pilotLen   uint16
	usedBits   byte

	// kindPureTone: one pulse length repeated toneCount times.
	toneLen   uint16
	toneCount uint16
	// kindPulseSeq: the pulse lengths, played verbatim. Also carries the
	// decoded streams of TZX 0x18 (CSW) and 0x19 (generalised data).
	seq []uint32
	// kindDirect: T-states per sample. data holds one bit per sample,
	// most-significant first; usedBits gives the valid bits of the last byte.
	sampleTStates uint16
	// kindJump: signed block-relative offset (1 = the next block).
	jumpOffset int
	// kindCall: the offsets to call, relative like jumpOffset.
	calls []int
	// kindJump / kindCall: position in the file, used while loading.
	fileIndex int
	// kindLoopStart: total number of iterations.
	loopCount uint16
	// kindSetLevel: the level to force the EAR line to.
	level bool
}

// NewTapePlayer creates an empty tape player.
func NewTapePlayer() *TapePlayer {
	return &TapePlayer{pulseBlock: -1}
}

// tapBlockPauseMs is the gap between TAP blocks. The format records none.
const tapBlockPauseMs = 1000

// LoadTAP loads a TAP file into the tape player.
func (tp *TapePlayer) LoadTAP(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read TAP file: %w", err)
	}
	return tp.LoadTAPBytes(data)
}

// LoadTAPBytes loads an in-memory TAP image into the tape player. It is the
// body of LoadTAP, split out for hosts that have no file path (the browser).
func (tp *TapePlayer) LoadTAPBytes(data []byte) error {
	tp.mu.Lock()
	defer tp.mu.Unlock()

	tp.blocks = nil
	tp.resetFlow()
	tp.blockIdx = 0
	tp.pulseBlock = -1
	tp.dataConsumed = false
	offset := 0
	for offset+2 <= len(data) {
		blockLen := int(binary.LittleEndian.Uint16(data[offset : offset+2]))
		offset += 2
		if offset+blockLen > len(data) {
			break
		}
		tp.blocks = append(tp.blocks, tapeBlock{data: data[offset : offset+blockLen], pause: tapBlockPauseMs})
		offset += blockLen
	}

	if len(tp.blocks) == 0 {
		return fmt.Errorf("no valid blocks found in TAP file")
	}

	tp.blockIdx = 0
	tp.playing = false
	return nil
}

// SaveTAP writes the currently loaded blocks back to a TAP file. Each block
// is emitted as a 16-bit little-endian length followed by the raw block
// bytes — the same wire format LoadTAP consumes. TZX-only metadata
// (per-block timing parameters, pause lengths) is dropped, since the TAP
// format has no place for it.
func (tp *TapePlayer) SaveTAP(path string) error {
	tp.mu.Lock()
	blocks := make([][]byte, len(tp.blocks))
	for i, b := range tp.blocks {
		// Copy so a concurrent mutator can't tear the bytes mid-write.
		cp := make([]byte, len(b.data))
		copy(cp, b.data)
		blocks[i] = cp
	}
	tp.mu.Unlock()

	if len(blocks) == 0 {
		return fmt.Errorf("no blocks to save")
	}

	// Written beside the target and renamed over it, so a block that cannot be
	// encoded does not destroy the file being replaced.
	return atomicfile.Write(path, 0o644, func(f io.Writer) error {
		for _, data := range blocks {
			if len(data) > 0xFFFF {
				return fmt.Errorf("block too large for TAP format: %d bytes", len(data))
			}
			var lenBuf [2]byte
			binary.LittleEndian.PutUint16(lenBuf[:], uint16(len(data)))
			if _, err := f.Write(lenBuf[:]); err != nil {
				return fmt.Errorf("write TAP length: %w", err)
			}
			if _, err := f.Write(data); err != nil {
				return fmt.Errorf("write TAP block: %w", err)
			}
		}
		return nil
	})
}

// Play starts tape playback from the current block.
func (tp *TapePlayer) Play() {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	if len(tp.blocks) == 0 || tp.blockIdx >= len(tp.blocks) {
		return
	}
	// Play on a stop block carries on past it. Any other flow control here
	// is executed, not skipped.
	if b := tp.blocks[tp.blockIdx]; b.kind == kindStop48K || (b.kind == kindPause && b.pause == 0) {
		tp.blockIdx++
	}
	tp.earBit = false // before advance, which may set the level (0x2B)
	if !tp.advance() {
		return
	}
	tp.playing = true
	tp.pulses, tp.dataPulses = tp.generatePulsesData(tp.blocks[tp.blockIdx])
	tp.dataConsumed = false
	tp.pulseBlock = tp.blockIdx
	tp.pulseIdx = 0
}

// Stop stops tape playback.
func (tp *TapePlayer) Stop() {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	tp.playing = false
}

// Resume re-enables playback WITHOUT restarting the current block (unlike
// Play, which regenerates the block's pulses from the start). Used by the
// loader-activity auto-pause: the tape is paused while the running program is
// not reading edges (e.g. a multi-load game's menu, or inter-block
// processing) so it doesn't advance past the next part, then resumed exactly
// where it left off when the loader starts reading again. Update() continues
// from the preserved pulse position (and re-generates only if a block boundary
// was crossed).
func (tp *TapePlayer) Resume() {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	if len(tp.blocks) == 0 || tp.blockIdx >= len(tp.blocks) {
		return
	}
	tp.playing = true
}

// IsPlaying returns whether the tape is playing.
func (tp *TapePlayer) IsPlaying() bool {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	return tp.playing
}

// BlockCount returns the number of blocks in the tape.
func (tp *TapePlayer) BlockCount() int {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	return len(tp.blocks)
}

// CurrentBlock returns the current block index.
func (tp *TapePlayer) CurrentBlock() int {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	return tp.blockIdx
}

// resetFlow abandons any open loop or call. The caller holds mu.
func (tp *TapePlayer) resetFlow() {
	tp.loopStack = nil
	tp.callAt, tp.callNext = 0, 0
}

// Rewind resets the tape to the beginning.
func (tp *TapePlayer) Rewind() {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	tp.blockIdx = 0
	tp.playing = false
	tp.pulseBlock = -1
	tp.dataConsumed = false
	tp.resetFlow()
}

// NextBlock returns the bytes of the next tape block (without the leading
// length word) and advances the block pointer. Used by the fast-load ROM trap.
// Returns nil if no further blocks are available.
func (tp *TapePlayer) NextBlock() []byte {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	// If the real-time player already played this block's data (we're in its
	// trailing pause), the block is spent — skip it so the trap returns the
	// next, unread block rather than the one just loaded in real time.
	if tp.dataConsumed && tp.blockIdx < len(tp.blocks) {
		tp.blockIdx++
		tp.dataConsumed = false
		tp.pulseBlock = -1 // force the real-time player to resync
	}
	// The trap hands the guest raw block bytes, so walk past anything that
	// isn't a data block — flow control and bare signal blocks (pure tone,
	// pulse sequence, direct recording) have no bytes to give it.
	//
	// Bounded: advance() can move blockIdx BACKWARDS (a jump or a loop end),
	// so a tape that cycles over blocks carrying no data would otherwise spin
	// here forever and hang the emulator on a fast-load trap.
	for steps := 0; tp.blockIdx < len(tp.blocks) && tp.blocks[tp.blockIdx].kind != kindData; steps++ {
		if steps >= maxTapeWalkSteps || !tp.advance() {
			return nil
		}
		if tp.blocks[tp.blockIdx].kind == kindData {
			break
		}
		tp.blockIdx++
	}
	if tp.blockIdx >= len(tp.blocks) {
		return nil
	}
	block := tp.blocks[tp.blockIdx].data
	tp.blockIdx++
	// Return a copy so callers can't mutate our internal state.
	out := make([]byte, len(block))
	copy(out, block)
	return out
}

// PlayTstates is how much guest time the tape still takes to play out from the
// block it is on: the sum of every remaining block's pulse durations,
// generated exactly the way playback generates them.
//
// It exists to bound a wait on a load. A title that decodes tape edges itself
// cannot load for longer than the tape takes to play, so the tape's own length
// is a deadline taken from the medium rather than a number picked in advance —
// the same reasoning that has the harness wait for the loader to fall silent
// instead of counting frames.
//
// TZX flow control is not followed: a tape whose blocks loop plays for longer
// than this says. It is a scale, not a guarantee.
func (tp *TapePlayer) PlayTstates() uint64 {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	var total uint64
	for i := tp.blockIdx; i >= 0 && i < len(tp.blocks); i++ {
		pulses, _ := tp.generatePulsesData(tp.blocks[i])
		for _, p := range pulses {
			total += uint64(p)
		}
	}
	return total
}

// HasMoreBlocks returns true if at least one more block is available.
func (tp *TapePlayer) HasMoreBlocks() bool {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	return tp.blockIdx < len(tp.blocks)
}

// BlockSummary describes a single tape block, suitable for display in a
// browser dialog.
type BlockSummary struct {
	Index    int
	Length   int
	Type     string // "Header", "Data", "Turbo", "Pure data"
	FlagByte byte   // 0x00 for headers, 0xFF for data, etc.
	Title    string // Decoded BASIC/CODE/screen header name where available
}

// Blocks returns a snapshot of the tape's block list. The slice is freshly
// allocated and safe for the caller to keep.
func (tp *TapePlayer) Blocks() []BlockSummary {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	out := make([]BlockSummary, len(tp.blocks))
	for i, b := range tp.blocks {
		s := BlockSummary{Index: i, Length: len(b.data)}
		switch {
		case b.kind == kindPureTone:
			s.Type = "Pure tone"
		case b.kind == kindPulseSeq:
			s.Type = "Pulse sequence"
		case b.kind == kindDirect:
			s.Type = "Direct recording"
		case b.kind == kindPause:
			s.Type = "Pause"
		case b.kind == kindStop48K:
			s.Type = "Stop (48K)"
		case b.kind == kindJump:
			s.Type = "Jump"
		case b.kind == kindLoopStart:
			s.Type = "Loop start"
		case b.kind == kindLoopEnd:
			s.Type = "Loop end"
		case b.kind == kindSetLevel:
			s.Type = "Signal level"
		case b.kind == kindCall:
			s.Type = "Call"
		case b.kind == kindReturn:
			s.Type = "Return"
		case b.turbo && b.pilotLen == 0:
			s.Type = "Pure data"
		case b.turbo:
			s.Type = "Turbo"
		default:
			s.Type = "Data"
		}
		if b.kind == kindData && len(b.data) > 0 {
			s.FlagByte = b.data[0]
			if b.data[0] == 0x00 && !b.turbo {
				s.Type = "Header"
				// 17-byte standard header: flag, type, name (10 chars), len, p1, p2, checksum
				if len(b.data) >= 13 {
					name := make([]byte, 0, 10)
					for _, c := range b.data[2:12] {
						if c < 32 || c > 126 {
							c = ' '
						}
						name = append(name, c)
					}
					s.Title = string(name)
				}
			}
		}
		out[i] = s
	}
	return out
}

// BlockIsData reports whether the block at idx carries bytes a loader can
// read, as opposed to bare signal or flow control.
//
// It exists so a count of blocks read can use the same population as
// DataBlockCount. Crediting any index against a data-block total lets the
// figure exceed 100%: a turbo TZX laid out as [pure tone][pulse sequence]
// [data] has the guest's edge loop running while the cursor sits on the tone
// and the pulse sequence, so all three indices were being credited against a
// total that counted one.
func (tp *TapePlayer) BlockIsData(idx int) bool {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	if idx < 0 || idx >= len(tp.blocks) {
		return false
	}
	return tp.blocks[idx].kind == kindData
}

// DataBlockCount is how many of the tape's blocks carry bytes a loader can
// read: headers, standard data, turbo and pure-data blocks.
//
// BlockCount is the length of the whole block list, which on a TZX also holds
// bare signal (pure tone, pulse sequence, set level) and flow control (pause,
// jump, loop start and end). Those are not blocks a title loads, so counting
// them makes a fully loaded tape read as a fraction of itself: a turbo tape
// laid out as [pure tone][pulse sequence][data] per payload reports three
// times as many blocks as it has.
func (tp *TapePlayer) DataBlockCount() int {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	n := 0
	for _, b := range tp.blocks {
		if b.kind == kindData {
			n++
		}
	}
	return n
}

// SeekToBlock positions the tape at the given block index. Playback is
// stopped (the caller can call Play afterwards). Out-of-range indices are
// clamped to the last playable block — clamping past the end would leave
// the tape in a non-playable state.
func (tp *TapePlayer) SeekToBlock(idx int) {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	if idx < 0 {
		idx = 0
	}
	if max := len(tp.blocks) - 1; idx > max {
		idx = max
	}
	if idx < 0 {
		idx = 0 // Empty tape: leave blockIdx at 0; Play will then no-op.
	}
	tp.blockIdx = idx
	tp.playing = false
	tp.pulses = nil
	tp.pulseBlock = -1
	tp.dataConsumed = false
	tp.pulseIdx = 0
	tp.resetFlow()
}

// Update advances the tape state by the given number of T-states.
// Returns the current EAR bit value.
func (tp *TapePlayer) Update(tstates uint64) bool {
	tp.mu.Lock()
	defer tp.mu.Unlock()

	if !tp.playing {
		return false
	}

	// Resync if blockIdx was moved out from under us (the fast-load trap's
	// NextBlock advances it without touching the pulse state) or pulses were
	// never generated. Generate this block's pulses from its pilot so a
	// real-time/custom loader taking over after a trapped block reads the
	// correct block rather than replaying the previous one or skipping ahead.
	if tp.pulseBlock != tp.blockIdx {
		// Execute any flow-control blocks sitting at the new position before
		// generating pulses (TZX jump / loop / stop).
		if !tp.advance() {
			tp.playing = false
			return false
		}
		tp.pulses, tp.dataPulses = tp.generatePulsesData(tp.blocks[tp.blockIdx])
		tp.dataConsumed = false
		tp.pulseBlock = tp.blockIdx
		tp.pulseIdx = 0
		tp.lastToggle = tp.tstate
	}

	tp.tstate += tstates

	// Process pulses
	for tp.pulseIdx < len(tp.pulses) {
		pulseDuration := uint64(tp.pulses[tp.pulseIdx])
		if tp.tstate-tp.lastToggle >= pulseDuration {
			tp.earBit = !tp.earBit
			tp.lastToggle += pulseDuration
			tp.pulseIdx++
		} else {
			break
		}
	}

	// Once the pilot/sync/data pulses are played, the block's bytes are off the
	// tape — only the trailing pause remains. Mark it so the trap skips this
	// block if it fires during the pause (see NextBlock).
	if tp.pulseIdx >= tp.dataPulses {
		tp.dataConsumed = true
	}

	// If we've exhausted all pulses, move to the next block.
	if tp.pulseIdx >= len(tp.pulses) {
		tp.blockIdx++
		if !tp.advance() {
			// The last pulse's closing edge has only just happened: report
			// it, or a tape with no trailing pause loses its final bit.
			tp.playing = false
			return tp.earBit
		}
		tp.pulses, tp.dataPulses = tp.generatePulsesData(tp.blocks[tp.blockIdx])
		tp.dataConsumed = false
		tp.pulseBlock = tp.blockIdx
		tp.pulseIdx = 0
		tp.lastToggle = tp.tstate
	}

	return tp.earBit
}

// generatePulses converts a tape block into a sequence of pulse durations (in T-states).
//
// Standard Spectrum (TAP / TZX 0x10) encoding:
//   - Pilot tone: 2168 T-states per pulse, 8063 pulses for header, 3223 for data
//   - Sync pulses: 667 then 735 T-states
//   - Data bits: 0 = 2x 855 T-states, 1 = 2x 1710 T-states
//
// TZX 0x11 (turbo) and 0x14 (pure data) blocks override these timings via the
// fields on tapeBlock; pure data blocks have pilotLen == 0 and so emit no
// pilot or sync.
func (tp *TapePlayer) generatePulses(blk tapeBlock) []uint32 {
	pulses, _ := tp.generatePulsesData(blk)
	return pulses
}

// generatePulsesData is generatePulses plus the count of pulses that precede the
// trailing inter-block pause (the pilot/sync/data pulses).
func (tp *TapePlayer) generatePulsesData(blk tapeBlock) (pulses []uint32, dataPulses int) {
	switch blk.kind {
	case kindPureTone:
		// 0x12: pulse length repeated pulse-count times. The spec gives the
		// block no trailing pause.
		pulses = make([]uint32, 0, blk.toneCount)
		for i := 0; i < int(blk.toneCount); i++ {
			pulses = append(pulses, uint32(blk.toneLen))
		}
		return pulses, len(pulses)
	case kindPulseSeq:
		// 0x13 pulse sequence, and the decoded 0x18 / 0x19 streams: the
		// listed pulse lengths, verbatim, then any trailing pause.
		pulses = make([]uint32, len(blk.seq))
		copy(pulses, blk.seq)
		dataPulses = len(pulses)
		return append(pulses, silencePulses(uint64(blk.pause)*3500)...), dataPulses
	case kindDirect:
		// 0x15: one EAR LEVEL per sample rather than a pulse length, so a run
		// of equal samples collapses into a single pulse of
		// runLength * sampleTStates.
		pulses = directRecordingPulses(blk)
		dataPulses = len(pulses)
		return append(pulses, silencePulses(uint64(blk.pause)*3500)...), dataPulses
	case kindPause:
		// 0x20 with a non-zero duration: pure silence. The zero case means
		// "stop the tape" and is handled by advance(), never played.
		return silencePulses(uint64(blk.pause) * 3500), 0
	}

	data := blk.data
	if len(data) == 0 {
		return nil, 0
	}

	// Resolve timings (turbo blocks override the defaults).
	pilotPulse := uint16(2168)
	syncFirst := uint16(667)
	syncSecond := uint16(735)
	zeroPulse := uint16(855)
	onePulse := uint16(1710)
	usedBits := byte(8)

	var pilotPulses int
	if blk.turbo {
		pilotPulse = blk.pilotPulse
		syncFirst = blk.syncFirst
		syncSecond = blk.syncSecond
		zeroPulse = blk.zeroPulse
		onePulse = blk.onePulse
		pilotPulses = int(blk.pilotLen)
		if blk.usedBits >= 1 && blk.usedBits <= 8 {
			usedBits = blk.usedBits
		}
	} else {
		pilotPulses = 3223 // Data block default
		if data[0] < 128 {
			pilotPulses = 8063 // Header block
		}
	}

	// Pre-allocate: pilot + 2 sync + 16 pulses per byte + pause padding.
	pulses = make([]uint32, 0, pilotPulses+2+len(data)*16+50)

	// Pilot tone
	for i := 0; i < pilotPulses; i++ {
		pulses = append(pulses, uint32(pilotPulse))
	}

	// Sync pulses (only if we emitted a pilot — pure data blocks have neither).
	if pilotPulses > 0 {
		pulses = append(pulses, uint32(syncFirst), uint32(syncSecond))
	}

	// Data bits. The last byte may have fewer than 8 valid bits (TZX usedBits).
	for i, b := range data {
		bits := 8
		if i == len(data)-1 {
			bits = int(usedBits)
		}
		for bit := 7; bit >= 8-bits; bit-- {
			if b&(1<<bit) != 0 {
				pulses = append(pulses, uint32(onePulse), uint32(onePulse))
			} else {
				pulses = append(pulses, uint32(zeroPulse), uint32(zeroPulse))
			}
		}
	}

	// Everything up to here is pilot/sync/data; the pause follows.
	dataPulses = len(pulses)

	// Trailing pause in milliseconds, 3500 T-states each on a 3.5MHz Z80.
	// Zero means the next block follows immediately, as the TZX spec says.
	pulses = append(pulses, silencePulses(uint64(blk.pause)*3500)...)

	return pulses, dataPulses
}

// silencePulses renders a silence as a single pulse. The EAR line holds one
// level for the whole gap, so it must NOT be split: the player toggles at
// every pulse boundary, and chunking a 1-second pause into 65535-T-state
// pieces produced ~53 spurious edges through it.
func silencePulses(tstates uint64) []uint32 {
	if tstates == 0 {
		return nil
	}
	var out []uint32
	for tstates > 0 {
		chunk := uint64(math.MaxUint32)
		if tstates < chunk {
			chunk = tstates
		}
		out = append(out, uint32(chunk))
		tstates -= chunk
	}
	return out
}

// directRecordingPulses converts a TZX 0x15 sample stream into pulse
// durations. Each bit is one sample of the EAR line, most-significant first;
// consecutive samples at the same level form one pulse.
func directRecordingPulses(blk tapeBlock) []uint32 {
	if len(blk.data) == 0 || blk.sampleTStates == 0 {
		return nil
	}
	usedBits := int(blk.usedBits)
	if usedBits < 1 || usedBits > 8 {
		usedBits = 8
	}

	var out []uint32
	run := 0
	var cur bool
	first := true
	flush := func() {
		if run == 0 {
			return
		}
		// One pulse per run. Splitting would be wrong: the player toggles the
		// EAR line at every pulse boundary, so a split run would come back as
		// alternating levels instead of the one level the samples recorded.
		out = append(out, uint32(uint64(run)*uint64(blk.sampleTStates)))
	}
	for i, b := range blk.data {
		bits := 8
		if i == len(blk.data)-1 {
			bits = usedBits
		}
		for bit := 7; bit >= 8-bits; bit-- {
			lvl := b&(1<<bit) != 0
			if first {
				cur, first, run = lvl, false, 1
				continue
			}
			if lvl == cur {
				run++
				continue
			}
			flush()
			cur, run = lvl, 1
		}
	}
	flush()
	return out
}

// advance executes any flow-control blocks at the current position and leaves
// blockIdx on the next block that produces pulses. It reports false when the
// tape has run out or a stop block halted playback.
//
// TZX flow control (0x23 jump, 0x24/0x25 loops, 0x20-with-zero and 0x2A
// stops) was previously parsed and discarded, so multi-load and protected
// tapes played their blocks in raw file order.
func (tp *TapePlayer) advance() bool {
	for steps := 0; steps < maxTapeWalkSteps; steps++ {
		if tp.blockIdx < 0 || tp.blockIdx >= len(tp.blocks) {
			return false
		}
		blk := tp.blocks[tp.blockIdx]
		if blk.kind.playable() {
			// A zero-length pause block is the spec's "stop the tape".
			if blk.kind == kindPause && blk.pause == 0 {
				return false
			}
			return true
		}
		switch blk.kind {
		case kindStop48K:
			if tp.is48K != nil && tp.is48K() {
				return false
			}
			tp.blockIdx++
		case kindJump:
			// The offset is relative to the jump block itself: 1 is the
			// following block, 0 would be the jump block again.
			tp.blockIdx += blk.jumpOffset
		case kindCall:
			// A call inside a called sequence is skipped: nesting is not
			// allowed, and following it would lose the way back.
			if tp.callNext != 0 || len(blk.calls) == 0 {
				tp.blockIdx++
				break
			}
			tp.callAt, tp.callNext = tp.blockIdx, 1
			tp.blockIdx += blk.calls[0]
		case kindReturn:
			// callAt can come from a saved state, so it is range checked.
			if tp.callNext == 0 || tp.callAt < 0 || tp.callAt >= len(tp.blocks) {
				tp.blockIdx++
				break
			}
			calls := tp.blocks[tp.callAt].calls
			if tp.callNext > 0 && tp.callNext < len(calls) {
				tp.blockIdx = tp.callAt + calls[tp.callNext]
				tp.callNext++
				break
			}
			tp.blockIdx = tp.callAt + 1
			tp.callNext = 0
		case kindLoopStart:
			if blk.loopCount == 0 {
				tp.blockIdx++
				break
			}
			tp.loopStack = append(tp.loopStack, tapeLoopFrame{
				bodyStart: tp.blockIdx + 1,
				remaining: blk.loopCount - 1,
			})
			tp.blockIdx++
		case kindLoopEnd:
			if n := len(tp.loopStack); n > 0 {
				f := &tp.loopStack[n-1]
				if f.remaining > 0 {
					f.remaining--
					tp.blockIdx = f.bodyStart
					break
				}
				tp.loopStack = tp.loopStack[:n-1]
			}
			tp.blockIdx++
		case kindSetLevel:
			// 0x2B forces the EAR line rather than toggling it.
			tp.earBit = blk.level
			tp.blockIdx++
		default:
			tp.blockIdx++
		}
	}
	return false
}
