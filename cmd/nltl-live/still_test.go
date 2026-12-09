package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestPNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for y := range 48 {
		for x := range 64 {
			img.SetRGBA(x, y, color.RGBA{uint8(x * 4), uint8(y * 5), 128, 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func runLive(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	cmd := newRootCmd()
	cmd.SetArgs(args)
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	err := cmd.Execute()
	return out.String(), err
}

func TestStill(t *testing.T) {
	setPath := demoSet(t, "text:\n  words: HELLO\n")
	fontDirs = nil // no fonts: the text is left out, with a warning
	out := filepath.Join(t.TempDir(), "s.png")
	msg, err := runLive(t, "still", "--scene", "two", "--beat", "3.5", "--size", "320x180", "--text", "-o", out, setPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "no text") || !strings.Contains(msg, `scene "two", beat 3.5`) {
		t.Errorf("output: %s", msg)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 320, 180) {
		t.Errorf("size %v", img.Bounds())
	}
}

// TestStillGridAndTrain draws the layouts nltl-live can't play yet: still
// renders on the CPU, so it shows them.
func TestStillGridAndTrain(t *testing.T) {
	setPath := demoSet(t, "")
	yaml := "scenes:\n  - name: tiles\n    layout: grid\n    images: [a.png, b.png]\n    tiles: mixed\n    motion: scattered\n    bars: 8\n" +
		"  - name: cars\n    layout: train\n    images: [a.png, b.png]\n    bars: 8\n"
	if err := os.WriteFile(setPath, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"tiles", "cars"} {
		out := filepath.Join(t.TempDir(), name+".png")
		if _, err := runLive(t, "still", "--scene", name, "--beat", "5", "--size", "320x180", "-o", out, setPath); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		f, err := os.Open(out)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds() != image.Rect(0, 0, 320, 180) {
			t.Errorf("%s: size %v", name, img.Bounds())
		}
	}
}

func TestStillErrors(t *testing.T) {
	setPath := demoSet(t, "")
	for _, c := range []struct {
		args    []string
		wantErr string
	}{
		{[]string{"--scene", "three"}, `no scene "three"`},
		{[]string{"--scene", "9"}, "no scene"},
		{[]string{"--size", "big"}, "size must be"},
		{[]string{"--beat", "-1"}, "--beat"},
	} {
		_, err := runLive(t, append(append([]string{"still"}, c.args...), setPath)...)
		if err == nil || !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("%v: want %q, got %v", c.args, c.wantErr, err)
		}
	}
}
