package status

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/control"
)

func snapshot() Snapshot {
	return Snapshot{
		Set: "/sets/gig-2027-01.yaml", Scene: 2, Scenes: 9, SceneName: "cutouts", Look: "layers · dream · slow-breath",
		Next: "notebook", NextAt: 64, Mode: clock.Locked, BPM: 132, FreeBPM: 100, Contrast: 6.1, Bar: 51.3, Factor: 1,
		Source: "/mixes/mix.wav", Position: 754, Level: 0.2, Intensity: 1, TextAt: 128,
	}
}

func TestView(t *testing.T) {
	at := time.Date(2026, 12, 8, 21, 47, 3, 0, time.UTC)
	v := View(snapshot(), []float64{0.01, 0.1, 0.5}, at, 0)
	for _, want := range []string{
		"nltl-live · gig-2027-01.yaml", "21:47:03",
		"3/9", "cutouts", "layers · dream · slow-breath",
		"next: notebook", "in 13 bars (phrase at bar 64)", "HOLD off",
		"LOCKED", "132.0 BPM", "confidence  6.1 ██████░░░░", "bar 51.3",
		"mix.wav at 12:34", "level ▂▅▇",
		"intensity 100%", "blackout off", "text at bar 128",
		"←/→ scene", "T tap",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("no %q in\n%s", want, v)
		}
	}
	for _, line := range strings.Split(strings.TrimRight(v, "\n"), "\n") {
		if n := len([]rune(line)); n > defaultWidth+2 {
			t.Errorf("%d columns: %q", n, line)
		}
	}
}

func TestViewStates(t *testing.T) {
	cases := []struct {
		change func(*Snapshot)
		want   []string
	}{
		{func(s *Snapshot) { s.Mode, s.BPM = clock.Free, 97.3 }, []string{"FREE · drifting around 100, now  97.3 BPM", "in 13 bars", "bar 51.3"}},
		{func(s *Snapshot) { s.Mode, s.Factor = clock.Free, 2 }, []string{"drifting around 200", "×2"}},
		{func(s *Snapshot) { s.Mode = clock.Coasting }, []string{"COASTING"}},
		{func(s *Snapshot) { s.Factor, s.Tapped, s.HalfBeat = 0.5, true, true }, []string{"÷2", "tapped", "½ beat"}},
		{func(s *Snapshot) { s.Hold = true }, []string{"held", "HOLD on"}},
		{func(s *Snapshot) { s.Next, s.NextAt = "", math.NaN() }, []string{"next: —", "stays on this scene"}},
		{func(s *Snapshot) { s.Next, s.NextAt = "", 80 }, []string{"next: —", "in 29 bars (phrase at bar 80)"}},
		{func(s *Snapshot) { s.Blackout, s.Intensity = true, 1.3 }, []string{"BLACKOUT on", "intensity 130%"}},
		{func(s *Snapshot) { s.TextShowing = true }, []string{"text showing"}},
		{func(s *Snapshot) { s.TextAt = math.NaN() }, []string{"no text"}},
		{func(s *Snapshot) { s.QuitArmed = true }, []string{"press Q again to quit"}},
		{func(s *Snapshot) { s.Source, s.InputLost = "Scarlett 2i2 USB", true }, []string{"Scarlett 2i2 USB LOST: looking for it every 2 s", "LOCKED"}},
	}
	for _, c := range cases {
		s := snapshot()
		c.change(&s)
		v := View(s, nil, time.Now(), 120)
		for _, w := range c.want {
			if !strings.Contains(v, w) {
				t.Errorf("no %q in\n%s", w, v)
			}
		}
	}
}

func TestMeter(t *testing.T) {
	if m := meter([]float64{0, 1e-9, 1, 2}); m != "▁▁██" {
		t.Errorf("meter %q", m)
	}
	long := make([]float64, 40)
	if n := len([]rune(meter(long))); n != levels {
		t.Errorf("meter %d wide", n)
	}
}

func TestModel(t *testing.T) {
	snap := snapshot()
	var sent []control.Action
	log := []string{"0:01.0  locked", "0:01.0  scene 1/9"}
	m := NewModel(func() Snapshot { return snap }, func() []string {
		out := log
		log = nil
		return out
	}, func(a control.Action) { sent = append(sent, a) })
	if m.Init() == nil {
		t.Error("no refresh")
	}
	var tm tea.Model = m
	snap.SceneName = "notebook"
	tm, cmd := tm.Update(tick{})
	if printed := fmt.Sprint(runBatch(cmd)); !strings.Contains(printed, "locked") || !strings.Contains(printed, "scene 1/9") {
		t.Errorf("log lines not printed: %s", printed)
	}
	for range 20 {
		tm, _ = tm.Update(tick{})
	}
	if v := tm.View(); !strings.Contains(v, "notebook") {
		t.Errorf("not refreshed:\n%s", v)
	}
	if n := len(tm.(Model).levels); n != levels {
		t.Errorf("%d levels kept", n)
	}
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100})
	tm, _ = tm.Update(tea.KeyMsg{Type: tea.KeyRight})
	tm, _ = tm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("]")})
	tm, _ = tm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	_, _ = tm.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	want := []control.Action{control.Next, control.TempoDouble, control.QuitNow}
	if len(sent) != len(want) {
		t.Fatalf("sent %v, want %v", sent, want)
	}
	for i := range want {
		if sent[i] != want[i] {
			t.Errorf("sent %v, want %v", sent, want)
		}
	}
	if tm.(Model).width != 100 {
		t.Error("width not taken")
	}
}

// runBatch runs a command, and each command in it if it's a batch, and
// returns their messages. (The refresh among them waits for its tick.)
func runBatch(cmd tea.Cmd) []tea.Msg {
	msg := cmd()
	b, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var out []tea.Msg
	for _, c := range b {
		out = append(out, c())
	}
	return out
}
