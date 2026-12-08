// Package director moves through a Set: which scene is on screen at each
// moment, when it hands over to the next and how, and when the Set's text
// shows. It works in the clock's beats and bars; see docs/live.md, "Scenes
// over time".
package director

import (
	"math"
	"math/rand/v2"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
)

const beatsPerBar = 4

// Now is what is on screen at one moment.
type Now struct {
	// Scene is the index of the scene on top, and Instance counts scene
	// starts (from 1), so a scene that comes round again is a fresh start.
	Scene, Instance int
	// Previous is the scene fading out under it, or -1; PreviousInstance is
	// its instance.
	Previous, PreviousInstance int
	// Mix is how far Scene has faded in over Previous: 1 when there is no
	// crossfade.
	Mix float64
	// TextInstance is the scene instance the text shows over (0 for none),
	// and TextAlpha how strongly (0–1). The text belongs to the scene it
	// started on, so it leaves with it.
	TextInstance int
	TextAlpha    float64
}

// Director decides Now from clock states. Give it every frame's state, in
// order.
type Director struct {
	set *set.Set
	rng *rand.Rand

	order    []int // this pass's scene order
	pos      int   // place in order
	instance int   // count of scene starts
	start    float64
	done     bool // end: hold reached the last scene

	prev, prevInstance int
	fadeStart, fadeLen float64

	textInstance       int
	textStart, textEnd float64
	textWanted         bool
	// textAfterFade is a turn that came during a crossfade, waiting for it
	// to end.
	textAfterFade bool

	last    clock.State
	started bool
}

// New directs s, starting with its first scene.
func New(s *set.Set) *Director {
	d := &Director{
		set:  s,
		rng:  rand.New(rand.NewPCG(1, 0x736574)), //nolint:gosec // visual randomness, not security
		prev: -1,
	}
	d.order = make([]int, len(s.Scenes))
	for i := range d.order {
		d.order[i] = i
	}
	return d
}

// ShowText asks for the text now, for its usual length, even over a scene
// that has it off (pressing a key is a deliberate choice). It shows from
// the next At.
func (d *Director) ShowText() { d.textWanted = d.set.Text != nil }

// At is Now at the clock's state s.
func (d *Director) At(s clock.State) Now {
	if !d.started {
		d.started = true
		d.instance = 1
		d.start = s.Beat
		d.last = s
	}

	if d.prev >= 0 && s.Beat >= d.fadeStart+d.fadeLen {
		d.prev = -1
	}
	if d.prev < 0 && !d.done && d.due(s) {
		d.advance(s)
	}
	d.updateText(s)
	d.last = s

	now := Now{
		Scene:            d.order[d.pos],
		Instance:         d.instance,
		Previous:         d.prev,
		PreviousInstance: d.prevInstance,
		Mix:              1,
	}
	if d.prev >= 0 {
		now.Mix = smooth((s.Beat - d.fadeStart) / d.fadeLen)
	} else {
		now.PreviousInstance = 0
	}
	if d.textInstance > 0 && (d.textInstance == now.Instance || d.textInstance == now.PreviousInstance) {
		now.TextInstance = d.textInstance
		// One beat in and one beat out, within its bars.
		now.TextAlpha = clamp01(min(s.Beat-d.textStart, d.textEnd-s.Beat))
	}
	return now
}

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
// the last state and s. Bars are counted afresh when the clock locks from
// free, so a lock is never a crossing.
func (d *Director) crossed(s clock.State, every float64) bool {
	if d.last.Mode == clock.Free && s.Mode != clock.Free {
		return false
	}
	return math.Floor(s.Bar/every) != math.Floor(d.last.Bar/every)
}

func (d *Director) advance(s clock.State) {
	next := d.pos + 1
	if next == len(d.order) {
		switch {
		case d.set.End == set.Hold || len(d.order) == 1:
			d.done = true
			return
		case d.set.End == set.Shuffle:
			last := d.order[d.pos]
			for {
				d.rng.Shuffle(len(d.order), func(i, j int) { d.order[i], d.order[j] = d.order[j], d.order[i] })
				if d.order[0] != last {
					break
				}
			}
		}
		next = 0
	}
	d.prev, d.prevInstance = d.order[d.pos], d.instance
	d.pos = next
	d.instance++
	d.start = s.Beat
	d.fadeStart = s.Beat
	d.fadeLen = d.set.Scenes[d.order[d.pos]].CrossfadeBeats
	if d.fadeLen <= 0 {
		d.prev = -1 // a cut
	}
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
		if d.prev >= 0 {
			d.textAfterFade = true
		} else {
			due = true
		}
	}
	if d.textAfterFade && d.prev < 0 {
		d.textAfterFade, due = false, true
	}
	// A scene without text skips its turn, so the text never turns up bars
	// late on the next one.
	if due && !d.set.Scenes[d.order[d.pos]].Text {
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
