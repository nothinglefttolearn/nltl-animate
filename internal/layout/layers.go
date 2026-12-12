package layout

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
	"github.com/nothinglefttolearn/nltl-animate/internal/variation"
)

// LayersOptions controls the layers layout. Zero values are not meaningful;
// start from DefaultLayersOptions.
type LayersOptions struct {
	// Spread is how far apart in their cycles the layers' breath and shake
	// are: 0 moves them all together, 1 spreads them evenly through the
	// cycle, so with 3 layers each is a third of a cycle behind the last.
	Spread float64
	// BG shows wherever no layer covers the frame.
	BG color.RGBA

	// Motion's breath and shake move each layer; BPM is its tempo (0: none,
	// see motion.AssumedBPM).
	Motion motion.Motion
	BPM    int
	// Variation deals every layer its own appearance for the
	// whole clip.
	Variation variation.Deck
}

func DefaultLayersOptions() LayersOptions {
	return LayersOptions{Spread: 1, BG: color.RGBA{A: 255}}
}

func (o LayersOptions) Validate() error {
	if o.Spread < 0 || o.Spread > 1 {
		return fmt.Errorf("spread must be between 0 and 1, got %g", o.Spread)
	}
	return nil
}

// Layers stacks its images, each filling the frame, the first at the
// bottom. Every layer gets the motion's breath and shake separately, started
// a different part of the way through their cycles, so the layers drift and
// breathe against each other while all keeping the same beat. Transparent
// areas show the layers below, and BG below them all. It implements
// ffmpeg.FrameSource.
type Layers struct {
	w, h   int
	images []*image.RGBA
	phases []float64
	looks  []variation.Appearance
	opts   LayersOptions
}

// NewLayers takes images that are already the output size (see
// frames.Cover).
func NewLayers(imgs []*image.RGBA, opts LayersOptions) (*Layers, error) {
	if len(imgs) < 1 {
		return nil, errors.New("layers need at least 1 image")
	}
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	b, err := sameSize("layers", imgs)
	if err != nil {
		return nil, err
	}
	l := &Layers{w: b.Dx(), h: b.Dy(), images: imgs, opts: opts}
	for i := range imgs {
		l.phases = append(l.phases, LayerPhase(i, len(imgs), opts.Spread))
		l.looks = append(l.looks, opts.Variation.At(i, 0))
	}
	return l, nil
}

// LayerPhase is how far through the breath and shake cycles layer i of n
// starts: spread evenly over spread of a cycle.
func LayerPhase(i, n int, spread float64) float64 {
	return spread * float64(i) / float64(n)
}

func (l *Layers) Size() (int, int) { return l.w, l.h }

// RenderFrame draws frame i into dst, which must be w x h.
func (l *Layers) RenderFrame(dst *image.RGBA, i int) {
	fillRGBA(dst, l.opts.BG)
	w, h := float64(l.w), float64(l.h)
	for k, img := range l.images {
		p := l.opts.Motion.PoseAt(i, l.w, l.h, l.opts.BPM, l.phases[k])
		// The view centered at (w/2+X, h/2+Y) of the picture, magnified by
		// Zoom, fills the frame: see motion.MoveFilter.
		left := w/2 - p.Zoom*(w/2+p.X)
		top := h/2 - p.Zoom*(h/2+p.Y)
		drawAppearance(dst, img, l.looks[k], left, top, w*p.Zoom, h*p.Zoom, 1)
	}
}

// WriteFrames renders frames in parallel and writes them in order.
func (l *Layers) WriteFrames(w io.Writer, n int) error {
	return writeParallel(w, n, l.w, l.h, l.RenderFrame)
}

// LayersFilter is the treatment over the stacked layers: the grade with the
// motion's pulse. The breath and shake are already in each layer.
func LayersFilter(m motion.Motion, g grade.Grade, bpm int) string {
	return "setsar=1," + g.Filter(m.PulseExpr(bpm))
}
