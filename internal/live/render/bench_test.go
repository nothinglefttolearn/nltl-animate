package render

import (
	"image"
	"image/color"
	"io"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
)

func benchSet(layout string) (*set.Set, *assets.Assets) {
	m, _ := motion.Get("steady")
	g, _ := grade.Get("muted")
	const w, h = 1920, 1080
	sc := set.Scene{Name: "a", Layout: layout, Images: []string{"a", "b"}, Motion: m, FreeMotion: m, Grade: g,
		HoldBeats: 4, Spread: 1, Seed: 1, Bars: 64, GridN: 3, Tiles: set.Same}
	img := func(w, h int) *image.RGBA {
		im := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := range im.Pix {
			im.Pix[i] = uint8(i * 7)
		}
		return im
	}
	s := &set.Set{Beat: beat.Config{MinBPM: 125, MaxBPM: 145}, Clock: clock.DefaultConfig(), PhraseBars: 16, End: set.Loop,
		Background: color.RGBA{A: 255}, Scenes: []set.Scene{sc}}
	iw, ih := w, h
	if layout == set.Grid {
		iw, ih = w/3, h/3
	}
	a := &assets.Assets{W: w, H: h, Images: [][]*image.RGBA{{img(iw, ih), img(iw, ih)}}}
	return s, a
}

func BenchmarkFrame(b *testing.B) {
	for _, l := range []string{set.Single, set.Layers, set.Grid} {
		b.Run(l, func(b *testing.B) {
			s, a := benchSet(l)
			f := New(s, a, Fixed{BPM: 128}, 1)
			for b.Loop() {
				if err := f.WriteFrames(io.Discard, 1); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
