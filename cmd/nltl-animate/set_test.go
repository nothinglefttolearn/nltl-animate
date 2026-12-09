package main

import (
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// testSet writes a Set with a scene of every layout next to two images,
// and returns its path.
func testSet(t *testing.T, extra string) string {
	t.Helper()
	dir := t.TempDir()
	writePNG(t, dir, "red.png", color.RGBA{R: 255, A: 255})
	writePNG(t, dir, "half.png", color.RGBA{G: 128, A: 128})
	yaml := extra + `phrase_bars: 4
scenes:
  - name: one
    images: [red.png, half.png]
    bars: 2
  - name: tiles
    layout: grid
    images: [red.png, half.png]
    tiles: mixed
    n: 2
    bars: 2
  - name: cars
    layout: train
    images: [red.png, half.png]
    bars: 2
  - name: stack
    layout: layers
    images: [red.png, half.png]
    bars: 2
`
	p := filepath.Join(dir, "gig.yaml")
	if err := os.WriteFile(p, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSetFollowsTheAudio(t *testing.T) {
	setPath := testSet(t, "")
	audio := filepath.Join(filepath.Dir(setPath), "mix.wav")
	if err := os.WriteFile(audio, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	args, stdin := runCLI(t, "set", "--size", "64x36", audio, setPath)
	if got := argAfter(args, "-video_size"); got != "64x36" {
		t.Errorf("-video_size %q", got)
	}
	if got := argAfter(args, "-filter_complex"); got != "[0:v]null[v]" {
		t.Errorf("the look is drawn before ffmpeg, got filter %q", got)
	}
	want := filepath.Join(filepath.Dir(audio), "nltl_animate_set_gig_audio_"+stamp+".mp4")
	if got := args[len(args)-1]; got != want {
		t.Errorf("output %s, want %s", got, want)
	}
	if !strings.Contains(strings.Join(args, " "), "-i "+audio) {
		t.Errorf("no audio input in %v", args)
	}
	// The fake audio lasts 1 s: 30 frames.
	if stdin != strconv.Itoa(30*64*36*4) {
		t.Errorf("%s bytes of frames, want 30 frames", stdin)
	}
}

func TestSetWithoutAudio(t *testing.T) {
	setPath := testSet(t, "")
	args, stdin := runCLI(t, "set", "--no-audio", "--bpm", "120", "--size", "32x18", setPath)
	// Four scenes of 2 bars, each waiting for a 4-bar phrase: 16 bars of
	// 2 s.
	frames, _ := strconv.Atoi(argAfter(args, "-frames:v"))
	if frames < 32*30-1 || frames > 32*30+1 {
		t.Errorf("-frames:v %d, want one pass, about %d", frames, 32*30)
	}
	if stdin != strconv.Itoa(frames*32*18*4) {
		t.Errorf("%s bytes of frames, want %d frames", stdin, frames)
	}
	if strings.Contains(strings.Join(args, " "), "1:a") {
		t.Error("a silent video has no audio")
	}
	if got, want := args[len(args)-1], filepath.Join(filepath.Dir(setPath), "nltl_animate_set_gig_noaudio_"+stamp+".mp4"); got != want {
		t.Errorf("output %s, want %s", got, want)
	}

	args, _ = runCLI(t, "set", "--no-audio", "--bpm", "120", "--size", "32x18", "--length", "2s", "--overwrite", setPath)
	if got := argAfter(args, "-frames:v"); got != "60" {
		t.Errorf("--length 2s: -frames:v %s", got)
	}
}

func TestSetLengthCutsTheAudio(t *testing.T) {
	setPath := testSet(t, "")
	audio := filepath.Join(filepath.Dir(setPath), "mix.wav")
	if err := os.WriteFile(audio, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	args, _ := runCLI(t, "set", "--size", "32x18", "--bpm", "128", "--length", "500ms", audio, setPath)
	if got := argAfter(args, "-t"); got != "0.500" {
		t.Errorf("-t %s, want 0.500", got)
	}
	args, _ = runCLI(t, "set", "--size", "32x18", "--length", "1h", "--overwrite", audio, setPath)
	if got := argAfter(args, "-t"); got != "1.000" {
		t.Errorf("--length past the audio: -t %s, want the audio's 1.000", got)
	}
}

func TestSetText(t *testing.T) {
	old := setFontDirs
	setFontDirs = nil
	t.Cleanup(func() { setFontDirs = old })
	setPath := testSet(t, "text:\n  words: NLTL\n")
	fakeFFmpeg(t)
	useTestTime(t)
	var out strings.Builder
	cmd := newRootCmd()
	cmd.SetArgs([]string{"set", "--no-audio", "--bpm", "120", "--size", "32x18", "--length", "1s", setPath})
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "no text") {
		t.Errorf("without the font, the text is left out with a warning:\n%s", out.String())
	}
}

func TestSetErrors(t *testing.T) {
	setPath := testSet(t, "")
	for _, c := range []struct {
		args    []string
		wantErr string
	}{
		{[]string{"set", setPath}, "expected audio and a Set file"},
		{[]string{"set", "--no-audio", "a.wav", setPath}, "just the Set file"},
		{[]string{"set", "--no-audio", setPath}, "--no-audio needs --bpm"},
		{[]string{"set", "--no-audio", "--bpm", "900", setPath}, "--bpm must be"},
		{[]string{"set", "--no-audio", "--bpm", "120", "--size", "33x18", setPath}, "--size must be"},
		{[]string{"set", "--no-audio", "--bpm", "120", "--length", "-1s", setPath}, "--length"},
		{[]string{"set", "--no-audio", "--bpm", "120", filepath.Join(t.TempDir(), "none.yaml")}, "none.yaml"},
	} {
		cmd := newRootCmd()
		cmd.SetArgs(c.args)
		cmd.SetOut(new(strings.Builder))
		cmd.SetErr(new(strings.Builder))
		err := cmd.Execute()
		if err == nil || !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("%v: got %v, want %q", c.args, err, c.wantErr)
		}
	}
}

func TestClockTime(t *testing.T) {
	for sec, want := range map[float64]string{0: "0:00", 59.6: "1:00", 754: "12:34", 3600: "60:00"} {
		if got := clockTime(sec); got != want {
			t.Errorf("clockTime(%g) = %s, want %s", sec, got, want)
		}
	}
}
