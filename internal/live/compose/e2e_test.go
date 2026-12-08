package compose

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/director"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/follow"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
)

func kicks(bpm, lead, seconds float64) []float32 {
	n := int((lead + seconds) * beat.SampleRate)
	out := make([]float32, n)
	for at := lead + 0.1; at < lead+seconds; at += 60 / bpm {
		start := int(at * beat.SampleRate)
		for i := 0; i < beat.SampleRate*3/10 && start+i < n; i++ {
			t := float64(i) / beat.SampleRate
			out[start+i] += float32(0.9 * math.Sin(2*math.Pi*(50*t+60*(1-math.Exp(-t*30))/30)) * math.Exp(-t*12))
		}
	}
	return out
}

// The whole chain play runs, without the window and speakers: audio →
// tracker → clock → director → scenes → frames.
func TestRehearsalEndToEnd(t *testing.T) {
	m, _ := motion.Get("pound")
	g, _ := grade.Get("clean")
	sc := func(name string, layout string) set.Scene {
		return set.Scene{Name: name, Layout: layout, Images: []string{"a", "b"}, Motion: m, FreeMotion: m,
			Grade: g, HoldBeats: 2, Spread: 1, Seed: 3, Bars: 4, CrossfadeBeats: 4, Text: true}
	}
	s := &set.Set{
		Beat: beat.Config{MinBPM: 125, MaxBPM: 145}, Clock: clock.DefaultConfig(),
		PhraseBars: 4, End: set.Loop, Background: color.RGBA{A: 255},
		Scenes: []set.Scene{sc("one", set.Single), sc("two", set.Layers)},
	}
	const w, h = 64, 36 // flat's size
	a := &assets.Assets{W: w, H: h, Images: [][]*image.RGBA{
		{flat(color.RGBA{200, 60, 60, 255}), flat(color.RGBA{60, 200, 60, 255})},
		{flat(color.RGBA{60, 60, 200, 255}), flat(color.RGBA{0, 0, 0, 0})},
	}}

	f, err := follow.New(s.Beat, s.Clock)
	if err != nil {
		t.Fatal(err)
	}
	f.Feed(kicks(132, 3, 40)) // 3 s of silence, then 40 s of kicks
	d := director.New(s)
	p := NewPlayers(s)
	var locked bool
	scenesSeen := map[int]bool{}
	var brightness []float64
	for frame := 0; frame <= 43*60; frame++ {
		st := f.At(float64(frame) / 60)
		now := d.At(st)
		dr := p.Draw(now, st, w, h)
		if st.Mode == clock.Locked {
			locked = true
		}
		scenesSeen[now.Scene] = true
		if frame%20 == 0 && frame > 25*60 {
			img := Render(dr, a, nil)
			c := img.RGBAAt(w/2, h/2)
			brightness = append(brightness, float64(c.R)+float64(c.G)+float64(c.B))
		}
	}
	if !locked || len(scenesSeen) != 2 {
		t.Errorf("locked %v, scenes seen %v", locked, scenesSeen)
	}
	// The pulse (12% every beat) makes the frames vary.
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, b := range brightness {
		lo, hi = min(lo, b), max(hi, b)
	}
	if hi-lo < 30 {
		t.Errorf("frames hardly change: brightness %g–%g", lo, hi)
	}
}
