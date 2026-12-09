// Package director moves through a Set: which scene is on screen at each
// moment, when it hands over to the next and how, and when the Set's text
// shows. It works in the clock's beats and bars; see docs/live.md, "Scenes
// over time".
package director

import (
	"math"
	"math/rand/v2"
	"slices"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
)

const (
	beatsPerBar = 4
	// maxShowing is how many scenes can be on screen at once: next or
	// previous during a crossfade fades over it, and pressing them faster
	// than that drops the scene at the bottom.
	maxShowing = 3
	// blackoutBeats is how long a blackout takes to fade out or back in.
	blackoutBeats = 2
	// intensityPerBeat is how fast intensity follows its setting, so a step
	// eases in over a quarter of a beat instead of jumping.
	intensityPerBeat = 0.4
	// MaxIntensity is the most intensity can be set to (1 is as designed),
	// in steps of 1/IntensitySteps.
	MaxIntensity   = 1.5
	IntensitySteps = 10
)

// Showing is one scene on screen.
type Showing struct {
	// Scene is its index in the Set, and Instance counts scene starts (from
	// 1), so a scene that comes round again is a fresh start.
	Scene, Instance int
	// Mix is how far it has faded in over the scenes below it (the bottom
	// one is always 1).
	Mix float64
}

// Now is what is on screen at one moment.
type Now struct {
	// Showing is every scene on screen, bottom first: the last is the
	// current one, and those under it are fading out.
	Showing []Showing
	// Scene and Instance are the current scene's.
	Scene, Instance int
	// TextInstance is the scene instance the text shows over (0 for none),
	// and TextAlpha how strongly (0–1). The text belongs to the scene it
	// started on, so it leaves with it.
	TextInstance int
	TextAlpha    float64
	// Blackout is how far the picture has faded to the background (0–1).
	Blackout float64
	// Intensity scales every motion strength (1 as designed).
	Intensity float64
}

// Controls are the live controls' settings.
type Controls struct {
	Hold, Blackout bool
	// Intensity is what intensity is set to; Now.Intensity eases to it.
	Intensity float64
}

// Director decides Now from clock states. Give it every frame's state, in
// order. Its actions (Next, ToggleHold, ...) take effect at the next At.
type Director struct {
	set *set.Set
	rng *rand.Rand

	order    []int // this pass's scene order
	pos      int   // place in order
	instance int   // count of scene starts
	start    float64
	done     bool // end: hold reached the last scene

	showing []fade // bottom first; the last is order[pos]

	moves     int // Next (+1) and Previous (-1) not yet made
	hold      bool
	blackout  bool
	blackLvl  float64
	intensity int     // as set, in steps
	intLvl    float64 // easing towards it

	textInstance       int
	textStart, textEnd float64
	textWanted         bool
	// textAfterFade is a turn that came during a crossfade, waiting for it
	// to end.
	textAfterFade bool

	last    clock.State
	started bool

	// ready says whether a scene's images are loaded (nil: all are).
	ready func(scene int) bool
	// blocked is a scene moved to by hand that wasn't ready, +1 (0: none).
	blocked int
}

// fade is a scene on screen, fading in from fadeStart over fadeLen beats.
type fade struct {
	scene, instance   int
	fadeStart, length float64
}

// in reports whether the fade is over.
func (f fade) in(beat float64) bool { return beat >= f.fadeStart+f.length }

func (f fade) mix(beat float64) float64 {
	if f.length <= 0 {
		return 1
	}
	return smooth((beat - f.fadeStart) / f.length)
}

// New directs s, starting with its first scene.
func New(s *set.Set) *Director {
	d := &Director{
		set:       s,
		rng:       rand.New(rand.NewPCG(1, 0x736574)), //nolint:gosec // visual randomness, not security
		intensity: IntensitySteps,
		intLvl:    1,
	}
	d.order = make([]int, len(s.Scenes))
	for i := range d.order {
		d.order[i] = i
	}
	return d
}

// Ready tells the director which scenes it can show: their images are
// loaded. It never moves to one that isn't; by itself it tries again at the
// next chance, and a move by hand is dropped (see Blocked).
func (d *Director) Ready(ready func(scene int) bool) { d.ready = ready }

// Blocked is the scene a move by hand (Next, Previous) couldn't go to
// because it wasn't ready, once, or -1.
func (d *Director) Blocked() int {
	b := d.blocked - 1
	d.blocked = 0
	return b
}

// Resume starts at scene, with the live controls as they were (blackout
// already dark, intensity already there): after a restart, the show
// carries on as it was. Call it before the first At.
func (d *Director) Resume(scene int, hold, blackout bool, intensity float64) {
	if scene >= 0 && scene < len(d.order) {
		d.pos = scene // the order is the Set's until the first shuffle
	}
	d.hold, d.blackout = hold, blackout
	if blackout {
		d.blackLvl = 1
	}
	d.intensity = 0
	d.Intensity(int(math.Round(intensity * IntensitySteps)))
	d.intLvl = float64(d.intensity) / IntensitySteps
}

// ShowText asks for the text now, for its usual length, even over a scene
// that has it off (pressing a key is a deliberate choice).
func (d *Director) ShowText() { d.textWanted = d.set.Text != nil }

// Next starts the crossfade to the next scene now.
func (d *Director) Next() { d.moves++ }

// Previous starts the crossfade to the previous scene now.
func (d *Director) Previous() { d.moves-- }

// ToggleHold stops the current scene's countdown, or starts it again: held,
// a scene plays on until released, then ends at the next phrase boundary
// (or at once, in free time, if its bars are up).
func (d *Director) ToggleHold() { d.hold = !d.hold }

// ToggleBlackout fades the picture to the background over 2 beats, or back.
func (d *Director) ToggleBlackout() { d.blackout = !d.blackout }

// Intensity steps intensity up (+1) or down (-1), within 0–MaxIntensity.
func (d *Director) Intensity(steps int) {
	d.intensity = min(MaxIntensity*IntensitySteps, max(0, d.intensity+steps))
}

// Controls are the live controls' settings now.
func (d *Director) Controls() Controls {
	return Controls{Hold: d.hold, Blackout: d.blackout, Intensity: float64(d.intensity) / IntensitySteps}
}

// At is Now at the clock's state s.
func (d *Director) At(s clock.State) Now {
	if !d.started {
		d.started = true
		d.instance = 1
		d.start = s.Beat
		d.last = s
		d.showing = []fade{{scene: d.order[d.pos], instance: 1}}
	}
	beats := max(0, s.Beat-d.last.Beat)

	d.settle(s.Beat)
	for ; d.moves > 0; d.moves-- {
		d.step(s, 1, true)
	}
	for ; d.moves < 0; d.moves++ {
		d.step(s, -1, true)
	}
	if len(d.showing) == 1 && !d.done && !d.hold && d.due(s) {
		d.step(s, 1, false)
	}
	d.updateText(s)
	d.last = s

	target := 0.0
	if d.blackout {
		target = 1
	}
	d.blackLvl = toward(d.blackLvl, target, beats/blackoutBeats)
	d.intLvl = toward(d.intLvl, float64(d.intensity)/IntensitySteps, beats*intensityPerBeat)

	top := d.showing[len(d.showing)-1]
	now := Now{Scene: top.scene, Instance: top.instance, Blackout: d.blackLvl, Intensity: d.intLvl}
	for i, f := range d.showing {
		m := f.mix(s.Beat)
		if i == 0 {
			m = 1
		}
		now.Showing = append(now.Showing, Showing{Scene: f.scene, Instance: f.instance, Mix: m})
	}
	if d.textInstance > 0 && d.onScreen(d.textInstance) {
		now.TextInstance = d.textInstance
		// One beat in and one beat out, within its bars.
		now.TextAlpha = clamp01(min(s.Beat-d.textStart, d.textEnd-s.Beat))
	}
	return now
}

// settle drops the scenes covered by one that has fully faded in.
func (d *Director) settle(beat float64) {
	for i := len(d.showing) - 1; i > 0; i-- {
		if d.showing[i].in(beat) {
			d.showing = d.showing[i:]
			return
		}
	}
}

func (d *Director) onScreen(instance int) bool {
	for _, f := range d.showing {
		if f.instance == instance {
			return true
		}
	}
	return false
}

func (d *Director) fading() bool { return len(d.showing) > 1 }

// due reports whether the current scene has played its bars and, in
// locked time, reached a phrase boundary.
func (d *Director) due(s clock.State) bool {
	sc := d.set.Scenes[d.order[d.pos]]
	if (s.Beat-d.start)/beatsPerBar < float64(sc.Bars) {
		return false
	}
	if s.Mode == clock.Free {
		return true // no phrases without a beat
	}
	return d.crossed(s, float64(d.set.PhraseBars))
}

// crossed reports whether the bar count passed a multiple of every between
// the last state and s. Bars counted afresh (a lock from free, beat one) are
// never a crossing.
func (d *Director) crossed(s clock.State, every float64) bool {
	if d.last.Mode == clock.Free && s.Mode != clock.Free || s.Epoch != d.last.Epoch {
		return false
	}
	return math.Floor(s.Bar/every) != math.Floor(d.last.Bar/every)
}

// step starts the crossfade to the next scene (by +1) or the previous one
// (-1). By hand, next always moves on (round to the first after the last);
// by itself, the Set's end decides.
func (d *Director) step(s clock.State, by int, byHand bool) {
	if len(d.order) == 1 {
		d.done = !byHand
		return
	}
	next := d.pos + by
	order := d.order
	switch {
	case next < 0:
		next = len(d.order) - 1
	case next == len(d.order):
		if !byHand && d.set.End == set.Hold {
			d.done = true
			return
		}
		if d.set.End == set.Shuffle {
			order = slices.Clone(d.order)
			last := d.order[d.pos]
			for {
				d.rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
				if order[0] != last {
					break
				}
			}
		}
		next = 0
	}
	if d.ready != nil && !d.ready(order[next]) {
		if byHand {
			d.blocked = order[next] + 1
		}
		return // not loaded yet: by itself, it tries again at the next chance
	}
	d.order, d.pos = order, next
	d.instance++
	d.start = s.Beat
	d.done = false
	f := fade{scene: d.order[d.pos], instance: d.instance, fadeStart: s.Beat, length: d.set.Scenes[d.order[d.pos]].CrossfadeBeats}
	if f.length <= 0 {
		d.showing = d.showing[:0] // a cut
	}
	d.showing = append(d.showing, f)
	if len(d.showing) > maxShowing {
		d.showing = append(d.showing[:0], d.showing[len(d.showing)-maxShowing:]...)
	}
}

// Done reports whether the Set has come to its end and stays on its last
// scene: a Set that holds there, or a Set of one scene, once it has played
// its bars.
func (d *Director) Done() bool { return d.done }

// Upcoming is the scene that comes next, or -1 if it isn't known yet (a
// shuffle at the end of a pass), and the bar at which the change is due,
// NaN if it isn't (held, or at the end of a Set that holds there). Bars are
// as in the last state given to At.
func (d *Director) Upcoming() (scene int, atBar float64) {
	if !d.started || d.done || len(d.order) == 1 {
		return -1, math.NaN()
	}
	scene = -1
	switch {
	case d.pos+1 < len(d.order):
		scene = d.order[d.pos+1]
	case d.set.End == set.Loop:
		scene = d.order[0]
	case d.set.End == set.Hold:
		return -1, math.NaN()
	}
	if d.hold {
		return scene, math.NaN()
	}
	s := d.last
	end := s.Bar + (d.start+float64(d.set.Scenes[d.order[d.pos]].Bars*beatsPerBar)-s.Beat)/beatsPerBar
	if s.Mode != clock.Free {
		p := float64(d.set.PhraseBars)
		end = max(math.Floor(s.Bar/p)+1, math.Ceil(end/p)) * p
	}
	return scene, end
}

// TextDue is the bar of the text's next turn, NaN without text. Bars are as
// in the last state given to At.
func (d *Director) TextDue() float64 {
	if d.set.Text == nil || !d.started {
		return math.NaN()
	}
	every := float64(d.set.Text.EveryBars)
	return (math.Floor(d.last.Bar/every) + 1) * every
}

func (d *Director) updateText(s clock.State) {
	t := d.set.Text
	if t == nil {
		return
	}
	if d.textInstance > 0 && s.Beat >= d.textEnd {
		d.textInstance = 0
	}
	asked := d.textWanted
	d.textWanted = false

	// Its turn. Scenes change on phrase boundaries too, so a turn often
	// comes as a crossfade starts: then it waits for the crossfade to end
	// (at most the crossfade's beats).
	due := false
	if d.crossed(s, float64(t.EveryBars)) {
		if d.fading() {
			d.textAfterFade = true
		} else {
			due = true
		}
	}
	if d.textAfterFade && !d.fading() {
		d.textAfterFade, due = false, true
	}
	// A scene without text, or a blackout, skips the turn, so the text
	// never turns up bars late.
	if due && (!d.set.Scenes[d.order[d.pos]].Text || d.blackout || d.blackLvl > 0) {
		due = false
	}
	if asked || due {
		d.textInstance = d.instance
		d.textStart = s.Beat
		d.textEnd = s.Beat + float64(t.Bars*beatsPerBar)
	}
}

// smooth eases 0–1 in and out.
func smooth(x float64) float64 {
	x = clamp01(x)
	return x * x * (3 - 2*x)
}

func clamp01(x float64) float64 { return min(1, max(0, x)) }

// toward moves v toward target by at most step.
func toward(v, target, step float64) float64 {
	if v < target {
		return min(target, v+step)
	}
	return max(target, v-step)
}
