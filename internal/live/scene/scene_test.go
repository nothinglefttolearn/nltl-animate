package scene

import (
	"math"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
)

func get(t *testing.T, name string) motion.Motion {
	t.Helper()
	m, ok := motion.Get(name)
	if !ok {
		t.Fatalf("no motion %s", name)
	}
	return m
}

// With a steady clock, the oscillators give exactly nltl-animate's motion.
func TestOscillatorsMatchAFixedTempo(t *testing.T) {
	m := get(t, "restless")
	var o Oscillators
	beat := 0.0
	for range 500 {
		o.Advance(0.137, m.Periods())
		beat += 0.137
		want := m.TurnsAt(beat, 0)
		got := o.Turns(0)
		if math.Abs(got.Breath-want.Breath) > 1e-9 || math.Abs(got.ShakeY-want.ShakeY) > 1e-9 || math.Abs(got.Pulse-want.Pulse) > 1e-9 {
			t.Fatalf("at beat %g: %+v, want %+v", beat, got, want)
		}
	}
	if p := o.Turns(0.25); math.Abs(p.Breath-o.Turns(0).Breath-0.25) > 1e-12 {
		t.Error("a phase should offset every cycle")
	}
}

// Changing the periods mid-cycle changes speed, not position.
func TestChangingPeriodsDoesntJump(t *testing.T) {
	a, b := get(t, "steady"), get(t, "drift") // breath every 8 beats, then 32
	var o Oscillators
	for range 37 {
		o.Advance(0.1, a.Periods())
	}
	before := a.PoseFromTurns(o.Turns(0), 1920, 1080)
	o.Advance(0.001, b.Periods())
	after := a.PoseFromTurns(o.Turns(0), 1920, 1080)
	if math.Abs(after.Zoom-before.Zoom) > 1e-5 || math.Abs(after.X-before.X) > 0.01 {
		t.Errorf("pose jumped: %+v → %+v", before, after)
	}
}

func TestBlend(t *testing.T) {
	a, b := get(t, "steady"), get(t, "drift")
	if Blend(a, b, 0) != a {
		t.Error("weight 0 should be a")
	}
	end := Blend(a, b, 1)
	if end.Breath != b.Breath || end.BreathBeats != b.BreathBeats || end.Pulse != b.Pulse || end.Name != a.Name {
		t.Errorf("weight 1 = %+v", end)
	}
	if mid := Blend(a, b, 0.5); mid.Breath != (a.Breath+b.Breath)/2 || mid.BreathBeats != (a.BreathBeats+b.BreathBeats)/2 {
		t.Errorf("weight 0.5 = %+v", mid)
	}
	if FreeMotion(get(t, "pound")).Pulse != 0 {
		t.Error("free motion should have no pulse")
	}
}

func TestPlace(t *testing.T) {
	// No movement at zoom 1: the image fills the frame exactly.
	if q := Place(motion.Pose{Zoom: 1}, 1920, 1080); q != (Quad{0, 0, 1920, 1080}) {
		t.Errorf("still: %+v", q)
	}
	// Zoomed in 10% about the center.
	q := Place(motion.Pose{Zoom: 1.1}, 1920, 1080)
	if math.Abs(q.Left+96) > 1e-9 || math.Abs(q.Top+54) > 1e-9 || math.Abs(q.Width-2112) > 1e-9 {
		t.Errorf("zoomed: %+v", q)
	}
	// Moving the view right moves the image left.
	if q := Place(motion.Pose{Zoom: 1, X: 10}, 1920, 1080); q.Left != -10 {
		t.Errorf("shifted: %+v", q)
	}
	// The motion's crop-in always keeps the image's edges out of view.
	m := get(t, "nervous")
	var o Oscillators
	for range 2000 {
		o.Advance(0.05, m.Periods())
		q := Place(m.PoseFromTurns(o.Turns(0), 1920, 1080), 1920, 1080)
		if q.Left > 0 || q.Top > 0 || q.Left+q.Width < 1920 || q.Top+q.Height < 1080 {
			t.Fatalf("an edge shows: %+v", q)
		}
	}
}

func TestPlayerFollowsTheClock(t *testing.T) {
	m := get(t, "pound") // 12% pulse every beat
	g, _ := grade.Get("muted")
	p := NewPlayer(Single{Motion: m, FreeMotion: FreeMotion(m), Grade: g})
	// Locked: a quarter beat in, the pulse is at its brightest.
	p.Frame(clock.State{Beat: 0}, 1920, 1080)
	if f := p.Frame(clock.State{Beat: 0.25}, 1920, 1080); math.Abs(f.Look.Brightness-0.12) > 1e-9 {
		t.Errorf("pulse a quarter beat in: %g", f.Look.Brightness)
	}
	if f := p.Frame(clock.State{Beat: 0.25}, 1920, 1080); f.Look.Contrast != 1.15 || f.Look.BlurNu == 0 {
		t.Errorf("muted look: %+v", f.Look)
	}
	// Free: no pulse at all.
	if f := p.Frame(clock.State{Beat: 1.25, FreeWeight: 1}, 1920, 1080); f.Look.Brightness != 0 {
		t.Errorf("pulse in free time: %g", f.Look.Brightness)
	}
	// Half way to free: half the pulse.
	if f := p.Frame(clock.State{Beat: 2.25, FreeWeight: 0.5}, 1920, 1080); math.Abs(f.Look.Brightness-0.06) > 1e-9 {
		t.Errorf("pulse half free: %g", f.Look.Brightness)
	}
	// The clock never goes back, but if a state repeats nothing moves.
	a := p.Frame(clock.State{Beat: 3}, 1920, 1080)
	if b := p.Frame(clock.State{Beat: 3}, 1920, 1080); a != b {
		t.Error("the same beat twice should give the same frame")
	}
}
