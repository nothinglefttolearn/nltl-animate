package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"

	"github.com/nothinglefttolearn/nltl-animate/internal/layout"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/setedit"
)

// huhPrompter asks with huh forms in the terminal.
type huhPrompter struct{}

// maxList is the most options a list shows at once. Lists are shown whole
// up to it, each on a page of its own: a list given a height opens
// scrolled to its current option, hiding the ones above with nothing to
// say they're there. Only a longer list scrolls, and says so.
const maxList = 24

// scrolls is the note for a list of n options: why some are out of sight,
// or "" when they all show.
func scrolls(n int) string {
	if n <= maxList {
		return ""
	}
	return fmt.Sprintf("\n%d options: ↑ ↓ to see them all, / to search", n)
}

// fit sizes a list of n options under a description of lines lines: all
// of them, or maxList of them scrolling.
func fit[T comparable](sel *huh.Select[T], n, lines int) *huh.Select[T] {
	if n > maxList {
		return sel.Height(maxList + 1 + lines)
	}
	return sel
}

// lines is how many lines s takes (0 for none).
func lines(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

func (huhPrompter) Choose(title, description string, options []option) (string, error) {
	opts := make([]huh.Option[string], len(options))
	for i, o := range options {
		opts[i] = huh.NewOption(o.label, o.key)
	}
	var k string
	desc := description + scrolls(len(options))
	sel := huh.NewSelect[string]().Title(title).Description(desc).Options(opts...).Value(&k)
	err := huh.NewForm(huh.NewGroup(fit(sel, len(options), lines(desc)))).Run()
	return k, err
}

func (huhPrompter) NewSet(s *setedit.Settings) error {
	tempo := fmtRange(s.MinBPM, s.MaxBPM)
	form := huh.NewForm(huh.NewGroup(
		huh.NewNote().Title("New Set").
			Description("A Set is the scenes for one gig, played in order. Start with the tempo range;\neverything else can be changed later under \"Set settings\"."),
		huh.NewInput().Title("Tempo range").
			Description("the tempos the music will be in, low-high: the beat found is folded into it,\nand previews play at its middle").
			Validate(validRange).Value(&tempo),
		huh.NewInput().Title("Text").
			Description("words shown now and then over the whole Set, often the DJ name; blank for none").
			Value(&s.Words),
		huh.NewSelect[string]().Title("After the last scene").
			Options(endOptions()...).Value(&s.End),
	))
	if err := form.Run(); err != nil {
		return err
	}
	s.MinBPM, s.MaxBPM, _ = parseRange(tempo)
	return nil
}

func endOptions() []huh.Option[string] {
	return []huh.Option[string]{
		huh.NewOption("loop      start again from the first scene", set.Loop),
		huh.NewOption("shuffle   play them again in a new order", set.Shuffle),
		huh.NewOption("hold      stay on the last scene", set.Hold),
	}
}

func (huhPrompter) Settings(s *setedit.Settings) error {
	var (
		tempo     = fmtRange(s.MinBPM, s.MaxBPM)
		phrase    = strconv.Itoa(s.PhraseBars)
		crossfade = fmtNum(s.CrossfadeBeats)
		freeBPM   = fmtNum(s.FreeBPM)
		wander    = fmtNum(s.Wander)
		offset    = fmtNum(s.OffsetMS)
		every     = strconv.Itoa(s.TextEvery)
		bars      = strconv.Itoa(s.TextBars)
	)
	noText := func() bool { return strings.TrimSpace(s.Words) == "" }
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().Title("Tempo range").Description("low-high, like 125-145").Validate(validRange).Value(&tempo),
			huh.NewInput().Title("Phrase").Description("bars: scenes change on phrase boundaries").Validate(validInt(1, 0)).Value(&phrase),
			huh.NewInput().Title("Crossfade").Description("beats each scene takes to fade in, unless it says otherwise; 0 is a cut").Validate(validNum(0, 0, false)).Value(&crossfade),
			huh.NewSelect[string]().Title("After the last scene").Options(endOptions()...).Value(&s.End),
		),
		huh.NewGroup(
			huh.NewInput().Title("Free tempo").Description("BPM: the loose tempo the picture drifts around when there's no beat").Validate(validNum(20, 300, false)).Value(&freeBPM),
			huh.NewInput().Title("Wander").Description("how far the free tempo drifts, ±%").Validate(validNum(0, 90, false)).Value(&wander),
			huh.NewInput().Title("Offset").Description("ms: show beats this much earlier, for audio and projector latency").Validate(validNum(-1000, 1000, false)).Value(&offset),
			huh.NewInput().Title("Background").Description("behind contained images and transparent layers: a hex color like #141414, or an nltl-values color; blank for black").
				Validate(func(v string) error { return validColor(v, true) }).Value(&s.Background),
		),
		huh.NewGroup(
			huh.NewInput().Title("Text").Description("words shown now and then over the whole Set; blank for none").Value(&s.Words),
		),
		huh.NewGroup(
			huh.NewInput().Title("Text every").Description("bars between showings").Validate(validInt(2, 0)).Value(&every),
			huh.NewInput().Title("Text for").Description("bars it shows for, fewer than the bars between").Validate(validInt(1, 0)).Value(&bars),
			huh.NewInput().Title("Text color").Description("an nltl-values color like art.primary, or a hex color (#RRGGBB or #RRGGBBAA)").
				Validate(func(v string) error { return validColor(v, false) }).Value(&s.TextColor),
		).WithHideFunc(noText),
	)
	if err := form.Run(); err != nil {
		return err
	}
	s.MinBPM, s.MaxBPM, _ = parseRange(tempo)
	s.PhraseBars, _ = strconv.Atoi(phrase)
	s.CrossfadeBeats, _ = strconv.ParseFloat(crossfade, 64)
	s.FreeBPM, _ = strconv.ParseFloat(freeBPM, 64)
	s.Wander, _ = strconv.ParseFloat(wander, 64)
	s.OffsetMS, _ = strconv.ParseFloat(offset, 64)
	s.TextEvery, _ = strconv.Atoi(every)
	s.TextBars, _ = strconv.Atoi(bars)
	s.Background = strings.TrimSpace(s.Background)
	return nil
}

func (huhPrompter) Scene(f sceneForm) error {
	sc := f.scene
	picked, other := setedit.Picked(sc.Images, f.sources)
	var imgOpts []huh.Option[string]
	var chosen []string
	for i, src := range f.sources {
		label := src.Name
		if src.Folder {
			label = fmt.Sprintf("%s/  (%d images)", src.Name, src.Images)
		}
		key := "src:" + strconv.Itoa(i)
		imgOpts = append(imgOpts, huh.NewOption(label, key).Selected(slices.Contains(picked, i)))
		if slices.Contains(picked, i) {
			chosen = append(chosen, key)
		}
	}
	for _, p := range other {
		imgOpts = append(imgOpts, huh.NewOption(p+"  (as written)", "pat:"+p).Selected(true))
		chosen = append(chosen, "pat:"+p)
	}
	images := func() []string {
		var idx []int
		var pats []string
		for _, k := range chosen {
			if p, ok := strings.CutPrefix(k, "pat:"); ok {
				pats = append(pats, p)
			} else if i, err := strconv.Atoi(strings.TrimPrefix(k, "src:")); err == nil {
				idx = append(idx, i)
			}
		}
		slices.Sort(idx)
		return setedit.ImagesFor(f.sources, idx, pats)
	}
	// A new scene is named after its first folder unless named otherwise.
	derived := func() string {
		for _, k := range chosen {
			if i, err := strconv.Atoi(strings.TrimPrefix(k, "src:")); err == nil && strings.HasPrefix(k, "src:") {
				n := f.sources[i].Name
				if !f.sources[i].Folder {
					n = strings.TrimSuffix(n, filepath.Ext(n))
				}
				return f.uniqueName(n)
			}
		}
		return f.uniqueName("scene")
	}

	var (
		name      = sc.Name
		bars      = strconv.Itoa(sc.Bars)
		hold      = fmtNum(sc.HoldBeats)
		spread    = fmtNum(sc.Spread)
		patches   = strconv.Itoa(sc.Patches)
		uneven    = fmtNum(sc.Uneven)
		seed      = ""
		crossfade = fmtNum(sc.CrossfadeBeats)
		more      = false
	)
	if sc.Pinned {
		seed = strconv.FormatUint(sc.Seed, 10)
	}
	if !slices.Contains(setedit.Layouts, sc.Layout) {
		sc.Layout = set.Single // grid and train can't be played live yet
	}
	is := func(l ...string) func() bool { return func() bool { return !slices.Contains(l, sc.Layout) } }

	form := huh.NewForm(
		huh.NewGroup(
			imagesSelect(imgOpts).
				Validate(func(v []string) error {
					if len(v) == 0 {
						return errors.New("pick at least one")
					}
					return nil
				}).Value(&chosen),
		),
		huh.NewGroup(
			huh.NewSelect[string]().Title("Layout").Options(
				huh.NewOption("single     one image filling the frame, switching every few beats", set.Single),
				huh.NewOption("layers     every image stacked, each filling the frame, moving on its own", set.Layers),
				huh.NewOption("patchwork  the frame cut into patches of different sizes, an image in each", set.Patchwork),
			).Value(&sc.Layout),
			// The derived name goes in the description: a placeholder that
			// changes after the form is drawn crashes bubbles' textinput.
			huh.NewInput().Title("Name").
				DescriptionFunc(func() string { return "blank: " + derived() }, &chosen).
				Validate(func(v string) error {
					if v = strings.TrimSpace(v); v != "" && f.nameTaken(v) {
						return fmt.Errorf("another scene is called %q", v)
					}
					return nil
				}).Value(&name),
			huh.NewInput().Title("Bars").Description("how long it plays, at least; it ends on the next phrase boundary").
				Validate(validInt(1, 0)).Value(&bars),
		),
		// Each list on a page of its own, so it shows whole.
		huh.NewGroup(namedSelect("Grade", "how the picture looks", f.grades, "New grade…", &sc.Grade)),
		huh.NewGroup(namedSelect("Motion", "how the picture moves with the beat", f.motions, "New motion…", &sc.Motion)),
		huh.NewGroup(namedSelect("Variation", "how every image shown differs from the original", f.variations, "New variation…", &sc.Variation)),
		huh.NewGroup(
			huh.NewInput().Title("Hold").Description("beats each image shows before the next").Validate(validNum(0, 0, true)).Value(&hold),
		).WithHideFunc(is(set.Single, set.Patchwork)),
		huh.NewGroup(
			huh.NewInput().Title("Spread").Description("how far apart in their movement the layers are: 0 together, 1 as far apart as they go").
				Validate(validNum(0, 1, false)).Value(&spread),
		).WithHideFunc(is(set.Layers)),
		huh.NewGroup(
			huh.NewInput().Title("Patches").Description(fmt.Sprintf("how many, %d–%d", layout.MinPatches, layout.MaxPatches)).
				Validate(validInt(layout.MinPatches, layout.MaxPatches)).Value(&patches),
			huh.NewInput().Title("Uneven").Description("how different their sizes are, 0–100").Validate(validNum(0, 100, false)).Value(&uneven),
			huh.NewSelect[string]().Title("Patches show").Options(
				huh.NewOption("same    one image in every patch, switching together", set.Same),
				huh.NewOption("mixed   a different image in each patch", set.Mixed),
			).Value(&sc.PatchesShow),
		).WithHideFunc(is(set.Patchwork)),
		huh.NewGroup(
			huh.NewConfirm().Title("More?").Description("free motion, fit, seed, text and crossfade").Affirmative("Yes").Negative("No, that's it").Value(&more),
		),
		huh.NewGroup(freeMotionSelect(f.motions, &sc.FreeMotion)).WithHideFunc(func() bool { return !more }),
		huh.NewGroup(
			huh.NewSelect[string]().Title("Fit").Options(
				huh.NewOption("cover     cropped to fill the frame", set.Cover),
				huh.NewOption("contain   all of it, on the Set's background", set.Contain),
			).Value(&sc.Fit),
		).WithHideFunc(func() bool { return !more || sc.Layout == set.Patchwork }),
		huh.NewGroup(
			huh.NewInput().Title("Seed").
				Description("picks the image order (and the patchwork's cuts); blank for its place in the Set").
				Validate(func(v string) error {
					if v = strings.TrimSpace(v); v == "" {
						return nil
					}
					if _, err := strconv.ParseUint(v, 10, 64); err != nil {
						return errors.New("a whole number, or blank")
					}
					return nil
				}).Value(&seed),
			huh.NewConfirm().Title("Text").Description("may the Set's text show over this scene?").Value(&sc.Text),
			huh.NewInput().Title("Text color").Description("blank for the Set's; an nltl-values color like art.canvas, or a hex color").
				Validate(func(v string) error { return validColor(v, true) }).Value(&sc.TextColor),
			huh.NewInput().Title("Crossfade").Description("beats it takes to fade in; 0 is a cut").Validate(validNum(0, 0, false)).Value(&crossfade),
		).WithHideFunc(func() bool { return !more }),
	)
	if err := form.Run(); err != nil {
		return err
	}

	sc.Images = images()
	if sc.Name = strings.TrimSpace(name); sc.Name == "" {
		sc.Name = derived()
	}
	sc.Bars, _ = strconv.Atoi(bars)
	sc.HoldBeats, _ = strconv.ParseFloat(hold, 64)
	sc.Spread, _ = strconv.ParseFloat(spread, 64)
	sc.Patches, _ = strconv.Atoi(patches)
	sc.Uneven, _ = strconv.ParseFloat(uneven, 64)
	sc.CrossfadeBeats, _ = strconv.ParseFloat(crossfade, 64)
	sc.TextColor = strings.TrimSpace(sc.TextColor)
	if v := strings.TrimSpace(seed); v != "" {
		sc.Seed, _ = strconv.ParseUint(v, 10, 64)
		sc.Pinned = true
	} else {
		sc.Pinned = false
	}
	return nil
}

// namedSelect is a grade, motion or variation list, custom ones first, ending with
// "New…", showing the highlighted one's dials.
func namedSelect(title, what string, choices []setedit.Choice, newLabel string, v *string) *huh.Select[string] {
	sums := map[string]string{newOne: "make a new one, starting from this scene's"}
	var opts []huh.Option[string]
	for _, l := range choices {
		label := l.Name
		if l.Custom {
			label += "  (custom)"
		}
		if l.Description != "" {
			label += " — " + l.Description
		}
		opts = append(opts, huh.NewOption(label, l.Name))
		sums[l.Name] = l.Summary
	}
	opts = append(opts, huh.NewOption(newLabel, newOne))
	more := scrolls(len(opts))
	sel := huh.NewSelect[string]().Title(title).
		DescriptionFunc(func() string { return what + "\n" + sums[*v] + more }, v).
		Options(opts...).Value(v)
	return fit(sel, len(opts), 2+lines(more))
}

// freeMotionSelect is the motion in free time: the scene's own without its
// pulse, or another.
func freeMotionSelect(choices []setedit.Choice, v *string) *huh.Select[string] {
	opts := []huh.Option[string]{huh.NewOption("the scene's motion, without its pulse", "")}
	for _, l := range choices {
		opts = append(opts, huh.NewOption(l.Name, l.Name))
	}
	desc := "how it moves when the beat is lost" + scrolls(len(opts))
	sel := huh.NewSelect[string]().Title("Free motion").Description(desc).Options(opts...).Value(v)
	return fit(sel, len(opts), lines(desc))
}

// imagesSelect is the list of folders and images a scene can take.
func imagesSelect(opts []huh.Option[string]) *huh.MultiSelect[string] {
	desc := "space to pick: a folder gives the scene every image in it, now and added later" + scrolls(len(opts))
	m := huh.NewMultiSelect[string]().Title("Images").Description(desc).Options(opts...)
	if len(opts) > maxList {
		m = m.Height(maxList + 1 + lines(desc))
	}
	return m
}

func (huhPrompter) CustomHead(c *setedit.Custom, bases []setedit.Choice, isNew bool) error {
	var opts []huh.Option[string]
	sums := map[string]string{}
	for _, b := range bases {
		label := b.Name
		if b.Custom {
			label += "  (custom)"
		}
		opts = append(opts, huh.NewOption(label, b.Name))
		sums[b.Name] = b.Summary
	}
	title := "New " + string(c.Kind)
	if !isNew {
		title = fmt.Sprintf("Change %s %q", c.Kind, c.Name)
	}
	more := scrolls(len(opts))
	base := huh.NewSelect[string]().Title(title+": start from").
		DescriptionFunc(func() string { return "its dials are where this one's start\n" + sums[c.Extends] + more }, &c.Extends).
		Options(opts...).Value(&c.Extends)
	return huh.NewForm(huh.NewGroup(fit(base, len(opts), 2+lines(more))), huh.NewGroup(
		huh.NewInput().Title("Name").Validate(func(v string) error {
			if strings.TrimSpace(v) == "" {
				return errors.New("a name is required")
			}
			return nil
		}).Value(&c.Name),
		huh.NewInput().Title("Description").Description("one line on how it looks, shown in the lists; optional").Value(&c.Description),
	)).Run()
}

func (huhPrompter) CustomDials(c *setedit.Custom) error {
	dials := c.Kind.Dials()
	vals := make([]string, len(dials))
	var fields []huh.Field
	for i, d := range dials {
		vals[i] = fmtNum(c.Values[i])
		fields = append(fields, huh.NewInput().Title(d.Key).Description(d.Help).
			Validate(validNum(d.Min, d.Max, d.Positive)).Value(&vals[i]))
	}
	if err := huh.NewForm(huh.NewGroup(fields...).Title(fmt.Sprintf("%s %q: dials", c.Kind, c.Name))).Run(); err != nil {
		return err
	}
	for i := range vals {
		c.Values[i], _ = strconv.ParseFloat(strings.TrimSpace(vals[i]), 64)
	}
	return nil
}

func fmtNum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func fmtRange(lo, hi float64) string { return fmtNum(lo) + "-" + fmtNum(hi) }

// parseRange reads a tempo range like 125-145.
func parseRange(s string) (float64, float64, error) {
	los, his, ok := strings.Cut(strings.ReplaceAll(s, " ", ""), "-")
	lo, err1 := strconv.ParseFloat(los, 64)
	hi, err2 := strconv.ParseFloat(his, 64)
	if !ok || err1 != nil || err2 != nil {
		return 0, 0, errors.New("two tempos, low-high, like 125-145")
	}
	return lo, hi, nil
}

func validRange(s string) error {
	lo, hi, err := parseRange(s)
	if err != nil {
		return err
	}
	return beat.Config{MinBPM: lo, MaxBPM: hi}.Validate()
}

// validNum checks a number is in [lo, hi] (no upper limit for hi 0), or
// more than lo when positive.
func validNum(lo, hi float64, positive bool) func(string) error {
	return func(s string) error {
		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		switch {
		case err != nil:
			return errors.New("a number")
		case positive && v <= lo:
			return fmt.Errorf("more than %g", lo)
		case v < lo:
			return fmt.Errorf("at least %g", lo)
		case hi != 0 && v > hi:
			return fmt.Errorf("at most %g", hi)
		}
		return nil
	}
}

// validInt checks a whole number is in [lo, hi] (no upper limit for hi 0).
func validInt(lo, hi int) func(string) error {
	return func(s string) error {
		v, err := strconv.Atoi(strings.TrimSpace(s))
		switch {
		case err != nil:
			return errors.New("a whole number")
		case v < lo:
			return fmt.Errorf("at least %d", lo)
		case hi != 0 && v > hi:
			return fmt.Errorf("at most %d", hi)
		}
		return nil
	}
}

func validColor(s string, blankOK bool) error {
	s = strings.TrimSpace(s)
	if s == "" && blankOK {
		return nil
	}
	_, err := set.Color(s)
	return err
}
