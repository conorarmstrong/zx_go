package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/conorarmstrong/zx_go/pkg/next/divmmc"
	"github.com/conorarmstrong/zx_go/pkg/next/nextregs"
	"github.com/conorarmstrong/zx_go/pkg/roms"
	"github.com/conorarmstrong/zx_go/pkg/trace"
)

func TestCommandLineTracesSurviveACoreRebuild(t *testing.T) {
	t.Cleanup(func() { memWatchPtr.Store(nil) })
	for _, start := range []roms.SpectrumModel{roms.Model128K, roms.ModelSAM} {
		t.Run(roms.GetModelName(start), func(t *testing.T) {
			emu := silentMobileEmulator(t, start)
			path := filepath.Join(t.TempDir(), "trace.jsonl")
			_, closeTrace := installTraceHooks(emu, &cliFlags{
				traceChannels: trace.Channels{PC: true, Ports: true, BankSwitch: true},
				traceOutput:   path,
			})
			tdb := newTraceDB(8)
			installTraceDBHook(emu, tdb)
			d := startDebugger(t, emu)
			emu.rdbg = d
			d.paused.Store(true)

			adopt(t, emu, roms.ModelZX81)
			adopt(t, emu, roms.Model128K)
			if got := d.handleCommand("watch-port FE"); !strings.HasPrefix(got, "OK") {
				t.Fatal(got)
			}
			adopt(t, emu, roms.ModelSAM)
			adopt(t, emu, roms.Model128K)

			before, _ := os.ReadFile(path)
			head := tdb.head
			d.paused.Store(false)
			emu.cpu.StepInstructionWithIRQ()
			emu.ula.WritePort(0x7FFD, 0x11)
			emu.ula.WritePort(0x00FE, 2)
			closeTrace()
			all, _ := os.ReadFile(path)
			out := string(all[len(before):])
			for _, ch := range []string{`"kind":"pc"`, `"kind":"port"`, `"kind":"bankswitch"`} {
				if !strings.Contains(out, ch) {
					t.Errorf("no %s event after the switch: %s", ch, out)
				}
			}
			if tdb.head == head {
				t.Error("--trace-db records nothing after the switch")
			}
			if !d.paused.Load() {
				t.Error("the trace displaced the debugger's port watch")
			}
		})
	}
}

// The Next's registers and divMMC are built afresh every time the machine
// becomes a Next, taking whatever was hung on the old ones with them.
func TestNextTracesSurviveLeavingTheNext(t *testing.T) {
	emu := silentMobileEmulator(t, roms.Model128K)
	d := startDebugger(t, emu)
	emu.rdbg = d
	d.paused.Store(true)
	become := func() *divmmc.Pager {
		pager := divmmc.New(make([]byte, 8192))
		emu.nextRegs = nextregs.New()
		emu.ula.SetNextDivMMC(pager)
		emu.reattachNextTools()
		return pager
	}
	path := filepath.Join(t.TempDir(), "trace.jsonl")
	_, closeTrace := installTraceHooks(emu, &cliFlags{
		traceChannels: trace.Channels{NextReg: true}, traceOutput: path,
	})
	become()
	for _, cmd := range []string{"watch-nextreg 07", "nr-trace 07", "trace-nextreg-deltas 07", "trace-divmmc-ram all"} {
		if got := d.handleCommand(cmd); !strings.HasPrefix(got, "OK") {
			t.Fatalf("%s = %q", cmd, got)
		}
	}
	emu.nextRegs = nil
	emu.ula.SetNextDivMMC(nil)
	emu.reattachNextTools() // nothing to hang them on
	pager := become()

	d.paused.Store(false)
	emu.nextRegs.WriteReg(0x07, 3)
	if !d.paused.Load() {
		t.Error("watch-nextreg does not fire")
	}
	if d.nrTraceHookedOn != emu.nextRegs {
		t.Error("nr-trace is not on the new registers")
	}
	if !d.nrDeltas.prevSeen[7] {
		t.Error("trace-nextreg-deltas saw nothing")
	}
	pager.SetEnabled(true)
	pager.WritePort(0xE3, 0x80) // CONMEM: divMMC RAM bank 0 at $2000
	pager.HandleWrite(0x2000, 0x5A)
	if d.divMMCTrace.count.Load() == 0 {
		t.Error("trace-divmmc-ram saw nothing")
	}
	closeTrace()
	if out, _ := os.ReadFile(path); !strings.Contains(string(out), "nextreg") {
		t.Errorf("--trace nextreg saw nothing: %s", out)
	}
}
