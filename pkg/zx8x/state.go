package zx8x

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"image"
)

// Complete state capture of the machine's own video and clock state, for
// rewind and replay. CPU, memory and keyboard capture themselves. Without this
// a restore leaves baseT ahead of the T-state counter, the line clock
// underflows and RunFrame never returns.

// machineState is the wire form. Every Machine field that changes while the
// machine runs is here; the rest is wiring.
type machineState struct {
	BeamX, BeamY int
	Started      bool
	VSync, NMIOn bool
	BaseT        uint64
	Line         int
	FrameEnd     uint64
	PrevR        byte
	Pix          []bool // picture being drawn
	Front        []byte // last presented frame; empty if none yet
}

// StateID identifies the machine in a captured machine state.
func (m *Machine) StateID() string { return "zx8x" }

// SaveState captures the video and clock state.
func (m *Machine) SaveState() []byte {
	s := machineState{
		BeamX: m.beamX, BeamY: m.beamY, Started: m.started,
		VSync: m.vsync, NMIOn: m.nmiOn,
		BaseT: m.baseT, Line: m.line, FrameEnd: m.frameEnd,
		PrevR: m.prevR,
		Pix:   m.Screen.pix,
	}
	if m.front != nil {
		s.Front = m.front.Pix
	}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(s); err != nil {
		panic("zx8x: encode state: " + err.Error()) // fixed-shape values
	}
	return buf.Bytes()
}

// LoadState restores a capture made by SaveState.
func (m *Machine) LoadState(b []byte) error {
	var s machineState
	if err := gob.NewDecoder(bytes.NewReader(b)).Decode(&s); err != nil {
		return fmt.Errorf("zx8x: decode state: %w", err)
	}
	if len(s.Pix) != Width*Height || (len(s.Front) != 0 && len(s.Front) != TotalWidth*TotalHeight*4) {
		return fmt.Errorf("zx8x: state has a picture of the wrong size")
	}
	m.beamX, m.beamY, m.started = s.BeamX, s.BeamY, s.Started
	m.vsync, m.nmiOn = s.VSync, s.NMIOn
	m.baseT, m.line, m.frameEnd = s.BaseT, s.Line, s.FrameEnd
	m.prevR = s.PrevR
	copy(m.Screen.pix, s.Pix)
	m.front = nil
	if len(s.Front) != 0 {
		m.front = image.NewRGBA(image.Rect(0, 0, TotalWidth, TotalHeight))
		copy(m.front.Pix, s.Front)
	}
	return nil
}
