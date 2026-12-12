package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/huh"

	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/setedit"
)

// script answers edit's questions in order: each menu with the next key
// ("!abort" backs out), each form with the next function.
type script struct {
	t        *testing.T
	choices  []string
	asked    []string // the title of every menu
	newSet   func(*setedit.Settings)
	settings func(*setedit.Settings)
	scenes   []func(sceneForm)
	heads    []func(*setedit.Custom, []setedit.Choice)
	dials    []func(*setedit.Custom)
}

var errTooOften = errors.New("asked once too often")

func (s *script) Choose(title, _ string, options []option) (string, error) {
	s.asked = append(s.asked, title)
	if len(s.choices) == 0 {
		s.t.Errorf("menu %q: no answer left", title)
		return "", errTooOften
	}
	k := s.choices[0]
	s.choices = s.choices[1:]
	if k == "!abort" {
		return "", huh.ErrUserAborted
	}
	if !slices.ContainsFunc(options, func(o option) bool { return o.key == k }) {
		s.t.Errorf("menu %q has no %q", title, k)
	}
	return k, nil
}

func (s *script) NewSet(st *setedit.Settings) error {
	if s.newSet == nil {
		return huh.ErrUserAborted
	}
	s.newSet(st)
	return nil
}

func (s *script) Settings(st *setedit.Settings) error {
	s.settings(st)
	return nil
}

func (s *script) Scene(f sceneForm) error {
	if len(s.scenes) == 0 {
		s.t.Error("scene form: no answer left")
		return errTooOften
	}
	s.scenes[0](f)
	s.scenes = s.scenes[1:]
	return nil
}

func (s *script) CustomHead(c *setedit.Custom, bases []setedit.Choice, _ bool) error {
	s.heads[0](c, bases)
	s.heads = s.heads[1:]
	return nil
}

func (s *script) CustomDials(c *setedit.Custom) error {
	s.dials[0](c)
	s.dials = s.dials[1:]
	return nil
}

// previews records what each preview showed, without ffmpeg.
type previews struct{ scenes []setedit.Scene }

func fakePreviews(t *testing.T) *previews {
	p := &previews{}
	oldRender, oldOpen := renderPreview, openFile
	t.Cleanup(func() { renderPreview, openFile = oldRender, oldOpen })
	renderPreview = func(ed *setedit.Editor, sc setedit.Scene, i int, out string) error {
		p.scenes = append(p.scenes, sc)
		return nil
	}
	openFile = func(string) error { return nil }
	return p
}

// newGig is a folder for a gig with two folders of images.
func newGig(t *testing.T) string {
	dir := t.TempDir()
	for _, p := range []string{"faces/a.png", "faces/b.png", "notebook/1.png", "notebook/2.png"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(p)), 0o750); err != nil {
			t.Fatal(err)
		}
		writeTestPNG(t, filepath.Join(dir, p))
	}
	return dir
}

func pick(f sceneForm, names ...string) []string {
	var idx []int
	for i, s := range f.sources {
		if slices.Contains(names, s.Name) {
			idx = append(idx, i)
		}
	}
	return setedit.ImagesFor(f.sources, idx, nil)
}

func TestEditANewGig(t *testing.T) {
	dir := newGig(t)
	pv := fakePreviews(t)
	s := &script{t: t,
		newSet: func(st *setedit.Settings) { st.MinBPM, st.MaxBPM, st.Words = 120, 130, "NLTL" },
		scenes: []func(sceneForm){
			func(f sceneForm) {
				f.scene.Images = pick(f, "faces")
				f.scene.Name = f.uniqueName("faces")
				f.scene.Bars = 8
			},
			func(f sceneForm) {
				f.scene.Images = pick(f, "notebook", "faces")
				f.scene.Name, f.scene.Layout, f.scene.Spread = "stack", set.Layers, 0.5
			},
		},
		choices: []string{
			"add", "preview", "put", // the first scene, previewed
			"add", "put", // a second
			"scene:0", "down", // moved after the second
			"save", "quit",
		},
	}
	var out bytes.Buffer
	if err := runEdit(&out, filepath.Join(dir, "set.yaml"), s); err != nil {
		t.Fatal(err)
	}
	if len(pv.scenes) != 1 || pv.scenes[0].Name != "faces" {
		t.Errorf("previews: %+v", pv.scenes)
	}
	if !strings.Contains(out.String(), "Saved set.yaml.") {
		t.Errorf("output:\n%s", out.String())
	}
	got, err := set.Load(filepath.Join(dir, "set.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Beat.MinBPM != 120 || got.Text == nil || got.Text.Words != "NLTL" || len(got.Scenes) != 2 {
		t.Fatalf("loaded: %+v", got)
	}
	if a, b := got.Scenes[0], got.Scenes[1]; a.Name != "stack" || a.Spread != 0.5 || len(a.Images) != 4 || b.Name != "faces" || b.Bars != 8 || b.Seed != 1 {
		t.Errorf("scenes: %+v / %+v", a, b)
	}
	if _, err := os.Stat(filepath.Join(dir, "nltl.yaml")); err == nil {
		t.Error("nltl.yaml written with no custom grades or motions")
	}
}

func TestEditNewGradeFromTheSceneForm(t *testing.T) {
	dir := newGig(t)
	pv := fakePreviews(t)
	s := &script{t: t,
		newSet: func(*setedit.Settings) {},
		scenes: []func(sceneForm){func(f sceneForm) {
			f.scene.Images, f.scene.Name = pick(f, "notebook"), "pages"
			f.scene.Grade = newOne
		}},
		heads: []func(*setedit.Custom, []setedit.Choice){func(c *setedit.Custom, bases []setedit.Choice) {
			if c.Extends != "muted" || len(bases) == 0 {
				t.Errorf("starts from %q, bases %d", c.Extends, len(bases))
			}
			c.Extends, c.Name, c.Description = "mono", "xerox", "A harsh photocopy"
		}},
		dials: []func(*setedit.Custom){func(c *setedit.Custom) {
			if mono, _ := grade.Get("mono"); c.Values[1] != mono.Saturation {
				t.Errorf("dials didn't start from mono: %v", c.Values)
			}
			c.Values[0], c.Values[4] = 80, 70
		}},
		choices: []string{"add", "preview", "put", "put", "save", "quit"},
	}
	if err := runEdit(&bytes.Buffer{}, filepath.Join(dir, "set.yaml"), s); err != nil {
		t.Fatal(err)
	}
	if len(pv.scenes) != 1 || pv.scenes[0].Grade != "xerox" || pv.scenes[0].Name != "pages" {
		t.Errorf("the grade was previewed on %+v", pv.scenes)
	}
	cfg, err := os.ReadFile(filepath.Join(dir, "nltl.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "grades:\n  - name: xerox\n    description: A harsh photocopy\n    extends: mono\n    contrast: 80\n    grain: 70\n"; string(cfg) != want {
		t.Errorf("nltl.yaml:\n%s", cfg)
	}
	got, err := set.Load(filepath.Join(dir, "set.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if g := got.Scenes[0].Grade; g.Name != "xerox" || g.Contrast != 80 {
		t.Errorf("scene grade = %+v", g)
	}
}

func savedGig(t *testing.T) string {
	dir := newGig(t)
	body := "config: nltl.yaml\nscenes:\n  - name: faces\n    layout: single\n    images: [faces/*.png]\n    grade: muted\n    motion: slow\n    bars: 16\n"
	cfg := "motions:\n  - name: slow\n    extends: gentle\n    breath_beats: 16\n"
	for name, b := range map[string]string{"set.yaml": body, "nltl.yaml": cfg} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestEditQuitWithUnsavedChanges(t *testing.T) {
	dir := savedGig(t)
	before, _ := os.ReadFile(filepath.Join(dir, "set.yaml"))
	s := &script{t: t, choices: []string{
		"scene:0", "copy",
		"quit", "back", // back to the list
		"!abort", "discard", // ctrl-c asks too
	}}
	if err := runEdit(&bytes.Buffer{}, filepath.Join(dir, "set.yaml"), s); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "set.yaml")); !bytes.Equal(before, after) {
		t.Error("written without saving")
	}
	if n := slices.Index(s.asked, "set.yaml (not saved)"); n < 0 {
		t.Errorf("the list doesn't say it isn't saved: %q", s.asked)
	}
}

func TestEditSaveAndQuit(t *testing.T) {
	dir := savedGig(t)
	s := &script{t: t, choices: []string{"scene:0", "copy", "quit", "save"}}
	if err := runEdit(&bytes.Buffer{}, filepath.Join(dir, "set.yaml"), s); err != nil {
		t.Fatal(err)
	}
	got, err := set.Load(filepath.Join(dir, "set.yaml"))
	if err != nil || len(got.Scenes) != 2 || got.Scenes[1].Name != "faces-2" {
		t.Errorf("after save and quit: %v %+v", err, got)
	}
}

func TestEditRenameACustomMotion(t *testing.T) {
	dir := savedGig(t)
	s := &script{t: t,
		heads: []func(*setedit.Custom, []setedit.Choice){func(c *setedit.Custom, bases []setedit.Choice) {
			if slices.ContainsFunc(bases, func(l setedit.Choice) bool { return l.Name == "slow" }) {
				t.Error("slow can extend itself")
			}
			c.Name = "slower"
		}},
		dials:   []func(*setedit.Custom){func(c *setedit.Custom) { c.Values[1] = 32 }},
		choices: []string{"customs", "motion:slow", "edit", "put", "back", "save", "quit"},
	}
	if err := runEdit(&bytes.Buffer{}, filepath.Join(dir, "set.yaml"), s); err != nil {
		t.Fatal(err)
	}
	got, err := set.Load(filepath.Join(dir, "set.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if m := got.Scenes[0].Motion; m.Name != "slower" || m.BreathBeats != 32 {
		t.Errorf("motion = %+v", m)
	}
}

func TestEditRefusesToRemoveAMotionInUse(t *testing.T) {
	dir := savedGig(t)
	s := &script{t: t, choices: []string{"customs", "motion:slow", "remove", "yes", "back", "quit"}}
	var out bytes.Buffer
	if err := runEdit(&out, filepath.Join(dir, "set.yaml"), s); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `Not removed: motion "slow" is still used: scenes "faces" use it`) {
		t.Errorf("output:\n%s", out.String())
	}
}

func TestEditWontSaveABrokenSet(t *testing.T) {
	dir := newGig(t)
	s := &script{t: t, newSet: func(*setedit.Settings) {}, choices: []string{"save", "quit", "discard"}}
	var out bytes.Buffer
	if err := runEdit(&out, filepath.Join(dir, "set.yaml"), s); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Not saved:") || !strings.Contains(out.String(), "at least one scene") {
		t.Errorf("output:\n%s", out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "set.yaml")); err == nil {
		t.Error("written")
	}
}

func TestEditBackingOutOfANewSetWritesNothing(t *testing.T) {
	dir := newGig(t)
	if err := runEdit(&bytes.Buffer{}, filepath.Join(dir, "set.yaml"), &script{t: t}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "set.yaml")); err == nil {
		t.Error("written")
	}
}

func TestEditOffersToAddImagesAFolderGained(t *testing.T) {
	dir := savedGig(t)
	writeTestPNG(t, filepath.Join(dir, "faces", "c.jpg"))
	s := &script{t: t, choices: []string{"add", "save", "quit"}}
	if err := runEdit(&bytes.Buffer{}, filepath.Join(dir, "set.yaml"), s); err != nil {
		t.Fatal(err)
	}
	got, err := set.Load(filepath.Join(dir, "set.yaml"))
	if err != nil || len(got.Scenes[0].Images) != 3 {
		t.Errorf("images: %v %v", err, got.Scenes[0].Images)
	}
}

func TestEditSettings(t *testing.T) {
	dir := savedGig(t)
	s := &script{t: t,
		settings: func(st *setedit.Settings) { st.PhraseBars, st.Words = 8, "HELLO" },
		choices:  []string{"settings", "save", "quit"},
	}
	if err := runEdit(&bytes.Buffer{}, filepath.Join(dir, "set.yaml"), s); err != nil {
		t.Fatal(err)
	}
	got, err := set.Load(filepath.Join(dir, "set.yaml"))
	if err != nil || got.PhraseBars != 8 || got.Text == nil || got.Text.Words != "HELLO" {
		t.Errorf("settings: %v %+v", err, got)
	}
}

func TestEditCmdArgs(t *testing.T) {
	dir := newGig(t)
	t.Chdir(dir)
	var s *script
	old := newPrompter
	t.Cleanup(func() { newPrompter = old })
	newPrompter = func() prompter { return s }
	s = &script{t: t} // backs out of the new Set
	if _, err := runLive(t, "edit"); err != nil {
		t.Fatal(err)
	}
	if _, err := runLive(t, "edit", "a.yaml", "b.yaml"); err == nil {
		t.Error("took two files")
	}
}

func TestFormChecks(t *testing.T) {
	for in, ok := range map[string]bool{"125-145": true, "125 - 145": true, "120-240": false, "145-125": false, "30-50": false, "125": false, "a-b": false} {
		if (validRange(in) == nil) != ok {
			t.Errorf("validRange(%q) ok = %v", in, !ok)
		}
	}
	if validNum(0, 1, false)("0") != nil || validNum(0, 1, false)("1.5") == nil || validNum(0, 0, true)("0") == nil || validNum(0, 0, false)("1e9") != nil {
		t.Error("validNum")
	}
	if validInt(1, 0)("0") == nil || validInt(1, 3)("4") == nil || validInt(1, 3)("2") != nil || validInt(1, 3)("x") == nil {
		t.Error("validInt")
	}
	if validColor("", true) != nil || validColor("", false) == nil || validColor("art.primary", false) != nil || validColor("#12345", false) == nil {
		t.Error("validColor")
	}
}

// A grade list opened on a grade in the middle shows every grade, the ones
// above it too: a list given a height opens scrolled to its value.
func TestListsShowEveryOption(t *testing.T) {
	e, err := setedit.Open(filepath.Join(t.TempDir(), "set.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	choices := e.Choices(setedit.Grades)
	v := choices[len(choices)/2].Name
	sel := namedSelect("Grade", "how the picture looks", choices, "New grade…", &v)
	form := huh.NewForm(huh.NewGroup(sel))
	form.Init()
	form.Update(nil)
	view := form.View()
	for _, c := range []string{choices[0].Name, choices[len(choices)-1].Name, "New grade…"} {
		if !strings.Contains(view, c) {
			t.Errorf("%q isn't shown:\n%s", c, view)
		}
	}

	// A list longer than maxList scrolls, and says so.
	many := make([]setedit.Choice, maxList+5)
	for i := range many {
		many[i] = setedit.Choice{Name: fmt.Sprintf("g%02d", i)}
	}
	v = "g00"
	form = huh.NewForm(huh.NewGroup(namedSelect("Grade", "how the picture looks", many, "New grade…", &v)))
	form.Init()
	if view := form.View(); strings.Contains(view, "g28") {
		t.Errorf("a long list should scroll:\n%s", view)
	}
	if !strings.Contains(scrolls(maxList+6), "30 options: ↑ ↓ to see them all") || scrolls(maxList) != "" {
		t.Error("only a list too long to show whole says it scrolls")
	}
}
