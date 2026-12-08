// Package scene works out what nltl-live shows at each moment: from the
// clock's state to where each image goes and how the frame is graded. It
// knows nothing about the GPU; internal/live/screen draws what it says.
package scene

import (
	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/look"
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
// and periods alike, in proportion. Shade is per appearance and isn't
// blended; it comes from a.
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

// FreeMotion is the default motion for free time: m without its pulse, as a
// brightness swell with no beat to swell to looks wrong.
func FreeMotion(m motion.Motion) motion.Motion {
	m.Pulse = 0
	return m
}

// Single is a scene with the single layout and one image.
type Single struct {
	Motion motion.Motion
	// FreeMotion takes over from Motion as the clock goes free (see
	// FreeMotion for the usual choice).
	FreeMotion motion.Motion
	Grade      grade.Grade
}

// Quad is where an image's corners go, in output pixels: its top-left
// corner and size. The image itself is fitted to the output size first.
type Quad struct {
	Left, Top, Width, Height float64
}

// Frame is everything drawn for one moment.
type Frame struct {
	Image Quad
	Look  look.Params
}

// Player plays a scene, advancing its oscillators with the clock.
type Player struct {
	scene    Single
	osc      Oscillators
	lastBeat float64
	started  bool
}

// NewPlayer plays s.
func NewPlayer(s Single) *Player {
	return &Player{scene: s}
}

// Frame advances the scene to the clock's state and says what to draw on a
// w x h output. States must come in order; the size may change between
// frames (a window being resized) without disturbing the motion.
func (p *Player) Frame(s clock.State, w, h int) Frame {
	m := Blend(p.scene.Motion, p.scene.FreeMotion, s.FreeWeight)
	if p.started {
		p.osc.Advance(max(0, s.Beat-p.lastBeat), m.Periods())
	}
	p.started, p.lastBeat = true, s.Beat

	turns := p.osc.Turns(0)
	l := look.ForGrade(p.scene.Grade, h)
	l.Brightness = m.PulseFromTurn(turns.Pulse)
	return Frame{
		Image: Place(m.PoseFromTurns(turns, w, h), w, h),
		Look:  l,
	}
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
