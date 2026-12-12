package setedit

import (
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/nothinglefttolearn/nltl-animate/internal/ffmpeg"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
)

// gig makes a gig folder: image folders, a loose image, and the files
// given (name → contents).
func gig(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for _, p := range []string{"faces/a.png", "faces/b.png", "faces/c.JPG", "notebook/1.png", "notebook/2.png", "poster.png", ".hidden/x.png"} {
		writePNG(t, filepath.Join(dir, p))
	}
	if err := os.MkdirAll(filepath.Join(dir, "empty"), 0o750); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func writePNG(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func open(t *testing.T, p string) *Editor {
	t.Helper()
	e, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

const handWritten = `# My gig.
config: nltl.yaml          # the looks
bpm_range: [120, 130]      # house

scenes:
  # The opener.
  - name: opening
    layout: single
    images: [poster.png]
    grade: clean
    motion: still
    hold_beats: 4            # written by hand at its default
    bars: 16

  - name: faces
    layout: layers
    images: [faces/*.png]
    grade: dream
    motion: slow
    bars: 8
`

const handConfig = `# Looks for my gig.
motions:
  # Slower.
  - name: slow
    extends: gentle
    breath_beats: 16
`

func TestOpenAndSaveUnchangedWritesNothing(t *testing.T) {
	dir := gig(t, map[string]string{"set.yaml": handWritten, "nltl.yaml": handConfig})
	e := open(t, filepath.Join(dir, "set.yaml"))
	if e.Dirty() {
		t.Fatal("dirty right after opening")
	}
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, "set.yaml")); got != handWritten {
		t.Errorf("set.yaml changed:\n%s", got)
	}
}

func TestUpdateSceneKeepsTheRestOfTheFile(t *testing.T) {
	dir := gig(t, map[string]string{"set.yaml": handWritten, "nltl.yaml": handConfig})
	e := open(t, filepath.Join(dir, "set.yaml"))
	sc := e.Scene(1)
	sc.Bars = 32
	sc.Spread = 0.5
	e.UpdateScene(1, sc)
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(handWritten, "    images: [faces/*.png]\n", "    images: [faces/*.png]\n    spread: 0.5\n", 1)
	want = strings.Replace(want, "bars: 8\n", "bars: 32\n", 1)
	if got := read(t, filepath.Join(dir, "set.yaml")); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if got := read(t, filepath.Join(dir, "nltl.yaml")); got != handConfig {
		t.Errorf("nltl.yaml was written though nothing in it changed:\n%s", got)
	}
}

func TestBackToDefaultRemovesTheKeyButAnUntouchedOneStays(t *testing.T) {
	dir := gig(t, map[string]string{"set.yaml": handWritten, "nltl.yaml": handConfig})
	e := open(t, filepath.Join(dir, "set.yaml"))

	sc := e.Scene(0)
	sc.Bars = 8 // hold_beats untouched: its hand-written key stays
	e.UpdateScene(0, sc)
	data, _ := encode(e.setDoc, e.setOrig)
	if !strings.Contains(string(data), "hold_beats: 4            # written by hand") {
		t.Errorf("an untouched key at its default was removed:\n%s", data)
	}

	sc = e.Scene(1)
	sc.Spread = 0.5
	e.UpdateScene(1, sc)
	sc.Spread = 1 // back to the default
	e.UpdateScene(1, e.Scene(1))
	before := e.Scene(1)
	after := before
	after.Spread = 1
	e.UpdateScene(1, after)
	if mapHas(e.sceneNodes()[1], "spread") {
		t.Error("spread back at its default is still written")
	}
}

func TestNewSet(t *testing.T) {
	dir := gig(t, nil)
	e := open(t, filepath.Join(dir, "set.yaml"))
	if e.Exists() {
		t.Fatal("exists before it was written")
	}
	s := DefaultSettings()
	s.Words = "NLTL"
	s.End = set.Shuffle
	e.Init(s)
	if err := e.Save(); err == nil || !strings.Contains(err.Error(), "at least one scene") {
		t.Fatalf("saved a Set with no scenes: %v", err)
	}

	sc := e.NewScene()
	sc.Name, sc.Images = "faces", []string{"faces/*.JPG", "faces/*.png"}
	e.AddScene(sc)
	sc = e.NewScene()
	sc.Name, sc.Layout, sc.Images, sc.Patches = "pages", set.Patchwork, []string{"notebook/*.png"}, 9
	e.AddScene(sc)
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	got := read(t, filepath.Join(dir, "set.yaml"))
	want := `# A Set for nltl-live: scenes, each a layout with images, a grade and a
# motion, played in order for so many bars. Image paths are relative to
# this file.
#
#   nltl-live edit set.yaml                 # change it
#   nltl-live check set.yaml                # check it before a gig
#   nltl-live play --audio mix.wav set.yaml # rehearse it

end: shuffle
text:
  words: NLTL

scenes:
  - name: faces
    layout: single
    images: [faces/*.JPG, faces/*.png]
    grade: muted
    motion: steady
    bars: 16

  - name: pages
    layout: patchwork
    images: [notebook/*.png]
    n: 9
    grade: muted
    motion: steady
    bars: 16
`
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if _, err := set.Load(filepath.Join(dir, "set.yaml")); err != nil {
		t.Errorf("the saved Set doesn't load: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "nltl.yaml")); err == nil {
		t.Error("nltl.yaml written with no custom grade or motion")
	}
	if e.Dirty() {
		t.Error("dirty after saving")
	}
}

func TestNewSceneAddedToASpacedFileGetsABlankLine(t *testing.T) {
	dir := gig(t, map[string]string{"set.yaml": handWritten, "nltl.yaml": handConfig})
	e := open(t, filepath.Join(dir, "set.yaml"))
	sc := e.NewScene()
	sc.Name, sc.Images = "pages", []string{"notebook/*.png"}
	e.AddScene(sc)
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	want := handWritten + "\n  - name: pages\n    layout: single\n    images: [notebook/*.png]\n    grade: muted\n    motion: steady\n    bars: 16\n"
	if got := read(t, filepath.Join(dir, "set.yaml")); got != want {
		t.Errorf("got:\n%s", got)
	}
}

func TestSaveRefusesASetThatWouldNotLoad(t *testing.T) {
	dir := gig(t, map[string]string{"set.yaml": handWritten, "nltl.yaml": handConfig})
	e := open(t, filepath.Join(dir, "set.yaml"))
	sc := e.Scene(0)
	sc.Images = []string{"gone/*.png"}
	e.UpdateScene(0, sc)
	err := e.Save()
	if err == nil || !strings.Contains(err.Error(), `nothing matches "gone/*.png"`) {
		t.Fatalf("err = %v", err)
	}
	if got := read(t, filepath.Join(dir, "set.yaml")); got != handWritten {
		t.Error("written anyway")
	}
}

func TestSaveRefusesLayoutsNltlLiveCannotPlay(t *testing.T) {
	grid := strings.Replace(handWritten, "layout: layers", "layout: grid", 1)
	dir := gig(t, map[string]string{"set.yaml": grid, "nltl.yaml": handConfig})
	e := open(t, filepath.Join(dir, "set.yaml"))
	if err := e.Check(); err == nil || !strings.Contains(err.Error(), "can't play grid") {
		t.Errorf("err = %v", err)
	}
}

func TestChangingLayoutDropsTheOldLayoutsKeys(t *testing.T) {
	dir := gig(t, map[string]string{"set.yaml": handWritten, "nltl.yaml": handConfig})
	e := open(t, filepath.Join(dir, "set.yaml"))
	sc := e.Scene(0)
	sc.Layout, sc.Patches = set.Patchwork, 5
	e.UpdateScene(0, sc)
	n := e.sceneNodes()[0]
	if mapHas(n, "fit") || !mapHas(n, "hold_beats") || !mapHas(n, "n") {
		t.Errorf("patchwork keys wrong: fit %v, hold_beats %v, n %v", mapHas(n, "fit"), mapHas(n, "hold_beats"), mapHas(n, "n"))
	}
	sc = e.Scene(0)
	sc.Layout = set.Layers
	e.UpdateScene(0, sc)
	if mapHas(n, "n") || mapHas(n, "hold_beats") {
		t.Error("layers kept patchwork's keys")
	}
	if err := e.Check(); err != nil {
		t.Error(err)
	}
}

func TestMovingScenesKeepsTheirSeeds(t *testing.T) {
	dir := gig(t, map[string]string{"set.yaml": handWritten, "nltl.yaml": handConfig})
	e := open(t, filepath.Join(dir, "set.yaml"))
	e.MoveScene(1, 0)
	got := e.Scenes()
	if got[0].Name != "faces" || got[0].Seed != 2 || !got[0].Pinned || got[1].Seed != 1 || !got[1].Pinned {
		t.Errorf("after the move: %+v", got)
	}

	e = open(t, filepath.Join(dir, "set.yaml"))
	e.RemoveScene(0)
	if sc := e.Scene(0); sc.Seed != 2 || !sc.Pinned {
		t.Errorf("after removing the first, the second has seed %d (pinned %v)", sc.Seed, sc.Pinned)
	}

	e = open(t, filepath.Join(dir, "set.yaml"))
	e.MoveScene(0, 5) // nowhere: nothing changes
	if e.Dirty() {
		t.Error("an impossible move changed something")
	}
}

func TestDuplicateScene(t *testing.T) {
	dir := gig(t, map[string]string{"set.yaml": handWritten, "nltl.yaml": handConfig})
	e := open(t, filepath.Join(dir, "set.yaml"))
	i := e.DuplicateScene(0)
	if i != 1 {
		t.Fatalf("copy at %d", i)
	}
	got := e.Scenes()
	if len(got) != 3 || got[1].Name != "opening-2" || got[1].Seed != 1 || got[0].Seed != 1 {
		t.Errorf("scenes: %+v", got)
	}
	if got[2].Name != "faces" || got[2].Seed != 2 || !got[2].Pinned {
		t.Errorf("the scene after moved without its seed: %+v", got[2])
	}
	if c := e.sceneNodes()[1]; c.Content[0].HeadComment != "" {
		t.Errorf("the copy took the original's comment: %q", c.Content[0].HeadComment)
	}
	if err := e.Check(); err != nil {
		t.Error(err)
	}
	if n := e.UniqueName("opening"); n != "opening-3" {
		t.Errorf("UniqueName = %q", n)
	}
}

func TestSettings(t *testing.T) {
	dir := gig(t, map[string]string{"set.yaml": handWritten, "nltl.yaml": handConfig})
	e := open(t, filepath.Join(dir, "set.yaml"))
	s := e.Settings()
	if s.MinBPM != 120 || s.MaxBPM != 130 || s.PhraseBars != set.DefaultPhraseBars || s.Words != "" {
		t.Fatalf("settings: %+v", s)
	}
	if e.MidBPM() != 125 {
		t.Errorf("mid = %g", e.MidBPM())
	}
	s.MinBPM, s.MaxBPM = 125, 145 // the default: the key goes
	s.Words, s.TextBars = "NLTL", 8
	e.SetSettings(s)
	r := e.root()
	if mapHas(r, "bpm_range") {
		t.Error("bpm_range at its default is still written")
	}
	if t2 := mapGet(r, "text"); t2 == nil || mapGet(t2, "bars").Value != "8" || mapHas(t2, "every_bars") {
		t.Errorf("text written wrong")
	}
	s = e.Settings()
	s.Words = ""
	e.SetSettings(s)
	if mapHas(r, "text") {
		t.Error("text kept with no words")
	}
	if err := e.Check(); err != nil {
		t.Error(err)
	}
}

func TestAddCustomMakesTheConfig(t *testing.T) {
	noConfig := strings.Replace(strings.Replace(handWritten, "config: nltl.yaml          # the looks\n", "", 1), "motion: slow", "motion: gentle", 1)
	dir := gig(t, map[string]string{"set.yaml": noConfig})
	e := open(t, filepath.Join(dir, "set.yaml"))
	if e.ConfigPath() != "" {
		t.Fatalf("config path %q before there is one", e.ConfigPath())
	}
	v := e.Values(Grades, "mono")
	v[0] = 80 // contrast
	if err := e.AddCustom(Custom{Kind: Grades, Name: "xerox", Description: "Harsh photocopy", Extends: "mono", Values: v}); err != nil {
		t.Fatal(err)
	}
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, "nltl.yaml")); got != "grades:\n  - name: xerox\n    description: Harsh photocopy\n    extends: mono\n    contrast: 80\n" {
		t.Errorf("nltl.yaml:\n%s", got)
	}
	if got := read(t, filepath.Join(dir, "set.yaml")); !strings.HasPrefix(got, "# My gig.\nconfig: nltl.yaml\nbpm_range") {
		t.Errorf("set.yaml doesn't name its config first:\n%s", got)
	}
	if e.ConfigShared() {
		t.Error("a config beside the Set is called shared")
	}
}

func TestCustoms(t *testing.T) {
	dir := gig(t, map[string]string{"set.yaml": handWritten, "nltl.yaml": handConfig})
	e := open(t, filepath.Join(dir, "set.yaml"))
	ms, err := e.Customs(Motions)
	if err != nil || len(ms) != 1 || ms[0].Name != "slow" || ms[0].Extends != "gentle" || ms[0].Values[1] != 16 {
		t.Fatalf("customs = %+v, %v", ms, err)
	}
	choices := e.Choices(Motions)
	if choices[0].Name != "slow" || !choices[0].Custom || slices.ContainsFunc(choices[1:], func(l Choice) bool { return l.Custom }) {
		t.Errorf("choices: custom ones first: %+v", choices[:2])
	}

	// A name that clashes, a value out of range: refused, nothing changes.
	v := e.Values(Motions, "slow")
	if err := e.AddCustom(Custom{Kind: Motions, Name: "gentle", Extends: "slow", Values: v}); err == nil {
		t.Error("took a built-in's name")
	}
	bad := slices.Clone(v)
	bad[0] = 99
	if err := e.AddCustom(Custom{Kind: Motions, Name: "huge", Extends: "slow", Values: bad}); err == nil || !strings.Contains(err.Error(), "breath must be") {
		t.Errorf("out of range: %v", err)
	}

	// One extending a custom one, then the custom one renamed: everything
	// follows the new name.
	v2 := slices.Clone(v)
	v2[2] = 3 // shake
	if err := e.AddCustom(Custom{Kind: Motions, Name: "shaky", Extends: "slow", Values: v2}); err != nil {
		t.Fatal(err)
	}
	if err := e.RemoveCustom(Motions, "slow"); err == nil || !strings.Contains(err.Error(), `"faces"`) || !strings.Contains(err.Error(), `"shaky" extend it`) {
		t.Errorf("removed while in use: %v", err)
	}
	slow := ms[0]
	slow.Name = "slower"
	slow.Values[1] = 32
	if err := e.UpdateCustom("slow", slow); err != nil {
		t.Fatal(err)
	}
	if sc := e.Scene(1); sc.Motion != "slower" {
		t.Errorf("scene motion = %q", sc.Motion)
	}
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	want := `# Looks for my gig.
motions:
  # Slower.
  - name: slower
    extends: gentle
    breath_beats: 32

  - name: shaky
    extends: slower
    shake: 3
`
	if got := read(t, filepath.Join(dir, "nltl.yaml")); got != want {
		t.Errorf("nltl.yaml:\n%s\nwant:\n%s", got, want)
	}
	if bases := e.Bases(Motions, "slower"); slices.ContainsFunc(bases, func(l Choice) bool { return l.Name == "shaky" || l.Name == "slower" }) {
		t.Error("a custom one can extend itself or one after it")
	}

	// A new base: every dial that differs from it is written.
	shaky, _ := e.Customs(Motions)
	sh := shaky[1]
	sh.Extends = "still"
	if err := e.UpdateCustom("shaky", sh); err != nil {
		t.Fatal(err)
	}
	if got := e.Values(Motions, "shaky"); !slices.Equal(got, sh.Values) {
		t.Errorf("changing the base changed the values: %v, want %v", got, sh.Values)
	}

	sc := e.Scene(1)
	sc.Motion = "gentle"
	e.UpdateScene(1, sc)
	if err := e.RemoveCustom(Motions, "shaky"); err != nil {
		t.Error(err)
	}
	if err := e.RemoveCustom(Motions, "slower"); err != nil {
		t.Error(err)
	}
	if err := e.Check(); err != nil {
		t.Error(err)
	}
}

func TestSharedConfigIsFollowed(t *testing.T) {
	root := t.TempDir()
	shared := filepath.Join(root, "shared")
	if err := os.MkdirAll(shared, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shared, "looks.yaml"), []byte(handConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "gig")
	writePNG(t, filepath.Join(dir, "poster.png"))
	writePNG(t, filepath.Join(dir, "faces/a.png"))
	body := strings.Replace(handWritten, "config: nltl.yaml", "config: ../shared/looks.yaml", 1)
	if err := os.WriteFile(filepath.Join(dir, "set.yaml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	e := open(t, filepath.Join(dir, "set.yaml"))
	if !e.ConfigShared() || e.ConfigPath() != filepath.Join(shared, "looks.yaml") {
		t.Fatalf("config %q, shared %v", e.ConfigPath(), e.ConfigShared())
	}
	if err := e.AddCustom(Custom{Kind: Grades, Name: "mine", Extends: "muted", Values: e.Values(Grades, "muted")}); err != nil {
		t.Fatal(err)
	}
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, filepath.Join(shared, "looks.yaml")), "name: mine") {
		t.Error("the custom one didn't go into the shared config")
	}
	if _, err := os.Stat(filepath.Join(dir, "nltl.yaml")); err == nil {
		t.Error("made a local nltl.yaml beside a shared one")
	}
}

func TestSources(t *testing.T) {
	dir := gig(t, nil)
	writePNG(t, filepath.Join(dir, "odd[1]/x.png"))
	src, err := Sources(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range src {
		names = append(names, s.Name)
	}
	if !slices.Equal(names, []string{"faces", "notebook", "odd[1]", "poster.png"}) {
		t.Fatalf("sources = %v", names)
	}
	if faces := src[0]; faces.Images != 3 || !slices.Equal(faces.Globs, []string{"faces/*.JPG", "faces/*.png"}) {
		t.Errorf("faces = %+v", faces)
	}
	if odd := src[2]; odd.Globs[0] != `odd\[1]/*.png` {
		t.Errorf("odd glob = %q", odd.Globs[0])
	} else if m, _ := filepath.Glob(filepath.Join(dir, odd.Globs[0])); len(m) != 1 {
		t.Errorf("the escaped glob matches %v", m)
	}

	picked, other := Picked([]string{"notebook/*.png", "faces/*.png", "faces/*.JPG", "faces/a*.png", "poster.png"}, src)
	if !slices.Equal(picked, []int{1, 0, 3}) || !slices.Equal(other, []string{"faces/a*.png"}) {
		t.Errorf("picked %v, other %v", picked, other)
	}
	if got := ImagesFor(src, []int{0, 3}, []string{"x/*.png"}); !slices.Equal(got, []string{"faces/*.JPG", "faces/*.png", "poster.png", "x/*.png"}) {
		t.Errorf("ImagesFor = %v", got)
	}
}

func TestDrift(t *testing.T) {
	dir := gig(t, map[string]string{"set.yaml": handWritten, "nltl.yaml": handConfig})
	e := open(t, filepath.Join(dir, "set.yaml"))
	src, _ := Sources(dir)
	drifts := e.Drifts(src)
	if len(drifts) != 1 || drifts[0].Scene != 1 || drifts[0].Folder != "faces" || !slices.Equal(drifts[0].Missing, []string{"faces/*.JPG"}) {
		t.Fatalf("drifts = %+v", drifts)
	}
	e.FixDrift(drifts[0])
	if got := e.Scene(1).Images; !slices.Equal(got, []string{"faces/*.png", "faces/*.JPG"}) {
		t.Errorf("images = %v", got)
	}
	if len(e.Drifts(src)) != 0 {
		t.Error("still drifting")
	}
}

func TestPreview(t *testing.T) {
	dir := gig(t, map[string]string{"set.yaml": handWritten, "nltl.yaml": handConfig})
	e := open(t, filepath.Join(dir, "set.yaml"))
	var got ffmpeg.Options
	old := renderVideo
	t.Cleanup(func() { renderVideo = old })
	renderVideo = func(o ffmpeg.Options) error {
		got = o
		return o.Frames.WriteFrames(io.Discard, 3)
	}

	// A grade not saved yet, tried on a clone.
	try := e.Clone()
	v := e.Values(Grades, "mono")
	v[4] = 90
	if err := try.AddCustom(Custom{Kind: Grades, Name: "gritty", Extends: "mono", Values: v}); err != nil {
		t.Fatal(err)
	}
	sc := try.Scene(1)
	sc.Grade = "gritty"
	if err := try.Preview(sc, 1, filepath.Join(dir, "p.mp4")); err != nil {
		t.Fatal(err)
	}
	if w, h := got.Frames.Size(); w != PreviewWidth || h != PreviewHeight {
		t.Errorf("size %dx%d", w, h)
	}
	if want := 230; got.NumFrames != want { // 16 beats at 125 BPM, 30 fps
		t.Errorf("frames = %d, want %d", got.NumFrames, want)
	}
	if !got.Preview || got.OutputPath != filepath.Join(dir, "p.mp4") {
		t.Errorf("options %+v", got)
	}
	if e.Dirty() {
		t.Error("previewing changed the editor")
	}

	// A scene the rest of the Set doesn't matter to.
	sc = e.NewScene()
	sc.Images = []string{"notebook/*.png"}
	if err := e.Preview(sc, 2, filepath.Join(dir, "p.mp4")); err != nil {
		t.Error(err)
	}
	sc.Images = []string{"nope/*.png"}
	if err := e.Preview(sc, 2, filepath.Join(dir, "p.mp4")); err == nil {
		t.Error("previewed a scene with no images")
	}
}

func TestRestoreKeepsAlignedCommentsAndBlankLines(t *testing.T) {
	orig := "a: 1          # one\n\nb:\n  - x: 1\n\n  - x: 2\n"
	out := "a: 1 # one\nb:\n  - x: 1\n  - x: 3\n  - x: 4\n"
	want := "a: 1          # one\n\nb:\n  - x: 1\n\n  - x: 3\n\n  - x: 4\n"
	if got := string(restore([]byte(orig), []byte(out))); got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
}

// The example Set, with its comments, aligned notes and blank lines: one
// change to one scene changes one line.
func TestExampleSetChangesOneLine(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"gig.yaml", "nltl.yaml"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "examples", "live", f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o600); err != nil { //nolint:gosec // the example files, by name
			t.Fatal(err)
		}
	}
	e := open(t, filepath.Join(dir, "gig.yaml"))
	for _, doc := range []struct {
		node *yaml.Node
		orig []byte
	}{{e.setDoc, e.setOrig}, {e.cfgDoc, e.cfgOrig}} {
		if same, err := encode(doc.node, doc.orig); err != nil || string(same) != string(doc.orig) {
			t.Errorf("unchanged, it doesn't come out the same (%v):\n%s", err, same)
		}
	}
	i := slices.IndexFunc(e.Scenes(), func(s Scene) bool { return s.Name == "tunnel" })
	sc := e.Scene(i)
	sc.Bars = 24
	e.UpdateScene(i, sc)
	got, err := encode(e.setDoc, e.setOrig)
	if err != nil {
		t.Fatal(err)
	}
	was := strings.Split(string(e.setOrig), "\n")
	now := strings.Split(string(got), "\n")
	if len(was) != len(now) {
		t.Fatalf("%d lines became %d", len(was), len(now))
	}
	var changed []string
	for k := range was {
		if was[k] != now[k] {
			changed = append(changed, was[k]+" → "+now[k])
		}
	}
	if len(changed) != 1 || !strings.Contains(changed[0], "bars: 24") {
		t.Errorf("changed lines: %q", changed)
	}
}

// A custom variation goes in the config after the motions, a scene names
// it, and a scene back on plain loses the key.
func TestCustomVariation(t *testing.T) {
	dir := gig(t, map[string]string{"set.yaml": handWritten, "nltl.yaml": handConfig})
	e := open(t, filepath.Join(dir, "set.yaml"))
	v := e.Values(Variations, "plenty")
	if len(v) != len(Variations.Dials()) || v[3] != 6 {
		t.Fatalf("plenty's values: %v", v)
	}
	v[3] = 12 // tilt
	if err := e.AddCustom(Custom{Kind: Variations, Name: "wonky", Extends: "plenty", Values: v}); err != nil {
		t.Fatal(err)
	}
	bad := slices.Clone(v)
	bad[3] = 90
	if err := e.AddCustom(Custom{Kind: Variations, Name: "upended", Extends: "plenty", Values: bad}); err == nil || !strings.Contains(err.Error(), "tilt must be") {
		t.Errorf("a 90° tilt: %v", err)
	}
	if c := e.Choices(Variations); c[0].Name != "wonky" || !c[0].Custom || !strings.Contains(c[0].Summary, "12°") {
		t.Errorf("choices: %+v", c[0])
	}
	sc := e.Scene(0)
	if sc.Variation != "plain" {
		t.Fatalf("a scene without a variation: %q", sc.Variation)
	}
	sc.Variation = "wonky"
	e.UpdateScene(0, sc)
	if err := e.RemoveCustom(Variations, "wonky"); err == nil || !strings.Contains(err.Error(), "still used") {
		t.Errorf("removed while in use: %v", err)
	}
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	cfg := read(t, filepath.Join(dir, "nltl.yaml"))
	if !strings.Contains(cfg, "variations:\n  - name: wonky\n    extends: plenty\n    tilt: 12\n") || strings.Index(cfg, "variations:") < strings.Index(cfg, "motions:") {
		t.Errorf("nltl.yaml:\n%s", cfg)
	}
	if got := read(t, filepath.Join(dir, "set.yaml")); !strings.Contains(got, "variation: wonky") {
		t.Errorf("set.yaml doesn't name the variation:\n%s", got)
	}
	sc.Variation = "plain"
	e.UpdateScene(0, sc)
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, "set.yaml")); strings.Contains(got, "variation:") {
		t.Errorf("plain should leave the key out:\n%s", got)
	}
}
