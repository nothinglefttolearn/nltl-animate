//go:build darwin

package main

import (
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/audioin"
)

func init() {
	listInputs = func() ([]audioin.Device, error) {
		b, err := audioin.CoreAudio()
		if err != nil {
			return nil, err
		}
		return b.Devices()
	}
	listDisplays = func() []display {
		var out []display
		for _, m := range ebiten.AppendMonitors(nil) {
			w, h := m.Size()
			out = append(out, display{Name: m.Name(), W: w, H: h})
		}
		return out
	}
}
