// Package motion is the part of a clip's treatment that follows the beat:
// breath (zoom in and out), shake (drift and jitter), pulse (brightness
// swell), and per appearance of an image its shade (lighter or darker), flip
// (mirrored or upside down) and reframe (a closer view of one part). See
// CONTEXT.md, docs/adr/0002-shade-lives-in-motion.md and
// docs/adr/0006-flip-and-reframe.md.
package motion

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"

	"github.com/nothinglefttolearn/nltl-animate/internal/video"
)

// AssumedBPM is the tempo the beat dials run at when there is no BPM: only a
// silent loop without --bpm (with audio the tempo is detected instead).
const AssumedBPM = 120

// shakeBeats is how many beats one shake cycle takes. It is fixed rather than
// a dial: shake reads as texture, not rhythm.
const shakeBeats = 2.0

// shakeYRatio makes the vertical shake a little faster than the horizontal,
// so the two never line up into a repeating loop.
const shakeYRatio = 0.9

// Motion is a named set of the eight motion dials. Strengths are percentages
// of what you see; rates are in beats.
type Motion struct {
	Name        string  `yaml:"name"`
	Description string  `yaml:"description"`
	Breath      float64 `yaml:"breath"`       // zoom in and out, % of the frame
	BreathBeats float64 `yaml:"breath_beats"` // beats per breath
	Shake       float64 `yaml:"shake"`        // drift and jitter, % of the frame
	Pulse       float64 `yaml:"pulse"`        // brightness swell, %
	PulseBeats  float64 `yaml:"pulse_beats"`  // beats per pulse
	Shade       float64 `yaml:"shade"`        // lighter or darker per appearance of an image, %
	Flip        float64 `yaml:"flip"`         // chance an appearance is mirrored or upside down, %
	Reframe     float64 `yaml:"reframe"`      // closest view of one part per appearance, % closer
}

// Default is the motion used when none is chosen.
const Default = "steady"

var BuiltIn = map[string]Motion{
	"still": {
		Name: "still", Description: "No movement at all",
		BreathBeats: 8, PulseBeats: 4,
	},
	"gentle": {
		Name: "gentle", Description: "Slow, barely-there drift",
		Breath: 0.5, BreathBeats: 16, Shake: 0.1, Pulse: 1, PulseBeats: 8,
	},
	"steady": {
		Name: "steady", Description: "Noticeable breathing that keeps time",
		Breath: 1, BreathBeats: 8, Shake: 0.2, Pulse: 2, PulseBeats: 4,
	},
	"restless": {
		Name: "restless", Description: "Fast, deep breathing and a strong pulse",
		Breath: 1.5, BreathBeats: 4, Shake: 0.3, Pulse: 4, PulseBeats: 2,
	},
	"drift": {
		Name: "drift", Description: "A deep, very slow zoom and nothing else",
		Breath: 4, BreathBeats: 32, PulseBeats: 4,
	},
	"nervous": {
		Name: "nervous", Description: "A strong shake over light breathing",
		Breath: 0.5, BreathBeats: 8, Shake: 1.5, Pulse: 1, PulseBeats: 4,
	},
	"pound": {
		Name: "pound", Description: "A hard pulse on every beat",
		Breath: 1, BreathBeats: 2, Shake: 0.2, Pulse: 12, PulseBeats: 1,
	},
	"shifting": {
		Name: "shifting", Description: "Steady, with every image a little lighter or darker",
		Breath: 1, BreathBeats: 8, Shake: 0.2, Pulse: 2, PulseBeats: 4, Shade: 15,
	},
	"scattered": {
		Name: "scattered", Description: "Steady, with images often flipped and seen closer up",
		Breath: 1, BreathBeats: 8, Shake: 0.2, Pulse: 2, PulseBeats: 4, Flip: 50, Reframe: 60,
	},
}

func Get(name string) (Motion, bool) {
	m, ok := BuiltIn[name]
	return m, ok
}

func Names() []string {
	names := make([]string, 0, len(BuiltIn))
	for k := range BuiltIn {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// Summary states the dial values in plain words.
func (m Motion) Summary() string {
	if m.Breath == 0 && m.Shake == 0 && m.Pulse == 0 && !m.Varies() {
		return "no breath, shake, pulse or shade"
	}
	parts := []string{
		fmt.Sprintf("%g%% breath every %g beats", m.Breath, m.BreathBeats),
		fmt.Sprintf("%g%% shake", m.Shake),
		fmt.Sprintf("%g%% pulse every %g beats", m.Pulse, m.PulseBeats),
	}
	if m.Shade > 0 {
		parts = append(parts, fmt.Sprintf("%g%% shade", m.Shade))
	}
	if m.Flip > 0 {
		parts = append(parts, fmt.Sprintf("%g%% of images flipped", m.Flip))
	}
	if m.Reframe > 0 {
		parts = append(parts, fmt.Sprintf("a part of each image up to %gx closer", 1+m.Reframe/100))
	}
	return strings.Join(parts, ", ")
}

// Validate reports every dial outside its range.
func (m Motion) Validate() error {
	var problems []string
	check := func(ok bool, format string, args ...any) {
		if !ok {
			problems = append(problems, fmt.Sprintf(format, args...))
		}
	}
	check(m.Name != "", "name is required")
	check(m.Breath >= 0 && m.Breath <= 50, "breath must be between 0 and 50, got %g", m.Breath)
	check(m.BreathBeats > 0, "breath_beats must be > 0, got %g", m.BreathBeats)
	check(m.Shake >= 0 && m.Shake <= 10, "shake must be between 0 and 10, got %g", m.Shake)
	check(m.Pulse >= 0 && m.Pulse <= 100, "pulse must be between 0 and 100, got %g", m.Pulse)
	check(m.PulseBeats > 0, "pulse_beats must be > 0, got %g", m.PulseBeats)
	check(m.Shade >= 0 && m.Shade <= 50, "shade must be between 0 and 50, got %g", m.Shade)
	check(m.Flip >= 0 && m.Flip <= 100, "flip must be between 0 and 100, got %g", m.Flip)
	check(m.Reframe >= 0 && m.Reframe <= MaxReframe, "reframe must be between 0 and %d, got %g", MaxReframe, m.Reframe)
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("motion %q:\n  - %s", m.Name, strings.Join(problems, "\n  - "))
}

// framesPerBeat at bpm, or at AssumedBPM when bpm is 0 (a silent loop).
func framesPerBeat(bpm int) float64 {
	if bpm <= 0 {
		bpm = AssumedBPM
	}
	return 60.0 / float64(bpm) * video.FPS
}

// baseZoom is the constant crop-in that keeps the image edges out of view:
// enough margin for the shake at the breath's smallest zoom.
func (m Motion) baseZoom() float64 {
	return 1/(1-2*m.Shake/100) + m.Breath/100
}

// MoveFilter scales and crops the input to width x height and applies the
// breath and shake. It expects one input frame per output frame.
func (m Motion) MoveFilter(width, height, bpm int) string {
	fpb := framesPerBeat(bpm)
	breathPeriod := m.BreathBeats * fpb
	shakePeriod := shakeBeats * fpb
	shakeX := m.Shake / 100 * float64(width)
	shakeY := m.Shake / 100 * float64(height)

	zoom := fmt.Sprintf("%.4f+%.4f*sin(2*PI*on/%.2f)", m.baseZoom(), m.Breath/100, breathPeriod)
	x := fmt.Sprintf("iw/2-(iw/zoom/2)+%.1f*sin(2*PI*on/%.2f)", shakeX, shakePeriod)
	y := fmt.Sprintf("ih/2-(ih/zoom/2)+%.1f*cos(2*PI*on/%.2f)", shakeY, shakePeriod*shakeYRatio)

	return fmt.Sprintf(
		"scale=%d:%d:force_original_aspect_ratio=increase,"+
			"crop=%d:%d,"+
			"zoompan=z='%s':x='%s':y='%s':d=1:fps=%d:s=%dx%d",
		width, height,
		width, height,
		zoom, x, y, video.FPS, width, height,
	)
}

// Pose is where the breath and shake put a picture at one frame, for
// layouts that move pictures themselves instead of with MoveFilter.
type Pose struct {
	// Zoom is the magnification: at 1 the picture exactly fills the frame.
	// It never drops below 1 plus the shake's margin, so edges stay out of
	// view.
	Zoom float64
	// X and Y move the view from the picture's center, in pixels of the
	// unzoomed picture: the picture itself shifts the other way.
	X, Y float64
}

// PoseAt is MoveFilter's breath and shake at frame for a width x height
// picture, with both started phase of the way through their cycles (0–1, so
// pictures with different phases move against each other in time with the
// same beat). Phase 0 is exactly MoveFilter's movement.
func (m Motion) PoseAt(frame, width, height, bpm int, phase float64) Pose {
	return m.PoseFromTurns(m.TurnsAt(float64(frame)/framesPerBeat(bpm), phase), width, height)
}

// Turns is how far each of a motion's cycles has gone round, in whole
// cycles (1 is once round, and 0.25 a quarter of the way). Breath, shake and
// pulse each have their own, so something that changes their periods while
// playing can advance each one by beats/period and keep it continuous,
// instead of recomputing it from the beat, which would jump.
type Turns struct {
	Breath float64
	ShakeX float64
	ShakeY float64
	Pulse  float64
}

// Periods is how many beats one cycle of each part of a motion takes.
type Periods struct {
	Breath float64
	ShakeX float64
	ShakeY float64
	Pulse  float64
}

// Periods returns the motion's cycle lengths in beats.
func (m Motion) Periods() Periods {
	return Periods{
		Breath: m.BreathBeats,
		ShakeX: shakeBeats,
		ShakeY: shakeBeats * shakeYRatio,
		Pulse:  m.PulseBeats,
	}
}

// TurnsAt is the turns at beat (beats since the start, at any tempo), with
// every cycle started phase of the way round. It is what a clip at a fixed
// tempo uses; see Turns for when not to.
func (m Motion) TurnsAt(beat, phase float64) Turns {
	p := m.Periods()
	return Turns{
		Breath: beat/p.Breath + phase,
		ShakeX: beat/p.ShakeX + phase,
		ShakeY: beat/p.ShakeY + phase,
		Pulse:  beat/p.Pulse + phase,
	}
}

// PoseFromTurns is the breath and shake for a width x height picture with
// its cycles at t. The pulse is not part of a pose: see PulseFromTurn.
func (m Motion) PoseFromTurns(t Turns, width, height int) Pose {
	return Pose{
		Zoom: m.baseZoom() + m.Breath/100*math.Sin(2*math.Pi*t.Breath),
		X:    m.Shake / 100 * float64(width) * math.Sin(2*math.Pi*t.ShakeX),
		Y:    m.Shake / 100 * float64(height) * math.Cos(2*math.Pi*t.ShakeY),
	}
}

// PulseFromTurn is the pulse's brightness change with its cycle at turn, as
// a fraction added to every channel (-1 to 1, 0 unchanged): the value
// PulseExpr gives ffmpeg's eq filter at the same point in the cycle.
func (m Motion) PulseFromTurn(turn float64) float64 {
	return m.Pulse / 100 * math.Sin(2*math.Pi*turn)
}

// PulseExpr is the ffmpeg brightness expression for the pulse, in time t
// (seconds), for the eq filter's brightness option.
func (m Motion) PulseExpr(bpm int) string {
	periodSeconds := m.PulseBeats * framesPerBeat(bpm) / video.FPS
	return fmt.Sprintf("%.4f*sin(2*PI*t/%.4f)", m.Pulse/100, periodSeconds)
}

// MaxReframe is the largest reframe: a part of the image 3x closer. Further
// in, the picture is too soft, as images are fitted to the frame first.
const MaxReframe = 200

// Varies reports whether each appearance of an image can look different:
// a shade, flip or reframe. Layouts that would otherwise show one still
// image then show a new appearance on every switch.
func (m Motion) Varies() bool { return m.Shade > 0 || m.Flip > 0 || m.Reframe > 0 }

// Variety gives each appearance of an image its shade, flip and reframe
// (see Motion.Variety). The zero Variety changes nothing.
type Variety struct {
	shade   float64 // largest brightness change, as a fraction
	flip    float64 // chance of a flip, as a fraction
	reframe float64 // largest extra magnification, as a fraction
	seed    uint64
}

// Variety returns the appearances for this motion's shade, flip and reframe
// dials. The seed picks them.
func (m Motion) Variety(seed uint64) Variety {
	return Variety{shade: m.Shade / 100, flip: m.Flip / 100, reframe: m.Reframe / 100, seed: seed}
}

// On reports whether the appearances change anything.
func (v Variety) On() bool { return v.shade > 0 || v.flip > 0 || v.reframe > 0 }

// Appearance is how one appearance of an image is shown.
type Appearance struct {
	// Gain is the shade: a brightness gain, 1 for none.
	Gain float64
	// FlipX mirrors the picture left to right, FlipY turns it upside down;
	// both together turn it half way round.
	FlipX, FlipY bool
	// View is the part of the image that fills the picture, before any
	// flip.
	View View
}

// View is a part of an image, as fractions of its width and height: its
// top-left corner and size. Whole is all of it.
type View struct {
	X, Y, W, H float64
}

// Whole is the whole image.
var Whole = View{W: 1, H: 1}

// Plain is an appearance that changes nothing.
var Plain = Appearance{Gain: 1, View: Whole}

// IsPlain reports whether a changes nothing.
func (a Appearance) IsPlain() bool { return a == Plain }

// At is appearance i (any integer): the same for the same seed and i. Each
// dial draws from its own random stream, so turning one up never changes
// what the others pick.
//
// For a clip that loops after period appearances, pass period so appearance
// i+period looks the same as appearance i. With period 0 they never repeat.
func (v Variety) At(i, period int) Appearance {
	a := Plain
	if period > 0 {
		i = posMod(i, period)
	}
	a.Gain = v.Gain(i, 0)
	if v.flip > 0 {
		r := v.rng(i, 0x666c6970)
		if r.Float64() < v.flip {
			switch r.IntN(3) {
			case 0:
				a.FlipX = true
			case 1:
				a.FlipY = true
			default:
				a.FlipX, a.FlipY = true, true
			}
		}
	}
	if v.reframe > 0 {
		r := v.rng(i, 0x7265667261)
		side := 1 / (1 + v.reframe*r.Float64())
		a.View = View{X: (1 - side) * r.Float64(), Y: (1 - side) * r.Float64(), W: side, H: side}
	}
	return a
}

// Gain is the brightness gain for appearance i (any integer): a random
// value between 1-shade and 1+shade, the same for the same seed and i. 1
// leaves the image untouched. period is as for At.
func (v Variety) Gain(i, period int) float64 {
	if v.shade <= 0 {
		return 1
	}
	if period > 0 {
		i = posMod(i, period)
	}
	return 1 + v.shade*(2*v.rng(i, 0x7368616465).Float64()-1)
}

func (v Variety) rng(i int, stream uint64) *rand.Rand {
	return rand.New(rand.NewPCG(v.seed, uint64(int64(i))^stream)) //nolint:gosec // visual randomness, not security
}

// Scale is a at strength k (intensity): 1 as it is, 0 plain. The shade and
// how much closer the view is scale with k, the view keeping its place in
// the image; a flip stays until k reaches 0.
func (a Appearance) Scale(k float64) Appearance {
	if k == 1 {
		return a
	}
	if k <= 0 {
		return Plain
	}
	a.Gain = 1 + (a.Gain-1)*k
	scaleView := func(at, side float64) (float64, float64) {
		if side >= 1 {
			return 0, 1
		}
		place := at / (1 - side) // 0 at the left or top edge, 1 at the other
		side = 1 / (1 + (1/side-1)*k)
		return place * (1 - side), side
	}
	a.View.X, a.View.W = scaleView(a.View.X, a.View.W)
	a.View.Y, a.View.H = scaleView(a.View.Y, a.View.H)
	return a
}

// Place is where the whole image goes, and whether it is mirrored, so that
// a's view of it, flipped, fills the rectangle (left, top, width, height).
// The rest of the image lies outside the rectangle.
func (a Appearance) Place(left, top, width, height float64) (l, t, w, h float64) {
	x, y := a.View.X, a.View.Y
	if a.FlipX {
		x = 1 - a.View.X - a.View.W
	}
	if a.FlipY {
		y = 1 - a.View.Y - a.View.H
	}
	w, h = width/a.View.W, height/a.View.H
	return left - x*w, top - y*h, w, h
}

// posMod is a mod b in [0, b).
func posMod(a, b int) int { return ((a % b) + b) % b }
