package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	fontDirs = nil
	var out bytes.Buffer
	if err := check(&out, demoSet(t, "text:\n  words: HELLO\n")); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"2 scenes, 4 images; tempo 125–145 BPM, phrases of 16 bars, then loop",
		"1  one              single · 2 images · muted · steady · 8 bars",
		"2  two              layers · 2 images · muted · steady · 8 bars · contain",
		"every image decodes",
		"one pass is at least 0:28.4 at 135 BPM",
		"ok",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}

func TestCheckFindsBrokenImages(t *testing.T) {
	setPath := demoSet(t, "")
	if err := os.WriteFile(filepath.Join(filepath.Dir(setPath), "b.png"), []byte("not a png"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := check(&bytes.Buffer{}, setPath)
	if err == nil || !strings.Contains(err.Error(), "b.png") {
		t.Errorf("want b.png reported, got %v", err)
	}
}

func TestNotLive(t *testing.T) {
	setPath := demoSet(t, "")
	dir := filepath.Dir(setPath)
	yaml := "scenes:\n  - name: one\n    images: [a.png]\n    bars: 8\n" +
		"  - name: tiles\n    layout: grid\n    images: [a.png, b.png]\n    bars: 8\n" +
		"  - name: cars\n    layout: train\n    images: [a.png, b.png]\n    bars: 8\n"
	if err := os.WriteFile(setPath, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"check": check(&bytes.Buffer{}, setPath),
		"play":  (&playOptions{setPath: setPath, audio: filepath.Join(dir, "a.png")}).resolve(),
	} {
		if err == nil {
			t.Errorf("%s: grid and train should be refused", name)
			continue
		}
		for _, want := range []string{`scene "tiles": nltl-live can't play grid yet`, `scene "cars": nltl-live can't play train yet`} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: missing %q in %v", name, want, err)
			}
		}
		if strings.Contains(err.Error(), `"one"`) {
			t.Errorf("%s: single is fine: %v", name, err)
		}
	}
}
