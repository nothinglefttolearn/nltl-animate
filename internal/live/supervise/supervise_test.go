package supervise

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// script runs the player with each exit in turn, a second apart.
type script struct {
	exits    []Exit
	resumes  []bool
	logged   []string
	now      time.Time
	stopping bool
	gap      time.Duration
}

func (s *script) config() Config {
	return Config{
		Run: func(resume bool) Exit {
			s.resumes = append(s.resumes, resume)
			s.now = s.now.Add(s.gap)
			e := s.exits[0]
			s.exits = s.exits[1:]
			return e
		},
		Stopping: func() bool { return s.stopping },
		Log:      func(l string) { s.logged = append(s.logged, l) },
		Now:      func() time.Time { return s.now },
		Sleep:    func(time.Duration) {},
	}
}

func TestRestartsAfterACrash(t *testing.T) {
	s := &script{gap: 30 * time.Second, exits: []Exit{{Code: 2}, {Code: -1, Signal: "segmentation fault"}, {Code: 0}}}
	if err := Loop(s.config()); err != nil {
		t.Fatal(err)
	}
	if len(s.resumes) != 3 || s.resumes[0] || !s.resumes[1] || !s.resumes[2] {
		t.Errorf("resumes %v: the first run afresh, the restarts resuming", s.resumes)
	}
	if len(s.logged) != 2 || !strings.Contains(s.logged[0], "crashed (exit code 2)") || !strings.Contains(s.logged[1], "killed by segmentation fault") {
		t.Errorf("log %q", s.logged)
	}
}

func TestStops(t *testing.T) {
	for name, s := range map[string]*script{
		"quit":                {exits: []Exit{{Code: 0}}},
		"interrupted":         {exits: []Exit{{Code: -1, Signal: "interrupt"}}},
		"terminated":          {exits: []Exit{{Code: -1, Signal: "terminated"}}},
		"supervisor stopping": {exits: []Exit{{Code: 2}}, stopping: true},
	} {
		if err := Loop(s.config()); err != nil || len(s.resumes) != 1 {
			t.Errorf("%s: %v after %d runs", name, err, len(s.resumes))
		}
	}
	s := &script{exits: []Exit{{Code: 1}}}
	if err := Loop(s.config()); !errors.Is(err, ErrStartup) {
		t.Errorf("a mistake in what it was given: %v", err)
	}
	s = &script{exits: []Exit{{Err: errors.New("no such file")}}}
	if err := Loop(s.config()); err == nil || err.Error() != "no such file" {
		t.Errorf("couldn't start: %v", err)
	}
	// Exit code 1 after a restart (the input is gone, say) is a crash
	// like any other.
	s = &script{gap: time.Minute, exits: []Exit{{Code: 2}, {Code: 1}, {Code: 0}}}
	if err := Loop(s.config()); err != nil || len(s.resumes) != 3 {
		t.Errorf("exit 1 when resuming: %v after %d runs", err, len(s.resumes))
	}
}

func TestGivesUp(t *testing.T) {
	// Five crashes within a minute: no more.
	s := &script{gap: 10 * time.Second}
	for range 10 {
		s.exits = append(s.exits, Exit{Code: 2})
	}
	err := Loop(s.config())
	if err == nil || !strings.Contains(err.Error(), "crashed 5 times in 1m0s") || len(s.resumes) != 5 {
		t.Errorf("%v after %d runs", err, len(s.resumes))
	}
	// Crashes spread out keep being restarted.
	s = &script{gap: 20 * time.Second}
	for range 12 {
		s.exits = append(s.exits, Exit{Code: 2})
	}
	s.exits = append(s.exits, Exit{Code: 0})
	if err := Loop(s.config()); err != nil || len(s.resumes) != 13 {
		t.Errorf("spread out: %v after %d runs", err, len(s.resumes))
	}
}
