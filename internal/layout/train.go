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

	"github.com/nothinglefttolearn/nltl-animate/internal/frames"
	"github.com/nothinglefttolearn/nltl-animate/internal/variation"
	"github.com/nothinglefttolearn/nltl-animate/internal/video"
)

// TrainOptions controls the train fly-by. Zero values are not meaningful;
// start from DefaultTrainOptions.
type TrainOptions struct {
	Copies  int     // copies on the track at once
	Spacing float64 // depth gap between consecutive copies, in copy heights
	Speed   float64 // copies passing the viewer per second (ignored when BPM > 0)
	BPM     int     // when > 0, one copy passes every Beats beats
	Beats   float64
	Offset  float64 // gap between the track and the viewer, in widths of the widest image
	FOV     float64 // horizontal field of view, degrees
	Vanish  float64 // horizontal position of the vanishing point, 0 = left edge, 1 = right edge
	BG      color.RGBA
	Fog     float64 // 0 = none, 1 = the farthest copies fully dissolve into BG

	// LoopFrames, when > 0, makes the train repeat exactly every LoopFrames
	// frames: the speed is nudged so a whole number of image cycles pass in
	// that time. See TrainLoopFrames.
	LoopFrames int

	// Variation deals every car its own appearance for its
	// whole trip.
	Variation variation.Deck

	// Seed picks the order of several images along the train.
	Seed uint64
}

func DefaultTrainOptions() TrainOptions {
	return TrainOptions{
		Copies:  24,
		Spacing: 1.0,
		Speed:   1.5,
		Beats:   1,
		Offset:  0.25,
		FOV:     60,
		Vanish:  0.5,
		BG:      color.RGBA{A: 255},
		Fog:     0.6,
	}
}

func (o TrainOptions) Validate() error {
	var errs []error
	if o.Copies < 1 || o.Copies > 200 {
		errs = append(errs, fmt.Errorf("copies must be between 1 and 200, got %d", o.Copies))
	}
	if o.Spacing <= 0 {
		errs = append(errs, fmt.Errorf("spacing must be > 0, got %g", o.Spacing))
	}
	if o.BPM > 0 && o.Beats <= 0 {
		errs = append(errs, fmt.Errorf("beats must be > 0, got %g", o.Beats))
	}
	if o.BPM <= 0 && o.Speed <= 0 {
		errs = append(errs, fmt.Errorf("speed must be > 0, got %g", o.Speed))
	}
	if o.Offset < 0.01 {
		// At 0 the copies' inner edge sits on the line of sight and never
		// leaves the screen.
		errs = append(errs, fmt.Errorf("offset must be >= 0.01, got %g", o.Offset))
	}
	if o.FOV < 10 || o.FOV > 150 {
		errs = append(errs, fmt.Errorf("fov must be between 10 and 150 degrees, got %g", o.FOV))
	}
	if o.Vanish < 0.1 || o.Vanish > 1 {
		errs = append(errs, fmt.Errorf("vanish must be between 0.1 and 1, got %g", o.Vanish))
	}
	if o.Fog < 0 || o.Fog > 1 {
		errs = append(errs, fmt.Errorf("fog must be between 0 and 1, got %g", o.Fog))
	}
	if o.LoopFrames < 0 {
		errs = append(errs, fmt.Errorf("loop frames must be >= 0, got %d", o.LoopFrames))
	}
	return errors.Join(errs...)
}

// PassesPerSecond is how many copies pass the viewer each second.
func (o TrainOptions) PassesPerSecond() float64 {
	if o.BPM > 0 {
		return float64(o.BPM) / 60 / o.Beats
	}
	return o.Speed
}

// TrainLoopFrames is the length of a seamless loop of a train of nImages:
// the time for nImages copies to pass (the cars then show the same images in
// the same places again), repeated until it lasts at least minFrames, and
// rounded to whole frames. Pass it as LoopFrames.
func TrainLoopFrames(o TrainOptions, nImages, minFrames int) int {
	perSecond := o.PassesPerSecond()
	cycleFrames := float64(nImages) * video.FPS / perSecond
	cycles := max(1, math.Ceil(float64(minFrames)/cycleFrames-1e-9))
	return max(1, int(math.Round(cycles*cycleFrames)))
}

// fadeInFraction is the far share of the track over which copies fade in,
// so they never pop into existence.
const fadeInFraction = 0.15

// Train renders copies of one or more images on a straight track to the
// viewer's left, traveling toward and past the camera. With several images,
// the cars go through them in passes, each image once per pass in a new
// random order (see imageFor), so a different image passes on every step and
// images made in batches don't line up with their look-alikes. It implements
// ffmpeg.FrameSource. Where the cars are is its TrainTrack's; Train adds the
// images and the time.
type Train struct {
	*TrainTrack
	imgs []trainImage

	velocity float64 // world units per second
}

// TrainTrack is a train without its images: where every car is and which
// image it shows, for a given distance traveled. nltl-animate's Train moves
// it by time; nltl-live moves it by beats.
//
// World space: pinhole camera at the origin looking down +z, x right, y down.
// Each copy is a camera-facing billboard 1 unit tall and as wide as its
// image's aspect ratio. All copies share the inner (right) edge x = innerX,
// so images of different shapes still line up along the track.
type TrainTrack struct {
	w, h    int
	opts    TrainOptions
	aspects []float64 // each image's width / height

	aspect float64 // widest image's width / height; sets the track offset
	focal  float64 // pixels per world unit at z = 1
	cx     float64 // screen x of the vanishing point (lens shift)
	innerX float64 // x of every copy's inner (right) edge
	near   float64 // depth at which a copy wraps to the back
	length float64 // track length in depth: Copies * Spacing

	shadePeriod int // cars per loop, so the appearances repeat with it; 0 = no loop
	passes      int // image passes per loop, so the orders repeat with it; 0 = no loop
}

// NewTrainTrack lays out a track for images of the given aspect ratios
// (width / height) on a w x h frame. opts.LoopFrames and the speed are not
// its concern: the caller says how far the train has traveled.
func NewTrainTrack(aspects []float64, w, h int, opts TrainOptions) (*TrainTrack, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	if len(aspects) == 0 {
		return nil, errors.New("train: no images")
	}
	t := &TrainTrack{w: w, h: h, opts: opts, aspects: aspects}
	for _, a := range aspects {
		t.aspect = max(t.aspect, a)
	}
	t.focal = float64(w) / 2 / math.Tan(opts.FOV*math.Pi/360)
	t.cx = opts.Vanish * float64(w)
	gap := opts.Offset * t.aspect
	t.innerX = -gap

	// A copy's inner (right) edge is at x = -gap. It is off the left of the
	// screen once cx - focal*gap/z < 0, i.e. z < focal*gap/cx. Wrap a
	// little closer than that so nothing visible ever pops.
	t.near = 0.9 * t.focal * gap / t.cx
	t.length = float64(opts.Copies) * opts.Spacing
	return t, nil
}

// Traveled is how far the train has gone after passed cars went by: the
// distance to give Cars.
func (t *TrainTrack) Traveled(passed float64) float64 {
	return passed * t.opts.Spacing
}

// TrainCar is one car as it shows on the frame: which image, its
// appearance, the rectangle it fills (a's view of the image fills it; the
// rest is cut off at its edges) and how opaque it is, fog included.
type TrainCar struct {
	Image                    int
	Look                     variation.Appearance
	Left, Top, Width, Height float64
	Alpha                    float64
}

// Cars is every car that shows after the train has traveled the given
// distance (see Traveled), far to near (draw order).
func (t *TrainTrack) Cars(traveled float64) []TrainCar {
	var cars []TrainCar
	for _, c := range t.copiesAt(traveled) {
		if c.alpha <= 0 {
			continue
		}
		left, top, width, height := t.screenRect(c.z, t.aspects[c.img])
		if left+width < 0 || left > float64(t.w) || height < 0.5 {
			continue
		}
		cars = append(cars, TrainCar{Image: c.img, Look: c.look, Left: left, Top: top, Width: width, Height: height, Alpha: c.alpha})
	}
	return cars
}

// trainImage is one image on the train, ready to draw.
type trainImage struct {
	mips   []*image.RGBA // mips[0] is the largest kept level; each next is half size
	aspect float64       // width / height
}

// NewTrain builds a train from one or more images. Copies show the images
// in a random order picked by opts.Seed, every image once per pass.
func NewTrain(imgs []image.Image, w, h int, opts TrainOptions) (*Train, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	if len(imgs) == 0 {
		return nil, errors.New("train: no images")
	}

	srcs := make([]*image.RGBA, len(imgs))
	aspects := make([]float64, len(imgs))
	for i, img := range imgs {
		src := frames.ToRGBA(img)
		if src.Bounds().Dx() < 1 || src.Bounds().Dy() < 1 {
			return nil, fmt.Errorf("train: image %d is empty", i+1)
		}
		srcs[i] = src
		aspects[i] = float64(src.Bounds().Dx()) / float64(src.Bounds().Dy())
	}
	track, err := NewTrainTrack(aspects, w, h, opts)
	if err != nil {
		return nil, err
	}
	t := &Train{TrainTrack: track, imgs: make([]trainImage, len(imgs))}

	// No copy is ever drawn taller than it is at the near plane, so mip
	// levels above that size would never be sampled. Dropping them keeps
	// many large images from piling up in memory.
	maxHeight := t.focal / t.near
	for i, src := range srcs {
		t.imgs[i].mips = TrimMips(MipChain(src), maxHeight)
		t.imgs[i].aspect = aspects[i]
	}

	perSecond := opts.PassesPerSecond()
	if opts.LoopFrames > 0 {
		// Round to a whole number of image cycles in the loop, so frame
		// LoopFrames is identical to frame 0.
		loopSec := float64(opts.LoopFrames) / video.FPS
		n := float64(len(imgs))
		cycles := max(1, math.Round(loopSec*perSecond/n))
		perSecond = cycles * n / loopSec
		t.passes = int(cycles)
		t.shadePeriod = t.passes * len(imgs)
	}
	t.velocity = perSecond * opts.Spacing
	return t, nil
}

// MaxCarHeight is the tallest a car is ever drawn, in pixels: at the near
// plane. Mip levels taller than that are never sampled (see TrimMips).
func (t *TrainTrack) MaxCarHeight() float64 { return t.focal / t.near }

// TrimMips drops the levels of chain (see MipChain) that nothing as tall as
// maxHeight or less would sample, keeping at least one.
func TrimMips(chain []*image.RGBA, maxHeight float64) []*image.RGBA {
	for len(chain) > 1 && float64(chain[1].Bounds().Dy()) >= maxHeight {
		chain = chain[1:]
	}
	return chain
}

func (t *TrainTrack) Size() (int, int) { return t.w, t.h }

// copyState is one copy's depth, opacity, image and appearance at a moment
// in time.
type copyState struct {
	z, alpha float64
	car      int                  // which car of the endless train this copy is right now
	img      int                  // index into Train.imgs
	look     variation.Appearance // its appearance of the variation
}

// copies returns every copy at time sec, sorted far to near (draw order).
func (t *Train) copies(sec float64) []copyState {
	return t.copiesAt(sec * t.velocity)
}

// copiesAt returns every copy once the train has traveled the given
// distance, sorted far to near (draw order).
func (t *TrainTrack) copiesAt(traveled float64) []copyState {
	cs := make([]copyState, t.opts.Copies)
	for k := range cs {
		// d is the distance from the wrap point; it shrinks as time passes.
		// wraps counts how often this copy has gone round (negative, since
		// d decreases), which identifies the car on an endless train.
		p := float64(k)*t.opts.Spacing - traveled
		wraps := math.Floor(p / t.length)
		d := p - wraps*t.length
		if d >= t.length { // floating-point edge
			d -= t.length
			wraps++
		}
		// Car n of the endless train; consecutive cars have consecutive n,
		// so the image order runs on unbroken across the wrap.
		n := k - int(wraps)*t.opts.Copies
		frac := d / t.length // 0 = nearest, 1 = farthest
		alpha := (1 - t.opts.Fog*frac) * clamp01((1-frac)/fadeInFraction)
		cs[k] = copyState{
			z: t.near + d, alpha: alpha, car: n,
			img: t.imageFor(n), look: t.opts.Variation.At(n, t.shadePeriod),
		}
	}
	slices.SortFunc(cs, func(a, b copyState) int { return cmp.Compare(b.z, a.z) }) // far first
	return cs
}

// imageFor returns the image shown by car n (any integer) of the endless
// train. The cars go through the images in passes of len(imgs) cars: each
// pass shows every image once, in its own random order, and no image is on
// two cars in a row, not even where one pass meets the next. In a loop the
// passes repeat with it. The same seed always gives the same order.
func (t *TrainTrack) imageFor(n int) int {
	nImages := len(t.aspects)
	pass, pos := floorDiv(n, nImages), posMod(n, nImages)
	order := t.passOrder(pass)
	// A pass can start with the image that ended the pass before; swap its
	// first two cars. That never changes a pass's last car (with 3+ images),
	// so checking against the unswapped order before is enough.
	if nImages > 2 && pos <= 1 {
		if before := t.passOrder(pass - 1); order[0] == before[nImages-1] {
			order[0], order[1] = order[1], order[0]
		}
	}
	return order[pos]
}

// passOrder is the shuffled image order of one pass, before imageFor's
// repair at its start.
func (t *TrainTrack) passOrder(pass int) []int {
	if len(t.aspects) <= 2 {
		pass = 0 // two images can only alternate: keep one order
	} else if t.passes > 0 {
		pass = posMod(pass, t.passes)
	}
	r := rand.New(rand.NewPCG(t.opts.Seed, uint64(int64(pass))^0x747261696e)) //nolint:gosec // visual randomness, not security
	return r.Perm(len(t.aspects))
}

// screenRect projects a copy of the given aspect ratio at depth z to pixel
// coordinates.
func (t *TrainTrack) screenRect(z, aspect float64) (left, top, width, height float64) {
	s := t.focal / z
	width, height = aspect*s, s
	left = t.cx + (t.innerX-aspect)*s
	top = float64(t.h)/2 - height/2
	return left, top, width, height
}

// RenderFrame draws frame i into dst, which must be w x h.
func (t *Train) RenderFrame(dst *image.RGBA, i int) {
	fillRGBA(dst, t.opts.BG)
	sec := float64(i) / video.FPS
	for _, c := range t.Cars(sec * t.velocity) {
		// The mip for the whole image, which a reframe or tilt shows larger.
		mip := MipFor(t.imgs[c.Image].mips, c.Height*c.Look.Magnification(c.Width, c.Height))
		drawAppearance(dst, mip, c.Look, c.Left, c.Top, c.Width, c.Height, c.Alpha)
	}
}

// MipFor picks the smallest level of mips (largest first) at least height
// tall, so bilinear sampling never minifies by more than 2x (which would
// shimmer).
func MipFor(mips []*image.RGBA, height float64) *image.RGBA {
	for i := len(mips) - 1; i > 0; i-- {
		if float64(mips[i].Bounds().Dy()) >= height {
			return mips[i]
		}
	}
	return mips[0]
}

// WriteFrames renders frames in parallel and writes them in order.
func (t *Train) WriteFrames(w io.Writer, n int) error {
	return writeParallel(w, n, t.w, t.h, t.RenderFrame)
}

// MipChain returns src followed by successive 2x box-filtered halvings,
// down to about 16 px tall.
func MipChain(src *image.RGBA) []*image.RGBA {
	chain := []*image.RGBA{src}
	for cur := src; cur.Bounds().Dx() >= 2 && cur.Bounds().Dy() >= 32; {
		cur = halve(cur)
		chain = append(chain, cur)
	}
	return chain
}

func halve(src *image.RGBA) *image.RGBA {
	w, h := src.Bounds().Dx()/2, src.Bounds().Dy()/2
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			o00 := src.PixOffset(2*x, 2*y)
			o01 := o00 + src.Stride
			d := dst.PixOffset(x, y)
			for c := range 4 {
				sum := int(src.Pix[o00+c]) + int(src.Pix[o00+4+c]) + int(src.Pix[o01+c]) + int(src.Pix[o01+4+c])
				dst.Pix[d+c] = uint8((sum + 2) / 4) //nolint:gosec // average of four uint8
			}
		}
	}
	return dst
}

// drawBilinear composites src, scaled to the sub-pixel rectangle
// (left, top, width, height), over dst with an extra opacity and a brightness
// gain (the shade; noShade for none). Both images are premultiplied
// RGBA. Samples outside src are transparent, which anti-aliases the copy's
// edges.
func drawBilinear(dst, src *image.RGBA, left, top, width, height, opacity float64, shade float32) {
	a := variation.Plain
	a.Gain = float64(shade)
	drawAppearance(dst, src, a, left, top, width, height, opacity)
}

// DrawPlaced composites src over dst within the pixels bounds (and dst's
// bounds): the whole of src goes where p puts it, in black and white if
// mono, with its brightness times gain and at an extra opacity
// (premultiplied RGBA). Bilinear: keep it drawn no smaller than half of src
// (see MipFor). Past src's edges is transparent, which anti-aliases them,
// unless clampEdges repeats its edge pixels: for an image cut off at bounds
// that should fill them.
func DrawPlaced(dst *image.RGBA, bounds image.Rectangle, src *image.RGBA, p variation.Placement,
	gain float64, mono bool, opacity float64, clampEdges bool) {
	drawPlaced(dst, bounds.Intersect(dst.Bounds()), src, p, gain, mono, opacity, clampEdges)
}

// drawAppearance is drawBilinear for one appearance of src: a's view of it,
// flipped, tilted and folded as a says, with a's shade and mono, fills the
// rectangle; the rest of src is cut off at the rectangle's edges.
func drawAppearance(dst, src *image.RGBA, a variation.Appearance, left, top, width, height, opacity float64) {
	db := dst.Bounds()
	x0 := max(db.Min.X, int(math.Floor(left)))
	x1 := min(db.Max.X, int(math.Ceil(left+width)))
	y0 := max(db.Min.Y, int(math.Floor(top)))
	y1 := min(db.Max.Y, int(math.Ceil(top+height)))
	if x0 >= x1 || y0 >= y1 {
		return
	}
	// A closer or turned view cut out of src has no transparent edge to
	// blend into: its edge pixels are the image's own, so clamp to them
	// instead.
	clamp := a.View != variation.Whole || a.Tilt != 0
	for _, p := range a.Pieces(variation.Rect{Left: left, Top: top, Width: width, Height: height}) {
		// A fold's halves meet at a rounded pixel, so they neither overlap
		// nor leave a gap; the rectangle's own edges stay as above.
		b := image.Rect(x0, y0, x1, y1)
		if c := p.Clip; c.Left > left {
			b.Min.X = max(b.Min.X, int(math.Round(c.Left)))
		}
		if c := p.Clip; c.Left+c.Width < left+width {
			b.Max.X = min(b.Max.X, int(math.Round(c.Left+c.Width)))
		}
		if c := p.Clip; c.Top > top {
			b.Min.Y = max(b.Min.Y, int(math.Round(c.Top)))
		}
		if c := p.Clip; c.Top+c.Height < top+height {
			b.Max.Y = min(b.Max.Y, int(math.Round(c.Top+c.Height)))
		}
		drawPlaced(dst, b, src, p.Placement, a.Gain, a.Mono, opacity, clamp)
	}
}

// drawPlaced draws the whole of src where p puts it, within the pixels b
// (inside dst), in black and white if mono, with its brightness times gain.
func drawPlaced(dst *image.RGBA, b image.Rectangle, src *image.RGBA, p variation.Placement, gain float64, mono bool, opacity float64, clampEdges bool) {
	x0, x1, y0, y1 := b.Min.X, b.Max.X, b.Min.Y, b.Max.Y
	if x0 >= x1 || y0 >= y1 {
		return
	}
	db := dst.Bounds()
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()

	left, top := p.Left, p.Top
	sx := float64(sw) / p.Width
	sy := float64(sh) / p.Height
	op := float32(opacity)
	opC := op * float32(gain)
	// A turn samples src along a slant: each pixel's center is turned back
	// about the pivot first.
	turned := p.Turn != 0
	sin, cos := math.Sincos(-p.Turn)

	texel := func(x, y int) (r, g, b, a float32) {
		if clampEdges {
			x, y = min(max(x, 0), sw-1), min(max(y, 0), sh-1)
		}
		if x < 0 || y < 0 || x >= sw || y >= sh {
			return 0, 0, 0, 0
		}
		o := y*src.Stride + x*4
		p := src.Pix[o : o+4 : o+4]
		return float32(p[0]), float32(p[1]), float32(p[2]), float32(p[3])
	}

	for y := y0; y < y1; y++ {
		py := float64(y) + 0.5
		row := y*dst.Stride - db.Min.Y*dst.Stride
		for x := x0; x < x1; x++ {
			px, qy := float64(x)+0.5, py
			if turned {
				dx, dy := px-p.PivotX, qy-p.PivotY
				px, qy = p.PivotX+dx*cos-dy*sin, p.PivotY+dx*sin+dy*cos
			}
			v := (qy-top)*sy - 0.5
			if p.FlipY {
				v = float64(sh) - 1 - v
			}
			ty := int(math.Floor(v))
			fy := float32(v - float64(ty))
			u := (px-left)*sx - 0.5
			if p.FlipX {
				u = float64(sw) - 1 - u
			}
			tx := int(math.Floor(u))
			fx := float32(u - float64(tx))

			r00, g00, b00, a00 := texel(tx, ty)
			r10, g10, b10, a10 := texel(tx+1, ty)
			r01, g01, b01, a01 := texel(tx, ty+1)
			r11, g11, b11, a11 := texel(tx+1, ty+1)
			w00, w10 := (1-fx)*(1-fy), fx*(1-fy)
			w01, w11 := (1-fx)*fy, fx*fy

			a := (a00*w00 + a10*w10 + a01*w01 + a11*w11) * op
			if a <= 0 {
				continue
			}
			// A lightened channel can pass its alpha; to8 clamps it.
			r := (r00*w00 + r10*w10 + r01*w01 + r11*w11) * opC
			g := (g00*w00 + g10*w10 + g01*w01 + g11*w11) * opC
			b := (b00*w00 + b10*w10 + b01*w01 + b11*w11) * opC
			if mono {
				r = variation.Luma(r, g, b)
				g, b = r, r
			}

			// Premultiplied "over": dst = src + dst*(1-srcAlpha).
			k := 1 - a/255
			o := row + (x-db.Min.X)*4
			d := dst.Pix[o : o+4 : o+4]
			d[0] = to8(r + float32(d[0])*k)
			d[1] = to8(g + float32(d[1])*k)
			d[2] = to8(b + float32(d[2])*k)
			d[3] = to8(a + float32(d[3])*k)
		}
	}
}

func fillRGBA(dst *image.RGBA, c color.RGBA) {
	px := [4]uint8{c.R, c.G, c.B, c.A}
	for i := 0; i < len(dst.Pix); i += 4 {
		copy(dst.Pix[i:i+4], px[:])
	}
}

// to8 rounds and clamps a channel value to uint8.
func to8(v float32) uint8 {
	return uint8(min(255, max(0, v+0.5)))
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

// posMod is a mod b in [0, b).
func posMod(a, b int) int { return ((a % b) + b) % b }

// floorDiv is a / b rounded down (toward minus infinity), for b > 0.
func floorDiv(a, b int) int { return (a - posMod(a, b)) / b }
