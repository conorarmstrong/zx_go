package main

import (
	"github.com/conorarmstrong/zx_go/pkg/next/nextregs"
	"github.com/conorarmstrong/zx_go/pkg/next/rasterlog"
)

// visualJournalRegs are the NextRegs whose mid-frame writes are replayed at
// the row they were made on, rather than applying retroactively to the whole
// frame (see pkg/next/rasterlog).
//
// This is a WHITELIST, and it must stay one. Replay re-runs the register's own
// write handler, so a register only belongs here if that handler is purely
// visual and idempotent — running it twice must land where running it once
// does. Anything that auto-increments a cursor (the palette index at NR$40 /
// NR$41 / NR$44), uploads data (sprite attributes at NR$34+), or changes the
// memory map (the MMU at NR$50-57) would corrupt state on replay and must
// never be added. TestJournalReplayDoesNotDoubleApply guards the property.
//
// Palette entries and Layer 2 scroll are journalled too, but at the object
// level rather than here: the palette because its register path is exactly the
// auto-incrementing kind that cannot be replayed, and Layer 2 scroll because
// it is assembled from two registers (NR$16 and NR$71).
var visualJournalRegs = []byte{
	0x14, // global transparency colour
	0x15, // layer priority / sprite enables
	0x2F, // tilemap X offset, high bits
	0x30, // tilemap X offset, low byte
	0x31, // tilemap Y offset (tilemap.vhd:326 adds it to the live row)
	0x4A, // fallback colour
	0x4C, // tilemap transparency index
	0x6E, // tilemap base address
	0x6F, // tile definitions base address
}

// NR$14, the global transparency colour, IS journalled: it is the first entry
// above, and TestVisualRegistersAreJournalledAtTheirRow pins it.
//
// It was excluded once, on the argument that transparency is decided by
// comparing a layer's pixel against NR$14 while the ULA layer it is compared
// against renders once per frame, so a per-row comparison against a per-frame
// operand is inconsistent rather than more faithful. That reasoning did not
// survive: the register is purely visual and idempotent like the rest, and the
// corpus renders correctly with it journalled.

// journalVisualRegs wraps the already-installed write handler for each
// whitelisted register so the change is recorded against the current display
// row. Call it AFTER all the handlers are wired, since it captures them.
func journalVisualRegs(disp *nextregs.Dispatcher, rlog *rasterlog.Log) {
	for _, reg := range visualJournalRegs {
		reg := reg
		inner := disp.OnWriteFn(reg)
		if inner == nil {
			// No handler wired for this register on this build; the raw
			// store still happens, so record that.
			inner = func(d *nextregs.Dispatcher, val byte) { d.Store(reg, val) }
		}
		disp.SetOnWrite(reg, func(d *nextregs.Dispatcher, val byte) {
			old := d.Raw(reg)
			inner(d, val)
			if old == val || rlog.Replaying() {
				// Nothing moved, or the write is the machine's own (a replay
				// or the Copper), which Record would drop: don't build the
				// closures for it.
				return
			}
			rlog.Record(
				func() { inner(d, old) },
				func() { inner(d, val) },
			)
		})
	}
}
