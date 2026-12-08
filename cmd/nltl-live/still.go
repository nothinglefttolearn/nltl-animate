package main

import (
	"errors"
	"fmt"
	"image/png"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/image/font/sfnt"

	values "github.com/nothinglefttolearn/nltl-values/go"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/compose"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/scene"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/text"
)

type stillOptions struct {
	scene string
	beat  float64
	free  bool
	text  bool
	size  string
	out   string
	seed  uint64
}

func stillCmd() *cobra.Command {
	o := stillOptions{scene: "1", size: "1920x1080", out: "still.png", seed: 1}
	cmd := &cobra.Command{
		Use:   "still <set.yaml>",
		Short: "Render one moment of a scene to a PNG",
		Long: `Renders one scene of a Set, a number of beats after it starts, to a PNG:
its images where the motion puts them, graded, with the text if asked. No
audio or screen needed, so it works anywhere: a quick way to see a scene's
look while preparing a Set.

The motion is as when locked to a beat (--free: as in free time, without a
beat, so no pulse).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			return still(cmd, args[0], o)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.scene, "scene", o.scene, "which scene: its name, or its number from 1")
	f.Float64Var(&o.beat, "beat", 0, "how many beats after the scene starts")
	f.BoolVar(&o.free, "free", false, "as in free time (no beat): the free motion, no pulse")
	f.BoolVar(&o.text, "text", false, "show the Set's text over it")
	f.StringVar(&o.size, "size", o.size, "output size, WxH")
	f.StringVarP(&o.out, "output", "o", o.out, "PNG file to write")
	f.Uint64Var(&o.seed, "seed", o.seed, "grain seed")
	return cmd
}

func still(cmd *cobra.Command, path string, o stillOptions) error {
	s, err := set.Load(path)
	if err != nil {
		return err
	}
	w, h, err := parseSize(o.size)
	if err != nil {
		return err
	}
	idx, err := findScene(s, o.scene)
	if err != nil {
		return err
	}
	if o.beat < 0 {
		return errors.New("--beat must be 0 or more")
	}

	// Only this scene's images are needed.
	one := *s
	one.Scenes = []set.Scene{s.Scenes[idx]}
	font, warn := sansFont(s)
	if warn != "" {
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), warn)
		one.Text = nil
	}
	a, err := assets.Load(&one, w, h, font, nil)
	if err != nil {
		return err
	}

	st := clock.State{Mode: clock.Locked}
	if o.free {
		st.Mode, st.FreeWeight = clock.Free, 1
	}
	p := scene.NewPlayer(one.Scenes[0])
	p.Frame(st, w, h) // the scene starts at beat 0
	st.Beat = o.beat
	sc := compose.Scene{Index: 0, Frame: p.Frame(st, w, h), Mix: 1, TextColor: one.Scenes[0].TextColor}
	if o.text && one.Text != nil {
		sc.TextAlpha = 1
	}
	img := compose.Render(compose.Draw{Background: s.Background, Scenes: []compose.Scene{sc}}, a,
		rand.New(rand.NewPCG(o.seed, 0))) //nolint:gosec // grain, not security

	f, err := os.Create(o.out)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "wrote %s: scene %q, beat %g\n", o.out, s.Scenes[idx].Name, o.beat)
	return nil
}

// findScene is a scene by name, or by number from 1.
func findScene(s *set.Set, which string) (int, error) {
	for i, sc := range s.Scenes {
		if sc.Name == which {
			return i, nil
		}
	}
	if n, err := strconv.Atoi(which); err == nil && n >= 1 && n <= len(s.Scenes) {
		return n - 1, nil
	}
	names := make([]string, len(s.Scenes))
	for i, sc := range s.Scenes {
		names[i] = strconv.Quote(sc.Name)
	}
	return 0, fmt.Errorf("no scene %q: the Set has %s (or 1–%d)", which, strings.Join(names, ", "), len(s.Scenes))
}

func parseSize(s string) (int, int, error) {
	ws, hs, ok := strings.Cut(s, "x")
	w, err1 := strconv.Atoi(ws)
	h, err2 := strconv.Atoi(hs)
	if !ok || err1 != nil || err2 != nil || w < 16 || h < 16 || w > 8192 || h > 8192 {
		return 0, 0, fmt.Errorf("size must be like 1920x1080, got %q", s)
	}
	return w, h, nil
}

// fontDirs is where sansFont looks; tests point it elsewhere.
var fontDirs = text.MacFontDirs

// sansFont is nltl-values' sans font, if the Set needs one. Without it
// there is a warning to show, and the text is left out.
func sansFont(s *set.Set) (*sfnt.Font, string) {
	if s.Text == nil {
		return nil, ""
	}
	stack, err := values.Font("sans")
	if err != nil {
		return nil, "no text: " + err.Error()
	}
	f, _, err := text.FindFont(stack, fontDirs)
	if err != nil {
		return nil, "no text: " + err.Error()
	}
	return f, ""
}
