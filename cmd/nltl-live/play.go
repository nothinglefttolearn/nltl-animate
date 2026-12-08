package main

import (
	"errors"
	"os"

	"github.com/spf13/cobra"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
)

// playOptions is what `play` needs.
type playOptions struct {
	audio      string
	setPath    string
	fullscreen bool

	set *set.Set
}

func playCmd() *cobra.Command {
	var o playOptions
	cmd := &cobra.Command{
		Use:   "play --audio <recording> <set.yaml>",
		Short: "Rehearse a Set: play a recording with the Set's scenes moving to it",
		Long: `Plays a recording (a DJ mix, say) through the speakers and shows the Set's
scenes in time with it, as at a gig: each scene for its bars, changing on
phrase boundaries with a crossfade, the text coming round every so often.
The beat comes from listening to the recording, as it will from the mixer:
the scenes breathe freely until the beat is found, then in time with it.

Every image is loaded before the music starts. The terminal shows what's
playing and how the beat is followed. Keys work in the terminal and in the
window alike:

  → / ←   next or previous scene now      H   hold this scene
  B       blackout, and back               N   show the text now
  ] / [   double or halve the tempo       T   tap along (4 taps or more)
  1       the beat now is beat one         2   move the beat half a beat
  = / -   intensity up or down             Q   twice within 2 s: quit

Only on macOS for now.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			o.setPath = args[0]
			if err := o.resolve(); err != nil {
				return err
			}
			return runPlay(o)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.audio, "audio", "", "the recording to play and follow (required)")
	f.BoolVar(&o.fullscreen, "fullscreen", false, "fill the screen instead of a window")
	return cmd
}

// resolve checks the options and loads the Set.
func (o *playOptions) resolve() error {
	if o.audio == "" {
		return errors.New("--audio is required: the recording to play")
	}
	if _, err := os.Stat(o.audio); err != nil {
		return err
	}
	s, err := set.Load(o.setPath)
	if err != nil {
		return err
	}
	o.set = s
	return nil
}
