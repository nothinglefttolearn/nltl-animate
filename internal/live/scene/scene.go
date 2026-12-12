// Package scene works out what nltl-live shows at each moment: from the
// clock's state to where each image goes and how the frame is graded. It
// knows nothing about the GPU; internal/live/screen draws what it says.
package scene

import (
	"math"
	"math/rand/v2"

	"github.com/nothinglefttolearn/nltl-animate/internal/layout"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/look"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
	"github.com/nothinglefttolearn/nltl-animate/internal/variation"
)

// Oscillators keep a motion's cycles going: each advances by the beats that
// pass divided by its own period, so changing a period (a blend to the free
// motion, a new scene) changes only how fast it turns, never where it is.
// See docs/adr/0004-one-clock-locked-and-free.md. The zero value starts
// every cycle at 0.
type Oscillators struct {
	turns motion.Turns
}

// Advance turns each cycle by beats over its period in p.
func (o *Oscillators) Advance(beats float64, p motion.Periods) {
	o.turns.Breath += beats / p.Breath
	o.turns.ShakeX += beats / p.ShakeX
	o.turns.ShakeY += beats / p.ShakeY
	o.turns.Pulse += beats / p.Pulse
}

// Turns is where the cycles are, with every one started phase of the way
// round (as layers offset each other).
func (o Oscillators) Turns(phase float64) motion.Turns {
	t := o.turns
	t.Breath += phase
	t.ShakeX += phase
	t.ShakeY += phase
	t.Pulse += phase
	return t
}

// Blend is the motion weight of the way from a to b: every dial, strengths
// and periods alike, in proportion.
func Blend(a, b motion.Motion, weight float64) motion.Motion {
	mix := func(x, y float64) float64 { return x + (y-x)*weight }
	m := a
	m.Breath = mix(a.Breath, b.Breath)
	m.BreathBeats = mix(a.BreathBeats, b.BreathBeats)
	m.Shake = mix(a.Shake, b.Shake)
	m.Pulse = mix(a.Pulse, b.Pulse)
	m.PulseBeats = mix(a.PulseBeats, b.PulseBeats)
	return m
}

// Scale is m with every strength (breath, shake and pulse) times k:
// intensity. The periods stay as they are. A Player scales each appearance
// of the variation itself (variation.Appearance.Scale).
func Scale(m motion.Motion, k float64) motion.Motion {
	m.Breath *= k
	m.Shake *= k
	m.Pulse *= k
	return m
}

// FreeMotion is the default motion for free time: m without its pulse, as a
// brightness swell with no beat to swell to looks wrong.
func FreeMotion(m motion.Motion) motion.Motion {
	m.Pulse = 0
	return m
}

// Layer is one image drawn in a frame: which of the scene's images, where
// (a reframe draws it larger, a flip mirrored, a tilt turned), how opaque,
// its shade (a gain on its brightness, 1 for none) and whether it is in
// black and white. Clip, if not nil, is the only part of the output it may
// cover: a grid's tile, a train's car, a patch, or half of one of them for
// a fold. Part, if not nil, is the part of the image drawn, as fractions of
// it, its edges rounded to the image's pixels (Patch.Rect): a patch's
// rectangle of its image's sheet (layout.PatchworkSheet). The Quad is then
// where that part goes.
type Layer struct {
	Image int
	Quad  Quad
	Alpha float64
	Gain  float64
	Mono  bool
	Clip  *Rect
	Part  *layout.Patch
}

// Quad is where an image's corners go, in output pixels: its top-left
// corner and size, whether it is mirrored left to right (FlipX) or upside
// down (FlipY) within that rectangle, and then how far it is turned (Turn,
// in radians, clockwise) about (PivotX, PivotY). The whole image (or its
// Layer.Part) goes there, whatever its size: single and layers fit their
// images to the output first, grid to a tile, patchwork each part to its
// patch, and train keeps their shapes.
type Quad struct {
	Left, Top, Width, Height float64
	FlipX, FlipY             bool
	Turn, PivotX, PivotY     float64
}

// Placement is q as variation.Placement, for drawing.
func (q Quad) Placement() variation.Placement {
	return variation.Placement{
		Rect:  variation.Rect{Left: q.Left, Top: q.Top, Width: q.Width, Height: q.Height},
		FlipX: q.FlipX, FlipY: q.FlipY, Turn: q.Turn, PivotX: q.PivotX, PivotY: q.PivotY,
	}
}

func quadOf(p variation.Placement) Quad {
	return Quad{Left: p.Left, Top: p.Top, Width: p.Width, Height: p.Height,
		FlipX: p.FlipX, FlipY: p.FlipY, Turn: p.Turn, PivotX: p.PivotX, PivotY: p.PivotY}
}

// Rect is a rectangle of the output, in pixels.
type Rect struct {
	Left, Top, Width, Height float64
}

// intersect is the part of r inside clip (all of r for a nil clip).
func intersect(r Rect, clip *Rect) Rect {
	if clip == nil {
		return r
	}
	left, top := max(r.Left, clip.Left), max(r.Top, clip.Top)
	right := min(r.Left+r.Width, clip.Left+clip.Width)
	bottom := min(r.Top+r.Height, clip.Top+clip.Height)
	return Rect{Left: left, Top: top, Width: max(0, right-left), Height: max(0, bottom-top)}
}

// Show is appearance a of an image filling q (unflipped and unturned), at
// full opacity: a's view of it, flipped and tilted, covers q, and the rest
// of the image lies outside q. It is one layer, or two for a fold, each
// cut off at its half of q. Each is cut off at clip too, if not nil.
// Images in single and layers fill the output, and q always covers it, so
// nothing outside q is seen; grid, patchwork and train clip it.
func Show(image int, a variation.Appearance, q Quad, clip *Rect) []Layer {
	pieces := a.Pieces(variation.Rect{Left: q.Left, Top: q.Top, Width: q.Width, Height: q.Height})
	layers := make([]Layer, 0, len(pieces))
	for _, pc := range pieces {
		l := Layer{Image: image, Quad: quadOf(pc.Placement), Alpha: 1, Gain: a.Gain, Mono: a.Mono, Clip: clip}
		if len(pieces) > 1 {
			c := intersect(Rect(pc.Clip), clip)
			l.Clip = &c
		}
		layers = append(layers, l)
	}
	return layers
}

// withAlpha sets every layer's opacity to alpha.
func withAlpha(layers []Layer, alpha float64) []Layer {
	for i := range layers {
		layers[i].Alpha = alpha
	}
	return layers
}

// Frame is everything drawn for one moment of one scene, bottom layer
// first.
type Frame struct {
	Layers []Layer
	Look   look.Params
	// Text is where the Set's text goes (an image the output's size, like
	// the scene's images), if it shows: it moves with the breath, with half
	// the shake, so it stays readable.
	Text Quad
}

// Player plays one start of a scene, advancing its oscillators with the
// clock. A scene that comes round again gets a new Player.
type Player struct {
	scene set.Scene
	osc   Oscillators
	deck  variation.Deck
	order *order
	tiles *tiles
	track *layout.TrainTrack
	// patches is a patchwork's cuts, worked out for a patchW x patchH
	// output as the scene's images were (assets.Load).
	patches        []layout.Patch
	patchW, patchH int
	start          float64
	lastBeat       float64
	started        bool
	// intensity scales the motion's strengths (1 as designed).
	intensity float64
}

// NewPlayer plays sc.
func NewPlayer(sc set.Scene) *Player {
	p := &Player{
		scene: sc,
		deck:  sc.Variation.Deck(sc.Seed),
		order: newOrder(len(sc.Images), sc.Seed),

		intensity: 1,
	}
	if sc.Layout == set.Grid && sc.Tiles == set.Mixed {
		p.tiles = &tiles{dealer: layout.NewMosaicDealer(len(sc.Images), sc.GridN*sc.GridN, sc.Seed)}
	}
	if sc.Layout == set.Patchwork && sc.Patches == set.Mixed {
		p.tiles = &tiles{dealer: layout.NewMosaicDealer(len(sc.Images), sc.PatchN, sc.Seed)}
	}
	return p
}

// SetIntensity scales the motion's and variation's strengths from the next
// Frame on: 1 is as designed, 0 is still and plain.
func (p *Player) SetIntensity(k float64) { p.intensity = max(0, k) }

// appear is appearance i of image filling q, at full opacity, scaled by
// the intensity, and cut off at clip if not nil (see Show).
func (p *Player) appear(image, i int, q Quad, clip *Rect) []Layer {
	return Show(image, p.deck.At(i, 0).Scale(p.intensity), q, clip)
}

// Frame advances the scene to the clock's state and says what to draw on a
// w x h output. States must come in order; the size may change between
// frames (a window being resized) without disturbing the motion.
func (p *Player) Frame(s clock.State, w, h int) Frame {
	m := Scale(Blend(p.scene.Motion, p.scene.FreeMotion, s.FreeWeight), p.intensity)
	if !p.started {
		p.started, p.start = true, s.Beat
	} else {
		p.osc.Advance(max(0, s.Beat-p.lastBeat), m.Periods())
	}
	p.lastBeat = s.Beat

	turns := p.osc.Turns(0)
	f := Frame{Look: look.ForGrade(p.scene.Grade, h)}
	f.Look.Brightness = m.PulseFromTurn(turns.Pulse)

	textPose := m.PoseFromTurns(turns, w, h)
	textPose.X, textPose.Y = textPose.X/2, textPose.Y/2
	f.Text = Place(textPose, w, h)

	switch p.scene.Layout {
	case set.Layers:
		n := len(p.scene.Images)
		for i := range n {
			pose := m.PoseFromTurns(p.osc.Turns(layout.LayerPhase(i, n, p.scene.Spread)), w, h)
			f.Layers = append(f.Layers, p.appear(i, i, Place(pose, w, h), nil)...)
		}
	case set.Grid:
		f.Layers = p.grid(m, turns, s, w, h)
	case set.Patchwork:
		f.Layers = p.patchwork(m, turns, s, w, h)
	case set.Train:
		f.Layers = p.train(m.PoseFromTurns(turns, w, h), s.Beat-p.start, w, h)
	default: // single
		q := Place(m.PoseFromTurns(turns, w, h), w, h)
		k, fade := p.step(s)
		if fade < 1 {
			f.Layers = append(f.Layers, p.appear(p.order.at(k-1), k-1, q, nil)...)
		}
		f.Layers = append(f.Layers, withAlpha(p.appear(p.order.at(k), k, q, nil), fade)...)
	}
	return f
}

// step is which switch of hold_beats the scene is at (from 0), and how far
// into it the dissolve from the one before has gone: a switch cuts in
// locked time (1 at once) and dissolves over a beat in free time, in
// proportion as the clock goes free.
func (p *Player) step(s clock.State) (k int, fade float64) {
	beat := s.Beat - p.start
	k = int(math.Floor(beat / p.scene.HoldBeats))
	if into := beat - float64(k)*p.scene.HoldBeats; k > 0 && into < s.FreeWeight {
		return k, into / s.FreeWeight
	}
	return k, 1
}

// grid is the grid's tiles, row by row: each its image at the tile's size,
// moving with the motion at that size (as nltl-animate moves a tile), and
// cut off at its edges. Every tile is its own appearance at every switch,
// as in layout.Mosaic.
func (p *Player) grid(m motion.Motion, turns motion.Turns, s clock.State, w, h int) []Layer {
	n := p.scene.GridN
	tw, th := float64(w)/float64(n), float64(h)/float64(n)
	pose := m.PoseFromTurns(turns, int(math.Round(tw)), int(math.Round(th)))
	k, fade := p.step(s)
	tile := func(k, t int, cell Rect) []Layer {
		image := p.order.at(k)
		if p.tiles != nil {
			image = p.tiles.at(k)[t]
		}
		return p.appear(image, k*n*n+t, placeIn(pose, cell), &cell)
	}
	layers := make([]Layer, 0, 2*n*n)
	for t := range n * n {
		cell := Rect{Left: float64(t%n) * tw, Top: float64(t/n) * th, Width: tw, Height: th}
		if fade < 1 {
			layers = append(layers, tile(k-1, t, cell)...)
		}
		layers = append(layers, withAlpha(tile(k, t, cell), fade)...)
	}
	return layers
}

// patchwork is the patches, row by row: each its image cover-cropped to
// the patch (its part of the image's sheet), moving with the motion at the
// patch's size, all in sync, and cut off at its edges. Every patch is its
// own appearance at every switch, as in layout.Patchwork.
func (p *Player) patchwork(m motion.Motion, turns motion.Turns, s clock.State, w, h int) []Layer {
	if p.patches == nil || p.patchW != w || p.patchH != h { // the first frame, or a new size
		sc := p.scene
		p.patches = layout.Patches(sc.PatchN, sc.Uneven, float64(w)/float64(h), sc.Seed)
		p.patchW, p.patchH = w, h
	}
	n := len(p.patches)
	k, fade := p.step(s)
	patch := func(k, t int) []Layer {
		image := p.order.at(k)
		if p.tiles != nil {
			image = p.tiles.at(k)[t]
		}
		part := p.patches[t]
		// Whole pixels, so the patches meet with neither a gap nor an
		// overlap.
		r := part.Rect(w, h)
		cell := Rect{Left: float64(r.Min.X), Top: float64(r.Min.Y), Width: float64(r.Dx()), Height: float64(r.Dy())}
		pose := m.PoseFromTurns(turns, r.Dx(), r.Dy())
		ls := p.appear(image, k*n+t, placeIn(pose, cell), &cell)
		for i := range ls {
			ls[i].Part = &part
		}
		return ls
	}
	layers := make([]Layer, 0, 2*n)
	for t := range n {
		if fade < 1 {
			layers = append(layers, patch(k-1, t)...)
		}
		layers = append(layers, withAlpha(patch(k, t), fade)...)
	}
	return layers
}

// train is the train's cars, far to near, beats after the scene started:
// one passes every Train.Beats beats. The motion moves the whole train,
// as nltl-animate moves its frame: each car's rectangle on the frame goes
// where the pose puts the frame.
func (p *Player) train(pose motion.Pose, beats float64, w, h int) []Layer {
	tw, th := 0, 0
	if p.track != nil {
		tw, th = p.track.Size()
	}
	if tw != w || th != h { // the first frame, or a new size
		opts := p.scene.Train
		opts.Variation, opts.Seed = p.deck, p.scene.Seed // as nltl-animate gives its train
		track, err := layout.NewTrainTrack(p.scene.Aspects, w, h, opts)
		if err != nil {
			return nil // the Set checked the options and images when loading
		}
		p.track = track
	}
	frame := Place(pose, w, h)
	sx, sy := frame.Width/float64(w), frame.Height/float64(h)
	var layers []Layer
	for _, c := range p.track.Cars(p.track.Traveled(max(0, beats) / p.scene.Train.Beats)) {
		clip := Rect{Left: frame.Left + c.Left*sx, Top: frame.Top + c.Top*sy, Width: c.Width * sx, Height: c.Height * sy}
		a := c.Look.Scale(p.intensity)
		q := Quad{Left: clip.Left, Top: clip.Top, Width: clip.Width, Height: clip.Height}
		var cut *Rect
		if a.Moves() {
			cut = &clip // a closer, turned or folded view is cut off at the car's edges
		}
		layers = append(layers, withAlpha(Show(c.Image, a, q, cut), c.Alpha)...)
	}
	return layers
}

// tiles is a mixed grid's image for each tile at each switch, dealt as
// layout.MosaicSequence deals them for the same seed. Only the switches
// still needed are kept.
type tiles struct {
	dealer *layout.MosaicDealer
	first  int     // the switch steps[0] is
	steps  [][]int // from first on
}

// at is switch k's images, tile by tile. k never goes back more than one
// switch from the furthest asked for.
func (t *tiles) at(k int) []int {
	for t.first+len(t.steps) <= k {
		t.steps = append(t.steps, t.dealer.Next())
	}
	if drop := len(t.steps) - 2; drop > 0 && k >= t.first+drop {
		t.steps = t.steps[drop:]
		t.first += drop
	}
	return t.steps[max(0, k-t.first)]
}

// order is the single layout's image for each appearance: a random one,
// never the same twice in a row, exactly as nltl-animate's layout.Sequence
// picks them for the same seed.
type order struct {
	n     int
	rng   *rand.Rand
	picks []int
}

func newOrder(n int, seed uint64) *order {
	return &order{n: n, rng: rand.New(rand.NewPCG(seed, 0x6e6c746c))} //nolint:gosec // visual randomness, not security
}

func (o *order) at(k int) int {
	if o.n < 2 || k < 0 {
		return 0
	}
	for len(o.picks) <= k {
		var next int
		if len(o.picks) == 0 {
			next = o.rng.IntN(o.n)
		} else {
			prev := o.picks[len(o.picks)-1]
			next = o.rng.IntN(o.n - 1)
			if next >= prev {
				next++ // skip prev: uniform over the other images
			}
		}
		o.picks = append(o.picks, next)
	}
	return o.picks[k]
}

// Place is where an image fitted to w x h goes for pose: the view centered
// at (w/2+X, h/2+Y) of the image, magnified by Zoom, fills the frame (as
// layout.Layers draws it, and as motion.MoveFilter crops).
func Place(pose motion.Pose, w, h int) Quad {
	return placeIn(pose, Rect{Width: float64(w), Height: float64(h)})
}

// placeIn is Place for an image fitted to r, moving within it (pose
// measured at r's size).
func placeIn(pose motion.Pose, r Rect) Quad {
	return Quad{
		Left:   r.Left + r.Width/2 - pose.Zoom*(r.Width/2+pose.X),
		Top:    r.Top + r.Height/2 - pose.Zoom*(r.Height/2+pose.Y),
		Width:  r.Width * pose.Zoom,
		Height: r.Height * pose.Zoom,
	}
}
