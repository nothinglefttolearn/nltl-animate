package setedit

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/nothinglefttolearn/nltl-animate/internal/config"
	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
	"github.com/nothinglefttolearn/nltl-animate/internal/variation"
)

// Kind is grades, motions or variations: the three things a config file
// defines.
type Kind string

const (
	Grades     Kind = "grade"
	Motions    Kind = "motion"
	Variations Kind = "variation"
)

// Kinds are every kind, in the order a config file lists them.
var Kinds = []Kind{Grades, Motions, Variations}

// list is the config file's key for the kind.
func (k Kind) list() string { return string(k) + "s" }

// Dial is one number a grade, motion or variation sets.
type Dial struct {
	Key  string
	Help string // what it does, and its range, in plain words
	Min  float64
	Max  float64 // 0 for no upper limit
	// Positive means it must be more than Min, not just at least.
	Positive bool
}

// Dials are the kind's dials, in the order they're written.
func (k Kind) Dials() []Dial {
	switch k {
	case Grades:
		return []Dial{
			{Key: "contrast", Help: "contrast change, % (-100 flat gray to 100)", Min: -100, Max: 100},
			{Key: "saturation", Help: "color change, % (-100 black and white to 100)", Min: -100, Max: 100},
			{Key: "softness", Help: "blur (0 sharp to 100 heavily smeared)", Min: 0, Max: 100},
			{Key: "vignette", Help: "corners darkened (0 none to 100)", Min: 0, Max: 100},
			{Key: "grain", Help: "film grain (0 clean to 100)", Min: 0, Max: 100},
		}
	case Variations:
		return []Dial{
			{Key: "shade", Help: fmt.Sprintf("shade: each image shown lighter or darker, %% (0–%d)", variation.MaxShade), Min: 0, Max: variation.MaxShade},
			{Key: "flip", Help: "flip: chance an image is shown mirrored or upside down, % (0–100)", Min: 0, Max: 100},
			{Key: "reframe", Help: fmt.Sprintf("reframe: a part of each image, up to %% closer (0–%d)", variation.MaxReframe), Min: 0, Max: variation.MaxReframe},
			{Key: "tilt", Help: fmt.Sprintf("tilt: each image turned up to this far either way, degrees (0–%d)", variation.MaxTilt), Min: 0, Max: variation.MaxTilt},
			{Key: "mono", Help: "mono: chance an image is shown in black and white, % (0–100)", Min: 0, Max: 100},
			{Key: "fold", Help: "fold: chance half of an image is mirrored onto the other half, % (0–100)", Min: 0, Max: 100},
		}
	}
	return []Dial{
		{Key: "breath", Help: "breath: zoom in and out, % of the frame (0–50)", Min: 0, Max: 50},
		{Key: "breath_beats", Help: "beats per breath (more than 0)", Min: 0, Positive: true},
		{Key: "shake", Help: "shake: drift and jitter, % of the frame (0–10)", Min: 0, Max: 10},
		{Key: "pulse", Help: "pulse: brightness swell, % (0–100)", Min: 0, Max: 100},
		{Key: "pulse_beats", Help: "beats per pulse (more than 0)", Min: 0, Positive: true},
	}
}

// DefaultBase is what a custom one without extends builds on.
func (k Kind) DefaultBase() string {
	switch k {
	case Grades:
		return grade.Default
	case Variations:
		return variation.Default
	}
	return motion.Default
}

// Custom is a custom grade, motion or variation as the form shows it.
type Custom struct {
	Kind        Kind
	Name        string
	Description string
	// Extends is the one of the same kind it builds on.
	Extends string
	// Values are its dials, in Kind.Dials order, inherited ones included.
	Values []float64
}

// Choice is a grade, motion or variation to pick: a built-in or a custom
// one.
type Choice struct {
	Name        string
	Description string
	Summary     string // the dial values in plain words
	Custom      bool
}

func gradeValues(g grade.Grade) []float64 {
	return []float64{g.Contrast, g.Saturation, g.Softness, g.Vignette, g.Grain}
}

func motionValues(m motion.Motion) []float64 {
	return []float64{m.Breath, m.BreathBeats, m.Shake, m.Pulse, m.PulseBeats}
}

func variationValues(v variation.Variation) []float64 {
	return []float64{v.Shade, v.Flip, v.Reframe, v.Tilt, v.Mono, v.Fold}
}

func toGrade(name string, v []float64) grade.Grade {
	return grade.Grade{Name: name, Contrast: v[0], Saturation: v[1], Softness: v[2], Vignette: v[3], Grain: v[4]}
}

func toMotion(name string, v []float64) motion.Motion {
	return motion.Motion{Name: name, Breath: v[0], BreathBeats: v[1], Shake: v[2], Pulse: v[3], PulseBeats: v[4]}
}

func toVariation(name string, v []float64) variation.Variation {
	return variation.Variation{Name: name, Shade: v[0], Flip: v[1], Reframe: v[2], Tilt: v[3], Mono: v[4], Fold: v[5]}
}

// Summary is the values in plain words, as `nltl-animate grades`,
// `motions` and `variations` say them.
func (k Kind) Summary(v []float64) string {
	switch k {
	case Grades:
		return toGrade("", v).Summary()
	case Variations:
		return toVariation("", v).Summary()
	}
	return toMotion("", v).Summary()
}

// Validate reports every value out of its range.
func (k Kind) Validate(name string, v []float64) error {
	switch k {
	case Grades:
		return toGrade(name, v).Validate()
	case Variations:
		return toVariation(name, v).Validate()
	}
	return toMotion(name, v).Validate()
}

// BuiltIn reports whether name is a built-in of the kind.
func (k Kind) BuiltIn(name string) bool {
	_, ok := k.builtIn(name)
	return ok
}

// builtIn is the built-in called name's description, if there is one.
func (k Kind) builtIn(name string) (description string, ok bool) {
	switch k {
	case Grades:
		g, ok := grade.Get(name)
		return g.Description, ok
	case Variations:
		v, ok := variation.Get(name)
		return v.Description, ok
	}
	m, ok := motion.Get(name)
	return m.Description, ok
}

// builtInNames are the kind's built-ins, sorted.
func (k Kind) builtInNames() []string {
	switch k {
	case Grades:
		return grade.Names()
	case Variations:
		return variation.Names()
	}
	return motion.Names()
}

// sceneKeys are a scene's keys that name one of the kind.
func (k Kind) sceneKeys() []string {
	switch k {
	case Grades:
		return []string{"grade"}
	case Variations:
		return []string{"variation"}
	}
	return []string{"motion", "free_motion"}
}

// customNodes are the config file's entries of the kind.
func (e *Editor) customNodes(k Kind) []*yaml.Node {
	if l := mapGet(e.cfgRoot(), k.list()); l != nil && l.Kind == yaml.SequenceNode {
		return l.Content
	}
	return nil
}

// Customs are the kind's custom ones, in the config file's order. With a
// config that doesn't load, the error says why.
func (e *Editor) Customs(k Kind) ([]Custom, error) {
	cfg, err := e.config()
	if err != nil {
		return nil, err
	}
	var out []Custom
	for _, n := range e.customNodes(k) {
		c := Custom{Kind: k, Name: e.str(n, "name"), Description: e.str(n, "description"), Extends: e.str(n, "extends")}
		if c.Extends == "" {
			c.Extends = k.DefaultBase()
		}
		c.Values = resolved(cfg, k, c.Name)
		out = append(out, c)
	}
	return out, nil
}

// resolved is the values of the custom or built-in name, or nil.
func resolved(cfg *config.Config, k Kind, name string) []float64 {
	switch k {
	case Grades:
		if g, ok := cfg.GetGrade(name); ok {
			return gradeValues(g)
		}
		if g, ok := grade.Get(name); ok {
			return gradeValues(g)
		}
		return nil
	case Variations:
		if v, ok := cfg.GetVariation(name); ok {
			return variationValues(v)
		}
		if v, ok := variation.Get(name); ok {
			return variationValues(v)
		}
		return nil
	}
	if m, ok := cfg.GetMotion(name); ok {
		return motionValues(m)
	}
	if m, ok := motion.Get(name); ok {
		return motionValues(m)
	}
	return nil
}

// Values are the dials of the grade, motion or variation called name,
// custom or built in, or nil if there's none.
func (e *Editor) Values(k Kind, name string) []float64 {
	cfg, err := e.config()
	if err != nil {
		cfg = &config.Config{}
	}
	return resolved(cfg, k, name)
}

// Choices are every grade, motion or variation a scene can pick: the custom
// ones first, then the built-ins they don't replace.
func (e *Editor) Choices(k Kind) []Choice {
	customs, _ := e.Customs(k)
	var out []Choice
	seen := map[string]bool{}
	for _, c := range customs {
		out = append(out, Choice{Name: c.Name, Description: c.Description, Summary: k.Summary(c.Values), Custom: true})
		seen[c.Name] = true
	}
	for _, n := range k.builtInNames() {
		if seen[n] {
			continue
		}
		desc, _ := k.builtIn(n)
		out = append(out, Choice{Name: n, Description: desc, Summary: k.Summary(e.Values(k, n))})
	}
	return out
}

// Bases are what custom one name can extend: the built-ins and the custom
// ones before it in the file (all of them for a new one, name "").
func (e *Editor) Bases(k Kind, name string) []Choice {
	var out []Choice
	customs, _ := e.Customs(k)
	before := map[string]bool{}
	for _, c := range customs {
		if c.Name == name {
			break
		}
		before[c.Name] = true
	}
	for _, l := range e.Choices(k) {
		if l.Name != name && (!l.Custom || before[l.Name]) {
			out = append(out, l)
		}
	}
	return out
}

// customOrder is a custom entry's keys in the order they're written.
func customOrder(k Kind) []string {
	o := []string{"name", "description", "extends"}
	for _, d := range k.Dials() {
		o = append(o, d.Key)
	}
	return o
}

// writeCustom changes entry m from before to after: an explicit extends,
// and only the dials that differ from what it extends.
func (e *Editor) writeCustom(m *yaml.Node, before, after Custom) {
	o := customOrder(after.Kind)
	field[string]{key: "name", before: before.Name, after: after.Name, always: true, node: str}.apply(m, o)
	field[string]{key: "description", before: before.Description, after: after.Description, node: str}.apply(m, o)
	field[string]{key: "extends", before: before.Extends, after: after.Extends, always: true, node: str}.apply(m, o)
	base := e.Values(after.Kind, after.Extends)
	newBase := before.Extends != after.Extends
	for i, d := range after.Kind.Dials() {
		was := after.Values[i] + 1 // forces a write when the base changed
		if !newBase && before.Values != nil {
			was = before.Values[i]
		}
		field[float64]{key: d.Key, before: was, after: after.Values[i], def: base[i], node: num}.apply(m, o)
	}
}

// ensureConfig makes sure the Set has a config file for custom ones: the
// first time, nltl.yaml beside the Set (read if it's already there), named
// at the top of the Set.
func (e *Editor) ensureConfig() error {
	if e.cfgDoc != nil {
		return nil
	}
	if err := e.loadConfig(filepath.Join(e.Dir(), DefaultConfigFile)); err != nil {
		return err
	}
	mapSet(e.root(), "config", str(DefaultConfigFile), setOrder)
	e.setDirty = true
	return nil
}

// checkCustom reports what's wrong with c as the custom one called self
// ("" for a new one).
func (e *Editor) checkCustom(c Custom, self string) error {
	name := strings.TrimSpace(c.Name)
	if name == "" {
		return errors.New("a name is required")
	}
	if name != self {
		if c.Kind.BuiltIn(name) {
			return fmt.Errorf("%q is a built-in %s: pick another name", name, c.Kind)
		}
		customs, _ := e.Customs(c.Kind)
		for _, o := range customs {
			if o.Name == name {
				return fmt.Errorf("there is already a custom %s called %q", c.Kind, name)
			}
		}
	}
	if e.Values(c.Kind, c.Extends) == nil {
		return fmt.Errorf("there is no %s %q to extend", c.Kind, c.Extends)
	}
	return c.Kind.Validate(name, c.Values)
}

// AddCustom adds a custom grade, motion or variation at the end of the config file,
// making the file if the Set has none.
func (e *Editor) AddCustom(c Custom) error {
	c.Name = strings.TrimSpace(c.Name)
	if err := e.checkCustom(c, ""); err != nil {
		return err
	}
	if err := e.ensureConfig(); err != nil {
		return err
	}
	root := e.cfgRoot()
	l := mapGet(root, c.Kind.list())
	if l == nil || l.Kind != yaml.SequenceNode {
		l = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		mapSet(root, c.Kind.list(), l, []string{"grades", "motions", "variations"})
	}
	m := mapping()
	e.writeCustom(m, Custom{Kind: c.Kind}, c)
	l.Content = append(l.Content, m)
	e.cfgDirty = true
	return nil
}

// UpdateCustom changes the custom one called name to c. A new name is
// followed everywhere: the Set's scenes and the custom ones that extend it.
func (e *Editor) UpdateCustom(name string, c Custom) error {
	c.Name = strings.TrimSpace(c.Name)
	if err := e.checkCustom(c, name); err != nil {
		return err
	}
	customs, err := e.Customs(c.Kind)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(customs, func(o Custom) bool { return o.Name == name })
	if i < 0 {
		return fmt.Errorf("there is no custom %s %q", c.Kind, name)
	}
	e.writeCustom(e.customNodes(c.Kind)[i], customs[i], c)
	if c.Name != name {
		e.rename(c.Kind, name, c.Name)
	}
	e.cfgDirty = true
	return nil
}

// rename points everything that names the custom one old at new.
func (e *Editor) rename(k Kind, old, new string) {
	for _, n := range e.sceneNodes() {
		for _, key := range k.sceneKeys() {
			if v := mapGet(n, key); v != nil && v.Value == old {
				v.Value = new
				e.setDirty = true
			}
		}
	}
	for _, n := range e.customNodes(k) {
		if v := mapGet(n, "extends"); v != nil && v.Value == old {
			v.Value = new
		}
	}
}

// UsedBy is what uses the custom one called name: the Set's scenes, and
// the custom ones that extend it.
func (e *Editor) UsedBy(k Kind, name string) (scenes, extendedBy []string) {
	for _, sc := range e.Scenes() {
		if (k == Grades && sc.Grade == name) || (k == Motions && (sc.Motion == name || sc.FreeMotion == name)) ||
			(k == Variations && sc.Variation == name) {
			scenes = append(scenes, sc.Name)
		}
	}
	customs, _ := e.Customs(k)
	for _, c := range customs {
		if c.Extends == name && c.Name != name {
			extendedBy = append(extendedBy, c.Name)
		}
	}
	return scenes, extendedBy
}

// RemoveCustom removes the custom one called name, unless something still
// uses it.
func (e *Editor) RemoveCustom(k Kind, name string) error {
	scenes, ext := e.UsedBy(k, name)
	var uses []string
	if len(scenes) > 0 {
		uses = append(uses, "scenes "+quoteAll(scenes)+" use it")
	}
	if len(ext) > 0 {
		uses = append(uses, quoteAll(ext)+" extend it")
	}
	if len(uses) > 0 {
		return fmt.Errorf("%s %q is still used: %s", k, name, strings.Join(uses, "; "))
	}
	l := mapGet(e.cfgRoot(), k.list())
	if l == nil {
		return fmt.Errorf("there is no custom %s %q", k, name)
	}
	for i, n := range l.Content {
		if e.str(n, "name") == name {
			l.Content = slices.Delete(l.Content, i, i+1)
			e.cfgDirty = true
			return nil
		}
	}
	return fmt.Errorf("there is no custom %s %q", k, name)
}

func quoteAll(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = fmt.Sprintf("%q", n)
	}
	return strings.Join(q, ", ")
}
