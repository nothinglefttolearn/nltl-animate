// Package motion is the part of a clip's treatment that moves while on
// screen in time with the beat: breath (zoom in and out), shake (drift and
// jitter) and pulse (brightness swell). What is fixed for each appearance of
// an image is its variation (internal/variation). See CONTEXT.md and
// docs/adr/0008-variation-leaves-motion.md.
package motion

import (
	"fmt"
	"math"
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

// Motion is a named set of the five motion dials. Strengths are percentages
// of what you see; rates are in beats.
type Motion struct {
	Name        string  `yaml:"name"`
	Description string  `yaml:"description"`
	Breath      float64 `yaml:"breath"`       // zoom in and out, % of the frame
	BreathBeats float64 `yaml:"breath_beats"` // beats per breath
	Shake       float64 `yaml:"shake"`        // drift and jitter, % of the frame
	Pulse       float64 `yaml:"pulse"`        // brightness swell, %
	PulseBeats  float64 `yaml:"pulse_beats"`  // beats per pulse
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
	if m.Breath == 0 && m.Shake == 0 && m.Pulse == 0 {
		return "no breath, shake or pulse"
	}
	parts := []string{
		fmt.Sprintf("%g%% breath every %g beats", m.Breath, m.BreathBeats),
		fmt.Sprintf("%g%% shake", m.Shake),
		fmt.Sprintf("%g%% pulse every %g beats", m.Pulse, m.PulseBeats),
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

// becameVariations are the built-in motions that only added a shade, flip
// or reframe to steady. Those dials now belong to a variation, so these are
// variations of the same names instead.
var becameVariations = map[string]bool{"shifting": true, "scattered": true}

// Moved is the error for name if it is a motion that became a variation
// (see docs/adr/0008-variation-leaves-motion.md), saying what to use
// instead; nil otherwise.
func Moved(name string) error {
	if !becameVariations[name] {
		return nil
	}
	return fmt.Errorf("motion %q is now a variation: use motion %q with variation %q", name, Default, name)
}

// MovedDials are the dials that left motion for variation.
var MovedDials = []string{"shade", "flip", "reframe"}

// MovedDialsError is the error for a custom motion that still sets any of
// MovedDials, saying where they go now.
func MovedDialsError(name string, dials []string) error {
	verb, them := "belong", "them"
	if len(dials) == 1 {
		verb, them = "belongs", "it"
	}
	return fmt.Errorf("motion %q: %s now %s to a variation, not a motion: "+
		"move %s into a variation under \"variations:\" and choose it on the scene (variation:) or with --variation",
		name, strings.Join(dials, ", "), verb, them)
}
