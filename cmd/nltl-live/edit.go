package main

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/setedit"
	"github.com/nothinglefttolearn/nltl-animate/internal/variation"
)

func editCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "edit [set.yaml]",
		Short: "Make or change a Set with forms: its scenes, custom grades, motions and variations, and settings",
		Long: `Makes or changes a Set with forms, in the folder of the gig: put a folder of
images there for each kind of picture, then run it. Each scene takes its
images from one or more of those folders (every image in them), or from
images beside the Set.

From the list of scenes you can add, change, copy, move, remove and preview
scenes, make and change custom grades, motions and variations, and change
the Set's settings. A preview is a few silent bars of a scene, as play draws it, that
opens in your video player (it needs ffmpeg).

Nothing is written until you save, and a Set that check would refuse isn't
saved. The Set is set.yaml unless you name another file. Custom grades,
motions and variations go in the config file the Set names (nltl.yaml
beside it, made with the first one). Comments and the order of keys are kept, and only what
differs from the defaults is written.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			path := setedit.DefaultSetFile
			if len(args) == 1 {
				path = args[0]
			}
			return runEdit(cmd.OutOrStdout(), path, newPrompter())
		},
	}
}

// option is one choice in a menu: what it says, and the key it returns.
type option struct{ label, key string }

// prompter asks the questions. The forms are huh's (edit_form.go); tests
// script their own.
type prompter interface {
	// Choose shows a menu and returns the key of the option picked.
	Choose(title, description string, options []option) (string, error)
	// NewSet asks for the settings a new Set starts with.
	NewSet(s *setedit.Settings) error
	// Settings asks for every one of the Set's settings.
	Settings(s *setedit.Settings) error
	// Scene asks for a scene's essentials, its layout's settings and,
	// if wanted, the rest.
	Scene(f sceneForm) error
	// CustomHead asks what a custom grade, motion or variation builds on, its name and
	// description; CustomDials asks for its dials.
	CustomHead(c *setedit.Custom, bases []setedit.Choice, isNew bool) error
	CustomDials(c *setedit.Custom) error
}

// sceneForm is what the scene form needs.
type sceneForm struct {
	scene      *setedit.Scene
	self       int // its index, or -1 for a new scene
	sources    []setedit.Source
	grades     []setedit.Choice
	motions    []setedit.Choice
	variations []setedit.Choice
	// nameTaken reports whether another scene has the name; uniqueName is a
	// free name like it.
	nameTaken  func(string) bool
	uniqueName func(string) string
}

// newOne in a grade, motion or variation list means "make a new one".
const newOne = "+new"

// newPrompter is the prompter edit uses; tests replace it.
var newPrompter = func() prompter { return huhPrompter{} }

// openFile opens path in the default app without waiting; tests replace it.
var openFile = func(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// renderPreview renders a preview; tests replace it.
var renderPreview = func(ed *setedit.Editor, sc setedit.Scene, i int, out string) error {
	return ed.Preview(sc, i, out)
}

// session is one run of edit.
type session struct {
	e   *setedit.Editor
	p   prompter
	out io.Writer
}

// aborted reports whether the person backed out of a form (esc, ctrl-c).
func aborted(err error) bool { return errors.Is(err, huh.ErrUserAborted) }

func runEdit(out io.Writer, path string, p prompter) error {
	e, err := setedit.Open(path)
	if err != nil {
		return err
	}
	s := &session{e: e, p: p, out: out}
	if !e.Exists() {
		st := setedit.DefaultSettings()
		if err := p.NewSet(&st); err != nil {
			if aborted(err) {
				return nil
			}
			return err
		}
		e.Init(st)
		s.say("New Set %s: add its first scene.", filepath.Base(path))
	} else if err := e.Check(); err != nil {
		s.say("This Set has problems; it can't be saved until they're fixed:\n%v", err)
	}
	if e.ConfigShared() {
		s.say("Custom grades, motions and variations are in %s, outside this folder: other Sets may use them too.", e.ConfigPath())
	}
	sources, err := setedit.Sources(e.Dir())
	if err != nil {
		return err
	}
	if len(sources) == 0 {
		s.say("No folders of images beside the Set yet: put one in %s for each kind of picture.", e.Dir())
	}
	if err := s.drifts(sources); err != nil {
		return err
	}
	return s.menu()
}

func (s *session) say(format string, args ...any) {
	_, _ = fmt.Fprintf(s.out, format+"\n", args...)
}

// drifts offers to add the images scenes leave out of their folders.
func (s *session) drifts(sources []setedit.Source) error {
	for _, d := range s.e.Drifts(sources) {
		name := s.e.Scene(d.Scene).Name
		k, err := s.p.Choose(
			fmt.Sprintf("Scene %q leaves out some of %s", name, d.Folder),
			"The folder has images its list doesn't take: "+strings.Join(d.Missing, ", "),
			[]option{{"Add them to the scene", "add"}, {"Leave it as it is", "leave"}})
		switch {
		case aborted(err):
			return nil
		case err != nil:
			return err
		case k == "add":
			s.e.FixDrift(d)
		}
	}
	return nil
}

// menu is the main screen, until quit.
func (s *session) menu() error {
	for {
		scenes := s.e.Scenes()
		var opts []option
		for i, sc := range scenes {
			opts = append(opts, option{fmt.Sprintf("%2d. %s", i+1, sceneLine(sc)), "scene:" + strconv.Itoa(i)})
		}
		opts = append(opts,
			option{"Add scene", "add"},
			option{"Grades, motions & variations", "customs"},
			option{"Set settings", "settings"},
			option{"Save", "save"},
			option{"Quit", "quit"})
		title := filepath.Base(s.e.Path())
		if s.e.Dirty() {
			title += " (not saved)"
		}
		desc := fmt.Sprintf("%d scenes", len(scenes))
		if len(scenes) == 1 {
			desc = "1 scene"
		}
		k, err := s.p.Choose(title, desc, opts)
		if aborted(err) {
			k, err = "quit", nil
		}
		if err != nil {
			return err
		}
		switch {
		case strings.HasPrefix(k, "scene:"):
			i, _ := strconv.Atoi(strings.TrimPrefix(k, "scene:"))
			if err := s.sceneActions(i); err != nil {
				return err
			}
		case k == "add":
			if err := s.editScene(-1, s.e.NewScene()); err != nil {
				return err
			}
		case k == "customs":
			if err := s.customs(); err != nil {
				return err
			}
		case k == "settings":
			st := s.e.Settings()
			switch err := s.p.Settings(&st); {
			case err == nil:
				s.e.SetSettings(st)
			case !aborted(err):
				return err
			}
		case k == "save":
			s.save()
		case k == "quit":
			done, err := s.quit()
			if done || err != nil {
				return err
			}
		}
	}
}

// sceneLine is a scene in one line: name, layout, images, grade, motion,
// variation (unless plain), bars.
func sceneLine(sc setedit.Scene) string {
	images := strings.Join(sc.Images, " ")
	if len(images) > 40 {
		images = images[:39] + "…"
	}
	look := sc.Grade + " · " + sc.Motion
	if sc.Variation != "" && sc.Variation != variation.Default {
		look += " · " + sc.Variation
	}
	return fmt.Sprintf("%-16s %s · %s · %s · %d bars", sc.Name, sc.Layout, images, look, sc.Bars)
}

func (s *session) save() bool {
	if err := s.e.Save(); err != nil {
		s.say("Not saved:\n%v", err)
		return false
	}
	saved := filepath.Base(s.e.Path())
	if s.e.ConfigPath() != "" {
		saved += " and " + filepath.Base(s.e.ConfigPath())
	}
	s.say("Saved %s.", saved)
	return true
}

// quit reports whether to stop: with nothing unsaved, or once the changes
// are saved or let go.
func (s *session) quit() (bool, error) {
	if !s.e.Dirty() {
		return true, nil
	}
	k, err := s.p.Choose("Some changes aren't saved", "",
		[]option{{"Save, then quit", "save"}, {"Quit without saving", "discard"}, {"Go back", "back"}})
	switch {
	case aborted(err):
		return false, nil
	case err != nil:
		return false, err
	}
	switch k {
	case "save":
		return s.save(), nil
	case "discard":
		return true, nil
	}
	return false, nil
}

func (s *session) sceneActions(i int) error {
	sc := s.e.Scene(i)
	k, err := s.p.Choose(sc.Name, sceneLine(sc), []option{
		{"Change it", "edit"}, {"Copy it (placed after it)", "copy"}, {"Move up", "up"}, {"Move down", "down"},
		{"Preview it", "preview"}, {"Remove it", "remove"}, {"Back", "back"},
	})
	switch {
	case aborted(err):
		return nil
	case err != nil:
		return err
	}
	switch k {
	case "edit":
		return s.editScene(i, sc)
	case "copy":
		j := s.e.DuplicateScene(i)
		s.say("Copied %q to %q, number %d.", sc.Name, s.e.Scene(j).Name, j+1)
	case "up":
		s.e.MoveScene(i, i-1)
	case "down":
		s.e.MoveScene(i, i+1)
	case "preview":
		s.preview(s.e, sc, i)
	case "remove":
		k, err := s.p.Choose(fmt.Sprintf("Remove scene %q?", sc.Name), "", []option{{"Remove it", "yes"}, {"Keep it", "no"}})
		if err == nil && k == "yes" {
			s.e.RemoveScene(i)
		}
	}
	return nil
}

// editScene asks for scene i (-1 for a new one), starting from sc, until
// it is put in the Set or let go.
func (s *session) editScene(i int, sc setedit.Scene) error {
	for {
		sources, err := setedit.Sources(s.e.Dir())
		if err != nil {
			return err
		}
		before := sc
		f := sceneForm{
			scene: &sc, self: i, sources: sources,
			grades: s.e.Choices(setedit.Grades), motions: s.e.Choices(setedit.Motions),
			variations: s.e.Choices(setedit.Variations),
			nameTaken:  func(n string) bool { return s.e.NameTaken(n, i) },
			uniqueName: s.e.UniqueName,
		}
		switch err := s.p.Scene(f); {
		case aborted(err):
			return nil
		case err != nil:
			return err
		}
		if sc.Grade == newOne {
			sc.Grade = before.Grade
			if name, ok, err := s.newCustom(setedit.Grades, before.Grade, &sc, i); err != nil {
				return err
			} else if ok {
				sc.Grade = name
			}
		}
		if sc.Motion == newOne {
			sc.Motion = before.Motion
			if name, ok, err := s.newCustom(setedit.Motions, before.Motion, &sc, i); err != nil {
				return err
			} else if ok {
				sc.Motion = name
			}
		}
		if sc.Variation == newOne {
			sc.Variation = before.Variation
			if name, ok, err := s.newCustom(setedit.Variations, before.Variation, &sc, i); err != nil {
				return err
			} else if ok {
				sc.Variation = name
			}
		}

		again, err := s.sceneNext(i, sc)
		if err != nil || !again {
			return err
		}
	}
}

// sceneNext asks what to do with a scene just filled in: put it in the Set,
// preview it, change it again (true) or let it go.
func (s *session) sceneNext(i int, sc setedit.Scene) (bool, error) {
	put := "Add it to the Set"
	if i >= 0 {
		put = "Keep the changes"
	}
	at := i
	if at < 0 {
		at = len(s.e.Scenes())
	}
	for {
		k, err := s.p.Choose(sc.Name, sceneLine(sc), []option{
			{put, "put"}, {"Preview it", "preview"}, {"Change it again", "again"}, {"Let it go", "cancel"},
		})
		switch {
		case aborted(err):
			return false, nil
		case err != nil:
			return false, err
		}
		switch k {
		case "put":
			if i < 0 {
				s.e.AddScene(sc)
			} else {
				s.e.UpdateScene(i, sc)
			}
			return false, nil
		case "preview":
			s.preview(s.e, sc, at)
		case "again":
			return true, nil
		default:
			return false, nil
		}
	}
}

// preview renders sc, as scene i, with ed's grades, motions and variations, and opens
// it.
func (s *session) preview(ed *setedit.Editor, sc setedit.Scene, i int) {
	out := setedit.PreviewFile()
	s.say("Previewing %q: %d bars at %g BPM…", sc.Name, setedit.PreviewBars, ed.MidBPM())
	if err := renderPreview(ed, sc, i, out); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			s.say("A preview needs ffmpeg: install it (brew install ffmpeg) and try again.")
			return
		}
		s.say("No preview:\n%v", err)
		return
	}
	if err := openFile(out); err != nil {
		s.say("The preview is at %s, but it didn't open: %v", out, err)
	}
}

// customs is the "Grades, motions & variations" screen.
func (s *session) customs() error {
	for {
		var opts []option
		for _, k := range setedit.Kinds {
			customs, err := s.e.Customs(k)
			if err != nil {
				s.say("%v", err)
			}
			for _, c := range customs {
				opts = append(opts, option{fmt.Sprintf("%-9s  %-14s %s", k, c.Name, k.Summary(c.Values)), string(k) + ":" + c.Name})
			}
		}
		opts = append(opts, option{"New grade", "new:grade"}, option{"New motion", "new:motion"},
			option{"New variation", "new:variation"}, option{"Back", "back"})
		desc := "No custom ones yet: they'll go in " + setedit.DefaultConfigFile + " beside the Set."
		if p := s.e.ConfigPath(); p != "" {
			desc = "In " + p
			if s.e.ConfigShared() {
				desc += ", outside this folder: other Sets may use these too"
			}
		}
		k, err := s.p.Choose("Grades, motions & variations", desc, opts)
		switch {
		case aborted(err) || k == "back":
			return nil
		case err != nil:
			return err
		}
		kind, name, _ := strings.Cut(k, ":")
		if kind == "new" {
			kind := setedit.Kind(name)
			if _, _, err := s.newCustom(kind, kind.DefaultBase(), nil, -1); err != nil {
				return err
			}
			continue
		}
		if err := s.customActions(setedit.Kind(kind), name); err != nil {
			return err
		}
	}
}

func (s *session) customActions(k setedit.Kind, name string) error {
	k2, err := s.p.Choose(fmt.Sprintf("%s %q", k, name), s.usedBy(k, name),
		[]option{{"Change it", "edit"}, {"Remove it", "remove"}, {"Back", "back"}})
	switch {
	case aborted(err):
		return nil
	case err != nil:
		return err
	}
	switch k2 {
	case "edit":
		return s.editCustom(k, name)
	case "remove":
		desc := ""
		if s.e.ConfigShared() {
			desc = "The config file is outside this folder: other Sets may use it."
		}
		yes, err := s.p.Choose(fmt.Sprintf("Remove %s %q?", k, name), desc, []option{{"Remove it", "yes"}, {"Keep it", "no"}})
		if err != nil || yes != "yes" {
			return nil
		}
		if err := s.e.RemoveCustom(k, name); err != nil {
			s.say("Not removed: %v", err)
		}
	}
	return nil
}

// usedBy says which of this Set's scenes use a custom one.
func (s *session) usedBy(k setedit.Kind, name string) string {
	scenes, ext := s.e.UsedBy(k, name)
	var parts []string
	if len(scenes) > 0 {
		parts = append(parts, "Used by scenes "+strings.Join(scenes, ", ")+" in this Set")
	} else {
		parts = append(parts, "No scene in this Set uses it")
	}
	if len(ext) > 0 {
		parts = append(parts, "extended by "+strings.Join(ext, ", "))
	}
	note := strings.Join(parts, "; ") + "."
	if s.e.ConfigShared() {
		note += " Other Sets may use it too: its config file is outside this folder."
	}
	return note
}

// newCustom makes a custom grade or motion, starting from base, previewed
// on ctx (scene number i) or else the first images beside the Set. It
// returns its name, and whether it was made.
func (s *session) newCustom(k setedit.Kind, base string, ctx *setedit.Scene, i int) (string, bool, error) {
	c := setedit.Custom{Kind: k, Extends: base, Values: s.e.Values(k, base)}
	return s.customLoop(c, "", ctx, i)
}

// editCustom changes the custom one called name.
func (s *session) editCustom(k setedit.Kind, name string) error {
	customs, err := s.e.Customs(k)
	if err != nil {
		return err
	}
	for _, c := range customs {
		if c.Name == name {
			_, _, err := s.customLoop(c, name, nil, -1)
			return err
		}
	}
	return nil
}

// customLoop asks for custom one c (called name, "" for a new one) until it
// is put in the config or let go.
func (s *session) customLoop(c setedit.Custom, name string, ctx *setedit.Scene, i int) (string, bool, error) {
	isNew := name == ""
	for {
		base := c.Extends
		switch err := s.p.CustomHead(&c, s.e.Bases(c.Kind, name), isNew); {
		case aborted(err):
			return "", false, nil
		case err != nil:
			return "", false, err
		}
		if c.Extends != base {
			c.Values = s.e.Values(c.Kind, c.Extends) // start from the new base's dials
		}
		switch err := s.p.CustomDials(&c); {
		case aborted(err):
			return "", false, nil
		case err != nil:
			return "", false, err
		}

		put, desc := "Add it", c.Kind.Summary(c.Values)
		if !isNew {
			put = "Keep the changes"
			desc += "\n" + s.usedBy(c.Kind, name)
		}
	next:
		for {
			k, err := s.p.Choose(fmt.Sprintf("%s %q", c.Kind, c.Name), desc, []option{
				{put, "put"}, {"Preview it", "preview"}, {"Change it again", "again"}, {"Let it go", "cancel"},
			})
			switch {
			case aborted(err):
				return "", false, nil
			case err != nil:
				return "", false, err
			}
			switch k {
			case "put":
				var err error
				if isNew {
					err = s.e.AddCustom(c)
				} else {
					err = s.e.UpdateCustom(name, c)
				}
				if err != nil {
					s.say("Not kept: %v", err)
					break next
				}
				return strings.TrimSpace(c.Name), true, nil
			case "preview":
				s.previewCustom(c, name, ctx, i)
			case "again":
				break next
			default:
				return "", false, nil
			}
		}
	}
}

// previewCustom previews c, not kept yet, on scene ctx (number i), or else
// on the first scene using it, or else the first images beside the Set as a
// single image.
func (s *session) previewCustom(c setedit.Custom, name string, ctx *setedit.Scene, i int) {
	try := s.e.Clone()
	var err error
	if name == "" {
		err = try.AddCustom(c)
	} else {
		err = try.UpdateCustom(name, c)
	}
	if err != nil {
		s.say("No preview: %v", err)
		return
	}
	var sc setedit.Scene
	switch {
	case ctx != nil:
		sc = *ctx
		if i < 0 {
			i = len(try.Scenes())
		}
	default:
		i = -1
		for j, o := range try.Scenes() {
			if (c.Kind == setedit.Grades && o.Grade == c.Name) || (c.Kind == setedit.Motions && o.Motion == c.Name) ||
				(c.Kind == setedit.Variations && o.Variation == c.Name) {
				sc, i = o, j
				break
			}
		}
		if i < 0 {
			sources, _ := setedit.Sources(try.Dir())
			if len(sources) == 0 {
				s.say("No preview: there are no images beside the Set to show it on.")
				return
			}
			sc = try.NewScene()
			sc.Name, sc.Images = sources[0].Name, sources[0].Globs
			i = len(try.Scenes())
		}
	}
	switch c.Kind {
	case setedit.Grades:
		sc.Grade = strings.TrimSpace(c.Name)
	case setedit.Variations:
		sc.Variation = strings.TrimSpace(c.Name)
	default:
		sc.Motion = strings.TrimSpace(c.Name)
	}
	s.preview(try, sc, i)
}
