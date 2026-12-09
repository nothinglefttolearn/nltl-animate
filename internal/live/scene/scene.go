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
// and periods alike, in proportion. Shade, flip and reframe are per
// appearance and aren't blended; they come from a.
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

// Scale is m with every strength (breath, shake, pulse, shade and reframe)
// times k: intensity. The periods, and the chance of a flip, stay as they
// are. A Player scales each appearance itself (motion.Appearance.Scale).
func Scale(m motion.Motion, k float64) motion.Motion {
	m.Breath *= k
	m.Shake *= k
	m.Pulse *= k
	m.Shade *= k
	m.Reframe *= k
	return m
}

// FreeMotion is the default motion for free time: m without its pulse, as a
// brightness swell with no beat to swell to looks wrong.
func FreeMotion(m motion.Motion) motion.Motion {
	m.Pulse = 0
	return m
}

// Layer is one image drawn in a frame: which of the scene's images (each
// fitted to the output first), where (a reframe draws it larger, and a flip
// mirrored), how opaque, and its shade (a gain on its brightness, 1 for
// none).
type Layer struct {
	Image int
	Quad  Quad
	Alpha float64
	Gain  float64
}

// Quad is where an image's corners go, in output pixels: its top-left
// corner and size, and whether it is mirrored left to right (FlipX) or
// upside down (FlipY) within that rectangle. The image itself is fitted to
// the output size first.
type Quad struct {
	Left, Top, Width, Height float64
	FlipX, FlipY             bool
}

// Show is q for appearance a of the image: a's view of it, flipped, fills
// q, and the rest of the image lies outside q. Images fill the output, and q
// always covers it, so nothing outside q is seen.
func (q Quad) Show(a motion.Appearance) Quad {
	l, t, w, h := a.Place(q.Left, q.Top, q.Width, q.Height)
	return Quad{Left: l, Top: t, Width: w, Height: h, FlipX: q.FlipX != a.FlipX, FlipY: q.FlipY != a.FlipY}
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
	scene    set.Scene
	osc      Oscillators
	variety  motion.Variety
	order    *order
	start    float64
	lastBeat float64
	started  bool
	// intensity scales the motion's strengths (1 as designed).
	intensity float64
}

// NewPlayer plays sc.
func NewPlayer(sc set.Scene) *Player {
	return &Player{
		scene:   sc,
		variety: sc.Motion.Variety(sc.Seed),
		order:   newOrder(len(sc.Images), sc.Seed),

		intensity: 1,
	}
}

// SetIntensity scales the motion's strengths from the next Frame on: 1 is
// as designed, 0 is still.
func (p *Player) SetIntensity(k float64) { p.intensity = max(0, k) }

// layer is appearance i of image at q, at full opacity, scaled by the
// intensity.
func (p *Player) layer(image, i int, q Quad) Layer {
	a := p.variety.At(i, 0).Scale(p.intensity)
	return Layer{Image: image, Quad: q.Show(a), Alpha: 1, Gain: a.Gain}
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
			f.Layers = append(f.Layers, p.layer(i, i, Place(pose, w, h)))
		}
	default: // single
		q := Place(m.PoseFromTurns(turns, w, h), w, h)
		beat := s.Beat - p.start
		k := int(math.Floor(beat / p.scene.HoldBeats))
		cur := p.layer(p.order.at(k), k, q)
		// A switch cuts in locked time and dissolves over a beat in free
		// time, in proportion as the clock goes free.
		if into := beat - float64(k)*p.scene.HoldBeats; k > 0 && into < s.FreeWeight {
			f.Layers = append(f.Layers, p.layer(p.order.at(k-1), k-1, q))
			cur.Alpha = into / s.FreeWeight
		}
		f.Layers = append(f.Layers, cur)
	}
	return f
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
	fw, fh := float64(w), float64(h)
	return Quad{
		Left:   fw/2 - pose.Zoom*(fw/2+pose.X),
		Top:    fh/2 - pose.Zoom*(fh/2+pose.Y),
		Width:  fw * pose.Zoom,
		Height: fh * pose.Zoom,
	}
}
