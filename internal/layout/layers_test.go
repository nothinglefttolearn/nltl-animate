package layout

import (
	"bytes"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
	"github.com/nothinglefttolearn/nltl-animate/internal/variation"
)

func layersOpts(m string) LayersOptions {
	o := DefaultLayersOptions()
	o.Motion, _ = motion.Get(m)
	o.BPM = 120
	return o
}

// halfTransparent is w x h of c on the left half, transparent on the right.
func halfTransparent(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w / 2 {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func TestLayersStackFirstAtTheBottom(t *testing.T) {
	red := solid(40, 40, color.RGBA{R: 255, A: 255})
	blue := halfTransparent(40, 40, color.RGBA{B: 255, A: 255})
	l, err := NewLayers([]*image.RGBA{red, blue}, layersOpts("still"))
	if err != nil {
		t.Fatal(err)
	}
	frame := image.NewRGBA(image.Rect(0, 0, 40, 40))
	l.RenderFrame(frame, 0)
	if got := frame.RGBAAt(5, 20); got != (color.RGBA{B: 255, A: 255}) {
		t.Errorf("left = %v, want the top layer (blue)", got)
	}
	if got := frame.RGBAAt(35, 20); got != (color.RGBA{R: 255, A: 255}) {
		t.Errorf("right = %v, want the bottom layer through the gap (red)", got)
	}
}

func TestLayersBackground(t *testing.T) {
	o := layersOpts("still")
	o.BG = color.RGBA{G: 200, A: 255}
	l, err := NewLayers([]*image.RGBA{halfTransparent(40, 40, color.RGBA{R: 255, A: 255})}, o)
	if err != nil {
		t.Fatal(err)
	}
	frame := image.NewRGBA(image.Rect(0, 0, 40, 40))
	l.RenderFrame(frame, 0)
	if got := frame.RGBAAt(35, 20); got != o.BG {
		t.Errorf("uncovered = %v, want the background %v", got, o.BG)
	}
}

// edgeAt is the x where the left-half image's color ends along row y.
func edgeAt(frame *image.RGBA, y int) int {
	for x := range frame.Bounds().Dx() {
		if frame.RGBAAt(x, y).R < 128 {
			return x
		}
	}
	return frame.Bounds().Dx()
}

func TestLayersMoveOnTheirOwn(t *testing.T) {
	img := halfTransparent(400, 400, color.RGBA{R: 255, A: 255})
	render := func(spread float64, layer, i int) int {
		o := layersOpts("nervous") // strong shake
		o.Spread = spread
		imgs := []*image.RGBA{img, img, img}
		l, err := NewLayers(imgs, o)
		if err != nil {
			t.Fatal(err)
		}
		// Render one layer alone, where the others would sit.
		l.images = []*image.RGBA{img}
		l.phases, l.looks = l.phases[layer:layer+1], l.looks[layer:layer+1]
		frame := image.NewRGBA(image.Rect(0, 0, 400, 400))
		l.RenderFrame(frame, i)
		return edgeAt(frame, 200)
	}
	if a, b := render(1, 0, 10), render(1, 1, 10); a == b {
		t.Errorf("spread layers should sit apart: layer 0 edge %d, layer 1 edge %d", a, b)
	}
	if a, b := render(0, 0, 10), render(0, 2, 10); a != b {
		t.Errorf("with no spread the layers should move together: %d vs %d", a, b)
	}
	if a, b := render(1, 0, 0), render(1, 0, 7); a == b {
		t.Errorf("a layer should move over time: edge %d at both frames", a)
	}
}

func TestLayerPhase(t *testing.T) {
	for _, c := range []struct {
		i, n   int
		spread float64
		want   float64
	}{
		{0, 3, 1, 0}, {1, 3, 1, 1.0 / 3}, {2, 3, 1, 2.0 / 3}, {2, 3, 0, 0}, {1, 2, 0.5, 0.25},
	} {
		if got := LayerPhase(c.i, c.n, c.spread); got != c.want {
			t.Errorf("LayerPhase(%d, %d, %g) = %g, want %g", c.i, c.n, c.spread, got, c.want)
		}
	}
}

func TestLayersShade(t *testing.T) {
	o := layersOpts("steady")
	v, _ := variation.Get("shifting")
	o.Variation = v.Deck(3)
	grey := solid(20, 20, color.RGBA{R: 128, G: 128, B: 128, A: 255})
	l, err := NewLayers([]*image.RGBA{grey, grey}, o)
	if err != nil {
		t.Fatal(err)
	}
	if l.looks[0].Gain == l.looks[1].Gain || l.looks[0].Gain == 1 {
		t.Errorf("every layer should get its own shade: %v", l.looks)
	}
}

func TestLayersErrors(t *testing.T) {
	if _, err := NewLayers(nil, layersOpts("still")); err == nil {
		t.Error("no images should be an error")
	}
	o := layersOpts("still")
	o.Spread = 1.5
	if _, err := NewLayers([]*image.RGBA{solid(4, 4, color.RGBA{A: 255})}, o); err == nil || !strings.Contains(err.Error(), "spread") {
		t.Errorf("spread 1.5: err = %v", err)
	}
	if _, err := NewLayers([]*image.RGBA{solid(4, 4, color.RGBA{}), solid(5, 4, color.RGBA{})}, layersOpts("still")); err == nil {
		t.Error("different sizes should be an error")
	}
}

func TestLayersWriteFrames(t *testing.T) {
	l, err := NewLayers([]*image.RGBA{solid(8, 6, color.RGBA{R: 9, A: 255})}, layersOpts("steady"))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := l.WriteFrames(&buf, 5); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 5*8*6*4 {
		t.Errorf("wrote %d bytes, want %d", buf.Len(), 5*8*6*4)
	}
}

func TestLayersFilterHasNoMovement(t *testing.T) {
	m, _ := motion.Get("steady")
	g, _ := grade.Get("muted")
	f := LayersFilter(m, g, 120)
	if strings.Contains(f, "zoompan") || !strings.Contains(f, "eq=brightness") {
		t.Errorf("layers already move; the filter should only pulse and grade: %s", f)
	}
}
