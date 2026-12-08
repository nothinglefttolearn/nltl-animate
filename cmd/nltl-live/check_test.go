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
