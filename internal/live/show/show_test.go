package show

import (
	"image/color"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/control"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/state"
	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
)

func kicks(bpm, lead, seconds float64) []float32 {
	n := int((lead + seconds) * beat.SampleRate)
	out := make([]float32, n)
	for at := lead + 0.1; at < lead+seconds; at += 60 / bpm {
		start := int(at * beat.SampleRate)
		for i := 0; i < beat.SampleRate*3/10 && start+i < n; i++ {
			t := float64(i) / beat.SampleRate
			out[start+i] += float32(0.9 * math.Sin(2*math.Pi*(50*t+60*(1-math.Exp(-t*30))/30)) * math.Exp(-t*12))
		}
	}
	return out
}

func testSet() *set.Set {
	m, _ := motion.Get("steady")
	g, _ := grade.Get("muted")
	sc := func(name string) set.Scene {
		return set.Scene{Name: name, Layout: set.Single, Images: []string{"a"}, Motion: m, FreeMotion: m,
			Grade: g, HoldBeats: 4, Seed: 1, Bars: 64, CrossfadeBeats: 4, Text: true}
	}
	return &set.Set{
		Path: "/sets/gig.yaml",
		Beat: beat.Config{MinBPM: 125, MaxBPM: 145}, Clock: clock.DefaultConfig(),
		PhraseBars: 16, End: set.Loop, Background: color.RGBA{A: 255},
		Text:   &set.Text{Words: "X", EveryBars: 64, Bars: 4},
		Scenes: []set.Scene{sc("opening"), sc("notebook"), sc("cutouts")},
	}
}

type logged struct {
	lines []string
}

func (l *logged) log(_ float64, line string) { l.lines = append(l.lines, line) }

func (l *logged) has(sub string) bool {
	for _, line := range l.lines {
		if strings.Contains(line, sub) {
			return true
		}
	}
	return false
}

// play runs sh at 60 frames a second from from to to seconds, calling
// each(t) before every frame.
func play(sh *Show, from, to float64, each func(t float64)) {
	for f := int(from * 60); f <= int(to*60); f++ {
		t := float64(f) / 60
		if each != nil {
			each(t)
		}
		sh.Frame(t, 64, 36)
	}
}

func TestActions(t *testing.T) {
	var l logged
	sh, err := New(testSet(), "/mixes/mix.wav", l.log)
	if err != nil {
		t.Fatal(err)
	}
	sh.Feed(kicks(132, 2, 40))
	wall := time.Unix(0, 0)
	play(sh, 0, 15, nil)
	if !l.has("locked") || !l.has(`scene 1/3 "opening"`) {
		t.Fatalf("log %q", l.lines)
	}

	// Director actions take effect in the next frame.
	for _, a := range []control.Action{control.Next, control.Hold, control.Blackout, control.IntensityUp, control.Text} {
		if sh.Act(a, wall) {
			t.Fatalf("%v quit", a)
		}
	}
	d := sh.Frame(15.02, 64, 36)
	if len(d.Scenes) != 2 || !l.has(`scene 2/3 "notebook"`) || !l.has("hold on") || !l.has("blackout on") {
		t.Errorf("after next, hold, blackout: %d scenes, log %q", len(d.Scenes), l.lines)
	}
	sh.Frame(15.5, 64, 36) // the text fades in over a beat
	st := sh.Status(wall)
	if st.SceneName != "notebook" || !st.Hold || !st.Blackout || st.Intensity != 1.1 || !st.TextShowing || !math.IsNaN(st.NextAt) {
		t.Errorf("status %+v", st)
	}
	sh.Act(control.Previous, wall)
	sh.Act(control.IntensityDown, wall)
	sh.Act(control.IntensityDown, wall)
	play(sh, 15.51, 16, nil)
	if st := sh.Status(wall); st.SceneName != "opening" || st.Intensity != 0.9 {
		t.Errorf("after previous: %+v", st)
	}

	// Clock actions.
	sh.Act(control.TempoDouble, wall)
	play(sh, 16.01, 20, nil)
	if st := sh.Status(wall); st.Factor != 2 || st.BPM < 250 || !l.has("tempo ×2") {
		t.Errorf("after ×2: %+v", st)
	}
	sh.Act(control.TempoHalf, wall)
	sh.Act(control.HalfBeat, wall)
	sh.Act(control.BeatOne, wall)
	play(sh, 20.01, 21, nil)
	if st := sh.Status(wall); st.Factor != 1 || !st.HalfBeat || st.Bar > 1 || !l.has("beat one") || !l.has("half a beat over") {
		t.Errorf("after ÷2, half beat, beat one: %+v", st)
	}

	// Taps along at 100 BPM, timed by the frames they land in.
	next := 21.2
	play(sh, 21.01, 25, func(tt float64) {
		if tt >= next {
			sh.Act(control.Tap, wall)
			next += 0.6
		}
	})
	if st := sh.Status(wall); !st.Tapped || math.Abs(st.BPM-100) > 3 {
		t.Errorf("after tapping 100: %+v", st)
	}
}

func TestQuit(t *testing.T) {
	sh, err := New(testSet(), "mix.wav", func(float64, string) {})
	if err != nil {
		t.Fatal(err)
	}
	sh.Frame(0, 64, 36)
	at := time.Unix(100, 0)
	if sh.Act(control.Quit, at) {
		t.Fatal("one Q quit")
	}
	if !sh.Status(at.Add(time.Second)).QuitArmed {
		t.Error("the status should say to press Q again")
	}
	if !sh.Act(control.Quit, at.Add(time.Second)) {
		t.Error("two Qs didn't quit")
	}
	if !sh.Act(control.QuitNow, at) {
		t.Error("Ctrl+C didn't quit")
	}
}

func TestStatus(t *testing.T) {
	sh, err := New(testSet(), "/mixes/mix.wav", func(float64, string) {})
	if err != nil {
		t.Fatal(err)
	}
	sh.Feed(kicks(132, 0, 5))
	if sh.Missing(10) == 0 {
		t.Error("nothing missing past the audio fed")
	}
	sh.Frame(4, 64, 36)
	st := sh.Status(time.Now())
	if st.Set != "/sets/gig.yaml" || st.Scenes != 3 || st.Look != "single · muted · steady" || st.Next != "notebook" ||
		st.Source != "/mixes/mix.wav" || st.Position != 4 || st.FreeBPM != 100 || st.Level == 0 || st.TextAt != 64 {
		t.Errorf("status %+v", st)
	}
}

func TestResumeAndState(t *testing.T) {
	var l logged
	sh, err := New(testSet(), "Scarlett", l.log)
	if err != nil {
		t.Fatal(err)
	}
	sh.Resume(state.State{Scene: 2, Hold: true, Intensity: 0.5, BPM: 131})
	sh.Frame(0, 64, 36)
	got := sh.State()
	want := state.State{Set: "/sets/gig.yaml", Scene: 2, Hold: true, Intensity: 0.5, BPM: 131}
	if got != want {
		t.Errorf("state %+v, want %+v", got, want)
	}
	if !l.has(`scene 3/3 "cutouts"`) {
		t.Errorf("log %q", l.lines)
	}
	// Once it locks, the tempo saved is the beat's.
	sh.Feed(kicks(128, 0, 30))
	play(sh, 0, 30, nil)
	if bpm := sh.State().BPM; math.Abs(bpm-128) > 1 {
		t.Errorf("saved tempo %g, want about 128", bpm)
	}
}

func TestWaitsForLoading(t *testing.T) {
	var l logged
	sh, err := New(testSet(), "mix.wav", l.log)
	if err != nil {
		t.Fatal(err)
	}
	sh.Ready(func(scene int) bool { return scene == 0 })
	sh.Frame(0, 64, 36)
	sh.Act(control.Next, time.Now())
	sh.Frame(0.1, 64, 36)
	if sh.State().Scene != 0 || !l.has(`scene 2/3 "notebook" is still loading`) {
		t.Errorf("scene %d, log %q", sh.State().Scene, l.lines)
	}
}
