package set

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setDir writes files into a temp dir: name → content.
func setDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const example = `config: nltl.yaml
bpm_range: [124, 140]
phrase_bars: 8
crossfade_beats: 4
free_bpm: 90
wander: 10
offset_ms: 40
background: art.bg-dark
end: shuffle
text:
  words: NOTHING LEFT TO LEARN
  every_bars: 32
scenes:
  - name: opening
    images: [images/cover.jpg]
    grade: muted
    motion: gentle
    text: false
    bars: 64
  - name: notebook
    images: [images/notebook/*.jpg]
    hold_beats: 8
    grade: mono
    motion: shifting
    seed: 7
    bars: 32
  - name: cutouts
    layout: layers
    images: [cutouts/a.png, cutouts/b.png]
    spread: 0.5
    grade: night
    motion: slow
    free_motion: drift
    fit: contain
    text_color: art.canvas
    crossfade_beats: 16
    bars: 16
`

func exampleDir(t *testing.T) string {
	return setDir(t, map[string]string{
		"gig.yaml":                example,
		"nltl.yaml":               "grades:\n  - name: night\n    extends: dark\nmotions:\n  - name: slow\n    extends: gentle\n    breath: 3\n",
		"images/cover.jpg":        "x",
		"images/notebook/002.jpg": "x",
		"images/notebook/001.jpg": "x",
		"cutouts/a.png":           "x",
		"cutouts/b.png":           "x",
	})
}

func TestLoadExample(t *testing.T) {
	dir := exampleDir(t)
	s, err := Load(filepath.Join(dir, "gig.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Beat.MinBPM != 124 || s.Beat.MaxBPM != 140 || s.PhraseBars != 8 || s.End != Shuffle {
		t.Errorf("settings: %+v", s)
	}
	if s.Clock.FreeBPM != 90 || s.Clock.Wander != 0.1 || s.Clock.Offset != 0.04 {
		t.Errorf("clock: %+v", s.Clock)
	}
	if s.Background != (color.RGBA{0x14, 0x14, 0x14, 0xff}) {
		t.Errorf("background %v, want art.bg-dark", s.Background)
	}
	if s.Text == nil || s.Text.Words != "NOTHING LEFT TO LEARN" || s.Text.EveryBars != 32 || s.Text.Bars != DefaultTextBars {
		t.Errorf("text %+v", s.Text)
	}
	if s.Text.Color != (color.RGBA{0xdf, 0xa4, 0xe3, 0xff}) {
		t.Errorf("text color %v, want art.primary", s.Text.Color)
	}
	if len(s.Scenes) != 3 {
		t.Fatalf("%d scenes", len(s.Scenes))
	}

	open, notebook, cutouts := s.Scenes[0], s.Scenes[1], s.Scenes[2]
	if open.Layout != Single || open.Text || open.HoldBeats != DefaultHoldBeats || open.Fit != Cover || open.Seed != 1 || open.CrossfadeBeats != 4 {
		t.Errorf("opening: %+v", open)
	}
	if open.Images[0] != filepath.Join(dir, "images/cover.jpg") {
		t.Errorf("paths are relative to the Set: %v", open.Images)
	}
	if open.FreeMotion.Pulse != 0 || open.FreeMotion.Breath != open.Motion.Breath {
		t.Errorf("default free motion is the motion without its pulse: %+v", open.FreeMotion)
	}
	if got := notebook.Images; len(got) != 2 || !strings.HasSuffix(got[0], "001.jpg") {
		t.Errorf("globs expand, sorted: %v", got)
	}
	if notebook.HoldBeats != 8 || notebook.Seed != 7 || notebook.Grade.Name != "mono" || notebook.Motion.Name != "shifting" {
		t.Errorf("notebook: %+v", notebook)
	}
	if !notebook.Text || notebook.TextColor != s.Text.Color {
		t.Error("scenes take the Set's text and color by default")
	}
	if cutouts.Layout != Layers || cutouts.Spread != 0.5 || cutouts.Fit != Contain || cutouts.CrossfadeBeats != 16 {
		t.Errorf("cutouts: %+v", cutouts)
	}
	if cutouts.Grade.Name != "night" || cutouts.Grade.Grain != 40 || cutouts.Motion.Breath != 3 || cutouts.FreeMotion.Name != "drift" {
		t.Errorf("custom grade and motion from the config: %+v", cutouts)
	}
	if cutouts.TextColor != (color.RGBA{0xf3, 0xee, 0xe3, 0xff}) {
		t.Errorf("text_color %v, want art.canvas", cutouts.TextColor)
	}
}

func TestLoadDefaults(t *testing.T) {
	dir := setDir(t, map[string]string{
		"s.yaml": "scenes:\n  - images: [a.png]\n    bars: 8\n",
		"a.png":  "x",
	})
	s, err := Load(filepath.Join(dir, "s.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Beat != DefaultBPMRange || s.PhraseBars != DefaultPhraseBars || s.End != Loop || s.Text != nil {
		t.Errorf("defaults: %+v", s)
	}
	if s.Background != (color.RGBA{A: 255}) || s.Clock.FreeBPM != 100 || s.Clock.Wander != 0.25 {
		t.Errorf("defaults: %+v, %+v", s.Background, s.Clock)
	}
	sc := s.Scenes[0]
	if sc.Name != "scene 1" || sc.Grade.Name != "muted" || sc.Motion.Name != "steady" || sc.CrossfadeBeats != DefaultCrossfadeBeats {
		t.Errorf("scene defaults: %+v", sc)
	}
}

func TestLoadErrors(t *testing.T) {
	dir := setDir(t, map[string]string{"a.png": "x"})
	write := func(yaml string) string {
		p := filepath.Join(dir, "s.yaml")
		if err := os.WriteFile(p, []byte(yaml), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	scene := "scenes:\n  - name: one\n    images: [a.png]\n    bars: 8\n"
	for _, c := range []struct {
		yaml    string
		wantErr []string
	}{
		{"scenes: []\n", []string{"at least one scene"}},
		{"bmp_range: [1, 2]\n" + scene, []string{"bmp_range not found"}},
		{"bpm_range: [100, 220]\n" + scene, []string{"octave"}},
		{"bpm_range: [130]\n" + scene, []string{"two tempos"}},
		{"end: forever\n" + scene, []string{"end must be"}},
		{"wander: 150\n" + scene, []string{"wander"}},
		{"background: art.nope\n" + scene, []string{"background", "not an nltl-values color"}},
		{"text:\n  every_bars: 8\n" + scene, []string{"text: words are required"}},
		{"text:\n  words: X\n  bars: 8\n  every_bars: 8\n" + scene, []string{"fewer than every_bars"}},
		{"scenes:\n  - name: one\n    images: [missing/*.png]\n    grade: sepia\n    motion: wobble\n    layout: grid\n    fit: stretch\n",
			[]string{`scene "one": bars is required`, `nothing matches "missing/*.png"`, `unknown grade "sepia"`, `unknown motion "wobble"`, "grid and train come later", "fit must be"}},
		{"scenes:\n  - images: [a.png]\n    bars: 8\n    spread: 2\n    hold_beats: 0\n    crossfade_beats: -1\n",
			[]string{"scene 1: spread", "hold_beats", "crossfade_beats"}},
		{scene + "  - name: one\n    images: [a.png]\n    bars: 8\n", []string{"used twice"}},
		{"config: nope.yaml\n" + scene, []string{"config:"}},
	} {
		_, err := Load(write(c.yaml))
		if err == nil {
			t.Errorf("no error for:\n%s", c.yaml)
			continue
		}
		for _, want := range c.wantErr {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error missing %q:\n%v", want, err)
			}
		}
	}
	if _, err := Load(filepath.Join(dir, "none.yaml")); err == nil {
		t.Error("a missing file should fail")
	}
}

func TestColor(t *testing.T) {
	for in, want := range map[string]color.RGBA{
		"brand.primary": {0xdf, 0xa4, 0xe3, 0xff},
		"#141414":       {0x14, 0x14, 0x14, 0xff},
		"#ff000080":     {0x80, 0, 0, 0x80}, // premultiplied
	} {
		if got, err := Color(in); err != nil || got != want {
			t.Errorf("Color(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"#12", "#zzzzzz", "primary", ""} {
		if _, err := Color(bad); err == nil {
			t.Errorf("Color(%q) should fail", bad)
		}
	}
}
