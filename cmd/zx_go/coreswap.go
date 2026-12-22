package main

import (
	"fmt"
	"log/slog"

	"github.com/conorarmstrong/zx_go/pkg/config"
	"github.com/conorarmstrong/zx_go/pkg/roms"
	"github.com/conorarmstrong/zx_go/pkg/rzx"
)

// adoptCore replaces this emulator's machine core with fresh's, which must be
// a classic machine (not the Next, whose wiring closes over the emulator it
// was built for). The goroutines, channels and window stay. The caller holds
// coreMu.
func (e *emulator) adoptCore(fresh *emulator) {
	e.cancelKeyMacroLocked()
	if e.nextRegs != nil {
		unwireNextSubsystems(e)
	}
	// Stop the outgoing machine's audio devices, or the old player keeps
	// sounding under the new one.
	if e.samAudio != nil {
		_ = e.samAudio.Close()
	}
	if e.ula != nil {
		e.ula.Close()
	}

	e.cpu, e.mem, e.ula, e.kbd = fresh.cpu, fresh.mem, fresh.ula, fresh.kbd
	e.peripherals, e.speccyDAC = fresh.peripherals, fresh.speccyDAC
	e.zx8x, e.sam = fresh.zx8x, fresh.sam
	e.samAudio, e.samAudioBuf = fresh.samAudio, nil
	// The disk interfaces are wired to the memory and CPU they were fitted to,
	// so they go with the old core. ensureBeta and ensureOpus reuse a non-nil
	// one as it stands: a stale one made every later mount a silent no-op.
	e.betaDisk, e.opus = fresh.betaDisk, fresh.opus
	e.model = fresh.model
	e.video60Hz = fresh.video60Hz

	installTapeTrap(e)
	if e.ula != nil {
		e.ula.KempstonEnabled = e.joystickType == JoystickKempston
	}
	e.reattachDebugTools()
}

// reattachDebugTools moves everything the debuggers have armed onto the core
// adoptCore just fitted. Their hooks sit on one CPU, memory and ULA, so left
// alone they stay listed and never fire again.
func (e *emulator) reattachDebugTools() {
	// First: a debugger watch chains onto a trace, but a trace replaces.
	for _, plant := range e.coreTraces {
		plant()
	}
	e.rdbg.attachCPU()
	e.rdbg.rearm()
	if e.timeTravel != nil {
		e.timeTravel.restart()
		e.cpu.AddPreFetchHook("debug-time-travel", e.timeTravel.Step)
	}
	for _, rebind := range e.visualDebuggers {
		rebind()
	}
}

// reattachNextTools does the same for the tools that hang off the Next's own
// hardware, which is built afresh each time the machine becomes a Next. The
// caller holds coreMu and is holding telnet commands out.
func (e *emulator) reattachNextTools() {
	if e.nextRegTrace != nil {
		e.nextRegTrace()
	}
	e.rdbg.rearmNext()
}

// refitClassicInterfaces brings the classic edge-connector interfaces into
// line with e.model after an in-place model switch. The Interface 1 and the
// Opus Discovery trap addresses of the 48K ROM and are withdrawn anywhere
// else; the Beta Disk stays, but which page holds 48 BASIC, the ROM its $3Dxx
// entry works from, depends on the model. The caller holds coreMu.
func (e *emulator) refitClassicInterfaces() {
	if e.model != roms.Model48K && e.peripherals.IsInterface1Enabled() {
		e.peripherals.DisableInterface1()
		e.cpu.PreFetchHook, e.cpu.PostFetchHook = nil, nil
		if dev := e.peripherals.GetDisciple(); dev != nil && e.peripherals.IsDiscipleEnabled() {
			e.cpu.PreFetchHook, e.cpu.PostFetchHook = dev.PreFetchHook, dev.PostFetchHook
		}
	}
	if e.opus != nil && !e.opusSupported() {
		e.mem.SetOpus(nil)
		e.cpu.RemovePreFetchHook("opus")
		e.opus = nil
	}
	if e.betaDisk == nil {
		return
	}
	if e.betaSupported() {
		if rom, err := e.loadTRDOSROM(); err == nil {
			e.mem.EnableBeta(rom)
			return
		}
	}
	e.mem.DisableBeta()
	e.ula.SetBetaDisk(nil)
	e.cpu.RemovePreFetchHook("betadisk")
	e.betaDisk = nil
}

// restorePeripherals enables the peripherals the user's settings ask for on
// the current machine, leaving any already enabled alone, and reports whether
// the machine must be reset for them to take effect. Best effort: a missing
// peripheral ROM logs and leaves that peripheral off.
//
// Classic-bus peripherals do not exist on the Next and their port decodes
// clash with its I/O space (the DISCiPLE's control port $1F shadows the
// Kempston read the firmware polls during boot), so they are skipped there.
func (e *emulator) restorePeripherals(cfg *config.Config) (needsReset bool) {
	if e.ula == nil {
		return false
	}
	if e.model != roms.ModelNext {
		if cfg.Disciple && !e.peripherals.IsDiscipleEnabled() {
			if err := e.peripherals.EnableDisciple("roms"); err != nil {
				slog.Warn("config: enable Disciple failed", "err", err)
			} else {
				dev := e.peripherals.GetDisciple()
				e.cpu.PreFetchHook = dev.PreFetchHook
				e.cpu.PostFetchHook = dev.PostFetchHook
				needsReset = true
			}
		}
		if cfg.Multiface != "" && !e.peripherals.IsMultifaceEnabled() {
			variant := configStringToMultifaceVariant(cfg.Multiface)
			if err := e.peripherals.EnableMultiface(variant, "roms"); err != nil {
				slog.Warn("config: enable Multiface failed", "variant", cfg.Multiface, "err", err)
			} else {
				needsReset = true
			}
		}
		if cfg.Interface1 && e.peripherals.CanEnableInterface1() && !e.peripherals.IsInterface1Enabled() {
			if err := e.enableInterface1(); err != nil {
				slog.Warn("config: enable Interface 1 failed", "err", err)
			} else {
				needsReset = true
			}
		}
		if e.speccyDAC != nil {
			e.speccyDAC.SetSpecDrum(cfg.SpecDrum)
			e.speccyDAC.SetCovox(cfg.Covox)
		}
	}
	if cfg.KempstonMouse && !e.peripherals.IsKempstonMouseEnabled() {
		e.peripherals.EnableKempstonMouse()
	}
	if cfg.ZXPrinter && !e.peripherals.IsZXPrinterEnabled() {
		e.peripherals.EnableZXPrinter()
	}
	return needsReset
}

// endRZXSessions stops a playback and finishes a recording before something
// outside the recording changes the machine. A playback left running would go
// on feeding its recorded input to whatever was loaded, and a recording's
// input stream only makes sense from the state it started in. The caller must
// not hold coreMu.
func (e *emulator) endRZXSessions() {
	e.stopRZXPlayback()
	name := e.rzxRecordFilename
	if e.rzxRecord.Load() == nil {
		return
	}
	if err := e.stopRZXRecording(); err != nil {
		slog.Error("RZX recording could not be saved", "path", name, "err", err)
		e.setStatus("RZX recording not saved")
		return
	}
	slog.Info("RZX recording saved", "path", name)
	e.setStatus("RZX recording saved")
}

// rzxModel returns the machine file's opening snapshot needs, given the
// current one. Playback on the wrong machine places the banks nowhere and
// desynchronises at once.
func rzxModel(file *rzx.File, current roms.SpectrumModel) roms.SpectrumModel {
	block, err := rzx.NewPlayback(file).Start(0)
	if err != nil || block == nil {
		return current
	}
	snap, err := rzx.DecodeSnapshot(block)
	if err != nil {
		return current // startRZXPlayback reports it
	}
	return snap.ModelFor(current)
}

// unsavedMedia names the mounted disks and cartridges holding guest writes
// that exist nowhere but in memory.
func (e *emulator) unsavedMedia() []string {
	e.coreMu.Lock()
	defer e.coreMu.Unlock()
	out := append(e.unsaved48KMedia(), e.unsavedPlus3Disks()...)
	for _, kind := range []mediaKind{mediaTRDOS, mediaDisciple, mediaSAM} {
		out = append(out, e.unsavedDisks(kind)...)
	}
	return out
}

// unsavedOnSwitch is the part of unsavedMedia a switch to model would discard.
// Crossing to or from a machine with no Spectrum ULA rebuilds the core and
// loses everything; between Spectrums only the interfaces model cannot take go.
func (e *emulator) unsavedOnSwitch(model roms.SpectrumModel) []string {
	if e.ula == nil || isZX8x(model) || model == roms.ModelSAM {
		return e.unsavedMedia()
	}
	e.coreMu.Lock()
	defer e.coreMu.Unlock()
	var out []string
	if model != roms.Model48K {
		out = e.unsaved48KMedia()
	}
	if !betaSupportedOn(model) {
		out = append(out, e.unsavedDisks(mediaTRDOS)...)
	}
	if model == roms.ModelNext {
		out = append(out, e.unsavedDisks(mediaDisciple)...)
	}
	return out
}

func (e *emulator) unsaved48KMedia() []string {
	var out []string
	for d := 0; d < 2; d++ {
		if e.opusDiskModified(d) {
			out = append(out, fmt.Sprintf("Opus disk %d", d+1))
		}
	}
	return append(out, e.unsavedMicrodrives()...)
}

func (e *emulator) unsavedMicrodrives() []string {
	var out []string
	for i := 0; i < e.peripherals.MicrodriveSlotCount(); i++ {
		if e.peripherals.MicrodriveModified(i) {
			out = append(out, fmt.Sprintf("Microdrive cartridge %d", i+1))
		}
	}
	return out
}

func (e *emulator) unsavedPlus3Disks() []string {
	var out []string
	for d, name := range []string{"A", "B"} {
		if e.peripherals.Plus3DiskModified(d) {
			out = append(out, "+3 disk "+name)
		}
	}
	return out
}
