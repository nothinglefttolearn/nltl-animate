//go:build integration

// Integration tests render real clips with the ffmpeg/ffprobe on PATH.
// Run with: mise run test:integration

package main

import (
	"image/color"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// probe returns ffprobe's stream and format info for path.
func probe(t *testing.T, path string) string {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-count_frames",
		"-show_entries", "stream=codec_type,width,height,nb_read_frames:format=duration",
		"-of", "default=noprint_wrappers=1", path).Output()
	if err != nil {
		t.Fatalf("ffprobe %s: %v", path, err)
	}
	return string(out)
}

func TestIntegrationNoAudioLoops(t *testing.T) {
	dir := t.TempDir()
	red := writePNG(t, dir, "red.png", color.RGBA{R: 255, A: 255})
	blue := writePNG(t, dir, "blue.png", color.RGBA{B: 255, A: 255})
	half := writePNG(t, dir, "half.png", color.RGBA{G: 128, A: 128})

	tests := []struct {
		name   string
		args   []string
		out    string // name between nltl_animate_ and the timestamp
		frames int
	}{
		{"one image", []string{red}, "single_loop_noaudio", 90},
		{"several images", []string{"--hold", "5", red, blue, half}, "cycle_loop_noaudio", 15},
		{"grid mixed", []string{"grid", "--n", "2", "--tiles", "mixed", "--hold", "3", red, blue, half}, "grid2_mixed_loop_noaudio", 9},
		{"train", []string{"train", "--bpm", "138", red, half}, "train_loop_noaudio", 26},
		{"layers", []string{"layers", "--bpm", "120", red, half, blue}, "layers_loop_noaudio", 90},
		{"patchwork mixed", []string{"patchwork", "--patches", "mixed", "--hold", "4", red, blue, half}, "patchwork7_mixed_loop_noaudio", 12},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useTestTime(t)
			cmd := newRootCmd()
			cmd.SetArgs(append(tt.args, "--no-audio", "-o", dir))
			if err := cmd.Execute(); err != nil {
				t.Fatalf("render: %v", err)
			}
			info := probe(t, filepath.Join(dir, "nltl_animate_"+tt.out+"_"+stamp+".mp4"))
			if strings.Contains(info, "codec_type=audio") {
				t.Errorf("%s has an audio stream:\n%s", tt.out, info)
			}
			if want := "nb_read_frames=" + strconv.Itoa(tt.frames); !strings.Contains(info, want) {
				t.Errorf("%s: missing %q in\n%s", tt.out, want, info)
			}
		})
	}
}

func TestIntegrationRenderEveryLayout(t *testing.T) {
	dir := t.TempDir()
	audio := filepath.Join(dir, "tone.wav")
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "sine=f=220:d=1",
		"-ac", "2", audio).CombinedOutput(); err != nil {
		t.Fatalf("making test audio: %v\n%s", err, out)
	}
	red := writePNG(t, dir, "red.png", color.RGBA{R: 255, A: 255})
	half := writePNG(t, dir, "half.png", color.RGBA{G: 128, A: 128}) // translucent
	blue := writePNG(t, dir, "blue.png", color.RGBA{B: 255, A: 255})

	// The tone has no beat to detect, so every case gives --bpm.
	tests := []struct {
		name string
		args []string
		out  string // name between nltl_animate_ and the timestamp
		w, h int
	}{
		{"single", []string{"--bpm", "128", audio, red}, "single_audio_preview", 1080, 1080},
		{"grid", []string{"grid", "--n", "3", "--bpm", "128", audio, red}, "grid3_audio_preview", 1080, 1080},
		{"several images", []string{"--seed", "1", "--bpm", "128", audio, red, blue}, "cycle_audio_preview", 1080, 1080},
		{"grid same", []string{"grid", "--n", "2", "--bpm", "120", audio, red, blue}, "grid2_audio_preview", 1080, 1080},
		{"grid mixed", []string{"grid", "--n", "3", "--tiles", "mixed", "--bpm", "128", audio, red, blue, half}, "grid3_mixed_audio_preview", 1080, 1080},
		{"train", []string{"train", "--bpm", "140", audio, half}, "train_audio_preview", 1080, 1080},
		{"layers", []string{"layers", "--bpm", "128", audio, red, half}, "layers_audio_preview", 1080, 1080},
		{"patchwork", []string{"patchwork", "--n", "9", "--bpm", "128", audio, red, blue}, "patchwork9_audio_preview", 1080, 1080},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useTestTime(t)
			cmd := newRootCmd()
			cmd.SetArgs(append([]string{"--preview", "-o", dir}, tt.args...))
			if err := cmd.Execute(); err != nil {
				t.Fatalf("render: %v", err)
			}

			out := filepath.Join(dir, "nltl_animate_"+tt.out+"_"+stamp+".mp4")
			probe, err := exec.Command("ffprobe", "-v", "error",
				"-show_entries", "stream=codec_type,width,height:format=duration",
				"-of", "default=noprint_wrappers=1", out).Output()
			if err != nil {
				t.Fatalf("ffprobe %s: %v", out, err)
			}
			info := string(probe)
			for _, want := range []string{
				"codec_type=video", "codec_type=audio",
				"width=" + strconv.Itoa(tt.w), "height=" + strconv.Itoa(tt.h),
			} {
				if !strings.Contains(info, want) {
					t.Errorf("%s: missing %q in\n%s", tt.out, want, info)
				}
			}
			for _, line := range strings.Split(info, "\n") {
				if d, ok := strings.CutPrefix(line, "duration="); ok {
					if f, _ := strconv.ParseFloat(d, 64); f < 0.9 || f > 1.2 {
						t.Errorf("duration = %s, want about 1s", d)
					}
				}
			}
		})
	}
}

// A Set of every layout renders with the real ffmpeg, following a
// recording's beat or at a fixed tempo.
func TestIntegrationRenderASet(t *testing.T) {
	setPath := testSet(t, "")
	dir := filepath.Dir(setPath)
	audio := filepath.Join(dir, "kicks.wav")
	kick := "0.9*sin(2*PI*(50*mod(t\\,0.46875)+40*(1-exp(-mod(t\\,0.46875)*30))))*exp(-mod(t\\,0.46875)*12)"
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "aevalsrc="+kick+":s=44100:d=3",
		audio).CombinedOutput(); err != nil {
		t.Fatalf("making test audio: %v\n%s", err, out)
	}
	for _, c := range []struct {
		name, out string
		args      []string
		frames    int
		audio     bool
	}{
		{"following the audio", "set_gig_audio", []string{audio, setPath}, 90, true},
		{"one pass at a fixed tempo", "set_gig_noaudio", []string{"--no-audio", "--bpm", "240", setPath}, 16 * 30, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			useTestTime(t)
			cmd := newRootCmd()
			cmd.SetArgs(append([]string{"set", "--size", "320x180", "-o", dir}, c.args...))
			if err := cmd.Execute(); err != nil {
				t.Fatalf("render: %v", err)
			}
			info := probe(t, filepath.Join(dir, "nltl_animate_"+c.out+"_"+stamp+".mp4"))
			for _, want := range []string{"width=320", "height=180", "nb_read_frames=" + strconv.Itoa(c.frames)} {
				if !strings.Contains(info, want) {
					t.Errorf("missing %q in\n%s", want, info)
				}
			}
			if strings.Contains(info, "codec_type=audio") != c.audio {
				t.Errorf("audio stream: want %v in\n%s", c.audio, info)
			}
		})
	}
}
