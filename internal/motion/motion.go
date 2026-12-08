// Package motion is the part of a clip's treatment that follows the beat:
// breath (zoom in and out), shake (drift and jitter), pulse (brightness
// swell) and shade (lighter or darker per appearance of an image). See
// CONTEXT.md and docs/adr/0002-shade-lives-in-motion.md.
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

// Motion is a named set of the six motion dials. Strengths are percentages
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
	if m.Breath == 0 && m.Shake == 0 && m.Pulse == 0 && m.Shade == 0 {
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

// Shader gives each appearance of an image its shade (see Motion.Shader).
// The zero Shader is off.
type Shader struct {
	strength float64 // largest brightness change, as a fraction
	seed     uint64
}

// Shader returns the shades for this motion's shade dial. The seed picks
// them.
func (m Motion) Shader(seed uint64) Shader {
	return Shader{strength: m.Shade / 100, seed: seed}
}

// On reports whether the shades change anything.
func (s Shader) On() bool { return s.strength > 0 }

// Gain is the brightness gain for appearance i (any integer): a random
// value between 1-strength and 1+strength, the same for the same seed and i.
// 1 leaves the image untouched.
//
// For a clip that loops after period appearances, pass period so appearance
// i+period gets the same shade as appearance i. With period 0 the shades
// never repeat.
func (s Shader) Gain(i, period int) float64 {
	if !s.On() {
		return 1
	}
	if period > 0 {
		i = posMod(i, period)
	}
	r := rand.New(rand.NewPCG(s.seed, uint64(int64(i))^0x7368616465)) //nolint:gosec // visual randomness, not security
	return 1 + s.strength*(2*r.Float64()-1)
}

// posMod is a mod b in [0, b).
func posMod(a, b int) int { return ((a % b) + b) % b }
