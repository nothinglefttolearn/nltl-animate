package main

import (
	"fmt"
	"io"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/image/font/sfnt"

	values "github.com/nothinglefttolearn/nltl-values/go"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/text"
	"github.com/nothinglefttolearn/nltl-animate/internal/variation"
)

func checkCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check <set.yaml>",
		Short: "Check a Set: every setting, image and font, without playing it",
		Long: `Loads a Set as play would, without opening a window: every setting and name
is checked, every image decoded, and the text's font found. Anything wrong
is reported at once. Run it before a gig.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			return check(cmd.OutOrStdout(), args[0])
		},
	}
}

func check(w io.Writer, path string) error {
	s, err := set.Load(path)
	if err != nil {
		return err
	}
	if err := notLive(s); err != nil {
		return err
	}
	p := func(format string, args ...any) { _, _ = fmt.Fprintf(w, format, args...) }

	images := 0
	for _, sc := range s.Scenes {
		images += len(sc.Images)
	}
	p("%d scenes, %d images; tempo %g–%g BPM, phrases of %d bars, then %s\n",
		len(s.Scenes), images, s.Beat.MinBPM, s.Beat.MaxBPM, s.PhraseBars, s.End)
	for i, sc := range s.Scenes {
		var parts []string
		parts = append(parts, sc.Layout, plural(len(sc.Images), "image"), sc.Grade.Name, sc.Motion.Name)
		if sc.FreeMotion.Name != sc.Motion.Name {
			parts = append(parts, "free: "+sc.FreeMotion.Name)
		}
		if sc.Variation.Name != variation.Default {
			parts = append(parts, sc.Variation.Name)
		}
		parts = append(parts, plural(sc.Bars, "bar"))
		if sc.Fit == set.Contain {
			parts = append(parts, "contain")
		}
		if s.Text != nil && !sc.Text {
			parts = append(parts, "no text")
		}
		p("  %2d  %-16s %s\n", i+1, sc.Name, strings.Join(parts, " · "))
	}

	var font *sfnt.Font
	family := ""
	if s.Text != nil {
		stack, err := values.Font("sans")
		if err != nil {
			return err
		}
		f, fam, err := text.FindFont(stack, fontDirs)
		switch {
		case err == nil:
			font, family = f, fam
		case runtime.GOOS == "darwin":
			return fmt.Errorf("text: %w", err)
		default:
			p("text: the font is only checked on macOS (%v)\n", err)
			s.Text = nil // nothing to render it with here
		}
	}
	if s.Text != nil {
		p("text: %q every %d bars for %d, in %s\n", s.Text.Words, s.Text.EveryBars, s.Text.Bars, family)
	}

	const w1080, h1080 = 1920, 1080
	a, err := assets.Load(s, w1080, h1080, font, nil)
	if err != nil {
		return err
	}
	p("every image decodes; at %dx%d they take %d MB\n", w1080, h1080, a.Bytes()>>20)

	bars := 0
	for _, sc := range s.Scenes {
		bars += sc.Bars
	}
	mid := (s.Beat.MinBPM + s.Beat.MaxBPM) / 2
	p("one pass is at least %s at %.0f BPM (longer while waiting for phrases)\n", clockTime(float64(bars*4)*60/mid), mid)
	p("ok\n")
	return nil
}

// notLive reports every scene with a layout nltl-live can't play yet (grid
// and train), or nil. The Set file takes them, and `still` draws them.
func notLive(s *set.Set) error {
	var errs []string
	for _, sc := range s.Scenes {
		if !set.Live(sc.Layout) {
			errs = append(errs, fmt.Sprintf("scene %q: nltl-live can't play %s yet (\"nltl-live still\" shows it, \"nltl-animate set\" renders it)", sc.Name, sc.Layout))
		}
	}
	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("%s:\n  - %s", s.Path, strings.Join(errs, "\n  - "))
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
