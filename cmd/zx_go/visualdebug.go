package main

import "github.com/conorarmstrong/zx_go/pkg/debugger"

// attachVisualDebugger wires a visual debugger window to the running machine,
// and keeps it wired when a machine switch replaces the core.
func (e *emulator) attachVisualDebugger(dbg *debugger.Debugger) {
	// Wire M1-fetch history. If the telnet debugger already started one,
	// reuse it (single ring, two surfaces); otherwise allocate a default-sized
	// wide ring (interactive investigation always wants IX/IY/HL visible).
	if e.debugHistory == nil {
		e.debugHistory = debugger.NewHistoryWide(4096)
	}
	hook := func() {
		// Wire breakpoints + register watchpoints: the CPU checks both before
		// each instruction and auto-pauses on a hit.
		e.cpu.BreakpointCheck = func(pc uint16) bool {
			if dbg.CheckBreakpoint() || dbg.CheckWatchpoints() {
				e.paused.Store(true)
				return true
			}
			return false
		}
		// The same BankAccessor the telnet bank-peek / bank-poke commands
		// use, so the two surfaces share behaviour.
		dbg.SetBankAccessor(&emuBanks{mem: e.mem, emu: e})
		if e.rdbg != nil && e.rdbg.history != nil {
			return // the telnet debugger's hook fills the ring
		}
		e.cpu.AddPreFetchHook("visual-debugger-history", func(pc uint16) {
			c := e.cpu
			// Same builder as the telnet surface: both write into this one
			// ring, so an entry must not mean different things depending on
			// who opened it.
			e.debugHistory.Push(buildGUIHistoryEntry(e, pc, true))
			c.BranchSource = 0
			c.BranchFrom = 0
		})
	}
	hook()
	e.visualDebuggers = append(e.visualDebuggers, func() {
		dbg.SetMachine(e.cpu, e.debugMemory())
		hook()
	})
}
