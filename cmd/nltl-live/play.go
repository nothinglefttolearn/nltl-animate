package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nothinglefttolearn/nltl-animate/internal/config"
	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/scene"
	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
)

// playOptions is what `play` needs; flags fill the raw fields, and resolve
// turns them into the scene and settings.
type playOptions struct {
	audio      string
	image      string
	bpmRange   string
	configPath string
	gradeName  string
	motionName string
	freeName   string
	offsetMS   float64
	fullscreen bool

	beat  beat.Config
	clock clock.Config
	scene scene.Single
}

func playCmd() *cobra.Command {
	o := playOptions{bpmRange: "125-145", gradeName: grade.Default, motionName: motion.Default, clock: clock.DefaultConfig()}
	cmd := &cobra.Command{
		Use:   "play --audio <recording> <image>",
		Short: "Rehearse: play a recording with an image moving to it",
		Long: `Plays a recording (a DJ mix, say) through the speakers and shows an image
moving in time with it, as nltl-animate's single layout would, with the
grade and motion given. The beat comes from listening to the recording, as
it will from the mixer at a gig: the image breathes freely until the beat
is found, then in time with it.

Q or Escape quits. Only on macOS for now.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			o.image = args[0]
			if err := o.resolve(); err != nil {
				return err
			}
			return runPlay(o)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.audio, "audio", "", "the recording to play and follow (required)")
	f.StringVar(&o.bpmRange, "bpm-range", o.bpmRange, "the tempos the music is in, low-high")
	f.StringVar(&o.configPath, "config", "", "nltl-animate config file with custom grades and motions")
	f.StringVarP(&o.gradeName, "grade", "g", o.gradeName, "how the picture looks")
	f.StringVarP(&o.motionName, "motion", "m", o.motionName, "how it moves with the beat")
	f.StringVar(&o.freeName, "free-motion", "", "how it moves without a beat (default: the motion without its pulse)")
	f.Float64Var(&o.offsetMS, "offset-ms", 0, "show beats this many milliseconds early")
	f.BoolVar(&o.fullscreen, "fullscreen", false, "fill the screen instead of a window")
	return cmd
}

// resolve checks the options and looks up the grade and motions.
func (o *playOptions) resolve() error {
	if o.audio == "" {
		return errors.New("--audio is required: the recording to play")
	}
	for _, path := range []string{o.audio, o.image} {
		if _, err := os.Stat(path); err != nil {
			return err
		}
	}
	var err error
	if o.beat, err = parseBPMRange(o.bpmRange); err != nil {
		return err
	}
	if err := o.beat.Validate(); err != nil {
		return err
	}
	o.clock.Offset = o.offsetMS / 1000
	if err := o.clock.Validate(); err != nil {
		return err
	}

	cfg := &config.Config{}
	if o.configPath != "" {
		if cfg, err = config.Load(o.configPath); err != nil {
			return fmt.Errorf("loading config: %w", err)
		}
	}
	g, ok := cfg.GetGrade(o.gradeName)
	if !ok {
		if g, ok = grade.Get(o.gradeName); !ok {
			return fmt.Errorf("unknown grade %q: built-ins are %s", o.gradeName, strings.Join(grade.Names(), ", "))
		}
	}
	m, err := findMotion(cfg, o.motionName)
	if err != nil {
		return err
	}
	free := scene.FreeMotion(m)
	if o.freeName != "" {
		if free, err = findMotion(cfg, o.freeName); err != nil {
			return err
		}
	}
	o.scene = scene.Single{Motion: m, FreeMotion: free, Grade: g}
	return nil
}

func findMotion(cfg *config.Config, name string) (motion.Motion, error) {
	if m, ok := cfg.GetMotion(name); ok {
		return m, nil
	}
	if m, ok := motion.Get(name); ok {
		return m, nil
	}
	return motion.Motion{}, fmt.Errorf("unknown motion %q: built-ins are %s", name, strings.Join(motion.Names(), ", "))
}
