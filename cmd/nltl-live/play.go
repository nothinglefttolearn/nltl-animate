package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/supervise"
)

// playOptions is what `play` needs.
type playOptions struct {
	audio      string
	input      string
	display    int
	setPath    string
	fullscreen bool
	// child is the player run by the supervisor (gig mode's restarter);
	// resume carries on from the saved state.
	child, resume bool

	set *set.Set
}

// supervised reports whether this is the supervisor, running the player
// as a child: live, unless this is the child.
func (o playOptions) supervised() bool { return o.live() && !o.child }

// live reports whether this is a gig (live input) rather than a rehearsal
// (a recording).
func (o playOptions) live() bool { return o.audio == "" }

func playCmd() *cobra.Command {
	var o playOptions
	cmd := &cobra.Command{
		Use:   "play <set.yaml>",
		Short: "Play a Set: live from an audio input, or rehearsed against a recording",
		Long: `Shows the Set's scenes in time with the music: each scene for its bars,
changing on phrase boundaries with a crossfade, the text coming round every
so often. The beat comes from listening to the music: the scenes breathe
freely until the beat is found, then in time with it.

At a gig it listens to an audio input (the mixer's booth or record out
through an audio interface: --input, else the default input) and fills a
display (--display, else the last one, usually the projector). "nltl-live
devices" lists both. If the input is lost, the picture keeps moving while
it is looked for every 2 s.

With --audio it rehearses instead: it plays a recording through the
speakers, in a window (or --fullscreen), and follows that.

Every image is loaded before the music starts. The terminal shows what's
playing and how the beat is followed. Keys work in the terminal and in the
window alike:

  → / ←   next or previous scene now      H   hold this scene
  B       blackout, and back               N   show the text now
  ] / [   double or halve the tempo       T   tap along (4 taps or more)
  1       the beat now is beat one         2   move the beat half a beat
  = / -   intensity up or down             Q   twice within 2 s: quit

Live, it restarts itself after a crash, where it was: the same scene, hold,
blackout and intensity (after 5 crashes in a minute it gives up). The log
of every run is kept in ~/Library/Logs/nltl-live.

The Mac and the display stay awake while it plays. Only on macOS.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			o.setPath = args[0]
			if err := o.resolve(); err != nil {
				return err
			}
			if o.supervised() {
				err := runSupervised(o)
				if errors.Is(err, supervise.ErrStartup) {
					cmd.SilenceErrors = true // the player said why
				}
				return err
			}
			return runPlay(o)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.audio, "audio", "", "rehearse: play this recording and follow it, instead of the live input")
	f.StringVar(&o.input, "input", "", `the audio input to listen to: its name or part of it (default: the system's default input)`)
	f.IntVar(&o.display, "display", 0, "the display to fill, by its number in \"nltl-live devices\" (default: the last one live, a window in rehearsal)")
	f.BoolVar(&o.fullscreen, "fullscreen", false, "rehearse fullscreen instead of in a window (always fullscreen live)")
	f.BoolVar(&o.child, "child", false, "run the player itself, without restarting it after a crash")
	f.BoolVar(&o.resume, "resume", false, "carry on from the saved state (the restarter uses this)")
	_ = f.MarkHidden("child")
	_ = f.MarkHidden("resume")
	return cmd
}

// resolve checks the options and loads the Set.
func (o *playOptions) resolve() error {
	if o.audio != "" {
		if o.input != "" {
			return errors.New("--input is for playing live; --audio rehearses with a recording instead")
		}
		if _, err := os.Stat(o.audio); err != nil {
			return err
		}
	}
	if o.display < 0 {
		return fmt.Errorf("--display must be 1 or more, got %d", o.display)
	}
	s, err := set.Load(o.setPath)
	if err != nil {
		return err
	}
	if err := notLive(s); err != nil {
		return err
	}
	o.set = s
	return nil
}

// chooseDisplay is the index of the display to use among n, for --display
// (from 1; 0 for the default): live, the last one (with a projector
// attached, that's it); rehearsing, none (-1: a window where macOS puts it).
func chooseDisplay(n, display int, live bool) (int, error) {
	switch {
	case n == 0:
		return -1, errors.New("no displays found")
	case display > n:
		return -1, fmt.Errorf("no display %d: there are %d (see \"nltl-live devices\")", display, n)
	case display > 0:
		return display - 1, nil
	case live:
		return n - 1, nil
	}
	return -1, nil
}

// childArgs are the arguments for the supervisor's player: its own, as the
// player, resuming after a crash.
func childArgs(args []string, resume bool) []string {
	out := append(slices.Clone(args), "--child")
	if resume {
		out = append(out, "--resume")
	}
	return out
}

// caffeinateArgs keeps the Mac and its displays awake while the process
// pid runs.
func caffeinateArgs(pid int) []string {
	return []string{"-dis", "-w", strconv.Itoa(pid)}
}
