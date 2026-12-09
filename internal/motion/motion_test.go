package motion

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func TestNamesSortedAndComplete(t *testing.T) {
	names := Names()
	if !slices.IsSorted(names) || len(names) != len(BuiltIn) {
		t.Fatalf("Names() = %v", names)
	}
	for _, n := range names {
		m, ok := Get(n)
		if !ok || m.Name != n {
			t.Errorf("Get(%q) = %+v, %v; map key and Name must match", n, m, ok)
		}
		if err := m.Validate(); err != nil {
			t.Errorf("built-in %s invalid: %v", n, err)
		}
	}
	if _, ok := Get(Default); !ok {
		t.Errorf("default %q is not a built-in", Default)
	}
	if _, ok := Get("does-not-exist"); ok {
		t.Error("Get returned ok for unknown motion")
	}
}

func TestStillDoesNotMove(t *testing.T) {
	m, _ := Get("still")
	f := m.MoveFilter(1080, 1080, 120)
	if !strings.Contains(f, "z='1.0000+0.0000*") || !strings.Contains(f, "+0.0*sin") {
		t.Errorf("still should not zoom or shake: %s", f)
	}
	if got := m.PulseExpr(120); !strings.HasPrefix(got, "0.0000*") {
		t.Errorf("still should not pulse: %s", got)
	}
}

func TestMoveFilter(t *testing.T) {
	m, _ := Get("steady") // breath 1% every 8 beats, shake 0.2%

	// 8 beats at 120 BPM = 4 s = 120 frames at 30 fps; shake every 2 beats = 30 frames.
	got := m.MoveFilter(1080, 1080, 120)
	for _, s := range []string{
		"scale=1080:1080:force_original_aspect_ratio=increase",
		"crop=1080:1080",
		"+0.0100*sin(2*PI*on/120.00)",
		"+2.2*sin(2*PI*on/30.00)", // 0.2% of 1080
		"s=1080x1080",
	} {
		if !strings.Contains(got, s) {
			t.Errorf("filter missing %q\n got: %s", s, got)
		}
	}

	// Without a BPM the beats run at AssumedBPM.
	if a, b := m.MoveFilter(1080, 1080, 0), m.MoveFilter(1080, 1080, AssumedBPM); a != b {
		t.Errorf("bpm 0 should match %d BPM:\n%s\n%s", AssumedBPM, a, b)
	}
	// Shake scales with the frame, so a grid tile shakes proportionally less.
	if tile := m.MoveFilter(360, 360, 120); !strings.Contains(tile, "+0.7*sin") {
		t.Errorf("tile shake should be 0.2%% of 360: %s", tile)
	}
}

// The crop-in leaves room for the shake at the breath's smallest zoom, so
// image edges never show.
func TestBaseZoomHidesEdges(t *testing.T) {
	for _, name := range Names() {
		m, _ := Get(name)
		minZoom := m.baseZoom() - m.Breath/100
		margin := (1 - 1/minZoom) / 2 // fraction of the frame on each side
		if margin+1e-9 < m.Shake/100 {
			t.Errorf("%s: margin %.4f smaller than shake %.4f", name, margin, m.Shake/100)
		}
		if minZoom < 1 {
			t.Errorf("%s: zoom dips below 1 (%.4f)", name, minZoom)
		}
	}
}

func TestPulseExpr(t *testing.T) {
	m, _ := Get("steady") // pulse 2% every 4 beats: 2 s at 120 BPM
	if got, want := m.PulseExpr(120), "0.0200*sin(2*PI*t/2.0000)"; got != want {
		t.Errorf("PulseExpr = %q, want %q", got, want)
	}
}

func TestSummary(t *testing.T) {
	m, _ := Get("steady")
	if got, want := m.Summary(), "1% breath every 8 beats, 0.2% shake, 2% pulse every 4 beats"; got != want {
		t.Errorf("Summary = %q, want %q", got, want)
	}
	shifting, _ := Get("shifting")
	if got, want := shifting.Summary(), "1% breath every 8 beats, 0.2% shake, 2% pulse every 4 beats, 15% shade"; got != want {
		t.Errorf("shifting Summary = %q, want %q", got, want)
	}
	still, _ := Get("still")
	if got := still.Summary(); got != "no breath, shake, pulse or shade" {
		t.Errorf("still Summary = %q", got)
	}
}

func TestValidate(t *testing.T) {
	base, _ := Get("steady")
	tests := []struct {
		name    string
		mutate  func(*Motion)
		wantErr []string
	}{
		{"valid", func(*Motion) {}, nil},
		{"missing name", func(m *Motion) { m.Name = "" }, []string{"name is required"}},
		{"zero beats", func(m *Motion) { m.BreathBeats, m.PulseBeats = 0, 0 }, []string{"breath_beats", "pulse_beats"}},
		{"out of range", func(m *Motion) { m.Breath, m.Shake, m.Pulse, m.Shade = 51, 11, 101, 51 }, []string{"breath", "shake", "pulse", "shade"}},
		{"negative", func(m *Motion) { m.Breath, m.Shake, m.Pulse, m.Shade = -1, -1, -1, -1 }, []string{"breath", "shake", "pulse", "shade"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := base
			tt.mutate(&m)
			err := m.Validate()
			if len(tt.wantErr) == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("expected error")
			}
			for _, s := range tt.wantErr {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("error missing %q: %v", s, err)
				}
			}
		})
	}
}

// shifting is steady with a shade, so the two only differ in brightness per
// image.
func TestShiftingIsSteadyWithShade(t *testing.T) {
	steady, _ := Get("steady")
	shifting, _ := Get("shifting")
	if shifting.Shade != 15 {
		t.Errorf("shifting shade = %g, want 15", shifting.Shade)
	}
	shifting.Name, shifting.Description, shifting.Shade = steady.Name, steady.Description, 0
	if shifting != steady {
		t.Errorf("shifting should be steady plus a shade:\n%+v\n%+v", shifting, steady)
	}
	for _, name := range Names() {
		if m, _ := Get(name); name != "shifting" && m.Shade != 0 {
			t.Errorf("%s has a shade; only shifting should", name)
		}
	}
}

// Every built-in dial is the main feature of at least one built-in, at a
// strength you clearly see.
func TestBuiltInsShowEveryDial(t *testing.T) {
	stars := map[string]func(Motion) bool{
		"deep breath":  func(m Motion) bool { return m.Breath >= 3 },
		"slow breath":  func(m Motion) bool { return m.BreathBeats >= 32 },
		"strong shake": func(m Motion) bool { return m.Shake >= 1 },
		"hard pulse":   func(m Motion) bool { return m.Pulse >= 10 },
		"fast pulse":   func(m Motion) bool { return m.PulseBeats <= 1 },
		"shade":        func(m Motion) bool { return m.Shade >= 10 },
		"flip":         func(m Motion) bool { return m.Flip >= 25 },
		"reframe":      func(m Motion) bool { return m.Reframe >= 50 },
	}
	for what, ok := range stars {
		if !slices.ContainsFunc(Names(), func(n string) bool { m, _ := Get(n); return ok(m) }) {
			t.Errorf("no built-in motion shows off %s", what)
		}
	}
}

func TestVarietyOff(t *testing.T) {
	still, _ := Get("still")
	s := still.Variety(7)
	if s.On() {
		t.Error("a motion without shade should give a Variety that is off")
	}
	if got := s.Gain(3, 0); got != 1 {
		t.Errorf("Gain with no shade = %v, want 1", got)
	}
	if (Variety{}).On() {
		t.Error("the zero Variety should be off")
	}
}

func TestVarietyGains(t *testing.T) {
	m, _ := Get("shifting") // 15%
	s := m.Variety(42)
	if !s.On() {
		t.Fatal("shifting should shade")
	}
	for _, period := range []int{0, 1, 2, 3, 7, 24, 100} {
		n := 50
		if period > 0 {
			n = 2 * period
		}
		var lighter, darker bool
		for i := -n; i < n; i++ {
			g := s.Gain(i, period)
			if g < 0.85 || g > 1.15 {
				t.Fatalf("period %d, gain %d = %v, outside 1±15%%", period, i, g)
			}
			lighter, darker = lighter || g > 1, darker || g < 1
			if g != s.Gain(i, period) {
				t.Fatalf("period %d: gain %d is not repeatable", period, i)
			}
			if period > 0 && s.Gain(i+period, period) != g {
				t.Fatalf("period %d: gain %d does not repeat", period, i)
			}
		}
		if (period == 0 || period >= 24) && (!lighter || !darker) {
			t.Errorf("period %d: want both lighter and darker shades", period)
		}
	}
	if s.Gain(0, 0) == m.Variety(43).Gain(0, 0) {
		t.Error("a different seed should give different shades")
	}
	if s.Gain(0, 0) == s.Gain(1, 0) {
		t.Error("consecutive appearances got the same shade")
	}
}

func TestPoseAtMatchesMoveFilter(t *testing.T) {
	m, _ := Get("steady") // breath 1% every 8 beats (120 frames at 120 BPM), shake 0.2%
	start := m.PoseAt(0, 1080, 1080, 120, 0)
	if start.Zoom != m.baseZoom() || start.X != 0 || math.Abs(start.Y-2.16) > 1e-9 {
		t.Errorf("frame 0 = %+v, want zoom %g, x 0, y 2.16 (sin 0, cos 0)", start, m.baseZoom())
	}
	// A quarter of the breath in, the zoom is at its widest.
	if got := m.PoseAt(30, 1080, 1080, 120, 0).Zoom; math.Abs(got-(m.baseZoom()+0.01)) > 1e-9 {
		t.Errorf("zoom at a quarter breath = %g", got)
	}
}

func TestPoseAtPhase(t *testing.T) {
	m, _ := Get("steady")
	// A phase is a head start: a quarter cycle ahead is a quarter breath
	// (30 frames) later.
	if a, b := m.PoseAt(0, 1080, 1080, 120, 0.25).Zoom, m.PoseAt(30, 1080, 1080, 120, 0).Zoom; math.Abs(a-b) > 1e-9 {
		t.Errorf("phase 0.25 zoom %g, want %g", a, b)
	}
	// A whole cycle changes nothing.
	if a, b := m.PoseAt(7, 1080, 1080, 120, 1), m.PoseAt(7, 1080, 1080, 120, 0); math.Abs(a.Zoom-b.Zoom) > 1e-9 || math.Abs(a.X-b.X) > 1e-9 {
		t.Errorf("phase 1 = %+v, phase 0 = %+v", a, b)
	}
	if still, _ := Get("still"); still.PoseAt(13, 1080, 1080, 120, 0.4) != (Pose{Zoom: 1}) {
		t.Error("still should not move at any phase")
	}
}

// poseAtBefore is PoseAt as it was before it was built on turns, kept to
// show the rebuild changed nothing.
func poseAtBefore(m Motion, frame, width, height, bpm int, phase float64) Pose {
	fpb := framesPerBeat(bpm)
	on := float64(frame)
	turn := func(periodFrames float64) float64 { return 2 * math.Pi * (on/periodFrames + phase) }
	shakePeriod := shakeBeats * fpb
	return Pose{
		Zoom: m.baseZoom() + m.Breath/100*math.Sin(turn(m.BreathBeats*fpb)),
		X:    m.Shake / 100 * float64(width) * math.Sin(turn(shakePeriod)),
		Y:    m.Shake / 100 * float64(height) * math.Cos(turn(shakePeriod*0.9)),
	}
}

func TestPoseAtUnchangedByTurns(t *testing.T) {
	for _, name := range Names() {
		m, _ := Get(name)
		for _, bpm := range []int{0, 125, 138} {
			for _, phase := range []float64{0, 1.0 / 3, 0.75} {
				for frame := range 2000 {
					got := m.PoseAt(frame, 1920, 1080, bpm, phase)
					want := poseAtBefore(m, frame, 1920, 1080, bpm, phase)
					if math.Abs(got.Zoom-want.Zoom) > 1e-12 || math.Abs(got.X-want.X) > 1e-9 || math.Abs(got.Y-want.Y) > 1e-9 {
						t.Fatalf("%s at %d BPM, phase %g, frame %d: %+v, want %+v", name, bpm, phase, frame, got, want)
					}
				}
			}
		}
	}
}

func TestPeriods(t *testing.T) {
	m, _ := Get("steady")
	want := Periods{Breath: 8, ShakeX: 2, ShakeY: 1.8, Pulse: 4}
	if got := m.Periods(); math.Abs(got.ShakeY-want.ShakeY) > 1e-12 || got.Breath != want.Breath || got.ShakeX != want.ShakeX || got.Pulse != want.Pulse {
		t.Errorf("steady periods = %+v, want %+v", got, want)
	}
}

func TestTurnsAt(t *testing.T) {
	m, _ := Get("steady")
	got := m.TurnsAt(4, 0.5)
	want := Turns{Breath: 4.0/8 + 0.5, ShakeX: 4.0/2 + 0.5, ShakeY: 4/1.8 + 0.5, Pulse: 4.0/4 + 0.5}
	if math.Abs(got.Breath-want.Breath) > 1e-12 || math.Abs(got.ShakeX-want.ShakeX) > 1e-12 ||
		math.Abs(got.ShakeY-want.ShakeY) > 1e-12 || math.Abs(got.Pulse-want.Pulse) > 1e-12 {
		t.Errorf("TurnsAt(4, 0.5) = %+v, want %+v", got, want)
	}
}

func TestPoseFromTurns(t *testing.T) {
	m, _ := Get("steady") // breath 1%, shake 0.2%
	p := m.PoseFromTurns(Turns{Breath: 0.25, ShakeX: 0.25, ShakeY: 0.5}, 1920, 1080)
	want := Pose{Zoom: m.baseZoom() + 0.01, X: 0.002 * 1920, Y: -0.002 * 1080}
	if math.Abs(p.Zoom-want.Zoom) > 1e-12 || math.Abs(p.X-want.X) > 1e-9 || math.Abs(p.Y-want.Y) > 1e-9 {
		t.Errorf("pose = %+v, want %+v", p, want)
	}
	// Whole turns change nothing, so turns can grow without bound.
	a := m.PoseFromTurns(Turns{Breath: 0.1, ShakeX: 0.2, ShakeY: 0.3}, 1920, 1080)
	b := m.PoseFromTurns(Turns{Breath: 1000.1, ShakeX: 2000.2, ShakeY: 3000.3}, 1920, 1080)
	if math.Abs(a.Zoom-b.Zoom) > 1e-9 || math.Abs(a.X-b.X) > 1e-6 || math.Abs(a.Y-b.Y) > 1e-6 {
		t.Errorf("whole turns moved the pose: %+v vs %+v", a, b)
	}
}

func TestPulseFromTurnMatchesPulseExpr(t *testing.T) {
	m, _ := Get("pound") // 12% pulse every beat
	if m.PulseExpr(120) != "0.1200*sin(2*PI*t/0.5000)" {
		t.Fatalf("PulseExpr changed: %s", m.PulseExpr(120))
	}
	// At 120 BPM, beat b is at t = b/2 seconds, so the expression is
	// 0.12*sin(2*PI*b).
	for _, beat := range []float64{0, 0.25, 0.5, 0.75, 3.1} {
		want := 0.12 * math.Sin(2*math.Pi*(beat/2)/0.5)
		if got := m.PulseFromTurn(m.TurnsAt(beat, 0).Pulse); math.Abs(got-want) > 1e-12 {
			t.Errorf("beat %g: pulse %g, want %g", beat, got, want)
		}
	}
	if still, _ := Get("still"); still.PulseFromTurn(0.25) != 0 {
		t.Error("still should not pulse")
	}
}
