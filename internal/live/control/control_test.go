package control

import (
	"testing"
	"time"
)

func TestForKey(t *testing.T) {
	for key, want := range map[string]Action{
		"right": Next, "left": Previous, "h": Hold, "H": Hold, "b": Blackout,
		"]": TempoDouble, "[": TempoHalf, "t": Tap, "1": BeatOne, "2": HalfBeat,
		"n": Text, "=": IntensityUp, "+": IntensityUp, "-": IntensityDown, "Q": Quit,
	} {
		if a, ok := ForKey(key); !ok || a != want {
			t.Errorf("%q: %v, want %v", key, a, want)
		}
	}
	if _, ok := ForKey("x"); ok {
		t.Error("x does something")
	}
}

func TestNames(t *testing.T) {
	// The names in docs/live.md's table of actions.
	for a, want := range map[Action]string{Next: "next", TempoDouble: "tempo_double", BeatOne: "beat_one", HalfBeat: "half_beat", IntensityDown: "intensity_down"} {
		if a.String() != want {
			t.Errorf("%d: %q, want %q", int(a), a.String(), want)
		}
	}
	for a := Next; a <= QuitNow; a++ {
		if _, ok := names[a]; !ok {
			t.Errorf("action %d has no name", int(a))
		}
	}
	if Action(99).String() != "Action(99)" {
		t.Error(Action(99).String())
	}
}

func TestQuitter(t *testing.T) {
	var q Quitter
	t0 := time.Unix(1000, 0)
	if q.Armed(t0) || q.Press(t0) {
		t.Fatal("one press quit")
	}
	if !q.Armed(t0.Add(time.Second)) {
		t.Error("not armed after one press")
	}
	if !q.Press(t0.Add(1900 * time.Millisecond)) {
		t.Error("two presses within 2 s didn't quit")
	}
	q = Quitter{}
	q.Press(t0)
	if q.Press(t0.Add(3 * time.Second)) {
		t.Error("two presses 3 s apart quit")
	}
	if !q.Press(t0.Add(4 * time.Second)) {
		t.Error("the late press should count as a first one")
	}
}
