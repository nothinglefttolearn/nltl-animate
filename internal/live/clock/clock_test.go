package clock

import (
	"math"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
)

const fps = 60.0

// grid is a true beat grid: beats at first, first+60/bpm, ...
type grid struct{ bpm, first float64 }

func (g grid) beatAtOrBefore(t float64) float64 {
	period := 60 / g.bpm
	return g.first + math.Floor((t-g.first)/period)*period
}

// phase is how far through a beat the grid is at t: 0 on a beat.
func (g grid) phase(t float64) float64 {
	b := (t - g.first) * g.bpm / 60
	return b - math.Floor(b)
}

// segment is a stretch of what the tracker reports.
type segment struct {
	until     float64 // seconds
	g         grid    // zero: no tempo known
	confident bool
}

// run drives a clock at fps through the segments, observing a snapshot
// every half second as the tracker would, and returns every frame's state.
func run(t *testing.T, cfg Config, segments ...segment) []State {
	t.Helper()
	return runActing(t, cfg, nil, segments...)
}

// runActing is run, calling act (if not nil) before every frame's Advance.
func runActing(t *testing.T, cfg Config, act func(c *Clock, now float64), segments ...segment) []State {
	t.Helper()
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var states []State
	nextSnap := 0.5
	seg := 0
	for frame := 0; ; frame++ {
		now := float64(frame) / fps
		for seg < len(segments) && now > segments[seg].until {
			seg++
		}
		if seg == len(segments) {
			return states
		}
		for nextSnap <= now {
			s := segments[seg]
			snap := beat.Snapshot{At: nextSnap, BPM: s.g.bpm, Confident: s.confident}
			if s.g.bpm > 0 {
				snap.BeatAt = s.g.beatAtOrBefore(nextSnap)
			}
			c.Observe(snap)
			nextSnap += 0.5
		}
		if act != nil {
			act(c, now)
		}
		states = append(states, c.Advance(now))
	}
}

func at(states []State, t float64) State {
	return states[min(len(states)-1, int(math.Round(t*fps)))]
}

// beatError is how far the clock's beat is from the grid's at s.T, in beats,
// the short way round.
func beatError(s State, g grid, offset float64) float64 {
	d := g.phase(s.T+offset) - (s.Beat - math.Floor(s.Beat))
	return d - math.Round(d)
}

var at130 = grid{bpm: 130, first: 0.37}

func TestStartsFree(t *testing.T) {
	cfg := DefaultConfig()
	for _, s := range run(t, cfg, segment{until: 30}) {
		if s.Mode != Free || s.FreeWeight != 1 {
			t.Fatalf("at %.2fs: mode %v, free weight %g; want free", s.T, s.Mode, s.FreeWeight)
		}
		if bpm := s.Rate * 60; bpm < 75-1e-9 || bpm > 125+1e-9 {
			t.Fatalf("at %.2fs free tempo %g, want 100 ±25%%", s.T, bpm)
		}
	}
}

func TestFreeTimeDrifts(t *testing.T) {
	states := run(t, DefaultConfig(), segment{until: 120})
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, s := range states {
		lo, hi = min(lo, s.Rate*60), max(hi, s.Rate*60)
	}
	if hi-lo < 15 {
		t.Errorf("free tempo only ranged %.1f–%.1f over two minutes", lo, hi)
	}
	other := run(t, Config{FreeBPM: 100, Wander: 0.25, Seed: 9}, segment{until: 10})
	if at(other, 10).Beat == at(states, 10).Beat {
		t.Error("a different seed should drift differently")
	}
}

func TestLocksAfterTwoConfidentBars(t *testing.T) {
	states := run(t, DefaultConfig(), segment{until: 30, g: at130, confident: true})
	twoBars := 8 * 60 / 130.0 // 3.69 s after the first confident snapshot at 0.5 s
	for _, s := range states {
		if s.T < 0.5+twoBars-1e-9 && s.Mode != Free {
			t.Fatalf("locked at %.2fs, before two bars of confidence", s.T)
		}
		if s.T > 0.5+twoBars+0.5 && s.Mode != Locked {
			t.Fatalf("still %v at %.2fs", s.Mode, s.T)
		}
	}
	// While confirming, free time already moved onto the beat, so locking
	// needs no catching up: close at the lock, settled a bar later.
	lockedAt := -1.0
	for _, s := range states {
		if s.Mode == Locked && lockedAt < 0 {
			lockedAt = s.T
			if e := beatError(s, at130, 0); math.Abs(e) > 0.1 || math.Abs(s.Rate*60-130) > 3 {
				t.Errorf("at the lock (%.2fs): %.3f beats off, %.1f BPM", s.T, e, s.Rate*60)
			}
		}
		if lockedAt >= 0 && s.T > lockedAt+4*60/130.0 && math.Abs(beatError(s, at130, 0)) > 0.03 {
			t.Fatalf("a bar after locking (%.2fs): %.3f beats off", s.T, beatError(s, at130, 0))
		}
	}
	end := at(states, 30)
	if math.Abs(end.Rate*60-130) > 0.1 || math.Abs(beatError(end, at130, 0)) > 0.005 {
		t.Errorf("after 25 s locked: %.2f BPM, %.3f beats off the grid", end.Rate*60, beatError(end, at130, 0))
	}
	if end.FreeWeight != 0 {
		t.Errorf("free weight %g when locked", end.FreeWeight)
	}
	// Whole beats now fall on the grid's beats (checked above), and bars
	// count from one of them: the bar origin is a whole beat.
	if origin := end.Beat - end.Bar*4; math.Abs(origin-math.Round(origin)) > 1e-9 {
		t.Errorf("bars count from beat %g, not a whole beat", origin)
	}
}

func TestEasesOntoTheGridWithinAFewBars(t *testing.T) {
	states := run(t, DefaultConfig(), segment{until: 40, g: at130, confident: true})
	var lockedAt float64
	for _, s := range states {
		if s.Mode == Locked {
			lockedAt = s.T
			break
		}
	}
	// However far off free time left it, 6 bars later it's on the beat.
	for _, s := range states {
		if s.T > lockedAt+6*4*60/130.0 && math.Abs(beatError(s, at130, 0)) > 0.02 {
			t.Fatalf("at %.2fs, %.1f s after locking: %.3f beats off", s.T, s.T-lockedAt, beatError(s, at130, 0))
		}
	}
}

func TestOffsetShowsBeatsEarly(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Offset = 0.05
	end := at(run(t, cfg, segment{until: 30, g: at130, confident: true}), 30)
	if e := beatError(end, at130, 0.05); math.Abs(e) > 0.005 {
		t.Errorf("%.3f beats off the grid shifted 50 ms early", e)
	}
	if e := beatError(end, at130, 0); math.Abs(e) < 0.1 {
		t.Errorf("only %.3f beats off the unshifted grid; the offset did nothing", e)
	}
}

func TestCoastsThenGoesFree(t *testing.T) {
	states := run(t, DefaultConfig(),
		segment{until: 20, g: at130, confident: true},
		segment{until: 60, g: at130}, // tempo remembered, no beat
	)
	fourBars := 16 * 60 / 130.0 // 7.4 s
	for _, s := range states {
		switch {
		case s.T > 20.6 && s.T < 20+fourBars-0.1:
			if s.Mode != Coasting || math.Abs(s.Rate*60-130) > 0.01 {
				t.Fatalf("at %.2fs: %v at %.2f BPM, want coasting at 130", s.T, s.Mode, s.Rate*60)
			}
			if s.FreeWeight != 0 {
				t.Fatalf("at %.2fs: free weight %g while coasting from locked", s.T, s.FreeWeight)
			}
		case s.T > 20.6+fourBars:
			if s.Mode != Free {
				t.Fatalf("at %.2fs: %v, want free four bars after the beat went", s.T, s.Mode)
			}
		}
	}
	if s := at(states, 59); s.FreeWeight != 1 || s.Rate*60 < 75 || s.Rate*60 > 125 {
		t.Errorf("long after going free: weight %g, %.1f BPM", s.FreeWeight, s.Rate*60)
	}
}

func TestShortBreakStaysLocked(t *testing.T) {
	states := run(t, DefaultConfig(),
		segment{until: 20, g: at130, confident: true},
		segment{until: 23, g: at130}, // under two bars
		segment{until: 40, g: at130, confident: true},
	)
	before := at(states, 19.9)
	for _, s := range states {
		if s.T > 20 && s.Mode == Free {
			t.Fatalf("went free at %.2fs during a short break", s.T)
		}
	}
	end := at(states, 40)
	if end.Mode != Locked || math.Abs(beatError(end, at130, 0)) > 0.005 {
		t.Errorf("after the break: %v, %.3f beats off", end.Mode, beatError(end, at130, 0))
	}
	// The bar count carried on: no new origin.
	if got, want := end.Bar-before.Bar, (end.Beat-before.Beat)/4; math.Abs(got-want) > 1e-9 {
		t.Errorf("bars moved %g over %g beats' worth", got, want*4)
	}
}

func TestFollowsATempoChange(t *testing.T) {
	at134 := grid{bpm: 134, first: 30.2}
	end := at(run(t, DefaultConfig(),
		segment{until: 30, g: at130, confident: true},
		segment{until: 60, g: at134, confident: true},
	), 60)
	if math.Abs(end.Rate*60-134) > 0.1 || math.Abs(beatError(end, at134, 0)) > 0.005 {
		t.Errorf("after moving to 134: %.2f BPM, %.3f beats off", end.Rate*60, beatError(end, at134, 0))
	}
}

// Whatever the tracker does, the beat only moves forward, smoothly: no
// jumps in position, and the speed never lurches.
func TestNeverJumps(t *testing.T) {
	states := run(t, DefaultConfig(),
		segment{until: 10},
		segment{until: 25, g: at130, confident: true},
		segment{until: 27, g: at130},
		segment{until: 40, g: grid{bpm: 141, first: 27.05}, confident: true},
		segment{until: 60, g: grid{bpm: 141, first: 27.05}},
		segment{until: 80, g: grid{bpm: 126, first: 60.4}, confident: true},
		segment{until: 95},
	)
	for i := 1; i < len(states); i++ {
		a, b := states[i-1], states[i]
		dt := b.T - a.T
		if d := b.Beat - a.Beat; d < 0 || math.Abs(d-b.Rate*dt) > 1e-9 {
			t.Fatalf("at %.3fs the beat moved %g, not %g at %g beats/s", b.T, d, b.Rate*dt, b.Rate)
		}
		// Speed changes come from the glide (a fraction of the gap per
		// frame) and the phase correction (at most 8% when it switches on or
		// off); neither is a jump in position.
		if rel := math.Abs(b.Rate-a.Rate) / a.Rate; rel > 0.10 {
			t.Fatalf("at %.3fs the speed changed by %.0f%% in one frame (%v → %v)", b.T, rel*100, a.Mode, b.Mode)
		}
		if math.Abs(b.FreeWeight-a.FreeWeight) > dt/freeFadeSeconds+1e-9 {
			t.Fatalf("at %.3fs the free weight jumped %g → %g", b.T, a.FreeWeight, b.FreeWeight)
		}
	}
}

func TestConfigValidate(t *testing.T) {
	for _, bad := range []Config{{}, {FreeBPM: 100, Wander: -0.1}, {FreeBPM: 100, Wander: 1}, {FreeBPM: 100, Offset: 2}} {
		if _, err := New(bad); err == nil {
			t.Errorf("%+v: no error", bad)
		}
	}
	if err := DefaultConfig().Validate(); err != nil {
		t.Error(err)
	}
}

func TestModeString(t *testing.T) {
	for m, want := range map[Mode]string{Free: "free", Locked: "locked", Coasting: "coasting", Mode(7): "Mode(7)"} {
		if m.String() != want {
			t.Errorf("%d: %q, want %q", int(m), m.String(), want)
		}
	}
}
