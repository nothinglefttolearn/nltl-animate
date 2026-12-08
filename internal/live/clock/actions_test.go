package clock

import (
	"math"
	"testing"
)

// once calls fn at the first frame at or after when.
func once(when float64, fn func(c *Clock, now float64)) func(c *Clock, now float64) {
	done := false
	return func(c *Clock, now float64) {
		if !done && now >= when {
			done = true
			fn(c, now)
		}
	}
}

// both calls a, then b.
func both(a, b func(c *Clock, now float64)) func(c *Clock, now float64) {
	return func(c *Clock, now float64) { a(c, now); b(c, now) }
}

// smooth fails if the beat ever goes backwards or moves faster than any
// tempo in play could explain.
func smooth(t *testing.T, states []State) {
	t.Helper()
	for i := 1; i < len(states); i++ {
		d := states[i].Beat - states[i-1].Beat
		if d < 0 || d > 300.0/60/fps*1.1 {
			t.Fatalf("at %.2fs the beat moved %g in a frame", states[i].T, d)
		}
	}
}

func TestDoubleAndHalf(t *testing.T) {
	cfg := DefaultConfig()
	states := runActing(t, cfg, both(once(10, (*Clock).doubleAt), once(30, (*Clock).halfAt)),
		segment{until: 20, g: at130, confident: true},
		segment{until: 50, g: grid{bpm: 140, first: 0.37}, confident: true})
	smooth(t, states)
	// Doubled: 260 BPM, on the doubled grid.
	s := at(states, 19)
	if s.Factor != 2 || math.Abs(s.Rate*60-260) > 1 || math.Abs(beatError(s, grid{bpm: 260, first: 0.37}, 0)) > 0.05 {
		t.Errorf("doubled: factor %g, %.1f BPM, %.3f beats off", s.Factor, s.Rate*60, beatError(s, grid{bpm: 260, first: 0.37}, 0))
	}
	// A new track (140) ends it.
	if s := at(states, 29); s.Factor != 1 || math.Abs(s.Rate*60-140) > 3 {
		t.Errorf("after the tempo moved: factor %g, %.1f BPM", s.Factor, s.Rate*60)
	}
	// Halved: 70 BPM, and it keeps to one beat in two of the tracker's for
	// as long as it lasts, though the tracker's latest beat alternates.
	half := grid{bpm: 70, first: 0.37}
	for tt := 40.0; tt < 50; tt += 0.1 {
		s := at(states, tt)
		e := beatError(s, half, 0)
		if s.Factor != 0.5 || math.Abs(s.Rate*60-70) > 1 || math.Abs(e) > 0.05 && math.Abs(math.Abs(e)-0.5) > 0.05 {
			t.Fatalf("halved at %.1fs: factor %g, %.1f BPM, %.3f off", tt, s.Factor, s.Rate*60, e)
		}
		if tt > 40.05 && math.Abs(e-beatError(at(states, tt-0.1), half, 0)) > 0.02 {
			t.Fatalf("halved at %.1fs: its beat moved from %.3f to %.3f", tt, beatError(at(states, tt-0.1), half, 0), e)
		}
	}
}

func (c *Clock) doubleAt(float64) { c.Double() }
func (c *Clock) halfAt(float64)   { c.Half() }

func TestDoubleAndHalfUndoEachOther(t *testing.T) {
	c, _ := New(DefaultConfig())
	c.Double()
	c.Double()
	if c.factor != 2 {
		t.Errorf("twice doubled: %g, want 2 (no more)", c.factor)
	}
	c.Half()
	if c.factor != 1 {
		t.Errorf("doubled then halved: %g", c.factor)
	}
	c.Half()
	c.Half()
	if c.factor != 0.5 {
		t.Errorf("twice halved: %g, want 0.5 (no less)", c.factor)
	}
}

// taps taps along with g from start, n times.
func taps(g grid, start float64, n int) func(c *Clock, now float64) {
	period := 60 / g.bpm
	first := g.beatAtOrBefore(start) + period
	k := 0
	return func(c *Clock, now float64) {
		if k < n && now >= first+float64(k)*period {
			c.Tap(first + float64(k)*period) // the moment of the tap
			k++
		}
	}
}

func TestTapLocksAtOnce(t *testing.T) {
	tapped := grid{bpm: 118, first: 0.21}
	// No beat in the audio at all.
	states := runActing(t, DefaultConfig(), taps(tapped, 5, 4), segment{until: 30})
	smooth(t, states)
	lockedAt := -1.0
	for _, s := range states {
		if s.Mode == Locked && lockedAt < 0 {
			lockedAt = s.T
		}
	}
	if lockedAt < 0 || lockedAt > 5+5*60/118.0+0.05 {
		t.Fatalf("locked at %.2fs, want right after the fourth tap", lockedAt)
	}
	end := at(states, 30)
	if !end.Tapped || math.Abs(end.Rate*60-118) > 0.1 || math.Abs(beatError(end, tapped, 0)) > 0.01 {
		t.Errorf("tapped: %v, %.2f BPM, %.3f beats off the taps", end.Tapped, end.Rate*60, beatError(end, tapped, 0))
	}
	// Three taps aren't enough.
	states = runActing(t, DefaultConfig(), taps(tapped, 5, 3), segment{until: 10})
	if at(states, 10).Mode != Free {
		t.Error("three taps set a tempo")
	}
	// A pause starts a new run of taps.
	c, _ := New(DefaultConfig())
	for _, tt := range []float64{1, 1.5, 2, 5, 5.5, 6} {
		c.Tap(tt)
	}
	if c.tap != nil {
		t.Error("taps either side of a pause counted as one run")
	}
}

func TestTapHandsOverToTheTracker(t *testing.T) {
	// Tapped at 129 while the tracker heard nothing; then it finds 130,
	// close enough to take over.
	states := runActing(t, DefaultConfig(), taps(grid{bpm: 129, first: 0.37}, 2, 6),
		segment{until: 10},
		segment{until: 30, g: at130, confident: true})
	smooth(t, states)
	if !at(states, 9).Tapped {
		t.Error("not tapped before the tracker was confident")
	}
	end := at(states, 30)
	if end.Tapped || math.Abs(end.Rate*60-130) > 0.1 || math.Abs(beatError(end, at130, 0)) > 0.01 {
		t.Errorf("after the tracker agreed: tapped %v, %.2f BPM, %.3f beats off", end.Tapped, end.Rate*60, beatError(end, at130, 0))
	}
	// Tapped on the tracker's off-beats: the tracker takes over the tempo,
	// and the beat stays where the taps put it.
	off := grid{bpm: 130, first: 0.37 + 30/130.0}
	states = runActing(t, DefaultConfig(), taps(off, 12, 6), segment{until: 30, g: at130, confident: true})
	end = at(states, 30)
	if end.Tapped || !end.HalfBeat || math.Abs(beatError(end, off, 0)) > 0.01 {
		t.Errorf("tapped on the off-beat: tapped %v, half beat %v, %.3f beats off the taps", end.Tapped, end.HalfBeat, beatError(end, off, 0))
	}
}

func TestTapOverridesATrackerThatDisagrees(t *testing.T) {
	// The tracker is sure of 132; the DJ taps 99. The taps win until the
	// tracker's tempo moves (a new track).
	tapped := grid{bpm: 99, first: 0.1}
	states := runActing(t, DefaultConfig(), taps(tapped, 10, 5),
		segment{until: 30, g: grid{bpm: 132, first: 0.2}, confident: true},
		segment{until: 50, g: grid{bpm: 138, first: 0.2}, confident: true})
	smooth(t, states)
	if s := at(states, 29); !s.Tapped || math.Abs(s.Rate*60-99) > 0.2 {
		t.Errorf("tapped over a confident tracker: %v, %.1f BPM", s.Tapped, s.Rate*60)
	}
	if s := at(states, 50); s.Tapped || math.Abs(s.Rate*60-138) > 0.2 {
		t.Errorf("after a new track: tapped %v, %.1f BPM", s.Tapped, s.Rate*60)
	}
}

func TestBeatOne(t *testing.T) {
	// Locked: bars count afresh from the nearest beat.
	states := runActing(t, DefaultConfig(), once(15.1, (*Clock).beatOneAt), segment{until: 30, g: at130, confident: true})
	before, after := at(states, 15.1-1/fps), at(states, 15.1)
	if after.Epoch != before.Epoch+1 || math.Abs(after.Bar) > 1.0/8+0.01 {
		t.Errorf("beat one when locked: bar %g, epoch %d→%d", after.Bar, before.Epoch, after.Epoch)
	}
	end := at(states, 30)
	if origin := end.Beat - end.Bar*4; math.Abs(origin-math.Round(origin)) > 1e-9 {
		t.Errorf("bars count from beat %g, not a whole beat", origin)
	}
	if math.Abs(beatError(end, at130, 0)) > 0.01 {
		t.Error("beat one moved the beat")
	}
	smooth(t, states)

	// Free: from that very moment, and kept when the clock locks.
	states = runActing(t, DefaultConfig(), once(5, (*Clock).beatOneAt),
		segment{until: 10},
		segment{until: 30, g: at130, confident: true})
	pressed := at(states, 5)
	if pressed.Bar < 0 || pressed.Bar > pressed.Rate/fps/4+1e-9 {
		t.Errorf("beat one in free time: bar %g a frame later, want 0 then", pressed.Bar)
	}
	end = at(states, 30)
	origin := end.Beat - end.Bar*4
	if math.Abs(origin-math.Round(origin)) > 1e-9 || math.Abs(origin-pressed.Beat) > 0.5+1e-9 {
		t.Errorf("after locking, bars count from beat %g; beat one was at %g", origin, pressed.Beat)
	}
	smooth(t, states)
}

func (c *Clock) beatOneAt(float64) { c.BeatOne() }

func TestHalfBeat(t *testing.T) {
	shifted := grid{bpm: 130, first: 0.37 + 30/130.0}
	states := runActing(t, DefaultConfig(), once(10, func(c *Clock, _ float64) { c.HalfBeat() }),
		segment{until: 20, g: at130, confident: true},
		// The tracker places its grid afresh, a third of a beat on.
		segment{until: 30, g: grid{bpm: 130, first: 0.37 + 20/130.0}, confident: true})
	smooth(t, states)
	// Half a beat at the most correction there is takes about 4 bars.
	if s := at(states, 10+16*60/130.0); !s.HalfBeat || math.Abs(beatError(s, shifted, 0)) > 0.02 {
		t.Errorf("four bars after half beat: %v, %.3f beats off the moved grid", s.HalfBeat, beatError(s, shifted, 0))
	}
	if s := at(states, 30); s.HalfBeat || math.Abs(beatError(s, grid{bpm: 130, first: 0.37 + 20/130.0}, 0)) > 0.02 {
		t.Errorf("after the grid was placed afresh: half beat %v", s.HalfBeat)
	}
	c, _ := New(DefaultConfig())
	c.HalfBeat()
	c.HalfBeat()
	if c.shift != 0 {
		t.Error("half beat twice should undo it")
	}
}
