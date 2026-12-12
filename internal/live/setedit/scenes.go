package setedit

import (
	"fmt"
	"slices"
	"strconv"

	"gopkg.in/yaml.v3"

	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/layout"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
	"github.com/nothinglefttolearn/nltl-animate/internal/variation"
)

// Layouts are the layouts the editor offers: the ones nltl-live plays.
var Layouts = []string{set.Single, set.Layers, set.Patchwork}

// DefaultBars is how long a new scene plays.
const DefaultBars = 16

// sceneOrder is a scene's keys in the order they're written.
var sceneOrder = []string{
	"name", "layout", "images",
	"hold_beats", "spread", "n", "tiles", "patches", "uneven",
	"copies", "spacing", "beats", "offset", "fov", "vanish", "fog",
	"fit", "grade", "motion", "free_motion", "variation", "seed",
	"text", "text_color", "crossfade_beats", "bars",
}

// Scene is a scene as the form shows it: every key with its value,
// defaults filled in.
type Scene struct {
	Name   string
	Layout string
	Images []string
	Grade  string
	Motion string
	// Variation is how each appearance of an image differs; written only
	// when it isn't the default.
	Variation string
	Bars      int

	// HoldBeats is how long single and patchwork show each image.
	HoldBeats float64
	// Spread is how far apart in their cycles layers move, 0–1.
	Spread float64
	// Patches, Uneven and PatchesShow are a patchwork's n, uneven and
	// patches (same or mixed).
	Patches     int
	Uneven      float64
	PatchesShow string

	// FreeMotion is the motion in free time, "" for the scene's own
	// without its pulse.
	FreeMotion string
	// Seed is written when Pinned; otherwise the scene's position (from 1)
	// is its seed.
	Seed   uint64
	Pinned bool
	Fit    string
	// Text says whether the Set's text may show over the scene, and
	// TextColor in what color ("" for the Set's).
	Text           bool
	TextColor      string
	CrossfadeBeats float64
}

// sceneYAML is a scene as written; pointers tell "left out".
type sceneYAML struct {
	Name           string   `yaml:"name"`
	Layout         string   `yaml:"layout"`
	Images         []string `yaml:"images"`
	HoldBeats      *float64 `yaml:"hold_beats"`
	Spread         *float64 `yaml:"spread"`
	N              *int     `yaml:"n"`
	Patches        string   `yaml:"patches"`
	Uneven         *float64 `yaml:"uneven"`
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

// NewScene is a scene with every default, for the "Add scene" form.
func (e *Editor) NewScene() Scene {
	return Scene{
		Layout:         set.Single,
		Grade:          grade.Default,
		Motion:         motion.Default,
		Variation:      variation.Default,
		Bars:           DefaultBars,
		HoldBeats:      set.DefaultHoldBeats,
		Spread:         1,
		Patches:        layout.DefaultPatches,
		Uneven:         layout.DefaultUneven,
		PatchesShow:    set.Same,
		Seed:           placeSeed(len(e.sceneNodes())),
		Fit:            set.Cover,
		Text:           true,
		CrossfadeBeats: e.Settings().CrossfadeBeats,
	}
}

// scenes is the Set's list of scenes, made if make is set and there is none.
func (e *Editor) scenes(create bool) *yaml.Node {
	m := e.root()
	s := mapGet(m, "scenes")
	if (s == nil || s.Kind != yaml.SequenceNode) && create {
		s = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		mapSet(m, "scenes", s, setOrder)
	}
	return s
}

func (e *Editor) sceneNodes() []*yaml.Node {
	if s := e.scenes(false); s != nil {
		return s.Content
	}
	return nil
}

// Scenes are the Set's scenes, in order.
func (e *Editor) Scenes() []Scene {
	nodes := e.sceneNodes()
	out := make([]Scene, len(nodes))
	for i := range nodes {
		out[i] = e.Scene(i)
	}
	return out
}

// Scene is scene i, from 0, as it stands.
func (e *Editor) Scene(i int) Scene {
	return e.decodeScene(e.sceneNodes()[i], i)
}

func (e *Editor) decodeScene(n *yaml.Node, i int) Scene {
	sc := e.NewScene()
	sc.Seed = placeSeed(i)
	sc.Layout, sc.Grade, sc.Motion = "", "", ""
	var f sceneYAML
	_ = n.Decode(&f) // a wrong type shows up in Check
	sc.Name, sc.Images, sc.Bars = f.Name, f.Images, f.Bars
	sc.Layout = orString(f.Layout, set.Single)
	sc.Grade = orString(f.Grade, grade.Default)
	sc.Motion = orString(f.Motion, motion.Default)
	sc.HoldBeats = or(f.HoldBeats, sc.HoldBeats)
	sc.Spread = or(f.Spread, sc.Spread)
	sc.Patches = or(f.N, sc.Patches)
	sc.Uneven = or(f.Uneven, sc.Uneven)
	sc.PatchesShow = orString(f.Patches, sc.PatchesShow)
	sc.FreeMotion = f.FreeMotion
	sc.Variation = orString(f.Variation, variation.Default)
	if f.Seed != nil {
		sc.Seed, sc.Pinned = *f.Seed, true
	}
	sc.Fit = orString(f.Fit, sc.Fit)
	sc.Text = or(f.Text, sc.Text)
	sc.TextColor = f.TextColor
	sc.CrossfadeBeats = or(f.CrossfadeBeats, sc.CrossfadeBeats)
	return sc
}

// keysFor are the layout keys a scene with layout l uses; the others are
// removed when its layout changes.
var keysFor = map[string][]string{
	set.Single:    {"hold_beats", "fit"},
	set.Layers:    {"spread", "fit"},
	set.Patchwork: {"hold_beats", "n", "patches", "uneven"},
	set.Grid:      {"hold_beats", "n", "tiles", "fit"},
	set.Train:     {"copies", "spacing", "beats", "offset", "fov", "vanish", "fog"},
}

var layoutKeys = []string{"hold_beats", "spread", "n", "tiles", "patches", "uneven", "copies", "spacing", "beats", "offset", "fov", "vanish", "fog", "fit"}

// writeScene changes scene node m from before to after.
func (e *Editor) writeScene(m *yaml.Node, before, after Scene) {
	d := e.NewScene()
	o := sceneOrder
	field[string]{key: "name", before: before.Name, after: after.Name, always: true, node: str}.apply(m, o)
	field[string]{key: "layout", before: before.Layout, after: after.Layout, always: true, node: str}.apply(m, o)
	if !slices.Equal(before.Images, after.Images) || !mapHas(m, "images") {
		mapSet(m, "images", flowList(after.Images), o)
	}
	uses := func(k string) bool { return slices.Contains(keysFor[after.Layout], k) }
	if uses("hold_beats") {
		field[float64]{key: "hold_beats", before: before.HoldBeats, after: after.HoldBeats, def: d.HoldBeats, node: num}.apply(m, o)
	}
	if uses("spread") {
		field[float64]{key: "spread", before: before.Spread, after: after.Spread, def: d.Spread, node: num}.apply(m, o)
	}
	if uses("n") {
		field[int]{key: "n", before: before.Patches, after: after.Patches, def: d.Patches, node: integer}.apply(m, o)
		field[string]{key: "patches", before: before.PatchesShow, after: after.PatchesShow, def: d.PatchesShow, node: str}.apply(m, o)
		field[float64]{key: "uneven", before: before.Uneven, after: after.Uneven, def: d.Uneven, node: num}.apply(m, o)
	}
	if uses("fit") {
		field[string]{key: "fit", before: before.Fit, after: after.Fit, def: d.Fit, node: str}.apply(m, o)
	}
	if before.Layout != after.Layout {
		for _, k := range layoutKeys {
			if !uses(k) {
				mapDel(m, k)
			}
		}
	}
	field[string]{key: "grade", before: before.Grade, after: after.Grade, always: true, node: str}.apply(m, o)
	field[string]{key: "motion", before: before.Motion, after: after.Motion, always: true, node: str}.apply(m, o)
	field[string]{key: "free_motion", before: before.FreeMotion, after: after.FreeMotion, node: str}.apply(m, o)
	field[string]{key: "variation", before: before.Variation, after: after.Variation, def: d.Variation, node: str}.apply(m, o)
	switch {
	case after.Pinned && (!before.Pinned || before.Seed != after.Seed || !mapHas(m, "seed")):
		mapSet(m, "seed", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatUint(after.Seed, 10)}, o)
	case !after.Pinned:
		mapDel(m, "seed")
	}
	field[bool]{key: "text", before: before.Text, after: after.Text, def: true, node: boolean}.apply(m, o)
	field[string]{key: "text_color", before: before.TextColor, after: after.TextColor, node: str}.apply(m, o)
	field[float64]{key: "crossfade_beats", before: before.CrossfadeBeats, after: after.CrossfadeBeats, def: d.CrossfadeBeats, node: num}.apply(m, o)
	field[int]{key: "bars", before: before.Bars, after: after.Bars, always: true, node: integer}.apply(m, o)
}

// AddScene puts a new scene at the end and returns its index.
func (e *Editor) AddScene(sc Scene) int {
	s := e.scenes(true)
	m := mapping()
	before := e.NewScene()
	before.Name, before.Layout, before.Grade, before.Motion, before.Bars = "", "", "", "", 0
	e.writeScene(m, before, sc)
	s.Content = append(s.Content, m)
	e.setDirty = true
	return len(s.Content) - 1
}

// UpdateScene changes scene i to sc.
func (e *Editor) UpdateScene(i int, sc Scene) {
	e.writeScene(e.sceneNodes()[i], e.Scene(i), sc)
	e.setDirty = true
}

// moving runs change, which reorders the scenes, keeping how each scene
// looks: a scene without a seed of its own gets its position as one, so
// one that moves is given the seed it had.
func (e *Editor) moving(change func(nodes []*yaml.Node) []*yaml.Node) {
	s := e.scenes(true)
	was := map[*yaml.Node]int{}
	for i, n := range s.Content {
		was[n] = i
	}
	s.Content = change(s.Content)
	for i, n := range s.Content {
		old, ok := was[n]
		if !ok || old == i || mapHas(n, "seed") {
			continue
		}
		mapSet(n, "seed", integer(old+1), sceneOrder)
	}
	e.setDirty = true
}

// DuplicateScene copies scene i to just after it, named like it but
// unique, and returns the copy's index. The copy looks the same: it has
// the same seed.
func (e *Editor) DuplicateScene(i int) int {
	orig := e.sceneNodes()[i]
	cp := clone(orig)
	cp.HeadComment, cp.FootComment = "", ""
	if len(cp.Content) > 0 {
		cp.Content[0].HeadComment = ""
	}
	if !mapHas(cp, "seed") {
		mapSet(cp, "seed", integer(i+1), sceneOrder)
	}
	mapSet(cp, "name", str(e.UniqueName(e.Scene(i).Name)), sceneOrder)
	e.moving(func(nodes []*yaml.Node) []*yaml.Node { return slices.Insert(nodes, i+1, cp) })
	return i + 1
}

// MoveScene moves scene i to position to.
func (e *Editor) MoveScene(i, to int) {
	if to < 0 || to >= len(e.sceneNodes()) || to == i {
		return
	}
	e.moving(func(nodes []*yaml.Node) []*yaml.Node {
		n := nodes[i]
		nodes = slices.Delete(nodes, i, i+1)
		return slices.Insert(nodes, to, n)
	})
}

// RemoveScene removes scene i.
func (e *Editor) RemoveScene(i int) {
	e.moving(func(nodes []*yaml.Node) []*yaml.Node { return slices.Delete(nodes, i, i+1) })
}

// UniqueName is base if no scene has that name, else base-2, base-3...
func (e *Editor) UniqueName(base string) string {
	if base == "" {
		base = "scene"
	}
	taken := map[string]bool{}
	for _, sc := range e.Scenes() {
		taken[sc.Name] = true
	}
	if !taken[base] {
		return base
	}
	for k := 2; ; k++ {
		if n := fmt.Sprintf("%s-%d", base, k); !taken[n] {
			return n
		}
	}
}

// NameTaken reports whether a scene other than scene self (-1 for none)
// has the name.
func (e *Editor) NameTaken(name string, self int) bool {
	for i, sc := range e.Scenes() {
		if i != self && sc.Name == name {
			return true
		}
	}
	return false
}

// placeSeed is the seed a scene without one gets from its place, i from 0,
// as the Set file gives it.
func placeSeed(i int) uint64 {
	return uint64(max(i, 0)) + 1
}

func orString(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
