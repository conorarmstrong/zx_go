# zx_go Roadmap

**Stage: released (v1.17.0)** · next: a reference emulator for the Next, where "the games run" becomes "arbitrary `.NEX` titles run" and no claim outruns what is wired

> **Last reviewed:** 2026-11-24 · **Last updated:** 2026-12-22 · **Change:** minor (item 8: VHDL rechecked, boot code bundled) · **Target:** real Sinclair hardware, and the Spectrum Next FPGA core (System/Next 26.11a, core 3.03.03), as defined by `zxnext.vhd`

zx_go is a hardware-faithful emulator for the Sinclair 8-bit line, written in Go. This page is the summary; the
detail is in the open-work items below, in [`docs/compatibility.md`](docs/compatibility.md) and in
[`CHANGELOG.md`](CHANGELOG.md).

**Why this stage:** every machine boots and is interactive, the classic line is mature, and the Next cold-boots
NextZXOS through the real FPGA chain to an interactive desktop. What is missing is confidence, not boot: Next game
compatibility is still the honest weak point, and the Windows ARM64 GUI has never produced a window.

## Headline numbers

| | Value | Kind |
|---|---|---|
| **Machines that boot and are interactive** | **all 9 listed** | measured |
| **Compatibility rows** (`docs/compatibility.md`) | **266**: 11 Works, 20 Works (caveat), 59 Boots (responds), 149 Boots, 1 Parses cleanly, 12 Known issue, 14 Untested | measured |
| **Known issue rows with a third-emulator reference** | **11 of 12** (8 settled as bad dumps; Funky Monkey Kid is traced to NextZXOS's snapshot loader instead) | measured |
| **Next games on the SD card** | **12 `.nex` launch and render**, 5 NextBASIC programs and NEXTipede also run | measured |
| **itch.io catalogue of Next titles** | **108**: 99 launch and render, 1 known issue (Funky Monkey Kid, an OS limit), 8 untested (5 paid, 1 without files, 2 with nothing loadable) | measured, screens read by eye |
| **Z80N opcode vectors captured from the FPGA HDL** | **8567, all green** | measured |
| **Open work items** | **5** (1 correctness note, 3 product, 1 research), plus item 2 kept as a closed record | counted from this page |
| **Time and effort estimates** | none kept | not estimated |

Nothing on this page is a percentage, because no weighted parity measure exists for this project. Counts above are
the ones the repository can reproduce.

## Release targets

zx_go must track the latest public Spectrum Next release. Checked 2026-11-11 against the
[official latest-distro page](https://www.specnext.com/latestdistro/).

| Target | Public release | zx_go | Status |
|---|---|---|---|
| Distribution | System/Next 26.11a | default download since 2026-11-10 (`bdfe1e1d3`) | achieved |
| NextZXOS | 2.10a (firmware 1.46) | boots to the menu, Browser and NextBASIC | achieved |
| Core ID | 3.03.03 | NR$01 = `$33`, NR$0E = `$03` | achieved, identity only |
| Core 3.03 hardware behaviour | 3.03.x | unchanged from the pre-3.03 VHDL model | **open**, item 8 |

"Achieved, identity only" means zx_go reports and boots the 26.11a release. It does not mean the 3.03
hardware changes are modelled; see item 8.

## By machine

| Machine | Status | Open |
|---|---|---|
| ZX80, ZX81 | supported (`pkg/zx8x`, [zx80-zx81.md](docs/zx80-zx81.md)) | none listed |
| 48K, 128K, +2, +2A, +3 | mature; +3 disk FDC proven on 6 reference-compared titles | item 5 (breadth) |
| Pentagon 128 | boots | none listed |
| SAM Coupé | boots to BASIC, stereo SAA1099 and beeper, typed-character symbol keys, disks and SBT from File → Load SAM Disk ([sam-coupe.md](docs/sam-coupe.md)) | SAM-specific debugger views |
| Spectrum Next | cold-boots NextZXOS to the desktop ([spectrum-next.md](docs/spectrum-next.md)) | item 5 |

## By dimension

| Dimension | Status | Doc |
|---|---|---|
| Next hardware blocks vs the FPGA VHDL | golden suites for the CPU, sprites, paging, DMA and others | `VHDL_CONFORMANCE.md` |
| Reachability (modelled and wired) | enforced by `pkg/next/reachability_test.go`; declared-unwired list is empty | item 2 |
| Next game compatibility | weak point, narrowing; 12 of 12 SD `.nex` launch, 99 of the 100 screenable catalogue titles render | item 5 |
| Timing fidelity | no known knife-edge title; TX-1696's was the raster counter, fixed in v1.12.4 | Do not re-derive |
| Performance | a saturated Copper list costs 6.1 ms a frame, 30% of a 50 Hz budget (was 108 ms) | `BenchmarkSaturatedCopperFrame` |
| Time travel and debugging | reverse debugging, snapshot rewind and `replay-back` on every machine, into frames the loop ran; 256-checkpoint ring with shared memory | `DEBUGGER.md` |
| Platforms | Windows ARM64 core proven, GUI blocked upstream; Android and iOS built, not yet run on a phone; classic machines run in a browser as WebAssembly | items 6, 9, `docs/web.md` |
| Out of scope | Wi-Fi, IF1 RS-232, NR$0B GPIO, SAM MIDI/IDE, Beta density bit | Catalogued below |

## Upcoming

Ranked; detail in the open-work items below.

1. **Next game compatibility** (item 5): the catalogue is screened end to end; the open part is playing titles,
   not just booting them.
2. **Then:** a physical Windows-on-ARM launch (item 6).
3. **Research:** the 3.02.05 diff is done, boot ROM included (item 8). 3.03 VHDL is not public.

## What this is

zx_go is a hardware-faithful emulator for the Sinclair 8-bit line, written
in Go: the **ZX80**, **ZX81**, the classic **48K / 128K / +2 / +2A / +3**,
the **Pentagon 128** clone, the **SAM Coupé**, and the **Spectrum Next**.

This file holds the **open-work backlog** and the **"do not regress"**
invariants. It is not a history: completed work lives in `CHANGELOG.md` and
in git. When an item is done, delete it — do not strike it through.

Every claim below cites a file (and line, where it pins a specific
behaviour). If you change one, re-check the citation.

## Format

- `[ ]` open · `[~]` partially complete · `[⊘]` catalogued, deliberately not doing
- **[correctness]** a faithfulness gap against real hardware
- **[product]** user-visible capability or confidence
- **[research]** the answer is unknown; needs evidence before it can be scoped

---

## CURRENT STATE (2026-12-22, v1.17.0)

Every machine listed above boots and is interactive. The classic line is
mature. The Next cold-boots NextZXOS through the real FPGA chain to an
interactive desktop, and the individual hardware blocks are tested against
the FPGA VHDL.

The goal this backlog is ordered against is that zx_go becomes the emulator a
hardware or demo developer checks their work against: the one where, if it and
the silicon disagree, the disagreement is worth investigating. That bar is
higher than "the games run", and it is not the same bar. It needs two things.
Every claim has to be traceable to the VHDL, which this project already does
well. And no claim may outrun what is actually wired up, which is where the
real gaps are.

**The honest weak point is Next game compatibility**, exactly as `README.md`
says: blocks being faithful in isolation has not yet been converted into
"arbitrary `.NEX` titles run".

The second weak point, the distance between modelled and reachable, is now
measured rather than assumed. `pkg/next/reachability_test.go` fails the build if
a subsystem under `pkg/next` is neither wired nor declared unwired, and the
declared list is empty. What remains unreachable is finer-grained than a
package: see item 2.

---

## Open work (ordered)

Ordered by what the reference-emulator goal above is worth, not by size.
Items 1 (TX-1696's timing edge), 3 (row composition cost) and 7 (time travel)
were finished on 2026-11-24 and removed, as finished items are here; their
numbers are not reused, so references elsewhere stay valid. What they found that
would be expensive to find again is under "Do not re-derive". Item 2 is kept as
a closed record. Item 4 is a correctness note, 5 and 6 are product work, and 8
is research.

### 2. [record] IM2 chain, `dma_delay_i`, CTC, UART and NMI arbiter — closed 2026-11-24

Nothing here is open. The section stays because `COMPARISON.md`,
`VHDL_CONFORMANCE.md`, `docs/spectrum-next.md` and code comments cite it as the
record of how the interrupt and bus-arbitration wiring was checked.

**Re-checked against the code on 2026-11-16.** The CTC, the IM2 chain, the UART,
the NMI arbiter and the DMA delay pin are wired and reachable, and the CTC and
chain are in save states. What is left is narrow.

**Wired and reachable** (`pkg/next/wire_im2.go`, `ctcclock.go`, `uartsys.go`, `insthook.go`, `nmictl.go`):

- The CTC: four channels (`zxnext.vhd:4067` is `NUM_CTC => 4`), ports
  `$183B`..`$1F3B`, zero-count chaining (`:4084`), enables from NR$C5 bits 3:0.
  It is advanced at a fixed 28 MHz regardless of NR$07 turbo (`:4072`).
- The chain: NR$C0 bit 0 hands `/INT` to it, bits 7:5 set the vector base, and
  NR$C4, C5 and C6 set the enables. The ULA frame and line enables follow NR$22
  (`:6711`). NR$C8, C9 and CA read and clear the sticky status. The CPU answers
  the acknowledge cycle (`SetINTAckHook`) and reports the end of interrupt
  (`SetRETISeenHook`, `ED 45` only, `im2_control.vhd:135`). NR$C0 bits 2:1 read the
  CPU's IM mode.
- The UART: the register block at `$133B`..`$163B`, an ESP8266 on UART 0, and the
  four request lines into the chain (`zxnext.vhd:1941-1943`). The lines are levels
  and the chain latches the edge, as in the VHDL. NR$0B can route a UART to the
  joystick connector (`:3340-3350`, `:3536-3539`): Rx is button C and CTS_n button
  B of the connector bit 4 picks, and UART 0 then loses the ESP. The host
  joystick is the left connector; its fire button is button B.
- The NMI arbiter (`zxnext.vhd:2088-2170`, `NMIController`): NR$06 bits 3 and 4
  enable the sources, first come first served, the cross-blocking on port `$E3`
  bit 7, the divMMC hold and the Multiface, and the FSM that holds the NMI from
  the request through the `$0066` fetch until the owner's hold drops. NR$02 bits
  3 and 2 and the F12 (M1) and F8 (DRIVE) keys go through it. The expansion-bus
  source is absent because there is no expansion bus.
- `dma_delay_i`. NR$CC, CD and CE choose which sources hold the DMA off, mapped
  onto chain indices as `zxnext.vhd:1957-1958` lays them out; NR$CC bit 7 adds
  `nmi_activated`. The chain's `o_dma_int` is `state /= S_0 and i_dma_int_en` per
  device (`im2_device.vhd:151`). The pin is sampled at every instruction
  boundary and after every byte of a continuous block (`Ticker`), which is where
  `TRANSFERING_WRITE_4` reads it (`dma.vhd:427-428`). A DMA started from an
  interrupt routine waits for the RETI, and a CTC interrupt arriving mid-block
  parks the block at that byte (`pkg/testharness/next_dmadelay_test.go`).
- Interrupt sources during a continuous block: the CTC, the UARTs and the ULA's
  frame and line interrupts are advanced to each byte (`Ticker.DMAByte`,
  `CPU.PollIntSources`).
- Save states: the CTC bank (`next.ctc`), the chain (`next.im2`) and the NMI
  arbiter (inside `next.reset`) are captured.

**Why one sample per boundary is exact for the RETI.** `im2_dma_delay` is a latch
(`zxnext.vhd:2007`): it is `im2_dma_int`, or the NMI term, or itself while
`dma_delay` (`im2_control.vhd:238`) is high. That last term holds the pin up for
the `ED` prefix fetch through two clocks past the second opcode of `ED 4D` and
`ED 45`. Every `ED` instruction is at least 8 T-states and the window closes by
T10 of a 14 T-state RETI or RETN (T7 for the others), so it is shut before the
instruction ends. At an instruction boundary the pin is therefore exactly
`im2_dma_int` or the NMI term.

**Not done:**

- ~~**A frame INT past the frame end, inside a block.**~~ Done 2026-11-17.
  Frames now sit on a fixed grid (`CPU.ExecuteFrame` starts each frame at its
  nominal T-state), and `PollIntSources` moves into the next frame when a
  block runs past the frame end, raising that frame's interrupts at their own
  times; the loop does not raise them again.
- ~~**`o_reti_decode`**~~ Done 2026-11-24, and it was not inert. It is high
  in `S_ED_T4` (`im2_control.vhd:233`), the state in which `o_reti_seen` is
  computed, and it opens the IEO of a device still waiting in `S_REQ`
  (`im2_device.vhd:142`). `IM2Driver.RETISeen` raised `reti_seen` without it,
  so a lower-priority device in service stayed in service after its RETI
  whenever a higher-priority one was pending, and with its dma-interrupt
  enable on it held the DMA off until the other interrupt had been taken and
  returned from. `TestIM2DriverRETIReachesPastAPendingHigherPriorityDevice`,
  and a new GHDL scenario in `im2_golden.txt` (s7) captured from the real
  `peripherals.vhd` with `reti_decode` and `reti_seen` raised together.
  The rest of the decode window changes nothing an instruction boundary can
  see: the CPU does not sample `/INT` inside the instruction and no other
  transition reads IEI.
- ~~**UART 1**~~ Checked 2026-11-24: nothing to do. With no Pi fitted,
  `zxnext.vhd:2333-2334` hold its Rx high and its CTS_n low whatever NR$A0
  says, and that is what the unrouted lines are. Its four IM2 request lines
  and its joystick routing are wired and tested.

**A known approximation, and the line not to cross.** The CTC and the UART are
advanced from instruction boundaries, `T-states * 8 / SpeedMultiplier` clocks at
a time. For the CTC that equals continuous ticking, because its channel FSM has
no timers of its own. For the UART it holds because a bit at 115200 baud is 243
clocks, longer than any instruction, and a register access is played out clock
by clock inside its instruction. It is not safe to extend the same trick to a
source that depends on a sub-instruction position. Do not approximate those: an
unfaithful interrupt source is worse than none, because a developer would trust it.

---

### 4. [correctness] zxnDMA: nothing outstanding except the interrupt logic

Not implementable, and not to be re-attempted: **the Z80 DMA's interrupt and
match logic**. The FPGA does not have it. The entity has no interrupt output
and no IEI/IEO pins (`dma.vhd:29-61`); R3's interrupt-enable, stop-on-match and
mask/match registers are declared and commented out (`dma.vhd:87-90`,
`:582-583`, `:802-813`); R4's interrupt-control, pulse-control and vector
registers and the three states that would read them are commented out too
(`dma.vhd:94-96`, `:835-857`); and the five WR6 interrupt commands
`$AF/$AB/$A3/$B7/$B3` decode into empty branches (`dma.vhd:679-686`, `:722`).
The daisy chain is inert on the machine side as well: `bus_busreq_n_i` is tied
high and `cpu_bao_n` left open, "no dma controller on the expansion bus at this
time" (`zxnext.vhd:1787`, `:1791`, `:1822`). Modelling it would mean inventing
hardware.

The `dma_delay_i` pin is modelled and driven from the IM2 chain and the NMI
arbiter; see item 2.

### 5. [product] Next game compatibility

`docs/compatibility.md` now holds **266 title rows: 11 Works, 20 Works
(caveat), 59 Boots (responds), 149 Boots, 1 Parses cleanly, 12 Known issue, 14
Untested.** It was 36 rows with 13 Untested before automated screening, and 158
before the itch.io catalogue was screened on 2026-11-24.

**Eight of the eleven Known issue rows are settled as bad dumps, on a third
emulator's evidence.** MAME's `specpls3`, driven from our own vendored ROMs
(CRCs `9bc85686` / `db551783`, matching its expected set exactly), **refuses to
mount four of them**: "floppy tracks=45, drive tracks=42", where a real +3 drive
has 40. Three more it mounts and fails on identically to us, ending on the same
vertical stripe pattern. Add the two already checked against two references (Bonanza Bros, 3D Grand
Prix) and **every Known issue row is now evidenced by a third emulator**.

**California Games came off the list entirely: it loads, and it was waiting for
a keypress.** Two references could not corroborate it — ZEsarUX never leaves its
own ROM menu on that image, and MAME's automated ENTER never registered — so
comparison was a dead end and disassembly settled it instead. The guest sits at
`$7670` inside `EI / HALT / RET`, called from
`7720 CALL $766B / 7723 CALL $76CC / 7726 JP NC,$7720`, and `$76CC` scans nine
bytes at `$5B0C` for a non-zero entry, returning carry set with a key code.
That is a keyboard poll: the loop reads "wait until a key is pressed". Tapping
SPACE moves the PC off `$7670` at once.

The lesson to keep: **when no reference will corroborate a title, disassemble
the loop rather than keep hunting for a reference.** Two emulators refusing to
start an image says nothing about ours. The sequence worth automating is:
sample the PC, dump the stack, disassemble the callers, press a key and report
whether it moved.

Tracing it also turned up a genuine datasheet violation on the way: READ A
TRACK was not setting ND when the ID it is given is absent from the track, now
fixed with the datasheet's wording behind it. It did **not** change this title,
and is recorded as a correctness fix rather than a compatibility one.

Both directions of that were corrections rather than fixes, on the same day.
Nine rows came *up* off Known issue: they were working titles downgraded on a
tape-block count that did not mean what it was taken to mean. Nine went *down*
after a differential sweep of the whole +3 disk class — eight of them scored
**Boots** on 18432 px in 2 colours, which is the uniform stripe pattern of
uninitialised video memory rather than any title screen. Five unrelated games
measured it to the pixel, which is the tell.

Screening (`TestScreenLocalTitles`, pkg/testharness) loads a title headlessly,
runs it, and measures the display window with the border cropped. A **Boots**
verdict means the guest's own code ran and drew its title or menu screen; it
does **not** mean the title was played, because no input is sent. That is the
remaining gap.

- [x] ~~Resolve the 13 Untested entries~~ — 8 resolved. Six rows still read
  Untested and each records why: no copy to hand (Jet Set Willy, The Hobbit,
  Baggers in Space, Lemmings +3), or no launchable program in the title's own
  directory (Pogie, THEH — assets plus a 48K-sized `.snx`). Where Time Stood
  Still +3, listed here as the sixth until 2026-08-14, is now a Known issue row
  instead: it was screened, and both machines are blank on that image.
- [x] ~~Drive input~~ — `Harness.ProbeInput` sends keys to a still screen and
  reports a material change, against a no-key control so self-animation is not
  credited to the keypress. 78 titles answer input.
- [x] ~~Bonanza Bros divergence~~ — closed, nothing to fix. Two independent
  reference emulators were checked: one blanks the screen after selecting
  Loader exactly as we do, the other never leaves the +3 menu. We match a
  reference precisely, so the earlier note that "we blank where the reference
  stays on the menu" was wrong — that reference is the outlier. The image is
  very likely not bootable. Control for the comparison: Captain Planet
  measures 27098 lit pixels in both that emulator and ours.
- [x] ~~Confirm the result-ID update at EOT~~ — settled from the published
  datasheet, and the current behaviour is right. The Result Phase Table's
  "C+1, R=01" row is qualified by its own preamble: it describes the *host*
  terminating a transfer, and "the termination must be normal". The +3 wires
  no Terminal Count, so neither holds, and ST1.EN is defined as "tried to
  access a sector beyond the final sector of the track. Will be set if TC is
  not issued after Read or Write". Leaving the ID at R+1 names the sector the
  controller tried and could not reach, which is the same statement EN makes.
  Pinned by TestDSResultIDAfterEOTIsNotTheHostTerminationCase so it is not
  re-litigated.
- [x] ~~Nine tape titles load only part of their tape~~ — **settled
  2026-08-14: none of them is a fault, and there was never a tenth.** Each
  was screened, its screen looked at, and the block count taken from
  `Harness.TapeBlocksDecoded` rather than from a counter that measures
  something else.

  RoboCop and Target Renegade decode **every block on their tape** — the old
  figures were trap fires, which cannot see a loader that decodes edges itself.
  Lemmings, Gauntlet, Turrican, Double Dragon, Last Ninja 2 and Myth are
  multiloads sitting on their own title screen or menu with the rest of the
  tape still to come: Lemmings shows "PRESS SPACE TO BEGIN" after 2 blocks of
  125, and the rest are levels.

  The Way of the Tiger reaches its main menu and matches a reference on the
  same frame, but **no block figure is quoted for it**. Its menu polls the
  keyboard hard enough to clear the loader read-rate threshold, and that is
  precisely the case where the counter credits a guest with every block the
  tape rolls past. An earlier revision of this item said "all 18 of 18",
  which was the polling being counted as loading.

  R-Type was briefly written up here as a genuine failure on the strength of
  a screenshot reading ERROR IN LOADING. It is not one. Both we and a
  reference emulator settle on **"REWIND SIDE 2 THEN PRESS ANY KEY"** at
  3724 lit pixels each, 0.1% apart and both still. The error screen came
  after the screening's own probe keys pressed on at that prompt.

  Two lessons worth not relearning. **A block count is not a load figure
  unless it is the decoded one** — the trap counter undercounts and the
  player's cursor overcounts, and quoting either put seven wrong rows in
  `docs/compatibility.md`. **Look at the screen**: every conclusion here
  turned on reading the text, and every wrong one before it turned on a
  pixel total.

- [~] **Verify what the keypress did.** Partly automated, and no longer purely
  manual. A response proves a title is waiting rather than hung; it does not
  prove the title is playable. Rather than hand-write an expectation per
  title, a differential driver runs zx_go and a reference emulator through the
  same load-and-keypress sequence and compares the resulting 6912-byte display
  file. **Six +3 disk titles verified so far**, two of them byte-identical.

  Both sides are now paced in **guest** T-states rather than one stepping
  frames while the other free-ran, so the old "cannot be synchronised" limit
  is gone; the run prints the residual skew per title. Adidas Tie-Break is
  the one open case, where the reference sticks at 1447 lit pixels regardless
  of how long it is given while a second reference loads the title fully, as
  we do.

  **The tape class is now covered.** Across its 18 rows the block counts agree
  with the reference on 15, and every pair was read by eye: each is the same
  correct sequence, differing only in where the sample landed. Getting there
  needed three fixes to the tool, each of it measuring the wrong thing — it
  compared our trap fires against the reference's loader entries, its motion
  guard sampled over 0.29 s and could not see a page swap, and its quiet window
  mistook a loader handover for the end of a load.

  **The method's real limit, and it is not fixable by tuning: an attract cycle
  puts the two machines on different phases of the same correct sequence.**
  RoboCop's title against its control menu, Target Renegade's title against its
  high-score table, Gauntlet III's credits one page apart, Operation Wolf's
  credits against its title art. The proof that this is phase and not
  divergence is that it moves: Renegade and Turrican came back byte-identical
  on one run and 6.4% and 14.0% apart on the next, with nothing changed but the
  quiet window. **So a byte-identical verdict on a cycling title is a
  coincidence of sampling, not a property to quote.** The longer motion window
  voids most of these as ANIMATED rather than calling them divergences, and the
  reliable move is to read the PNGs `-keep` writes.

  **Phase-tolerant matching is built, and it now lives in `pkg/screendiff`.**
  Each side samples `CycleSamples = 12` screens `CycleStepT` apart after the
  compared one, spanning 36 s, and `BestCrossMatch` asks whether either
  machine's screen appears anywhere in the other's sequence. A hit within
  `PhaseMatchPct = 0.5` reports `PHASE` instead of `DIVERGES`.

  It sits in a tracked package rather than beside the driver for one reason:
  the driver is not part of a clone, so tests written there are invisible to CI
  by construction, and the verdict taxonomy is mostly refusal. A guard that can
  never fire looks exactly like a guard that never needed to fire. The driver
  still produces the screens; the package decides what they mean, and
  `go test ./...` now covers it.

  **A review on 2026-08-16 found four ways the rescue could fire wrongly, all
  now fixed and pinned.** The cause was shared: `BestCrossMatch` searched raw
  screens with none of the guards protecting the pointwise comparison. A flat
  screen anywhere in either 13-screen sequence cross-matched perfectly; so did
  a failed capture, because `Diff` scores a zero-length overlap as 0%. The
  rescue also outranked `INERT`, reporting agreement about a probe key neither
  machine answered, and reached up into the `match (minor)` and `PARTIAL`
  bands, relabelling a pair 0.6% apart as `PHASE` at 0.0%.

  The ordering is now: `RESET`, `LOADING`, `CUSTOM`, `SPLIT`, `BLANK` and
  `INERT` all outrank the rescue; the rescue outranks `ANIMATED`, because an
  attract cycle is moving by definition and requiring stillness would void
  every case the verdict exists for; and it fires only inside the divergence
  band, so it can never replace a verdict that already reports agreement.

  **Not yet validated end to end**, which needs a reference-emulator run.
  `-keep` now writes the two screens a `PHASE` verdict was actually decided on,
  which that run will need: the percentage says how far apart two screens are
  and never what either one shows.

  Two counts still disagree for a structural reason rather than a fault: ours
  is blocks the guest read, the reference's is entries into the ROM loader, and
  a title's own loader never appears in the second. R-Type reads 10 where the
  reference logs 9 and both settle on the same screen to 0.1%; The Way of the
  Tiger reads all 18 where the reference logs 9. The run voids both, which is
  conservative and right, but it is the guard admitting the two quantities are
  not comparable rather than finding anything.

  The +3 disk rows were re-run after the motion window changed, since that path
  shares it: every percentage is unchanged or slightly better than recorded
  (Action Force 2 4.2%, Captain Planet 1.3% from 1.4%, Chase H.Q. II 0.6% from
  2.0%, Barbarian II and Capitan Sevilla still 0.0%). No regression. It did
  surface that two of those rows claimed more than they had: Barbarian II and
  Capitan Sevilla report INERT, meaning SPACE moved *neither* machine, so their
  matching screens said nothing about input. Both menus take number keys. The
  rows now say screen-verified rather than input-verified.

  **The 128K snapshot class is done, 2026-11-24.** `refdiff` now loads `.z80`
  and `.sna` on both sides, the reference held in cpu-step mode so the snapshot
  starts both machines at the same instant. Of the 27 rows, 11 are
  byte-identical with both screens still, two are the same attract sequence at
  different phases, 11 void as still animating, one is inert and one blank on
  both. The one difference, Saboteur II at 7.6%, is a 48K snapshot run on the
  128K: the reference runs it on a 48K ROM, and the panel it draws is read from
  ROM, where the 128K's ROM 1 differs. On the 48K both are byte-identical.
- [x] ~~A +3 disk loader for the harness~~ — `Harness.InsertPlus3Disk` plus
  `.dsk`/`.edsk` screening (v1.8.4). Screening the disk class immediately
  surfaced three real loader bugs, all fixed; see the CHANGELOG.
- [x] ~~Copy-protection track layouts~~ — done. The image declares its own
  track length and the guest only ever reads by sector ID, so a track is now
  sized to what the image describes rather than to a nominal capacity. Of a
  250-image sample, 1 still fails to parse, and that one is a truncated dump.
- [x] ~~Investigate Warhawk~~ — not a fault. It calls NextZXOS at runtime, so
  bank injection cannot host it; through the genuine NEXLOAD path it launches
  and renders (`TestNexloadOSGamesIfPresent`, cmd/zx_go). The screening
  harness had recorded a working title as broken, which is now impossible:
  a blank frame from bank injection classifies as *inconclusive*, never a
  fault.

**The Next half now exists.** `TestNexloadSDGames` (cmd/zx_go) drives every
`.nex` on the SD card through the genuine NextZXOS NEXLOAD path — the only one
that can host a title calling the OS at runtime. **All 12 launch and render**,
re-confirmed at v1.9.0 on 2026-08-15.

The maintainer's download staging area holds two different things, and they are
easy to confuse. Four of its titles are already installed on the SD card and
already counted in the figures above, so finding them there is not evidence of
unscreened work.

**The itch.io catalogue is screened, 2026-11-24.** Its 108 Next titles were
fetched through itch.io's normal free-download flow, paid titles left alone,
unpacked into a `Catalogue` folder of the SD tree (gitignored) and run through
the genuine paths on a card built from that tree: `.nex` through NEXLOAD,
NextBASIC through the Command Line, sharded six ways (`NEX_SD_GAMES_SUBDIR`,
`NEX_SD_REPORT_ONLY`, `NEX_SD_SHARD`). The card has to be built from the tree
for this (`ZX_GO_NEXT_SD_IMG` pointed at a missing file), because the default
card is `roms/next/sd.img`, which knows nothing of new folders.

- **99 launch and render** after the fixes below. Every screen was read by eye. That corrected six
  pixel-count verdicts: four sparse but genuine screens scored blank, and two
  "renders" were the NextZXOS welcome page, reached because the harness ran a
  separately downloaded patch `.bas` outside the game folder it belongs in, where
  its loads fail and its `ON ERROR` resets the machine. Run from their folders
  both titles render.
- **The screening harness had four gaps, all fixed:** the typist had no `_`, `+`,
  `(` or `)`, and a deep path in one `.cd` overran the two rows of the command
  line the OS's copy can be confirmed against, so it now changes directory one
  component at a time. The `_` gap also reached the GUI's File > Open macro.
- [x] ~~**Celeste crashes, both builds.**~~ Fixed 2026-11-24. NR$1E/$1F counted
  lines from the frame interrupt; the FPGA counts from the first paper line plus
  NR$64, so they read 248 at the interrupt. Celeste syncs a DMA to the raster
  with them and ran it 248 lines late. Every build now renders.
- [x] ~~**Formats the screening does not drive yet.**~~ `TestOtherSDFormats` now
  drives tapes (`.tapein`, `LOAD "t:"`, `LOAD ""`), snapshots (`SPECTRUM
  "file"`) and extensionless NEX or +3DOS BASIC files. 16 of the 20 render.
  Snapshots needed two hardware fixes: no divMMC automap, and no divMMC in the
  memory mux, while the Multiface is paged; and $EFF7 bit 3 acts only on a
  paging write.
- [x] ~~**Funky Monkey Kid**~~ traced 2026-11-24, not an emulator fault. Its
  first act is an esxDOS call (RST $08), and NextZXOS 2.10a loads every 48K
  snapshot with NR$B8 = $00 (ROM 2 `NEXTREG $B8,$00` at $0A85, kept by the
  Multiface restore), with or without the loader's Printer support option.
  Accepted as final 2026-11-25: a faithful emulator reproduces it, so it stays
  recorded as a known issue with that evidence.
- [x] ~~**+3 CP/M disk images**~~: mystery-city-fortuneteller's Next build is
  its `.z5`, which the Browser's ZXZVM command runs; it answers a key.

**Every Next game on the SD card is now accounted for**: every title directory
holding a launchable program runs — 12 `.nex` through NEXLOAD, 5 NextBASIC
programs through the Command Line, and NEXTipede from tape. Pogie and THEH
hold only assets and a 48K-sized `.snx`, which cannot represent a Next game's
banked state, so there is nothing to launch.

TX-1696's own entry records why it needed its assets at the card root: it
opens `C:/common/...` by absolute path. That is unrelated to the working
directory and is not an emulator fault.

That corpus is what the old zxnDMA and Copper items were waiting on. Copper
MOVE timing is now done. The zxnDMA half split in two on inspection:
the interrupt/match logic turned out not to be implementable at all, and the
arbitration work that replaced it uncovered four real timing defects, which are
item 2 below.

### 6. [product] Windows ARM64: the core is proven, the GUI is not

**Run 2026-08-14 against v1.8.23 on Windows 11 Pro ARM64 (Build 28000).**
Two of the three checks pass outright; the third could not be reached.

**The emulator core is proven on ARM64.** A headless run
(`--headless --frames 500 --save-screen`) matched a linux-amd64 reference on
every deterministic value: final PC 5631, 3 972 119 instructions, 419
interrupt fires, and a byte-identical screen PNG (SHA-256
`e0a590c3…a108a04`). The binary also loads and reports its version cleanly, so
the llvm-mingw packaging is sound and the toolchain question is closed.

**Read that result with one caveat.** The guest was QEMU TCG on an x86 host,
not a Snapdragon. TCG executes real AArch64 semantics, so the arm64 compiler
output genuinely ran, and the headless path is single-threaded, so its
determinism holds in full. What TCG does **not** reproduce is ARM's weak
memory model, so a data race between the emulation goroutine and the GUI
would be invisible there and could still appear on real hardware.

**Step 3 never produced a window**, because that guest has no GPU (ramfb
framebuffer only). So there is no picture to judge, correct or otherwise, and
the resize check was never reached. **The `experimental` marker stays.**

**The durable finding is a Fyne build constraint, verified in the module
cache** (see "Do not re-derive" below): a Windows ARM64 Fyne binary always
requests OpenGL ES 2.0 over WGL and cannot be built any other way.

**The GUI half is now a toolkit bug, not ours, and is parked.** It is filed at
[fyne-io/fyne#6483](https://github.com/fyne-io/fyne/issues/6483) with a fix at
[#6484](https://github.com/fyne-io/fyne/pull/6484), and the full write-up lives
in `KNOWN_ISSUES.md`. **Do not carry a local patch for it.** A `replace` onto a
forked toolkit, for a platform we cannot test, is the kind of workaround this
project rejects, and the fix must be a fallback rather than an unconditional
hint — a physical Snapdragon may expose the WGL extension, and forcing EGL
would break that case.

Worth knowing if it goes quiet: it is the Windows instance of
[#4782](https://github.com/fyne-io/fyne/issues/4782), open since April 2024,
where a Fyne contributor reached the same diagnosis in one line and the thread
then became an argument about whether devcontainers are in scope. Ours is
argued from a shipping consumer platform plus a third-party report
([netbirdio/netbird#4691](https://github.com/netbirdio/netbird/issues/4691))
so it cannot be dismissed the same way. If it stalls anyway, that is a signal
to leave it stalled, not to work around it here.

- [ ] **Launch the binary once on a physical Windows-on-ARM device.** The one
  piece of this that is **not** waiting on Fyne. Both failure reports are from
  virtual GPUs, so if a Qualcomm driver does grant the context then the GUI
  already works and none of the above applies. If a window appears, check the
  picture against the 48K boot screen and resize once. Needs the hardware.
- [⊘] **The process hangs when window creation fails.** Same toolkit, same
  answer: the run loop blocks with no window to service, and the only fix from
  our side is a watchdog, which is a hack. Noted at the end of #6483. Not
  pursuing it separately.
- [x] ~~ANSI escapes printed literally in the Windows console~~ — ours, and
  fixed. `term.IsTerminal` accepts a console handle because GetConsoleMode
  succeeds, but nothing enabled `ENABLE_VIRTUAL_TERMINAL_PROCESSING`, so the
  banner arrived as `<-[38;5;196m`. Colour now depends on the console
  accepting ANSI as well as being a terminal, and falls back to plain text
  (`pkg/zxlog/color.go`). Not ARM-specific: it affected every legacy Windows
  console on any architecture.

### 9. [product] Android and iOS: built, not yet run on a phone

Added 2026-12-10. `cmd/zx_go/mobile.go` (build tags `android || ios || mobile`)
is a touch front end over the unchanged core; `docs/mobile.md` has the build.
What is proven and what is not:

- [x] Package `main` compiles for `ios/arm64` and `android/arm64`, including
  `modernc.org/sqlite`, `golang.org/x/term` and oto v2.4.2.
- [x] `make mobile-android` packages a debug APK; `make mobile-ios-sim`
  packages a simulator app that installs, launches and keeps running.
- [x] Keyboard, latching shifts, joystick, machine switch and reset driven by
  pointer through Fyne's mobile driver (`make mobile-preview`).
- [ ] **Runs on an Android device or emulator.** Needs `adb` or an emulator
  image, which needs the Android SDK licence accepted.
- [ ] **Renders in the iOS simulator.** Black on iOS 26.5 and 27.2; a bare Fyne
  label app is black too, so the simulator's OpenGL ES path, not zx_go.
- [ ] **Signed iOS device build.** No manually managed profile for
  `com.conorarmstrong.zxgo` exists yet.
- [ ] **Speed on a phone.** The Next at 28 MHz is excluded anyway; the classic
  machines have not been timed on ARM phone cores.

### 8. [research] Core 3.03 hardware behaviour is not modelled

The release targets table above is met for the distribution, the OS and the core ID. The hardware under
that ID is still the pre-3.03 model.

**Checked 2026-11-11: no 3.03 VHDL is public.**

- The official [latest-distro page](https://www.specnext.com/latestdistro/) states core 3.03.03 "featuring
  Zero Wait State 28MHz and zxnDimensionalDMA (zxnDDMA aka Blitter)" and says KS1 cores split into HDMI and
  VGA parts from 3.03.00. So the features are real. It links no VHDL.
- The official core repository, `gitlab.com/SpectrumNext/ZX_Spectrum_Next_FPGA` (GPLv3), has `master` at
  3.02.03 (2025-11-06) and a `30205` branch at 3.02.05 (2026-09-25; `g_version` `$32`, `g_sub_version` `$05`
  in `zxnext_top_issue5.vhd`). There is no 3.03 branch or tag, and a search of the 3.02.05 tree finds no
  Blitter or DDMA source.
- `gitlab.com/thesmog358/tbblue` is the distribution repo (binaries such as `TBBLUE.TBU`), not VHDL.
- The MiSTer port is built from core 3.02.

So the newest public VHDL is 3.02.05, and the 3.03 changes are binary-only. The oracle this project uses
cannot cover Zero Wait State 28 MHz, the Blitter or the DDMA.

**Step 1 done, 2026-11-14.** Our reference is 3.02.03 (`master`, commit `b047011`). The remote also holds
`30204` and `30205`; the `28MHz` branch is a 2019 experiment and not the 3.03 feature. Diffing `master`
against `30205` (VHDL only, ignoring Vivado netlists) gives:

| Change | Guest-visible | Status |
|---|---|---|
| NR$0A bit 5 (`sd_swap`) needs bit 2 set in the same write, in config mode (3.02.04, `6395c28`) | yes | **done**, `TestSpec_NR0A_SDSwapNeedsLockBit` |
| Boot ROM shrinks to `$0000-$1FFF`; config memory shows through `$2000-$3FFF` (`zxnext.vhd` `cpu_a(15 downto 13)`) | yes | **done**: the default, loader bundled; `TestBootROMWindow`, `TestBootCore` |
| NR$A0 bit 1 (Pi SPI slave enable) is now live, readable, and sticky across reset | yes, via NR$A0 | **done**, `TestNRA0Bit1SurvivesAResetAndTheRestDoesNot` |
| Six-button Mega Drive pad also reports as three-button (`md6_joystick_connector_x2.vhd`) | yes | not modelled: no Mega Drive pad in zx_go |
| `spi_master` refuses a new transaction while `rd` or `wr` is held (`spi_active`) | SD SPI only | **no change needed**: one transfer per port access, which is what `spi_active` enforces |
| Pi debug SPI slave, Pi CPU and BRAM debug, SRAM port C, TZX hotkeys QWERT, AB core drops DMA, Multiface and divMMC | no, Pi side or other board | out of scope |
| PS/2 hotkeys: expansion bus F11/F12 moved to F5/F6, F12 a second PS/2 reset | no, host keyboard | not applicable |
| `t80n` CPU: debug variant is the production default (`g_option` `$FFF2`); `mcode` and `alu` identical | no | no behaviour change found |

**Rechecked 2026-12-22.** `30205` has moved from `15e206d` (2026-09-25) to `48d6d24` (2026-12-19), still 3.02.05.
The CPU, DMA, Copper, sprite, audio and serial sources are unchanged. No emulator change was needed:

| Change | Why it does not apply |
|---|---|
| NR$11 gains HDMI v3 modes, and bit 7 to write it outside config mode | `g_board_issue >= 2` or the issue 2/3 HDMI build; NR$0F says we are an issue 3 board, and we model its VGA build |
| `/ROMCS` is sampled later, and its replacement ROM comes from SRAM bank 5, not divMMC banks 14/15 | nothing drives the expansion bus `/ROMCS` in zx_go |
| Expansion bus memory cycles are hidden unless the slot holds its standard bank | expansion bus pins only |
| Hotkeys no longer fire more than once per press | host keyboard |
| HDMI windows moved in `zxula_timing.vhd` | HDMI output only; the ULA counters are the same |
| Anti-brick core: 60 Hz default, divMMC and Multiface back, sprites out | not the Next core |

**Boot code.** The 3.02.05 loader is bundled as `tbblue_loader_30205.rom`, with that core's boot ROM window of
$0000-$1FFF (`TestBootROMWindow`, `TestBootCore`). The team published it under GPL3 for emulators on 2026-11-15
(`228cf78`); its source is still not public, which `LICENSES/tbblue_loader-NOTICE.md` says.
`ZX_GO_NEXT_CORE=3.02.03` selects the older core's window and needs its loader installed. The 3.03 features cannot
be modelled: no 3.03 VHDL is public.

Next steps, in order:

1. Nothing left on 3.02.05.
2. Watch the official repo for a 3.03 branch, and `30205` for new commits. Last checked 2026-12-22, at `48d6d24`; `master` is still 3.02.03; no tags.
3. For the 3.03 features, the only evidence today is the register map and behaviour of the shipped
   NextZXOS 2.10a and the Next manual. Do not invent hardware from that. Anything modelled without VHDL
   must be labelled as not VHDL-derived.

`docs/spectrum-next.md` must not claim 3.03 hardware parity.

---

## Catalogued — deliberately not doing

Kept so they are not re-proposed.

- [⊘] **Real Wi-Fi / TCP networking.** A live network stack is out of scope for
  a reference emulator. The UART register block and the serial lines to the
  module are modelled (`pkg/next/uart`); what answers on them is an AT-command
  responder with nothing behind it.
- [⊘] **Interface 1 RS-232 / SinclairNET.** The NET port is decoded
  (`pkg/if1/ula.go:8`); bit-banging an external serial device is out of
  scope, same rationale as the UART. The microdrive, the IF1's primary
  function, is fully modelled.
- [⊘] **NR$0B bit-bang and clock modes.** The register is modelled exactly
  (writable mask `$B1`, reset `$01`) and its UART mode is wired (item 2);
  driving the joystick pins as GPIO for external add-ons is out of scope.
- [⊘] **SAM MIDI, clock and SD/IDE ports** — writes ignored
  (`pkg/sam/io.go`).
- [⊘] **Beta Disk density bit** (status bit 5) — TR-DOS is always MFM
  (`pkg/betadisk/interface.go`).
- [⊘] **A +3 drive's cylinder limit.** A real +3 3" drive has 40 cylinders and
  cannot seek past the head stop; we accept a seek to any cylinder the image
  declares. Four corpus images declare **45**, and MAME refuses to mount them
  for exactly this reason ("floppy tracks=45, drive tracks=42"). Modelling the
  limit would be more faithful, and it is deliberately not done: it would make
  no title work — those four fail on all three emulators either way — while
  risking the images that legitimately use 41 or 42 tracks, since the real
  limit varies by drive. Revisit only if a title is found that depends on a
  seek failing.

---

## Do not re-derive

Solved problems whose answers were expensive to find.

- **TX-1696 was never knife-edge on the DMA.** It polls NR$1E/$1F for the
  raster, and that counter ran on CPU T-states, eight times too fast at 28 MHz,
  until `61f329dfc` (v1.12.4) divided it by the speed multiplier. Any change to
  a DMA block's cost moved the phase of its raster waits, which is why an
  August sweep of the per-block cost from -5 to +10 T-states failed at seven
  scattered values. Bisected on 2026-11-24 with a temporary charge knob: the
  sweep reproduces exactly at `c0078c84d` and `9682141ba`, every delta passes
  from `61f329dfc` on (and +100000 passes today), and putting the fast counter
  back on today's code brings failures back. The bus-trip clocks it held back
  are now charged (`busAcquireCycles`, `busReleaseCycles`, `pkg/next/dma`).
- **The Copper row cache is guarded by a differential test, not by the
  enumeration.** `compositor.LayerRenderReads` lists the registers a layer's
  scanline render reads, per layer, and `TestLayerCacheMatchesUncached*`
  (cmd/zx_go) renders every Copper-reachable register through the cached and
  uncached paths and compares pixels; its mutation twin drops each register in
  turn. Change the layers and the test tells you what to add. Which layers are
  enabled is part of the cache key, so an enable bit alone (NR$69) needs no
  entry.
- **Replay re-runs frame-loop turns, it does not step them.** `ExecuteFrame`
  rebases the T-state counter per frame and the GUI loop renders after each
  frame, so a span the frame loop ran can only be replayed by calling the same
  turn (`timeTravelBuffer.runFrame`). A landing inside a GUI frame is the
  machine as a breakpoint there leaves it, render included; inside a headless
  frame it is the live machine exactly. Order instants by instruction count,
  not T-states: the T-state counter rewinds every frame and `clockBase` is not
  in saved state.

- **Opus Discovery ROM paging** is an **M1 address trap delayed one
  fetch**: in at `$0008`, `$0048`, `$1708`; out at `$1748`. The tell is
  placeholder bytes in the Opus ROM copying the Spectrum's at those
  addresses. Transfers are **NMI-per-byte**, not DMA, and the byte spacing
  is load-bearing. The interface is **memory-mapped, not port-mapped** — do
  not go hunting for a port map. Full record in `pkg/opus/README.md`.
- **"+3 disk copy protection we cannot represent" was never real.** Twelve
  titles were recorded as blocked by it, then five, and both were wrong: the
  cause was inferred from the images carrying unusual track layouts, never
  from evidence that the layout caused the failure. A +3 reference emulator
  loads every one. Four controller bugs were behind them: EDSK `ST1.DE` read
  as an ID-field CRC error when `ST2.DD` attributes it to the data field;
  oversized (N=6) sectors refused instead of streamed across the index hole;
  the sector ID compare ignoring the size code; and end of cylinder reported
  as a normal termination when the +3, asserting no Terminal Count, makes it
  an abnormal one. First three in v1.8.17, the fourth in v1.8.18. A fifth
  candidate, `ST3.RY` machine-wide rather than per-drive, was tried and
  **reverted** — it fixed nothing and its only evidence was an artefact of
  the reference emulator wiring a single drive. **Before blaming a disk
  format, run the image on a reference** — `ZX_GO_FDC_TRACE=1` then shows
  which command is answered wrongly.
- **A Windows ARM64 Fyne binary always asks for OpenGL ES, and cannot be
  built to ask for anything else.** Verified in fyne v2.6.3 in the module
  cache. `internal/painter/gl/gl_es.go` is selected by
  `(gles || arm || arm64) && !android && !ios && !mobile && !darwin && !wasm`,
  and `gl_core.go` carries an explicit `!arm && !arm64`, so **no build tag can select
  desktop GL on arm64**. `internal/driver/glfw/glfw_es.go:8` then asks GLFW
  for `ClientAPI = OpenGLESAPI` at version 2.0. The constraint keys on
  architecture rather than platform, which is right for ARM SBCs and mobile
  and wrong for Windows-on-ARM: there it means requesting a GLES context
  through **WGL**, which needs the display driver to expose
  `WGL_EXT_create_context_es2_profile`. On Windows, GLES normally arrives via
  ANGLE's EGL instead.
  **Ruled out by test: bundling ANGLE next to the executable does not help.**
  With `libEGL.dll` in the same directory the error still named WGL, because
  GLFW never consults EGL unless asked. It needs
  `glfw.WindowHint(glfw.ContextCreationAPI, glfw.EGLContextAPI)`, which
  `glfw_es.go` never sets. Both symbols exist in the binding we already
  depend on (`go-gl/glfw/v3.3`, `window.go:89` and `:132`; also v3.4, which
  Fyne's `develop` uses), so the fix is upstream in Fyne and nothing in zx_go.
  **Filed 2026-08-17**: fyne-io/fyne#6483 and #6484.
  **The fix is NOT "set the hint", which is how this entry once read.** Setting
  `ContextCreationAPI` to EGL unconditionally is a bet that no Windows-on-ARM
  driver exposes `WGL_EXT_create_context_es2_profile`, and a physical
  Snapdragon may well do so; forcing EGL would then break a working device and
  oblige every Fyne app to ship ANGLE. The PR retries through EGL only *after*
  the native attempt has failed, so it cannot regress a driver that works. If
  this ever needs re-deriving, re-derive the fallback, not the one-liner.
- **The bootable SD image is FAT32.** An older FAT16 builder never booted.
- **The 128K BASIC launch bug is closed** (Multiface-3 `$7F3F`/`$1F3F`
  paging readback, Layer 2 `$123B` readback, zero-filled cold RAM). Do not
  re-chase the superseded `$2009` / IM-1 / `$5Dxx` theories.

---

## Key invariants (do not regress)

- **A debugger view of the past that the recording cannot answer is refused,
  not guessed.** Reverse debugging over the M1 ring refuses memory conditions
  and registers a narrow ring never recorded; `replay-back` re-runs the window
  to the present and refuses if the machine it produces differs, byte for byte.
  A breakpoint that silently stops being the one the user wrote, or a machine at
  the right instruction with one byte from another history, is the failure
  these exist to prevent.

- **No hacks.** `zxnext.vhd` + the t80n VHDL are the oracle for every Next
  hardware question. Where behaviour is ambiguous, the VHDL wins over
  folklore and over other emulators.
- **Modelled is not reachable, and coverage must say which.** A tick in
  `docs/spectrum-next.md`, `COMPARISON.md` or `VHDL_CONFORMANCE.md` means
  implemented, pinned against the VHDL **and** exercisable by a guest; NOT WIRED
  means the first two without the third. `pkg/next/reachability_test.go` enforces
  the package-level half and fails in both directions, so a subsystem cannot
  quietly stop being wired and a declared-unreachable one cannot stay on the list
  after it is wired. The rule exists because the zxnDMA bus arbitration was
  published as "modelled" in three documents while nothing drove the pin it
  needs, and review found that rather than the documents.
- **Bootable SD must be FAT32** — either a real card image at
  `roms/next/sd.img`, or the FAT32 image built in memory from
  `roms/next/sd` at runtime. Case-only 8.3 aliases matter: the firmware
  resolves `menu.ini` by short name.
- **`ZX_GO_RTC_FIXED=<RFC3339>` freezes the guest clock**
  (`cmd/zx_go/next.go:841`). Required for deterministic menu-interaction
  tests — a wall-clock RTC makes the menu's clock-tick phase
  nondeterministic.
- **Never write to the real install directory from tests.** Use
  `installtest.RedirectConfig`
  (`pkg/next/install/installtest/installtest.go:30`), which redirects via
  `ZX_GO_NEXT_ROM_DIR` (`pkg/next/install/install.go:40`). A test without
  it once destroyed `roms/next/sd.img` on every run, and was the recurring
  out-of-the-box regression.
- **Test-harness chords** are `--press-key 'caps+space@N'` / `'sym+p@N'`,
  which press every named key together at frame N (`cmd/zx_go/debug.go:674`).
- **Rough real-time GUI boot timings:** splash ~5s, NextZXOS welcome ~10s.
  A large deviation means something regressed.

---

## Progress log

Newest first. Earlier history is in `CHANGELOG.md` and git.

| Date | What landed |
|---|---|
| 2026-12-22 | Next: boots with the bundled core 3.02.05 boot code. The public VHDL was rechecked at `48d6d24`: no emulator change needed (item 8). |
| 2026-12-10 | Beta Disk: TR-DOS finds a mounted disk (the WD1793 index pulse), so real `.trd` images boot, and truncated `.trd` dumps load. Next: DAC ports decode under NR$08 bit 3 and NR$84, NR$82-85 reset values, NR$31 in the raster journal. SAM Coupé row corrected (stereo, symbol keys and GUI disk load were already done). |
| 2026-12-10 | Android and iOS builds: touch keyboard with latching shifts, touch joystick, machine picker, picker loading, pause/reset; APK and simulator app package (item 9). |
| 2026-12-10 | Browser: the classic machines run as WebAssembly in a web page (`make web`, `docs/web.md`): ROMs embedded, canvas video, Web Audio sound, any-layout keyboard, snapshot and tape files from disk with fast tape load. 50 fps in headless Chrome. Next, SAM Coupe, ZX80/81, disks and peripherals are not in the page. |
| 2026-11-25 | Next: NR$03 machine timing (48K, 128K, +3, Pentagon) drives the frame, interrupt, contention, floating bus, Copper, line interrupt and NR$1E/$1F, latched at the frame sync; power-on is +3. The Multiface runs the FPGA state machine and hides the divMMC; snapshots load; Funky Monkey Kid traced to NextZXOS's snapshot loader; the fortuneteller runs on the Z-machine; 3.02.05 boot path is the default when its loader is installed; NR$08 bit 6 latches at hc(8) and gates port contention; $7FFD and the ULA+ ports contend; NR$69/22/C4 reach the Timex register. |
| 2026-11-24 | Debugger: `replay-back` steps back into frames the loop ran, GUI and headless, render included; consecutive checkpoints share unchanged memory (64 Next checkpoints 4.5 MB, was 149 MB) and the default ring is 256. |
| 2026-11-24 | Next: a busy Copper list costs 6.1 ms a frame, was 108 ms (each pixel painted once, layer renders cached per row, guarded by a per-register differential test); the zxnDMA charges each bus trip (START_DMA, WAITING_ACK, FINISH_DMA, and WAITING_ACK per byte after a prescaler wait); RETI raises `reti_decode` on the IM2 chain (GHDL scenario s7); TX-1696's marginality traced to the pre-v1.12.4 raster counter. |
| 2026-11-24 | Compatibility: the 27 snapshot-loaded 128K titles compared against a reference through the same keys; the itch.io catalogue of 108 Next titles fetched (102 free, 5 paid and skipped, 1 with no files) and screened. |
| 2026-11-16 | Debugger: NextReg names and decoded fields everywhere; `im2`, `nmi-state`, `dma`, `uart`, `ctc`, `nr-list`; port masks and read watches; GUI tools split into CPU and Next groups with Interrupts, DMA, UART/CTC, Copper and NextRegs tabs; debugger reads no longer reach the trace hooks. |
| 2026-11-16 | Next: the NMI arbiter (NR$06 enables, first-come latch, `$0066` hold) drives NR$02, the F12/F8 keys and the NMI term of `dma_delay_i`; the CTC, UARTs and ULA interrupts run during a continuous DMA block and can park it mid-block; joystick buttons B and C drive a routed UART; NR$0B resets to `$01`. |
| 2026-11-15 | Next: the CTC and IM2 chain are in save states; NR$CC/CD/CE hold the zxnDMA off the bus through `dma_delay_i` (tested from a Z80 guest); NR$C0 bits 2:1 report the IM mode; a UART can be routed to the joystick port; NR$A0 follows 3.02.05. |
| 2026-11-15 | Next: the UART register block (`serial/uart.vhd`) is modelled and wired: ports `$133B`..`$163B`, both UARTs, the FIFOs, the status and error logic, an ESP8266 on UART 0 over the real serial lines, the four request lines into the IM2 chain, reset, and save states. Replayed against a GHDL golden of 17,334 output changes and 3,325 reads, with the idle skip replayed against the same golden. NR$A8 and NR$A9 are now the ESP GPIO0 pair; the AT stub that sat there is gone. Mutation testing found a per-UART gating error in the Rx FIFO write. |
| 2026-11-14 | Next: a port `$FF` write now sets the ULA interrupt disable (bit 6) and shows in NR$22 and NR$C4. Verified NR$C4's read composition and reset against `zxnext.vhd`. Found that the guest-visible UART (ports `$133B`..`$173B`) is not modelled and that the stub at NR$A8/A9 is on the ESP GPIO0 registers. |
| 2026-11-14 | Next: NR$0A `sd_swap` now needs the bit 2 lock bit (public VHDL 3.02.04). Item 8 step 1 done: 3.02.03 vs 3.02.05 diffed, five guest-visible changes found, one taken. Item 2 rewritten against the code. |
| 2026-11-10 | Next: the CTC (four channels, fixed 28 MHz clock, zero-count chaining) and the IM2 chain are wired to the guest, with NR$C0, C4, C5, C6 and the NR$C8 to CA status registers. 60 Hz video timing via NR$05 bit 2. The RETN hook now fires for `ED 45` only, which fixed a TX-1696 crash. |
| 2026-11-10 | Next: targets System/Next 26.11a and identifies as core 3.03.03 (version registers only; 3.03 hardware is not emulated, see item 8). |
| 2026-09-30 | v1.12.5: border changes painted from their beam position, ULA-port I/O charged once and placed in its cycle, audio read-ahead capped at one pull. |
| 2026-09-28 | v1.12.4: audio no longer drops frames; the ring matches the paced rate. |
| 2026-08-25 | v1.12.3: the IM2 daisy chain is driven from CPU bus events; zxnDMA comment and test fixes. |

## Revision history

| Date | Change | Summary |
|---|---|---|
| 2026-12-22 | minor | Item 8: VHDL rechecked at `48d6d24`, boot code bundled. |
| 2026-12-10 | minor | SAM Coupé row no longer lists stereo audio, GUI disk load and symbol keys as open; they were done. Progress log row added. |
| 2026-12-10 | minor | Item 9 added (Android and iOS builds); Platforms row and open-item count updated. |
| 2026-12-10 | minor | Browser (WebAssembly) build added to the Platforms row and the progress log. |
| 2026-11-24 | major | Items 1, 3 and 7 done and removed, findings moved to "Do not re-derive" and "Key invariants"; item 2 closed and kept as a record; item 5 updated with the 128K snapshot class and the catalogue screening. Summary tables and Upcoming rewritten. |
| 2026-11-16 | minor | Item 2: NMI term and in-block arbitration done; divMMC RETN rule done; left are a frame INT past the frame end inside a block, `o_reti_decode` and UART 1. NR$0B catalogue entry narrowed to the GPIO modes. |
| 2026-11-15 | minor | Item 2 narrowed to the NMI term and in-block arbitration; item 8 rows for NR$A0 and `spi_active` closed. |
| 2026-11-15 | minor | Item 2 rewritten: the UART is wired, `dma_delay_i` and save-state capture of the CTC and chain remain. Catalogued Wi-Fi entry corrected again. |
| 2026-11-14 | minor | Item 2: UART finding (wrong registers, ports not decoded) and the three missing pieces of `dma_delay_i`. Catalogued Wi-Fi entry corrected. |
| 2026-11-14 | minor | Item 2 rewritten to what is actually unwired (UART request lines, `dma_delay_i`). Item 8 step 1 done with a results table. |
| 2026-11-11 | minor | Added the release targets table (26.11a, NextZXOS 2.10a, core 3.03.03 achieved; 3.03 hardware open) and item 8. |
| 2026-11-11 | minor | Roadmap restructured to the stage line, headline numbers, by-machine and by-dimension tables, upcoming list, progress log and revision history. Open-work text unchanged. Item 2 flagged as predating the 2026-11-10 wiring commit. |
