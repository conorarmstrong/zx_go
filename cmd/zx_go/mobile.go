//go:build android || ios || mobile

package main

// Touch front end for the Android and iOS builds (see docs/mobile.md). The
// `mobile` tag builds it for the desktop through Fyne's mobile driver, as a
// preview (make mobile-preview). It drives
// the same emulator core as the desktop build and adds only what a phone
// lacks: an on-screen Spectrum keyboard, a touch joystick, a machine picker,
// loading through the platform file picker, and pause/reset. The desktop
// menus, CLI flags, debuggers and config file are not used here.

import (
	"fmt"
	"image/color"
	"log/slog"
	"os"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/widget"

	"github.com/conorarmstrong/zx_go/pkg/roms"
	"github.com/conorarmstrong/zx_go/pkg/touch"
)

func init() { mobileMain = runMobile }

// mobileModels are the machines the touch front end offers: every one that
// boots from the embedded ROMs and reads the standard 40-key matrix. The Next
// needs the user's licensed ROMs and SD card, and the SAM Coupé has its own
// keyboard matrix, so both stay desktop-only.
var mobileModels = []roms.SpectrumModel{
	roms.Model48K, roms.Model128K, roms.ModelPlus2, roms.ModelPlus2A,
	roms.ModelPlus3, roms.ModelPentagon, roms.ModelZX81, roms.ModelZX80,
}

var mobileJoysticks = []struct {
	name string
	kind JoystickType
}{
	{"Kempston", JoystickKempston},
	{"Cursor", JoystickCursor},
	{"Sinclair 1", JoystickSinclair1},
	{"Sinclair 2", JoystickSinclair2},
}

type mobileApp struct {
	app    fyne.App
	win    fyne.Window
	emu    *emulator
	model  roms.SpectrumModel
	screen *canvas.Image
	keypad *touch.Keypad
	shifts map[touch.Key]*touchButton

	joystick   JoystickType
	userPaused bool // the Pause button, as opposed to backgrounding
	bgPaused   bool // paused because the app went to the background

	machine  *widget.Select
	pauseBtn *widget.Button
}

func runMobile() {
	a := app.NewWithID("com.conorarmstrong.zxgo")
	a.SetIcon(spectrumIcon())
	m := &mobileApp{
		app:      a,
		win:      a.NewWindow("zx_go"),
		joystick: JoystickKempston,
		shifts:   map[touch.Key]*touchButton{},
	}
	m.keypad = touch.NewKeypad(func(k touch.Key, down bool) {
		if m.emu.kbd != nil {
			m.emu.kbd.PressMatrixKey(k.Row, k.Mask, down)
		}
	})
	m.screen = canvas.NewImageFromImage(nil)
	m.screen.ScaleMode = canvas.ImageScalePixels
	m.screen.FillMode = canvas.ImageFillContain
	if err := m.switchTo(roms.Model48K); err != nil {
		slog.Error("failed to create emulator", "err", err)
		os.Exit(1)
	}

	m.win.SetContent(m.content())
	a.Driver().SetDisableScreenBlanking(true)
	a.Lifecycle().SetOnExitedForeground(func() {
		if !m.emu.paused.Load() {
			m.bgPaused = true
			m.emu.paused.Store(true)
		}
		m.releaseInput()
	})
	a.Lifecycle().SetOnEnteredForeground(func() {
		if m.bgPaused && !m.userPaused {
			m.emu.paused.Store(false)
		}
		m.bgPaused = false
	})
	m.win.ShowAndRun()
}

// switchTo replaces the running machine with a freshly booted one. Building a
// new core is the desktop's own path for machine-type changes
// (rebuildEmulatorCore); here it is used for every switch, which keeps the
// front end free of the in-place paging swap and its Next wiring.
func (m *mobileApp) switchTo(model roms.SpectrumModel) error {
	emu, err := newEmulator(model)
	if err != nil {
		return err
	}
	installTapeTrap(emu)
	if old := m.emu; old != nil {
		old.paused.Store(true)
		old.coreMu.Lock() // let an in-flight frame finish
		old.cleanup()
		old.coreMu.Unlock()
		m.keypad.ReleaseAll()
	}
	m.emu, m.model = emu, model
	m.applyJoystick()
	m.screen.Image = emu.renderFrame()
	m.screen.Refresh()
	emu.run(m.app, m.screen)
	if !m.userPaused {
		emu.paused.Store(false)
	}
	if m.machine != nil {
		m.machine.SetSelected(roms.GetModelName(model))
	}
	return nil
}

func (m *mobileApp) applyJoystick() {
	m.emu.joystickType = m.joystick
	if m.emu.ula != nil {
		m.emu.ula.KempstonEnabled = m.joystick == JoystickKempston
	}
}

func (m *mobileApp) releaseInput() {
	m.keypad.ReleaseAll()
	m.emu.releaseAllInput()
	m.refreshShifts()
}

func (m *mobileApp) refreshShifts() {
	for k, b := range m.shifts {
		b.setLit(m.keypad.Latched(k))
	}
}

func (m *mobileApp) content() fyne.CanvasObject {
	names := make([]string, len(mobileModels))
	for i, md := range mobileModels {
		names[i] = roms.GetModelName(md)
	}
	m.machine = widget.NewSelect(names, func(name string) {
		for _, md := range mobileModels {
			if roms.GetModelName(md) == name && md != m.model {
				if err := m.switchTo(md); err != nil {
					dialog.ShowError(err, m.win)
				}
			}
		}
	})
	m.machine.SetSelected(roms.GetModelName(m.model))

	joyNames := make([]string, len(mobileJoysticks))
	for i, j := range mobileJoysticks {
		joyNames[i] = j.name
	}
	joy := widget.NewSelect(joyNames, func(name string) {
		for _, j := range mobileJoysticks {
			if j.name == name {
				m.emu.releaseAllInput()
				m.joystick = j.kind
				m.applyJoystick()
			}
		}
	})
	joy.SetSelected(mobileJoysticks[0].name)

	m.pauseBtn = widget.NewButton("Pause", func() {
		m.userPaused = !m.userPaused
		m.emu.paused.Store(m.userPaused)
		if m.userPaused {
			m.pauseBtn.SetText("Resume")
		} else {
			m.pauseBtn.SetText("Pause")
		}
	})
	reset := widget.NewButton("Reset", func() {
		m.releaseInput()
		m.emu.reboot()
	})
	load := widget.NewButton("Load", m.pickFile)

	keyboard := m.keyboardPanel()
	pad := m.joystickPanel()
	pad.Hide()
	var toggle *widget.Button
	toggle = widget.NewButton("Joystick", func() {
		m.releaseInput()
		if keyboard.Visible() {
			keyboard.Hide()
			pad.Show()
			toggle.SetText("Keyboard")
		} else {
			pad.Hide()
			keyboard.Show()
			toggle.SetText("Joystick")
		}
	})

	controls := container.NewVBox(
		container.NewGridWithColumns(2, m.machine, joy),
		container.NewGridWithColumns(4, load, m.pauseBtn, reset, toggle),
		container.NewStack(keyboard, pad),
	)
	screen := container.NewStack(canvas.NewRectangle(color.Black), m.screen)
	return container.NewBorder(nil, controls, nil, nil, screen)
}

func (m *mobileApp) keyboardPanel() fyne.CanvasObject {
	rows := container.NewVBox()
	for _, row := range touch.SpectrumLayout {
		keys := container.NewGridWithColumns(len(row))
		for _, k := range row {
			k := k
			b := newTouchButton(k.Label, 40, func() {
				m.keypad.Down(k)
				m.refreshShifts()
			}, func() {
				m.keypad.Up(k)
				m.refreshShifts()
			})
			if k.Label == "CAPS" || k.Label == "SYM" {
				m.shifts[k] = b
			}
			keys.Add(b)
		}
		rows.Add(keys)
	}
	return rows
}

func (m *mobileApp) joystickPanel() fyne.CanvasObject {
	labels := [3][3]string{{"UL", "UP", "UR"}, {"LEFT", "", "RIGHT"}, {"DL", "DOWN", "DR"}}
	grid := container.NewGridWithColumns(3)
	for row := 0; row < 3; row++ {
		for col := 0; col < 3; col++ {
			dirs := touch.PadCell(col, row)
			grid.Add(newTouchButton(labels[row][col], 56, func() {
				for _, d := range dirs {
					m.emu.dispatchJoystick(d, true)
				}
			}, func() {
				for _, d := range dirs {
					m.emu.dispatchJoystick(d, false)
				}
			}))
		}
	}
	fire := newTouchButton("FIRE", 168, func() {
		m.emu.dispatchJoystick(touch.DirFire, true)
	}, func() {
		m.emu.dispatchJoystick(touch.DirFire, false)
	})
	return container.NewGridWithColumns(2, grid, fire)
}

// pickFile opens the platform picker and loads the chosen file, switching
// machine first if the file needs another one (a ZX81 program, a 128K
// snapshot on a 48K, and so on).
func (m *mobileApp) pickFile() {
	dialog.ShowFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil || r == nil {
			if err != nil {
				fyne.Do(func() { dialog.ShowError(err, m.win) })
			}
			return
		}
		name := r.URI().Name()
		path, err := touch.StageFile(os.TempDir(), name, r)
		_ = r.Close()
		var f *mobileFile
		if err == nil {
			f, err = readMobileFile(path)
		}
		fyne.Do(func() {
			if err == nil {
				if need := f.model(m.model); need != m.model {
					err = m.switchTo(need)
				}
			}
			if err == nil {
				err = f.apply(m.emu)
			}
			if err != nil {
				dialog.ShowError(fmt.Errorf("%s: %w", name, err), m.win)
				return
			}
			slog.Info("loaded", "kind", f.kind, "name", name, "model", roms.GetModelName(m.model))
		})
	}, m.win)
}

// touchButton is a key that reports finger down and up, so a key or joystick
// direction is held for as long as it is touched. Each finger is tracked
// separately, so keys can be chorded.
type touchButton struct {
	widget.BaseWidget
	bg           *canvas.Rectangle
	text         *canvas.Text
	onDown, onUp func()
	down         bool
}

func newTouchButton(label string, height float32, onDown, onUp func()) *touchButton {
	b := &touchButton{
		bg:     canvas.NewRectangle(color.NRGBA{R: 0x30, G: 0x30, B: 0x38, A: 0xff}),
		text:   canvas.NewText(label, color.White),
		onDown: onDown,
		onUp:   onUp,
	}
	b.bg.CornerRadius = 4
	b.bg.SetMinSize(fyne.NewSize(24, height))
	b.text.TextSize = 11
	b.text.Alignment = fyne.TextAlignCenter
	b.ExtendBaseWidget(b)
	return b
}

func (b *touchButton) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(b.bg, container.NewCenter(b.text)))
}

func (b *touchButton) setLit(on bool) {
	if on {
		b.bg.FillColor = color.NRGBA{R: 0x00, G: 0x80, B: 0xd0, A: 0xff}
	} else {
		b.bg.FillColor = color.NRGBA{R: 0x30, G: 0x30, B: 0x38, A: 0xff}
	}
	b.bg.Refresh()
}

func (b *touchButton) TouchDown(*mobile.TouchEvent) {
	if b.down {
		return
	}
	b.down = true
	b.setLit(true)
	b.onDown()
}

func (b *touchButton) TouchUp(*mobile.TouchEvent) { b.release() }

func (b *touchButton) TouchCancel(*mobile.TouchEvent) { b.release() }

func (b *touchButton) release() {
	if !b.down {
		return
	}
	b.down = false
	b.setLit(false)
	b.onUp()
}
