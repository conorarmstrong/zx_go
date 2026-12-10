//go:build js && wasm

// Command zx_go_web is the browser build of zx_go: the same emulator core as
// the desktop app, driven from a web page. Go owns the machine, the frame loop
// and the canvas; index.html owns the buttons and file picker and calls the
// functions registered on window.zxgo. See docs/web.md.
package main

import (
	"log/slog"
	"syscall/js"
	"time"

	"github.com/conorarmstrong/zx_go/pkg/audio"
	"github.com/conorarmstrong/zx_go/pkg/roms"
	"github.com/conorarmstrong/zx_go/pkg/web"
)

// models are the machines the page offers, by the name its picker sends.
var models = map[string]roms.SpectrumModel{
	"48k":      roms.Model48K,
	"128k":     roms.Model128K,
	"plus2":    roms.ModelPlus2,
	"plus2a":   roms.ModelPlus2A,
	"plus3":    roms.ModelPlus3,
	"pentagon": roms.ModelPentagon,
}

// maxCatchUp bounds the frames run to catch up after the tab stalls. Past it
// the missed frames are dropped rather than run back to back.
const maxCatchUp = 3

type app struct {
	m       *web.Machine
	paused  bool
	canvas  js.Value
	ctx     js.Value
	pixels  js.Value // Uint8ClampedArray backing the ImageData
	w, h    int
	last    float64 // performance.now() of the previous animation frame
	owed    float64 // milliseconds of emulated time not yet run
	frames  int
	busyMs  float64 // wall time spent inside RunFrame, for the stats call
	raf     js.Func
	started bool
}

func main() {
	a := &app{}
	doc := js.Global().Get("document")
	a.canvas = doc.Call("getElementById", "screen")
	a.ctx = a.canvas.Call("getContext", "2d")

	// oto registers its "unlock on first user gesture" listeners when the
	// shared audio context is created, so make it now: a click on the start
	// button is then early enough to count. It blocks until that gesture.
	go func() {
		if _, err := audio.New(); err != nil {
			slog.Warn("web: audio unavailable", "err", err)
		}
	}()

	a.raf = js.FuncOf(func(js.Value, []js.Value) any {
		a.tick(js.Global().Get("performance").Call("now").Float())
		js.Global().Call("requestAnimationFrame", a.raf)
		return nil
	})

	api := js.Global().Get("Object").New()
	// start(model) builds the machine and starts the frame loop. The page calls
	// it from a click so the browser lets audio play.
	api.Set("start", js.FuncOf(func(_ js.Value, args []js.Value) any {
		model := args[0].String()
		go a.start(model)
		return nil
	}))
	api.Set("reset", js.FuncOf(func(js.Value, []js.Value) any {
		if a.m != nil {
			a.m.Reset()
		}
		return nil
	}))
	api.Set("setPaused", js.FuncOf(func(_ js.Value, args []js.Value) any {
		a.paused = args[0].Bool()
		a.last = 0 // do not owe the time spent paused
		if a.m != nil {
			a.m.ReleaseAll()
		}
		return nil
	}))
	// loadFile(name, Uint8Array) returns "" or an error message.
	api.Set("loadFile", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if a.m == nil {
			return "start the machine first"
		}
		data := make([]byte, args[1].Get("length").Int())
		js.CopyBytesToGo(data, args[1])
		if err := a.m.LoadFile(args[0].String(), data); err != nil {
			return err.Error()
		}
		return ""
	}))
	// keyDown(code, key) reports whether the Spectrum used the key, so the page
	// knows to stop the browser acting on it too.
	api.Set("keyDown", js.FuncOf(func(_ js.Value, args []js.Value) any {
		return a.m != nil && !a.paused && a.m.KeyDown(args[0].String(), args[1].String())
	}))
	api.Set("keyUp", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if a.m != nil {
			a.m.KeyUp(args[0].String())
		}
		return nil
	}))
	api.Set("releaseAll", js.FuncOf(func(js.Value, []js.Value) any {
		if a.m != nil {
			a.m.ReleaseAll()
		}
		return nil
	}))
	// stats() returns {frames, busyMs}: emulated frames run and the wall time
	// they took, which is how much headroom the host has.
	api.Set("stats", js.FuncOf(func(js.Value, []js.Value) any {
		o := js.Global().Get("Object").New()
		o.Set("frames", a.frames)
		o.Set("busyMs", a.busyMs)
		return o
	}))
	js.Global().Set("zxgo", api)
	js.Global().Call("dispatchEvent", js.Global().Get("Event").New("zxgo-ready"))

	select {} // the page drives everything through the callbacks above
}

// start replaces the running machine with a fresh one of the named model.
// It runs on its own goroutine because building the machine opens the audio
// output, which waits for the browser's go-ahead.
func (a *app) start(name string) {
	model, ok := models[name]
	if !ok {
		model = roms.Model48K
	}
	m, err := web.New(model, true)
	if err != nil {
		slog.Error("web: cannot build machine", "err", err)
		js.Global().Call("alert", "Cannot start the emulator: "+err.Error())
		return
	}
	old := a.m
	a.m = m
	if old != nil {
		old.Close()
	}
	a.last, a.owed = 0, 0
	if !a.started {
		a.started = true
		js.Global().Call("requestAnimationFrame", a.raf)
	}
}

// tick runs the frames due by now (a display refresh is 60 Hz, a Spectrum
// frame about 50) and draws the newest.
func (a *app) tick(now float64) {
	if a.m == nil || a.paused {
		a.last = 0
		return
	}
	if a.last == 0 {
		a.last = now
		return
	}
	period := float64(a.m.FramePeriod()) / float64(time.Millisecond)
	a.owed += now - a.last
	a.last = now
	if a.owed > period*maxCatchUp {
		a.owed = period * maxCatchUp
	}
	for a.owed >= period {
		start := js.Global().Get("performance").Call("now").Float()
		img := a.m.RunFrame()
		a.busyMs += js.Global().Get("performance").Call("now").Float() - start
		a.frames++
		a.owed -= period
		if a.owed < period {
			a.draw(img.Bounds().Dx(), img.Bounds().Dy(), img.Pix)
		}
	}
}

// draw copies one frame's RGBA pixels onto the canvas.
func (a *app) draw(w, h int, pix []byte) {
	if w != a.w || h != a.h {
		a.w, a.h = w, h
		a.canvas.Set("width", w)
		a.canvas.Set("height", h)
		a.pixels = js.Global().Get("Uint8ClampedArray").New(len(pix))
	}
	js.CopyBytesToJS(a.pixels, pix)
	data := js.Global().Get("ImageData").New(a.pixels, w, h)
	a.ctx.Call("putImageData", data, 0, 0)
}
