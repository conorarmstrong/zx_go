# Browser (WebAssembly) build

The classic Spectrum machines run in a web page with no install: the same
emulator core as the desktop app, compiled to WebAssembly, drawing to a canvas
and playing through Web Audio. Nothing is uploaded; the page is a static site
that runs entirely in the visitor's browser.

## Build and serve

```
make web          # builds bin/web/ (zx_go.wasm, wasm_exec.js, index.html)
make web-serve    # builds, then serves bin/web on http://localhost:8080/
```

`web-serve` uses `python3 -m http.server`. Any static file server works, as long
as it serves `.wasm` as `application/wasm` (the page falls back if it does not)
and, for a public site, compresses it: the module is about 9.4 MB raw and
2.6 MB gzipped.

Override the port with `make web-serve WEB_PORT=9000`.

## What it does

| Feature | Status |
| --- | --- |
| Machines | 48K, 128K, +2, +2A, +3, Pentagon, from the embedded ROMs |
| Video | Full speed, 50 Hz, the ULA's own frame with border |
| Sound | Beeper and AY, through Web Audio (starts on the first click or key) |
| Keyboard | Physical keys for letters and digits, typed character for punctuation, so any layout works |
| Load | `.sna`, `.z80`, `.szx` snapshots run at once; `.tap`, `.tzx` tapes load through the ROM loader |
| Controls | Reset, Pause, machine picker |

Keys follow the desktop app: Left Shift is CAPS SHIFT; Right Shift, Ctrl and Alt
are SYMBOL SHIFT; Backspace is DELETE; the arrows are CAPS SHIFT plus 5 to 8;
Esc and Tab are BREAK. The Meta key is left to the browser.

For a tape, load the file, then type `LOAD ""` and press Enter (on a 128K pick
Tape Loader). The ROM loader is trapped as on the desktop, and while a custom
loader polls the tape the emulator runs 16 frames per display refresh with sound
muted, so a multi-minute load takes under a minute.

## How it is built

`cmd/zx_go_web` is a thin `syscall/js` program (`js && wasm` only). It owns the
frame loop, the canvas and the exported functions on `window.zxgo`; `index.html`
owns the buttons. All logic that can be tested natively is in `pkg/web`: building
a machine from the embedded ROMs, running a frame, DOM key codes to the Spectrum
matrix, and loading snapshots and tapes from bytes. `pkg/web` has no build tag
and has native tests.

The desktop GUI is not used. It depends on a filesystem, a telnet debugger,
SQLite and native dialogs, and Fyne's web target is experimental, so reusing it
would have pulled all of that into the page for a worse result.

## Limitations

- Classic machines only. The Next, SAM Coupe and ZX80/ZX81 are not offered.
- No disk images, microdrives, Multiface or other peripherals, and no debugger.
- No saved settings, state slots or snapshot saving; closing the tab loses the
  session.
- No joystick or gamepad; the arrow keys are the cursor keys.
- Tape loading is real time for loaders that bypass the ROM routine, and turbo
  runs them at about 16 times real speed. A 7 minute tape takes about 40 seconds.
- A tab that is hidden is throttled by the browser, so the emulator slows with it.
- Browsers refuse to play sound before the first click or key press.
- The module embeds every ROM in `pkg/roms/data`, not only those the picker
  offers. Hosting it publicly republishes them; see `LICENSES/`.
