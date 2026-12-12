package layout

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"math/rand/v2"
	"slices"

	"golang.org/x/image/draw"

	"github.com/nothinglefttolearn/nltl-animate/internal/frames"
	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
	"github.com/nothinglefttolearn/nltl-animate/internal/variation"
)

// The patchwork's settings: how many patches, and how uneven they are (a
// percentage, 0 as even as the count allows).
const (
	MinPatches     = 2
	MaxPatches     = 32
	DefaultPatches = 7
	DefaultUneven  = 50
)

// minPatchSide is the narrowest a patch can be, as a fraction of the
// frame's shorter side: even very uneven patchworks have no slivers.
const minPatchSide = 0.08

// ValidatePatchwork checks a patchwork's count and unevenness, naming them
// as n and uneven.
func ValidatePatchwork(n int, uneven float64) error {
	var errs []error
	if n < MinPatches || n > MaxPatches {
		errs = append(errs, fmt.Errorf("n must be between %d and %d, got %d", MinPatches, MaxPatches, n))
	}
	if uneven < 0 || uneven > 100 {
		errs = append(errs, fmt.Errorf("uneven must be between 0 and 100, got %g", uneven))
	}
	return errors.Join(errs...)
}

// Patch is one rectangle of a patchwork, as fractions of the frame (0 to
// 1): its left, top, right and bottom edges. Neighbors share their edges
// exactly, so they meet with neither a gap nor an overlap at any size.
type Patch struct {
	Left, Top, Right, Bottom float64
}

// Rect is p on a w x h frame, its edges rounded to whole pixels.
func (p Patch) Rect(w, h int) image.Rectangle {
	return image.Rect(
		int(math.Round(p.Left*float64(w))), int(math.Round(p.Top*float64(h))),
		int(math.Round(p.Right*float64(w))), int(math.Round(p.Bottom*float64(h))))
}

// Patches cuts a frame of the given aspect (width / height) into n patches,
// row by row from the top left. Each cut splits one piece in two across
// its longer side. uneven (0–100) is how far from the middle cuts may fall
// and how freely small pieces are cut again instead of the largest: 0
// gives patches as even as n allows, 100 a few large ones and several
// small. No patch is narrower than minPatchSide of the frame's shorter
// side. The same arguments always give the same patches.
func Patches(n int, uneven, aspect float64, seed uint64) []Patch {
	type piece struct{ x0, y0, x1, y1 float64 } // the frame is aspect x 1
	u := clamp01(uneven / 100)
	minSide := minPatchSide * math.Min(aspect, 1)
	r := rand.New(rand.NewPCG(seed, 0x7061746368)) //nolint:gosec // visual randomness, not security
	pieces := []piece{{0, 0, aspect, 1}}
	weights := make([]float64, 0, n)
	for len(pieces) < n {
		// Larger pieces are likelier to be cut: at uneven 0 always the
		// largest, at 100 any piece that can be.
		largest := 0.0 // of the pieces wide enough to cut
		for _, p := range pieces {
			if w, h := p.x1-p.x0, p.y1-p.y0; max(w, h) >= 2*minSide {
				largest = max(largest, w*h)
			}
		}
		weights = weights[:0]
		total := 0.0
		for _, p := range pieces {
			w, h := p.x1-p.x0, p.y1-p.y0
			wt := 0.0
			switch {
			case max(w, h) < 2*minSide: // too narrow to cut
			case u == 0:
				if w*h == largest {
					wt = 1
				}
			default:
				wt = math.Pow(w*h/largest, 2*(1-u)/u)
			}
			weights = append(weights, wt)
			total += wt
		}
		if total == 0 {
			break // nothing left to cut (n is never that large)
		}
		pick := r.Float64() * total
		i := 0
		for ; i < len(pieces)-1; i++ {
			if pick < weights[i] {
				break
			}
			pick -= weights[i]
		}
		for weights[i] == 0 { // pick landed on a rounding edge
			i--
		}

		p := pieces[i]
		w, h := p.x1-p.x0, p.y1-p.y0
		long := max(w, h)
		margin := minSide / long
		t := 0.5 + (r.Float64()-0.5)*u*(1-2*margin)
		a, b := p, p
		if w >= h {
			c := p.x0 + t*w
			a.x1, b.x0 = c, c
		} else {
			c := p.y0 + t*h
			a.y1, b.y0 = c, c
		}
		pieces[i] = a
		pieces = append(pieces, b)
	}

	patches := make([]Patch, len(pieces))
	for i, p := range pieces {
		patches[i] = Patch{Left: p.x0 / aspect, Top: p.y0, Right: p.x1 / aspect, Bottom: p.y1}
	}
	slices.SortFunc(patches, func(a, b Patch) int {
		return cmp.Or(cmp.Compare(a.Top, b.Top), cmp.Compare(a.Left, b.Left))
	})
	return patches
}

// PatchworkSheet is img prepared for a w x h patchwork: each patch's
// rectangle of the sheet holds the whole image cover-cropped to that
// patch's shape, at its size. A patch then shows any image by drawing that
// rectangle of the image's sheet, which takes no more memory than the
// image fitted to the frame.
func PatchworkSheet(img image.Image, patches []Patch, w, h int) *image.RGBA {
	// Scale a large original down once, to just cover the frame: no patch
	// needs more, and covering each patch from it is then quick.
	b := img.Bounds()
	if s := max(float64(w)/float64(b.Dx()), float64(h)/float64(b.Dy())); s < 1 {
		small := image.NewRGBA(image.Rect(0, 0,
			max(w, int(math.Ceil(float64(b.Dx())*s))), max(h, int(math.Ceil(float64(b.Dy())*s)))))
		draw.CatmullRom.Scale(small, small.Bounds(), img, b, draw.Src, nil)
		img = small
	}
	sheet := image.NewRGBA(image.Rect(0, 0, w, h))
	for _, p := range patches {
		r := p.Rect(w, h)
		if r.Empty() {
			continue
		}
		covered := frames.Cover(img, r.Dx(), r.Dy())
		draw.Copy(sheet, r.Min, covered, covered.Bounds(), draw.Src, nil)
	}
	return sheet
}

// Patchwork is the frame cut into patches of different sizes (see
// Patches), each showing an image cover-cropped to fill it. The cuts stay
// put. All patches switch together every hold frames: to the same image
// in every patch, in the order of Sequence, or, mixed, to an image of
// each patch's own, dealt as MosaicSequence deals tiles. Every patch moves
// with the motion's breath and shake at its own size, all in sync, and is
// cut off at its edges; with a variation, each patch at each switch is a new
// appearance with its own variation. The pulse and grade go
// over the whole frame (PatchworkFilter). It implements ffmpeg.FrameSource.
type Patchwork struct {
	// Loop makes the patchwork repeat after one step per image (see
	// LoopSequence and MosaicLoopSequence). The appearances then repeat
	// with the clip.
	Loop bool
	// Motion's breath and shake move each patch; BPM is its tempo (0: none,
	// see motion.AssumedBPM).
	Motion motion.Motion
	BPM    int
	// Variation deals every patch its own appearance at every
	// switch.
	Variation variation.Deck

	w, h   int
	sheets []*image.RGBA
	rects  []image.Rectangle
	hold   int
	seed   uint64
	mixed  bool

	steps  [][]int // each step's image for each patch (WriteFrames deals them)
	period int     // appearances in one pass of a loop, 0 if it doesn't
}

// NewPatchwork takes the images' sheets for patches (PatchworkSheet), all
// the output size. mixed gives each patch an image of its own and needs at
// least 2 images.
func NewPatchwork(sheets []*image.RGBA, patches []Patch, hold int, seed uint64, mixed bool) (*Patchwork, error) {
	switch {
	case len(sheets) < 1:
		return nil, errors.New("patchwork needs at least 1 image")
	case mixed && len(sheets) < 2:
		return nil, errors.New("mixed patches need at least 2 images")
	case len(patches) < 1:
		return nil, errors.New("patchwork needs at least 1 patch")
	case hold < 1:
		return nil, errors.New("hold must be at least 1 frame")
	}
	b, err := sameSize("patchwork", sheets)
	if err != nil {
		return nil, err
	}
	p := &Patchwork{w: b.Dx(), h: b.Dy(), sheets: sheets, hold: hold, seed: seed, mixed: mixed}
	for _, patch := range patches {
		p.rects = append(p.rects, patch.Rect(p.w, p.h))
	}
	return p, nil
}

func (p *Patchwork) Size() (int, int) { return p.w, p.h }

// deal works out which image each patch shows at each switch of an n-frame
// clip.
func (p *Patchwork) deal(n int) {
	nPatches := len(p.rects)
	nSteps := max(1, (n+p.hold-1)/p.hold)
	p.steps = p.steps[:0]
	switch {
	case !p.mixed:
		seq := Sequence
		if p.Loop {
			seq = LoopSequence
		}
		for _, img := range seq(len(p.sheets), nSteps, 1, p.seed) {
			p.steps = append(p.steps, slices.Repeat([]int{img}, nPatches))
		}
	case p.Loop:
		p.steps = MosaicLoopSequence(len(p.sheets), nPatches, p.seed)
	default:
		p.steps = MosaicSequence(len(p.sheets), nPatches, nSteps, p.seed)
	}
	p.period = shadePeriod(p.Loop, n, p.hold, nPatches)
}

// RenderFrame draws frame i into dst, which must be w x h. WriteFrames
// deals the images first.
func (p *Patchwork) RenderFrame(dst *image.RGBA, i int) {
	fillRGBA(dst, color.RGBA{A: 255})
	step := i / p.hold
	images := p.steps[step%len(p.steps)]
	for t, r := range p.rects {
		if r.Empty() {
			continue
		}
		// An RGBA's sub-image is always an RGBA.
		src := p.sheets[images[t]].SubImage(r).(*image.RGBA)
		cut := dst.SubImage(r).(*image.RGBA)
		pw, ph := float64(r.Dx()), float64(r.Dy())
		pose := p.Motion.PoseAt(i, r.Dx(), r.Dy(), p.BPM, 0)
		// As Layers places a picture, within the patch.
		left := float64(r.Min.X) + pw/2 - pose.Zoom*(pw/2+pose.X)
		top := float64(r.Min.Y) + ph/2 - pose.Zoom*(ph/2+pose.Y)
		a := p.Variation.At(step*len(p.rects)+t, p.period)
		drawAppearance(cut, src, a, left, top, pw*pose.Zoom, ph*pose.Zoom, 1)
	}
}

// WriteFrames deals the images, then renders frames in parallel and writes
// them in order.
func (p *Patchwork) WriteFrames(w io.Writer, n int) error {
	p.deal(n)
	return writeParallel(w, n, p.w, p.h, p.RenderFrame)
}

// PatchworkFilter is the treatment over the patchwork: the grade with the
// motion's pulse. The breath and shake are already in each patch.
func PatchworkFilter(m motion.Motion, g grade.Grade, bpm int) string {
	return LayersFilter(m, g, bpm)
}
