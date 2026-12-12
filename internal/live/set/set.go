// Package set loads a Set: what is prepared for a gig, an ordered list of
// scenes plus settings for the whole set, in one YAML file. See
// docs/live.md, "The Set file", and CONTEXT.md.
package set

import (
	"bytes"
	hexpkg "encoding/hex"
	"errors"
	"fmt"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	values "github.com/nothinglefttolearn/nltl-values/go"

	"github.com/nothinglefttolearn/nltl-animate/internal/config"
	"github.com/nothinglefttolearn/nltl-animate/internal/frames"
	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/layout"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
	"github.com/nothinglefttolearn/nltl-animate/internal/variation"
)

// Layouts a scene can have. nltl-live plays single, layers and patchwork
// so far (Live); nltl-animate renders them all.
const (
	Single    = "single"
	Layers    = "layers"
	Grid      = "grid"
	Patchwork = "patchwork"
	Train     = "train"
)

// Live reports whether nltl-live can play a scene with this layout yet.
func Live(layout string) bool { return layout == Single || layout == Layers || layout == Patchwork }

// What a grid's tiles, or a patchwork's patches, show.
const (
	// Same shows one image in every tile (patch), switching together.
	Same = "same"
	// Mixed gives every tile (patch) its own image, all switching together.
	Mixed = "mixed"
)

// How an image is fitted to the output before it moves.
const (
	// Cover crops the image to fill the frame.
	Cover = "cover"
	// Contain shows all of it, on the Set's background.
	Contain = "contain"
)

// What happens after the last scene.
const (
	Loop    = "loop"
	Shuffle = "shuffle"
	Hold    = "hold"
)

// Set is a loaded, checked Set file.
type Set struct {
	// Path is the file it came from.
	Path string

	Beat  beat.Config
	Clock clock.Config
	// PhraseBars is how long a phrase is: scenes change on phrase
	// boundaries in locked time.
	PhraseBars int
	// Background shows wherever no image covers the frame.
	Background color.RGBA
	// End is what happens after the last scene: Loop, Shuffle or Hold.
	End string
	// Text is the Set's words, or nil for none.
	Text   *Text
	Scenes []Scene
}

// Text is shown now and then over the whole Set (CONTEXT.md: Text).
type Text struct {
	Words string
	// EveryBars is how often it comes round; Bars is how long it shows.
	EveryBars int
	Bars      int
	Color     color.RGBA
}

// Scene is one entry in a Set (CONTEXT.md: Scene).
type Scene struct {
	Name   string
	Layout string
	// Images are absolute paths, globs expanded, in order.
	Images []string
	// HoldBeats is how long single and grid show each image before
	// switching.
	HoldBeats float64
	// Spread is how far apart in their cycles layers move (0–1).
	Spread float64
	// GridN is a grid's tiles per side; Tiles is Same or Mixed (Same with
	// a single image).
	GridN int
	Tiles string
	// PatchN is a patchwork's number of patches, Uneven how different
	// their sizes are (0–100), and Patches Same or Mixed (Same with a
	// single image). The scene's seed picks the cuts.
	PatchN  int
	Uneven  float64
	Patches string
	// Train is a train's track: copies, spacing, beats per passing car,
	// offset, field of view, vanishing point and fog. Its BG, Variation and
	// Seed are left to whoever draws it.
	Train layout.TrainOptions
	// Aspects are a train's images' width / height, in the order of
	// Images: its cars keep their shapes.
	Aspects    []float64
	Grade      grade.Grade
	Motion     motion.Motion
	FreeMotion motion.Motion
	Variation  variation.Variation
	Seed       uint64
	Fit        string
	// Text says whether the Set's text may show over this scene, and in
	// what color.
	Text      bool
	TextColor color.RGBA
	// CrossfadeBeats is how long this scene takes to fade in.
	CrossfadeBeats float64
	// Bars is how long it plays at least; it ends on the next phrase
	// boundary after.
	Bars int
}

// file is the YAML as written. Pointers tell "left out" from zero.
type file struct {
	Config         string      `yaml:"config"`
	BPMRange       []float64   `yaml:"bpm_range"`
	PhraseBars     *int        `yaml:"phrase_bars"`
	CrossfadeBeats *float64    `yaml:"crossfade_beats"`
	FreeBPM        *float64    `yaml:"free_bpm"`
	Wander         *float64    `yaml:"wander"`
	OffsetMS       float64     `yaml:"offset_ms"`
	Background     string      `yaml:"background"`
	End            string      `yaml:"end"`
	Text           *textFile   `yaml:"text"`
	Scenes         []sceneFile `yaml:"scenes"`
}

type textFile struct {
	Words     string `yaml:"words"`
	EveryBars *int   `yaml:"every_bars"`
	Bars      *int   `yaml:"bars"`
	Color     string `yaml:"color"`
}

type sceneFile struct {
	Name           string   `yaml:"name"`
	Layout         string   `yaml:"layout"`
	Images         []string `yaml:"images"`
	HoldBeats      *float64 `yaml:"hold_beats"`
	Spread         *float64 `yaml:"spread"`
	N              *int     `yaml:"n"`
	Tiles          string   `yaml:"tiles"`
	Patches        string   `yaml:"patches"`
	Uneven         *float64 `yaml:"uneven"`
	Copies         *int     `yaml:"copies"`
	Spacing        *float64 `yaml:"spacing"`
	Beats          *float64 `yaml:"beats"`
	Offset         *float64 `yaml:"offset"`
	FOV            *float64 `yaml:"fov"`
	Vanish         *float64 `yaml:"vanish"`
	Fog            *float64 `yaml:"fog"`
	Grade          string   `yaml:"grade"`
	Motion         string   `yaml:"motion"`
	FreeMotion     string   `yaml:"free_motion"`
	Variation      string   `yaml:"variation"`
	Seed           *uint64  `yaml:"seed"`
	Fit            string   `yaml:"fit"`
	Text           *bool    `yaml:"text"`
	TextColor      string   `yaml:"text_color"`
	CrossfadeBeats *float64 `yaml:"crossfade_beats"`
	Bars           int      `yaml:"bars"`
}

// Defaults for what a Set file leaves out.
const (
	DefaultPhraseBars     = 16
	DefaultCrossfadeBeats = 8
	DefaultHoldBeats      = 4
	DefaultGridN          = 3
	DefaultTextEvery      = 64
	DefaultTextBars       = 4
	DefaultTextColor      = "art.primary"
)

// DefaultBPMRange is the tempo range when a Set gives none.
var DefaultBPMRange = beat.Config{MinBPM: 125, MaxBPM: 145}

// Load reads, checks and resolves the Set file at path. Every problem is
// reported at once, each naming its scene.
func Load(path string) (*Set, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data, path, config.Load)
}

// Parse is Load for a Set file already read: data is its YAML, path where
// it is (image and config paths are relative to it), and loadConfig reads
// the config file it names, given its path.
func Parse(data []byte, path string, loadConfig func(path string) (*config.Config, error)) (*Set, error) {
	var f file
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	s, errs := resolve(f, abs, loadConfig)
	if len(errs) > 0 {
		return nil, fmt.Errorf("%s:\n  - %s", path, strings.Join(errs, "\n  - "))
	}
	return s, nil
}

func resolve(f file, path string, loadConfig func(string) (*config.Config, error)) (*Set, []string) {
	var errs []string
	fail := func(format string, args ...any) { errs = append(errs, fmt.Sprintf(format, args...)) }
	dir := filepath.Dir(path)
	rel := func(p string) string {
		if filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(dir, p)
	}

	s := &Set{
		Path:       path,
		Beat:       DefaultBPMRange,
		Clock:      clock.DefaultConfig(),
		PhraseBars: or(f.PhraseBars, DefaultPhraseBars),
		End:        f.End,
		Background: color.RGBA{A: 255},
	}

	cfg := &config.Config{}
	if f.Config != "" {
		c, err := loadConfig(rel(f.Config))
		if err != nil {
			fail("config: %v", err)
		} else {
			cfg = c
		}
	}

	switch len(f.BPMRange) {
	case 0:
	case 2:
		s.Beat = beat.Config{MinBPM: f.BPMRange[0], MaxBPM: f.BPMRange[1]}
		if err := s.Beat.Validate(); err != nil {
			fail("bpm_range: %v", err)
		}
	default:
		fail("bpm_range must be two tempos, low and high, like [125, 145]")
	}
	if s.PhraseBars < 1 {
		fail("phrase_bars must be at least 1, got %d", s.PhraseBars)
	}
	crossfade := or(f.CrossfadeBeats, DefaultCrossfadeBeats)
	s.Clock.FreeBPM = or(f.FreeBPM, s.Clock.FreeBPM)
	s.Clock.Wander = or(f.Wander, s.Clock.Wander*100) / 100
	s.Clock.Offset = f.OffsetMS / 1000
	if err := s.Clock.Validate(); err != nil {
		for _, e := range strings.Split(err.Error(), "\n") {
			fail("%s", e)
		}
	}
	switch s.End {
	case "":
		s.End = Loop
	case Loop, Shuffle, Hold:
	default:
		fail("end must be loop, shuffle or hold, got %q", s.End)
	}
	if f.Background != "" {
		c, err := Color(f.Background)
		if err != nil {
			fail("background: %v", err)
		}
		s.Background = c
	}

	if f.Text != nil {
		t := &Text{
			Words:     strings.TrimSpace(f.Text.Words),
			EveryBars: or(f.Text.EveryBars, DefaultTextEvery),
			Bars:      or(f.Text.Bars, DefaultTextBars),
		}
		if t.Words == "" {
			fail("text: words are required (leave text out for none)")
		}
		if t.EveryBars < 1 || t.Bars < 1 || t.Bars >= t.EveryBars {
			fail("text: bars (%d) must be at least 1 and fewer than every_bars (%d)", t.Bars, t.EveryBars)
		}
		c, err := Color(orString(f.Text.Color, DefaultTextColor))
		if err != nil {
			fail("text color: %v", err)
		}
		t.Color = c
		s.Text = t
	}

	if len(f.Scenes) == 0 {
		fail("a Set needs at least one scene")
	}
	names := map[string]bool{}
	for i, sf := range f.Scenes {
		label := fmt.Sprintf("scene %d", i+1)
		if sf.Name != "" {
			label = fmt.Sprintf("scene %q", sf.Name)
			if names[sf.Name] {
				fail("%s: the name is used twice", label)
			}
			names[sf.Name] = true
		}
		sceneFail := func(format string, args ...any) { fail(label+": "+format, args...) }
		sc := Scene{
			Name:           orString(sf.Name, label),
			Layout:         orString(sf.Layout, Single),
			HoldBeats:      or(sf.HoldBeats, DefaultHoldBeats),
			Spread:         or(sf.Spread, 1),
			Seed:           or(sf.Seed, uint64(i+1)),
			Fit:            orString(sf.Fit, Cover),
			Text:           or(sf.Text, true),
			CrossfadeBeats: or(sf.CrossfadeBeats, crossfade),
			Bars:           sf.Bars,
		}
		switch sc.Layout {
		case Single, Layers:
		case Grid:
			resolveGrid(&sc, sf, sceneFail)
		case Patchwork:
			resolvePatchwork(&sc, sf, sceneFail)
		case Train:
			resolveTrain(&sc, sf, sceneFail)
		default:
			sceneFail("layout must be single, grid, patchwork, train or layers, got %q", sc.Layout)
		}
		if sc.Layout != Grid && sc.Layout != Patchwork && sf.N != nil {
			sceneFail("n is only for the grid and patchwork layouts")
		}
		if sc.Layout != Grid {
			only(sceneFail, Grid, sf.Tiles != "", "tiles")
		}
		if sc.Layout != Patchwork {
			only(sceneFail, Patchwork, sf.Patches != "", "patches")
			only(sceneFail, Patchwork, sf.Uneven != nil, "uneven")
		}
		if sc.Layout != Train {
			for _, k := range []struct {
				set  bool
				name string
			}{
				{sf.Copies != nil, "copies"}, {sf.Spacing != nil, "spacing"}, {sf.Beats != nil, "beats"},
				{sf.Offset != nil, "offset"}, {sf.FOV != nil, "fov"}, {sf.Vanish != nil, "vanish"}, {sf.Fog != nil, "fog"},
			} {
				only(sceneFail, Train, k.set, k.name)
			}
		}
		if sc.Fit != Cover && sc.Fit != Contain {
			sceneFail("fit must be cover or contain, got %q", sc.Fit)
		}
		if sc.Bars < 1 {
			sceneFail("bars is required: how many bars it plays, at least 1")
		}
		if sc.HoldBeats <= 0 {
			sceneFail("hold_beats must be more than 0, got %g", sc.HoldBeats)
		}
		if sc.Spread < 0 || sc.Spread > 1 {
			sceneFail("spread must be between 0 and 1, got %g", sc.Spread)
		}
		if sc.CrossfadeBeats < 0 {
			sceneFail("crossfade_beats must be 0 (a cut) or more, got %g", sc.CrossfadeBeats)
		}

		if len(sf.Images) == 0 {
			sceneFail("images are required")
		}
		for _, pattern := range sf.Images {
			matches, err := filepath.Glob(rel(pattern))
			if err != nil {
				sceneFail("images: %q: %v", pattern, err)
				continue
			}
			if len(matches) == 0 {
				sceneFail("images: nothing matches %q", pattern)
			}
			slices.Sort(matches)
			sc.Images = append(sc.Images, matches...)
		}
		if sc.Layout == Train {
			for _, img := range sc.Images {
				a, err := frames.Aspect(img)
				if err != nil {
					sceneFail("images: %v", err)
				}
				sc.Aspects = append(sc.Aspects, a)
			}
		}
		if sc.Tiles == Mixed && len(sc.Images) < 2 {
			sc.Tiles = Same // as in nltl-animate: one image can't be mixed
		}
		if sc.Patches == Mixed && len(sc.Images) < 2 {
			sc.Patches = Same
		}

		var err error
		if sc.Grade, err = findGrade(cfg, orString(sf.Grade, grade.Default)); err != nil {
			sceneFail("%v", err)
		}
		if sc.Motion, err = findMotion(cfg, orString(sf.Motion, motion.Default)); err != nil {
			sceneFail("%v", err)
		}
		sc.FreeMotion = sc.Motion
		sc.FreeMotion.Pulse = 0
		if sf.FreeMotion != "" {
			if sc.FreeMotion, err = findMotion(cfg, sf.FreeMotion); err != nil {
				sceneFail("free_motion: %v", err)
			}
		}
		if sc.Variation, err = findVariation(cfg, orString(sf.Variation, variation.Default)); err != nil {
			sceneFail("%v", err)
		}

		sc.TextColor = color.RGBA{}
		if s.Text != nil {
			sc.TextColor = s.Text.Color
		}
		if sf.TextColor != "" {
			if sc.TextColor, err = Color(sf.TextColor); err != nil {
				sceneFail("text_color: %v", err)
			}
		}
		s.Scenes = append(s.Scenes, sc)
	}
	return s, errs
}

// resolveGrid reads a grid scene's own keys.
func resolveGrid(sc *Scene, sf sceneFile, fail func(string, ...any)) {
	sc.GridN = or(sf.N, DefaultGridN)
	if sc.GridN < 1 || sc.GridN > layout.MaxGrid {
		fail("n must be between 1 and %d, got %d", layout.MaxGrid, sc.GridN)
	}
	sc.Tiles = orString(sf.Tiles, Same)
	if sc.Tiles != Same && sc.Tiles != Mixed {
		fail("tiles must be same or mixed, got %q", sc.Tiles)
	}
}

// resolvePatchwork reads a patchwork scene's own keys. Patches always
// cover, so fit doesn't apply.
func resolvePatchwork(sc *Scene, sf sceneFile, fail func(string, ...any)) {
	sc.PatchN = or(sf.N, layout.DefaultPatches)
	sc.Uneven = or(sf.Uneven, layout.DefaultUneven)
	if err := layout.ValidatePatchwork(sc.PatchN, sc.Uneven); err != nil {
		for _, e := range strings.Split(err.Error(), "\n") {
			fail("%s", e)
		}
	}
	sc.Patches = orString(sf.Patches, Same)
	if sc.Patches != Same && sc.Patches != Mixed {
		fail("patches must be same or mixed, got %q", sc.Patches)
	}
	if sf.Fit != "" {
		fail("fit is not for patchwork: every patch is filled by its image")
	}
}

// resolveTrain reads a train scene's own keys. A train's cars keep their
// images' shapes, so fit doesn't apply.
func resolveTrain(sc *Scene, sf sceneFile, fail func(string, ...any)) {
	d := layout.DefaultTrainOptions()
	t := layout.TrainOptions{
		Copies:  or(sf.Copies, d.Copies),
		Spacing: or(sf.Spacing, d.Spacing),
		Speed:   d.Speed,
		Beats:   or(sf.Beats, d.Beats),
		Offset:  or(sf.Offset, d.Offset),
		FOV:     or(sf.FOV, d.FOV),
		Vanish:  or(sf.Vanish, d.Vanish),
		Fog:     or(sf.Fog, d.Fog),
	}
	if t.Beats <= 0 {
		fail("beats must be more than 0, got %g", t.Beats)
	}
	if err := t.Validate(); err != nil {
		for _, e := range strings.Split(err.Error(), "\n") {
			fail("%s", e)
		}
	}
	if sf.Fit != "" {
		fail("fit is not for train: its cars keep their images' shapes")
	}
	sc.Train = t
}

// only reports a key given to a scene whose layout isn't the one it's for.
func only(fail func(string, ...any), want string, given bool, key string) {
	if given {
		fail("%s is only for the %s layout", key, want)
	}
}

func or[T any](p *T, fallback T) T {
	if p == nil {
		return fallback
	}
	return *p
}

func orString(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func findGrade(cfg *config.Config, name string) (grade.Grade, error) {
	if g, ok := cfg.GetGrade(name); ok {
		return g, nil
	}
	if g, ok := grade.Get(name); ok {
		return g, nil
	}
	return grade.Grade{}, fmt.Errorf("unknown grade %q (built-ins: %s)", name, strings.Join(grade.Names(), ", "))
}

func findMotion(cfg *config.Config, name string) (motion.Motion, error) {
	if m, ok := cfg.GetMotion(name); ok {
		return m, nil
	}
	if m, ok := motion.Get(name); ok {
		return m, nil
	}
	if err := motion.Moved(name); err != nil {
		return motion.Motion{}, err
	}
	return motion.Motion{}, fmt.Errorf("unknown motion %q (built-ins: %s)", name, strings.Join(motion.Names(), ", "))
}

func findVariation(cfg *config.Config, name string) (variation.Variation, error) {
	if v, ok := cfg.GetVariation(name); ok {
		return v, nil
	}
	if v, ok := variation.Get(name); ok {
		return v, nil
	}
	return variation.Variation{}, fmt.Errorf("unknown variation %q (built-ins: %s)", name, strings.Join(variation.Names(), ", "))
}

// Color is an nltl-values color token (art.primary, brand.secondary...),
// or failing that a hex color like #141414.
func Color(s string) (color.RGBA, error) {
	hex := s
	if !strings.HasPrefix(s, "#") {
		v, err := values.Color(s)
		if err != nil {
			return color.RGBA{}, fmt.Errorf("%q is not an nltl-values color (like art.primary) or a hex color", s)
		}
		hex = v
	}
	return parseHex(hex)
}

func parseHex(hex string) (color.RGBA, error) {
	b, err := hexpkg.DecodeString(strings.TrimPrefix(hex, "#"))
	if err != nil || (len(b) != 3 && len(b) != 4) {
		return color.RGBA{}, fmt.Errorf("%q is not a hex color like #141414", hex)
	}
	c := color.NRGBA{R: b[0], G: b[1], B: b[2], A: 255}
	if len(b) == 4 {
		c.A = b[3]
	}
	// color.RGBA is premultiplied by alpha.
	return color.RGBAModel.Convert(c).(color.RGBA), nil
}
