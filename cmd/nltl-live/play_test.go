package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// demoSet writes a small Set with real images and returns its path.
func demoSet(t *testing.T, extra string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"a.png", "b.png"} {
		writeTestPNG(t, filepath.Join(dir, name))
	}
	yaml := extra + "scenes:\n  - name: one\n    images: [a.png, b.png]\n    bars: 8\n  - name: two\n    layout: layers\n    images: [a.png, b.png]\n    fit: contain\n    bars: 8\n"
	p := filepath.Join(dir, "set.yaml")
	if err := os.WriteFile(p, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPlayResolve(t *testing.T) {
	setPath := demoSet(t, "")
	audio := filepath.Join(filepath.Dir(setPath), "mix.wav")
	if err := os.WriteFile(audio, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	o := playOptions{audio: audio, setPath: setPath}
	if err := o.resolve(); err != nil {
		t.Fatal(err)
	}
	if len(o.set.Scenes) != 2 {
		t.Errorf("set %+v", o.set)
	}
	for _, c := range []struct {
		o       playOptions
		wantErr string
	}{
		{playOptions{audio: audio, input: "2i2", setPath: setPath}, "--input is for playing live"},
		{playOptions{setPath: setPath, display: -1}, "--display must be 1 or more"},
		{playOptions{audio: "nope.wav", setPath: setPath}, "nope.wav"},
		{playOptions{audio: audio, setPath: "nope.yaml"}, "nope.yaml"},
	} {
		if err := c.o.resolve(); err == nil || !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("want %q, got %v", c.wantErr, err)
		}
	}
}

func TestIsTerminal(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "x")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if isTerminal(f) {
		t.Error("a file is not a terminal")
	}
}

func TestPlayLive(t *testing.T) {
	setPath := demoSet(t, "")
	o := playOptions{setPath: setPath, input: "2i2", display: 2}
	if err := o.resolve(); err != nil || !o.live() {
		t.Errorf("live: %v, %v", o.live(), err)
	}
}

func TestChooseDisplay(t *testing.T) {
	for _, c := range []struct {
		n, display int
		live       bool
		want       int
		err        string
	}{
		{2, 0, true, 1, ""},   // live: the last, the projector
		{2, 0, false, -1, ""}, // rehearsing: a window
		{2, 1, true, 0, ""},
		{1, 1, false, 0, ""},
		{2, 3, true, -1, "no display 3: there are 2"},
		{0, 0, true, -1, "no displays"},
	} {
		got, err := chooseDisplay(c.n, c.display, c.live)
		if got != c.want || (err == nil) != (c.err == "") || err != nil && !strings.Contains(err.Error(), c.err) {
			t.Errorf("%+v: %d, %v", c, got, err)
		}
	}
}

func TestCaffeinateArgs(t *testing.T) {
	if got := strings.Join(caffeinateArgs(42), " "); got != "-dis -w 42" {
		t.Errorf("caffeinate %s", got)
	}
}

func TestChildArgs(t *testing.T) {
	args := []string{"play", "gig.yaml", "--input", "2i2"}
	if got := strings.Join(childArgs(args, false), " "); got != "play gig.yaml --input 2i2 --child" {
		t.Errorf("first run: %s", got)
	}
	if got := strings.Join(childArgs(args, true), " "); got != "play gig.yaml --input 2i2 --child --resume" {
		t.Errorf("restart: %s", got)
	}
	if len(args) != 4 {
		t.Error("changed the supervisor's own arguments")
	}
	live := playOptions{}
	if !live.supervised() {
		t.Error("live should be supervised")
	}
	live.child = true
	if live.supervised() || (playOptions{audio: "mix.wav"}).supervised() {
		t.Error("the child and rehearsals aren't supervised")
	}
}

func TestExitCode(t *testing.T) {
	if exitCode(errors.New("no such Set")) != 1 || exitCode(fmt.Errorf("x: %w", playingError{errors.New("GPU")})) != 3 {
		t.Error("exit codes")
	}
	if (playingError{errors.New("GPU")}).Error() != "GPU" {
		t.Error("message")
	}
}
