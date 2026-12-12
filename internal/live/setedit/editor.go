// Package setedit changes a Set file and its config file (custom grades
// and motions) for `nltl-live edit`. It edits the YAML as a node tree, so
// comments, key order and keys it doesn't know stay as they were written,
// and only writes what changed. The forms are in cmd/nltl-live; this is
// everything they change, check and preview.
package setedit

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/nothinglefttolearn/nltl-animate/internal/config"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
)

// The files `nltl-live edit` writes when nothing else is named.
const (
	DefaultSetFile    = "set.yaml"
	DefaultConfigFile = "nltl.yaml"
)

// The Set's own keys in the order they're written (the order of
// docs/examples/live/gig.yaml).
var (
	setOrder  = []string{"config", "bpm_range", "phrase_bars", "crossfade_beats", "free_bpm", "wander", "offset_ms", "background", "end", "text", "scenes"}
	textOrder = []string{"words", "every_bars", "bars", "color"}
)

// Editor holds a Set file and its config file while they're being
// changed. Nothing is written until Save.
type Editor struct {
	setPath  string // absolute
	setOrig  []byte // as it was read, to keep its formatting when writing
	setDoc   *yaml.Node
	exists   bool
	setDirty bool

	cfgPath  string // absolute, or "" until the Set has one
	cfgOrig  []byte
	cfgDoc   *yaml.Node
	cfgDirty bool
}

// Open reads the Set file at path and the config file it names, if any. A
// Set file that doesn't exist yet is fine: call Init before anything else.
func Open(path string) (*Editor, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	e := &Editor{setPath: abs}
	data, err := os.ReadFile(abs)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return e, nil
	case err != nil:
		return nil, err
	}
	e.exists = true
	if e.setDoc, err = parseDoc(data, path); err != nil {
		return nil, err
	}
	e.setOrig = data

	if name := e.str(e.root(), "config"); name != "" {
		if err := e.loadConfig(e.rel(name)); err != nil {
			return nil, err
		}
	}
	return e, nil
}

// parseDoc is a YAML file's document, whose top is a mapping (one is made
// for an empty file).
func parseDoc(data []byte, path string) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{mapping()}}
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: expected keys and values at the top (config:, scenes: ...)", path)
	}
	return &doc, nil
}

// loadConfig reads the config file at the absolute path p. One that doesn't
// exist yet is created on Save.
func (e *Editor) loadConfig(p string) error {
	e.cfgPath = p
	data, err := os.ReadFile(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		e.cfgDoc = &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{mapping()}}
		e.cfgDirty = true
		return nil
	case err != nil:
		return err
	}
	e.cfgOrig = data
	e.cfgDoc, err = parseDoc(data, p)
	return err
}

// Init starts a new Set with the settings from the "New Set" form, and a
// comment at the top saying what the file is.
func (e *Editor) Init(s Settings) {
	name := filepath.Base(e.setPath)
	e.setDoc = &yaml.Node{
		Kind: yaml.DocumentNode,
		HeadComment: "# A Set for nltl-live: scenes, each a layout with images, a grade and a\n" +
			"# motion, played in order for so many bars. Image paths are relative to\n" +
			"# this file.\n" +
			"#\n" +
			"#   nltl-live edit " + name + "                 # change it\n" +
			"#   nltl-live check " + name + "                # check it before a gig\n" +
			"#   nltl-live play --audio mix.wav " + name + " # rehearse it",
		Content: []*yaml.Node{mapping()},
	}
	e.SetSettings(s)
	e.setDirty = true
}

// Path is the Set file.
func (e *Editor) Path() string { return e.setPath }

// Dir is the folder the Set file is in: its image paths are relative to it.
func (e *Editor) Dir() string { return filepath.Dir(e.setPath) }

// Exists reports whether the Set file was there when it was opened.
func (e *Editor) Exists() bool { return e.exists }

// ConfigPath is the config file custom grades, motions and variations go in: the one the
// Set names, or the one it will name once there is a custom one ("").
func (e *Editor) ConfigPath() string { return e.cfgPath }

// ConfigShared reports whether the config file is outside the Set's folder,
// so other Sets may use it too.
func (e *Editor) ConfigShared() bool {
	if e.cfgPath == "" {
		return false
	}
	r, err := filepath.Rel(e.Dir(), e.cfgPath)
	return err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator))
}

// Dirty reports whether anything changed since it was opened or saved.
func (e *Editor) Dirty() bool { return e.setDirty || e.cfgDirty }

// Clone is a copy to try changes on (a preview) without touching e.
func (e *Editor) Clone() *Editor {
	c := *e
	c.setDoc, c.cfgDoc = clone(e.setDoc), clone(e.cfgDoc)
	return &c
}

func (e *Editor) root() *yaml.Node {
	if e.setDoc == nil {
		return mapping()
	}
	return e.setDoc.Content[0]
}

func (e *Editor) cfgRoot() *yaml.Node {
	if e.cfgDoc == nil {
		return mapping()
	}
	return e.cfgDoc.Content[0]
}

// rel is p relative to the Set file, as its paths are.
func (e *Editor) rel(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(e.Dir(), p)
}

func (e *Editor) str(m *yaml.Node, key string) string {
	if v := mapGet(m, key); v != nil && v.Kind == yaml.ScalarNode {
		return v.Value
	}
	return ""
}

// Check loads the Set as it stands, with its config, as `nltl-live check`
// does (except decoding every image): every problem at once, or nil.
func (e *Editor) Check() error {
	if e.setDoc == nil {
		return errors.New("the Set is empty")
	}
	if _, err := e.parse(e.setDoc); err != nil {
		return err
	}
	return nil
}

// parse loads doc (a Set document) as set.Load would, with this editor's
// config as it stands, and refuses layouts nltl-live can't play yet.
func (e *Editor) parse(doc *yaml.Node) (*set.Set, error) {
	data, err := encode(doc, nil)
	if err != nil {
		return nil, err
	}
	s, err := set.Parse(data, e.setPath, e.readConfig)
	if err != nil {
		return nil, err
	}
	var errs []string
	for _, sc := range s.Scenes {
		if !set.Live(sc.Layout) {
			errs = append(errs, fmt.Sprintf("scene %q: nltl-live can't play %s yet", sc.Name, sc.Layout))
		}
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("%s:\n  - %s", e.setPath, strings.Join(errs, "\n  - "))
	}
	return s, nil
}

// readConfig is the config at p: this editor's, as it stands, or one on
// disk.
func (e *Editor) readConfig(p string) (*config.Config, error) {
	if e.cfgDoc != nil && filepath.Clean(p) == e.cfgPath {
		return e.config()
	}
	return config.Load(p)
}

// config is the custom grades, motions and variations as they stand, resolved.
func (e *Editor) config() (*config.Config, error) {
	if e.cfgDoc == nil {
		return &config.Config{}, nil
	}
	data, err := encode(e.cfgDoc, nil)
	if err != nil {
		return nil, err
	}
	c, err := config.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", e.cfgPath, err)
	}
	return c, nil
}

// Save checks the Set and writes the files that changed. A Set that
// wouldn't load isn't written: the error says why.
func (e *Editor) Save() error {
	if err := e.Check(); err != nil {
		return err
	}
	if e.cfgDirty && e.cfgDoc != nil {
		data, err := encode(e.cfgDoc, e.cfgOrig)
		if err != nil {
			return err
		}
		if err := writeFile(e.cfgPath, data); err != nil {
			return err
		}
		e.cfgOrig, e.cfgDirty = data, false
	}
	if e.setDirty {
		data, err := encode(e.setDoc, e.setOrig)
		if err != nil {
			return err
		}
		if err := writeFile(e.setPath, data); err != nil {
			return err
		}
		e.setOrig, e.setDirty, e.exists = data, false, true
	}
	return nil
}

// writeFile replaces path with data all at once, through a file beside it,
// keeping its permissions.
func writeFile(path string, data []byte) error {
	mode := fs.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Settings are the Set's own settings, as the "Set settings" form shows
// them: every one with its value, defaults filled in.
type Settings struct {
	MinBPM, MaxBPM float64
	PhraseBars     int
	CrossfadeBeats float64
	FreeBPM        float64
	Wander         float64 // ±%
	OffsetMS       float64
	Background     string // "" for black
	End            string
	// Words are the Set's text, "" for none.
	Words     string
	TextEvery int
	TextBars  int
	TextColor string
}

// DefaultSettings are what a Set file that leaves everything out gets.
func DefaultSettings() Settings {
	c := clock.DefaultConfig()
	return Settings{
		MinBPM: set.DefaultBPMRange.MinBPM, MaxBPM: set.DefaultBPMRange.MaxBPM,
		PhraseBars:     set.DefaultPhraseBars,
		CrossfadeBeats: set.DefaultCrossfadeBeats,
		FreeBPM:        c.FreeBPM,
		Wander:         c.Wander * 100,
		End:            set.Loop,
		TextEvery:      set.DefaultTextEvery,
		TextBars:       set.DefaultTextBars,
		TextColor:      set.DefaultTextColor,
	}
}

// setYAML is the Set's own keys as written; pointers tell "left out".
type setYAML struct {
	BPMRange       []float64 `yaml:"bpm_range"`
	PhraseBars     *int      `yaml:"phrase_bars"`
	CrossfadeBeats *float64  `yaml:"crossfade_beats"`
	FreeBPM        *float64  `yaml:"free_bpm"`
	Wander         *float64  `yaml:"wander"`
	OffsetMS       *float64  `yaml:"offset_ms"`
	Background     string    `yaml:"background"`
	End            string    `yaml:"end"`
	Text           *struct {
		Words     string `yaml:"words"`
		EveryBars *int   `yaml:"every_bars"`
		Bars      *int   `yaml:"bars"`
		Color     string `yaml:"color"`
	} `yaml:"text"`
}

// Settings are the Set's settings as they stand.
func (e *Editor) Settings() Settings {
	s := DefaultSettings()
	var f setYAML
	_ = e.root().Decode(&f) // a wrong type shows up in Check
	if len(f.BPMRange) == 2 {
		s.MinBPM, s.MaxBPM = f.BPMRange[0], f.BPMRange[1]
	}
	s.PhraseBars = or(f.PhraseBars, s.PhraseBars)
	s.CrossfadeBeats = or(f.CrossfadeBeats, s.CrossfadeBeats)
	s.FreeBPM = or(f.FreeBPM, s.FreeBPM)
	s.Wander = or(f.Wander, s.Wander)
	s.OffsetMS = or(f.OffsetMS, s.OffsetMS)
	s.Background = f.Background
	if f.End != "" {
		s.End = f.End
	}
	if t := f.Text; t != nil {
		s.Words = t.Words
		s.TextEvery = or(t.EveryBars, s.TextEvery)
		s.TextBars = or(t.Bars, s.TextBars)
		if t.Color != "" {
			s.TextColor = t.Color
		}
	}
	return s
}

// SetSettings changes the Set's settings to s, writing only what differs
// from the defaults (or was already written).
func (e *Editor) SetSettings(s Settings) {
	before, d, m := e.Settings(), DefaultSettings(), e.root()
	field[[2]float64]{key: "bpm_range", before: [2]float64{before.MinBPM, before.MaxBPM}, after: [2]float64{s.MinBPM, s.MaxBPM},
		def: [2]float64{d.MinBPM, d.MaxBPM}, node: func(v [2]float64) *yaml.Node { return flowNums(v[0], v[1]) }}.apply(m, setOrder)
	field[int]{key: "phrase_bars", before: before.PhraseBars, after: s.PhraseBars, def: d.PhraseBars, node: integer}.apply(m, setOrder)
	field[float64]{key: "crossfade_beats", before: before.CrossfadeBeats, after: s.CrossfadeBeats, def: d.CrossfadeBeats, node: num}.apply(m, setOrder)
	field[float64]{key: "free_bpm", before: before.FreeBPM, after: s.FreeBPM, def: d.FreeBPM, node: num}.apply(m, setOrder)
	field[float64]{key: "wander", before: before.Wander, after: s.Wander, def: d.Wander, node: num}.apply(m, setOrder)
	field[float64]{key: "offset_ms", before: before.OffsetMS, after: s.OffsetMS, def: d.OffsetMS, node: num}.apply(m, setOrder)
	field[string]{key: "background", before: before.Background, after: s.Background, def: d.Background, node: str}.apply(m, setOrder)
	field[string]{key: "end", before: before.End, after: s.End, def: d.End, node: str}.apply(m, setOrder)

	if words := strings.TrimSpace(s.Words); words == "" {
		mapDel(m, "text")
	} else {
		t := mapGet(m, "text")
		if t == nil || t.Kind != yaml.MappingNode {
			t = mapping()
			mapSet(m, "text", t, setOrder)
			before.Words, before.TextEvery, before.TextBars, before.TextColor = "", d.TextEvery, d.TextBars, d.TextColor
		}
		field[string]{key: "words", before: before.Words, after: words, always: true, node: str}.apply(t, textOrder)
		field[int]{key: "every_bars", before: before.TextEvery, after: s.TextEvery, def: d.TextEvery, node: integer}.apply(t, textOrder)
		field[int]{key: "bars", before: before.TextBars, after: s.TextBars, def: d.TextBars, node: integer}.apply(t, textOrder)
		field[string]{key: "color", before: before.TextColor, after: s.TextColor, def: d.TextColor, node: str}.apply(t, textOrder)
	}
	e.setDirty = true
}

// MidBPM is the middle of the Set's tempo range, the tempo previews play at.
func (e *Editor) MidBPM() float64 {
	s := e.Settings()
	return (s.MinBPM + s.MaxBPM) / 2
}

func or[T any](p *T, fallback T) T {
	if p == nil {
		return fallback
	}
	return *p
}
