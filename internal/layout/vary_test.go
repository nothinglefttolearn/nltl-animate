package layout

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/variation"
)

var (
	red    = color.RGBA{R: 200, A: 255}
	green  = color.RGBA{G: 200, A: 255}
	blue   = color.RGBA{B: 200, A: 255}
	yellow = color.RGBA{R: 200, G: 200, A: 255}
)

// quadrants is a w x h image of four colors: red at the top left, green at
// the top right, blue at the bottom left and yellow at the bottom right.
func quadrants(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := [2][2]color.RGBA{{red, green}, {blue, yellow}}[2*y/h][2*x/w]
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// gradient is a w x h image whose every pixel differs, so a flip shows.
func gradient(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{R: uint8(10 * x), G: uint8(10 * y), B: 50, A: 255})
		}
	}
	return img
}

func appearance(flipX, flipY bool, view variation.View, gain float64) variation.Appearance {
	return variation.Appearance{Gain: gain, FlipX: flipX, FlipY: flipY, View: view}
}

func TestVaryFlipsExactly(t *testing.T) {
	src := gradient(7, 5)
	dst := image.NewRGBA(src.Bounds())
	for _, c := range []struct{ x, y bool }{{false, false}, {true, false}, {false, true}, {true, true}} {
		vary(dst, src, appearance(c.x, c.y, variation.Whole, 1))
		for y := range 5 {
			for x := range 7 {
				sx, sy := x, y
				if c.x {
					sx = 6 - x
				}
				if c.y {
					sy = 4 - y
				}
				if got, want := dst.RGBAAt(x, y), src.RGBAAt(sx, sy); got != want {
					t.Fatalf("flip %v: (%d, %d) = %v, want %v", c, x, y, got, want)
				}
			}
		}
	}
	// drawAppearance draws a whole-image flip the same as the exact copy.
	a := appearance(true, true, variation.Whole, 1)
	vary(dst, src, a)
	drawn := image.NewRGBA(src.Bounds())
	drawAppearance(drawn, src, a, 0, 0, 7, 5, 1)
	if !bytes.Equal(dst.Pix, drawn.Pix) {
		t.Error("drawAppearance and vary disagree on a flip")
	}
}

func TestVaryReframes(t *testing.T) {
	src := quadrants(40, 40)
	dst := image.NewRGBA(src.Bounds())
	quarter := variation.View{W: 0.5, H: 0.5} // the top-left (red) quarter
	vary(dst, src, appearance(false, false, quarter, 1))
	for _, p := range []image.Point{{0, 0}, {20, 20}, {37, 37}} {
		if got := dst.RGBAAt(p.X, p.Y); got != red {
			t.Errorf("top-left quarter at %v: %v, want red", p, got)
		}
	}
	// The bottom-right quarter, mirrored and shaded.
	vary(dst, src, appearance(true, false, variation.View{X: 0.5, Y: 0.5, W: 0.5, H: 0.5}, 0.5))
	if got, want := dst.RGBAAt(20, 20), shaded(yellow, 0.5); got != want {
		t.Errorf("bottom-right quarter shaded: %v, want %v", got, want)
	}
	// Half way across the top: the left of the view is red, its right green;
	// mirrored, the other way round.
	across := variation.View{X: 0.25, W: 0.5, H: 0.5}
	vary(dst, src, appearance(false, false, across, 1))
	if l, r := dst.RGBAAt(5, 10), dst.RGBAAt(34, 10); l != red || r != green {
		t.Errorf("across: left %v right %v, want red then green", l, r)
	}
	vary(dst, src, appearance(true, false, across, 1))
	if l, r := dst.RGBAAt(5, 10), dst.RGBAAt(34, 10); l != green || r != red {
		t.Errorf("across mirrored: left %v right %v, want green then red", l, r)
	}
}

// A closer view drawn into a rectangle stays inside it.
func TestDrawAppearanceClipsToItsRectangle(t *testing.T) {
	dst := image.NewRGBA(image.Rect(0, 0, 60, 60))
	a := appearance(false, false, variation.View{X: 0.25, Y: 0.25, W: 0.5, H: 0.5}, 1)
	drawAppearance(dst, quadrants(20, 20), a, 20, 20, 20, 20, 1)
	for _, p := range []image.Point{{10, 10}, {19, 30}, {41, 30}, {30, 50}} {
		if got := dst.RGBAAt(p.X, p.Y); got.A != 0 {
			t.Errorf("outside the rectangle at %v: %v", p, got)
		}
	}
	if got := dst.RGBAAt(22, 22); got != red {
		t.Errorf("view's top left: %v, want red", got)
	}
	if got := dst.RGBAAt(37, 37); got != yellow {
		t.Errorf("view's bottom right: %v, want yellow", got)
	}
}

func flipping(t *testing.T, seed uint64) variation.Deck {
	t.Helper()
	return variation.Variation{Name: "flipping", Flip: 100}.Deck(seed)
}

// A single image with a flip becomes a cycle of flipped copies of it.
func TestCycleFlipsEachAppearance(t *testing.T) {
	src := quadrants(4, 4)
	c, err := NewCycle([]*image.RGBA{src}, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	c.Variation = flipping(t, 5)
	var buf bytes.Buffer
	if err := c.WriteFrames(&buf, 20); err != nil {
		t.Fatal(err)
	}
	dst := image.NewRGBA(src.Bounds())
	for f := range 20 {
		vary(dst, src, c.Variation.At(f/2, 0))
		if !bytes.Equal(frameAt(buf.Bytes(), f, 4, 4).Pix, dst.Pix) {
			t.Fatalf("frame %d is not appearance %d", f, f/2)
		}
		if frameAt(buf.Bytes(), f, 4, 4).RGBAAt(0, 0) == red {
			t.Fatalf("frame %d: with flip 100 every appearance is flipped", f)
		}
	}
}

func TestMosaicFlipsEachTile(t *testing.T) {
	src := quadrants(4, 4)
	m, err := NewSameMosaic([]*image.RGBA{src}, 2, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	m.Variation = flipping(t, 6)
	var buf bytes.Buffer
	if err := m.WriteFrames(&buf, 3); err != nil {
		t.Fatal(err)
	}
	tile := image.NewRGBA(src.Bounds())
	for f := range 3 {
		frame := frameAt(buf.Bytes(), f, 8, 8)
		for tl := range 4 {
			vary(tile, src, m.Variation.At(f*4+tl, 0))
			x0, y0 := (tl%2)*4, (tl/2)*4
			for y := range 4 {
				for x := range 4 {
					if frame.RGBAAt(x0+x, y0+y) != tile.RGBAAt(x, y) {
						t.Fatalf("frame %d tile %d: not appearance %d", f, tl, f*4+tl)
					}
				}
			}
		}
	}
}

func TestTrainVariesEachCar(t *testing.T) {
	o := DefaultTrainOptions()
	o.Copies = 6
	v, _ := variation.Get("scattered")
	o.Variation = v.Deck(4)
	tr, err := NewTrain([]image.Image{quadrants(32, 32)}, 96, 96, o)
	if err != nil {
		t.Fatal(err)
	}
	for f := range 20 {
		for _, c := range tr.copies(float64(f) / 30) {
			if c.look != o.Variation.At(c.car, 0) {
				t.Fatalf("frame %d car %d: %+v, want appearance %d", f, c.car, c.look, c.car)
			}
		}
	}
	plain := o
	plain.Variation = variation.Deck{}
	same, _ := NewTrain([]image.Image{quadrants(32, 32)}, 96, 96, plain)
	a, b := image.NewRGBA(image.Rect(0, 0, 96, 96)), image.NewRGBA(image.Rect(0, 0, 96, 96))
	tr.RenderFrame(a, 10)
	same.RenderFrame(b, 10)
	if bytes.Equal(a.Pix, b.Pix) {
		t.Error("varied cars look the same as plain ones")
	}
}

func TestLayersVaryEachLayer(t *testing.T) {
	o := layersOpts("still")
	o.Variation = flipping(t, 1)
	l, err := NewLayers([]*image.RGBA{quadrants(20, 20)}, o)
	if err != nil {
		t.Fatal(err)
	}
	frame := image.NewRGBA(image.Rect(0, 0, 20, 20))
	l.RenderFrame(frame, 0)
	want := image.NewRGBA(frame.Bounds())
	vary(want, quadrants(20, 20), l.looks[0])
	if !bytes.Equal(frame.Pix, want.Pix) {
		t.Errorf("the layer is not drawn as its appearance %+v", l.looks[0])
	}
}

func TestVaryMono(t *testing.T) {
	src := quadrants(8, 8)
	dst := image.NewRGBA(src.Bounds())
	a := variation.Plain
	a.Mono, a.Gain = true, 1.2
	vary(dst, src, a)
	for y := range 8 {
		for x := range 8 {
			c := dst.RGBAAt(x, y)
			if c.R != c.G || c.G != c.B || c.A != 255 {
				t.Fatalf("(%d,%d) = %v, want grey", x, y, c)
			}
		}
	}
	// Green is brighter than red, and lighter for the shade.
	if g, r := dst.RGBAAt(6, 1).R, dst.RGBAAt(1, 1).R; g <= r {
		t.Errorf("green became %d, red %d", g, r)
	}
	if want := to8(variation.Luma(200, 0, 0) * 1.2); dst.RGBAAt(1, 1).R != want {
		t.Errorf("red became %d, want %d", dst.RGBAAt(1, 1).R, want)
	}
}

// A fold mirrors half of what is seen onto the other half: the picture is
// symmetrical about the middle, the kept half as it was.
func TestVaryFolds(t *testing.T) {
	src := gradient(16, 16)
	dst := image.NewRGBA(src.Bounds())
	for _, c := range []struct {
		fold     variation.Fold
		mirrorOf func(x, y int) (int, int)
		kept     func(x, y int) bool
	}{
		{variation.FoldLeft, func(x, y int) (int, int) { return 15 - x, y }, func(x, _ int) bool { return x < 8 }},
		{variation.FoldRight, func(x, y int) (int, int) { return 15 - x, y }, func(x, _ int) bool { return x >= 8 }},
		{variation.FoldTop, func(x, y int) (int, int) { return x, 15 - y }, func(_, y int) bool { return y < 8 }},
		{variation.FoldBottom, func(x, y int) (int, int) { return x, 15 - y }, func(_, y int) bool { return y >= 8 }},
	} {
		a := variation.Plain
		a.Fold = c.fold
		vary(dst, src, a)
		for y := range 16 {
			for x := range 16 {
				mx, my := c.mirrorOf(x, y)
				if dst.RGBAAt(x, y) != dst.RGBAAt(mx, my) {
					t.Fatalf("fold %d: (%d,%d) %v, its mirror %v", c.fold, x, y, dst.RGBAAt(x, y), dst.RGBAAt(mx, my))
				}
				if c.kept(x, y) && dst.RGBAAt(x, y) != src.RGBAAt(x, y) {
					t.Fatalf("fold %d: kept (%d,%d) changed from %v to %v", c.fold, x, y, src.RGBAAt(x, y), dst.RGBAAt(x, y))
				}
			}
		}
	}
}

// A tilt turns the picture and enlarges it, so no corner shows: every
// pixel stays opaque.
func TestVaryTiltFillsTheFrame(t *testing.T) {
	src := quadrants(40, 40)
	dst := image.NewRGBA(src.Bounds())
	for _, deg := range []float64{-20, -5, 12, 20} {
		a := variation.Plain
		a.Tilt = deg
		vary(dst, src, a)
		for y := range 40 {
			for x := range 40 {
				if c := dst.RGBAAt(x, y); c.A != 255 {
					t.Fatalf("%g°: (%d,%d) = %v, a corner shows", deg, x, y, c)
				}
			}
		}
	}
	// Turned clockwise, the left of the picture rises over the top: just
	// right of the top's middle is red, not green.
	a := variation.Plain
	a.Tilt = 20
	vary(dst, src, a)
	if got := dst.RGBAAt(22, 2); got != red {
		t.Errorf("clockwise: just right of the top middle is %v, want red", got)
	}
}
