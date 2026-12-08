package main

import (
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
		{playOptions{setPath: setPath}, "--audio is required"},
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
