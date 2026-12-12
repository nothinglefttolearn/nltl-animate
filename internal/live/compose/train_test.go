package compose

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/layout"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/scene"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
	"github.com/nothinglefttolearn/nltl-animate/internal/variation"
	"github.com/nothinglefttolearn/nltl-animate/internal/video"
)

// pattern is a w x h image with a gradient and a transparent corner, so
// a wrong placement, flip or blend shows.
func pattern(w, h int, tint uint8) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if x < w/4 && y < h/4 {
				continue // transparent
			}
			img.SetRGBA(x, y, color.RGBA{uint8(255 * x / w), uint8(255 * y / h), tint, 255}) //nolint:gosec // x < w, y < h
		}
	}
	return img
}

// everything is a variation with every dial on, so the tools are compared
// on all of them.
var everything = variation.Variation{Name: "everything", Shade: 15, Flip: 50, Reframe: 60, Tilt: 8, Mono: 30, Fold: 30}

// A train scene drawn by Render looks like nltl-animate's train at the same
// moment, every car varied (with no grade or motion: those are compared
// elsewhere).
func TestTrainLooksLikeNltlAnimate(t *testing.T) {
	const w, h, bpm = 320, 180, 120
	imgs := []*image.RGBA{pattern(120, 80, 40), pattern(60, 90, 200), pattern(100, 100, 120)}
	m := motion.Motion{Name: "still", BreathBeats: 8, PulseBeats: 1}
	v := everything

	opts := layout.DefaultTrainOptions()
	opts.Copies, opts.Fog = 12, 0.5
	sc := set.Scene{Name: "cars", Layout: set.Train, Images: []string{"a", "b", "c"}, Motion: m, FreeMotion: m,
		Variation: v, Grade: grade.Grade{}, Seed: 5, HoldBeats: 4, Train: opts}

	animate := opts
	animate.BPM, animate.Variation, animate.Seed = bpm, v.Deck(sc.Seed), sc.Seed
	var srcs []image.Image
	for _, img := range imgs {
		srcs = append(srcs, img)
		sc.Aspects = append(sc.Aspects, float64(img.Bounds().Dx())/float64(img.Bounds().Dy()))
	}
	train, err := layout.NewTrain(srcs, w, h, animate)
	if err != nil {
		t.Fatal(err)
	}
	a := &assets.Assets{W: w, H: h, Images: [][]*image.RGBA{imgs}, Mips: [][][]*image.RGBA{make([][]*image.RGBA, len(imgs))}}
	for i, img := range imgs {
		a.Mips[0][i] = layout.TrimMips(layout.MipChain(img), train.MaxCarHeight())
	}

	p := scene.NewPlayer(sc)
	want := image.NewRGBA(image.Rect(0, 0, w, h))
	for _, frame := range []int{0, 17, 45, 90} {
		sec := float64(frame) / video.FPS
		if frame == 0 {
			p.Frame(clock.State{}, w, h)
		}
		f := p.Frame(clock.State{Beat: sec * bpm / 60}, w, h)
		got := Render(Draw{Background: color.RGBA{A: 255}, Scenes: []Scene{{Frame: f, Mix: 1}}}, a, nil)
		train.RenderFrame(want, frame)

		var sum float64
		for i := range got.Pix {
			sum += math.Abs(float64(got.Pix[i]) - float64(want.Pix[i]))
		}
		lit := 0
		for i := 0; i < len(want.Pix); i += 4 {
			if want.Pix[i]+want.Pix[i+1] > 20 {
				lit++
			}
		}
		if lit < w*h/10 {
			t.Fatalf("frame %d: only %d pixels show a car: nothing to compare", frame, lit)
		}
		if mean := sum / float64(len(got.Pix)); mean > 1.5 {
			t.Errorf("frame %d: differs from nltl-animate's train by %.2f levels on average", frame, mean)
		}
	}
}

// Grid tiles meet with no gap: a grid of an opaque image leaves no
// background showing.
func TestGridLeavesNoGaps(t *testing.T) {
	const w, h = 320, 180
	still, _ := motion.Get("still")
	for _, n := range []int{3, 7} {
		sc := set.Scene{Name: "tiles", Layout: set.Grid, GridN: n, Tiles: set.Same, Images: []string{"a"},
			Motion: still, FreeMotion: still, Grade: grade.Grade{}, HoldBeats: 4, Seed: 1}
		a := &assets.Assets{W: w, H: h, Images: [][]*image.RGBA{{flatSize(w/n, h/n, color.RGBA{200, 100, 50, 255})}}}
		p := scene.NewPlayer(sc)
		f := p.Frame(clock.State{Beat: 1}, w, h)
		out := Render(Draw{Background: color.RGBA{0, 0, 255, 255}, Scenes: []Scene{{Frame: f, Mix: 1}}}, a, nil)
		for y := range h {
			for x := range w {
				if c := out.RGBAAt(x, y); c.B > 100 {
					t.Fatalf("n=%d: background shows at (%d, %d): %v", n, x, y, c)
				}
			}
		}
	}
}

func flatSize(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return img
}
