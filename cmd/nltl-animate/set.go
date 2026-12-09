package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/nothinglefttolearn/nltl-animate/internal/ffmpeg"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/render"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/text"
	"github.com/nothinglefttolearn/nltl-animate/internal/outdir"
	"github.com/nothinglefttolearn/nltl-animate/internal/video"
)

// setOptions is everything needed to render a Set.
type setOptions struct {
	audioPath string // empty with noAudio
	setPath   string
	noAudio   bool
	bpm       float64       // > 0: a fixed tempo instead of following the audio
	length    time.Duration // 0: the audio's length, or one pass
	size      string
	seed      uint64
	preview   bool
	verbose   bool
	overwrite bool
	outputDir string
}

// setFontDirs is where the text's font is looked for; tests point it
// elsewhere.
var setFontDirs = text.MacFontDirs

func setCmd() *cobra.Command {
	o := setOptions{size: "1920x1080", seed: 1}
	cmd := &cobra.Command{
		Use:   "set <audio> <set.yaml>",
		Short: "Render a Set of scenes, as nltl-live plays it, to a video",
		Long: `Renders a Set (the YAML file nltl-live plays, a list of scenes) to a video:
each scene a layout with its images, a grade and a motion, for its bars,
changing on phrase boundaries with a crossfade, with the Set's text now and
then, as nltl-live would play it to the recording with nobody touching the
keys. Every layout works, grid and train included. See docs/guide.md,
"Sets".

The beat is followed from the audio as nltl-live follows it: the scenes
move freely until the beat is found, then lock to it. --bpm sets a tempo
instead, locked from the first frame.

The video is 1920×1080 (--size), as Sets are made for a 16:9 screen, and
lasts as long as the audio (--length cuts it short). With --no-audio, only
the Set is given, --bpm is required, and the silent video plays every scene
once (or for --length).`,
		Args: func(cmd *cobra.Command, args []string) error {
			want := 2
			if o.noAudio {
				want = 1
			}
			if len(args) != want {
				if o.noAudio {
					return fmt.Errorf("with --no-audio, give just the Set file, got %d args", len(args))
				}
				return fmt.Errorf("expected audio and a Set file, got %d args (pass --no-audio for a silent video)", len(args))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			o.setPath = args[len(args)-1]
			if !o.noAudio {
				o.audioPath = args[0]
			}
			return renderSet(cmd, o)
		},
	}
	f := cmd.Flags()
	f.BoolVar(&o.noAudio, "no-audio", o.noAudio, "no audio file: a silent video of every scene once, at --bpm")
	f.Float64Var(&o.bpm, "bpm", 0, "a fixed tempo, locked from the start (default: followed from the audio)")
	f.DurationVar(&o.length, "length", 0, "how long the video is, like 90s or 2m30s, at most the audio's length (default: the audio's length, or one pass with --no-audio)")
	f.StringVar(&o.size, "size", o.size, "video size, WxH")
	f.Uint64Var(&o.seed, "seed", o.seed, "grain seed")
	f.BoolVar(&o.preview, "preview", o.preview, "render a short low-quality preview")
	f.BoolVarP(&o.verbose, "verbose", "v", o.verbose, "show raw ffmpeg output during render")
	f.StringVarP(&o.outputDir, "output-dir", "o", o.outputDir, "output directory (default: $"+outdir.EnvVar+" if set, else same as the audio file, or the Set file with --no-audio)")
	f.BoolVar(&o.overwrite, "overwrite", o.overwrite, "replace an existing output file without asking")
	return cmd
}

func (o *setOptions) validate() (w, h int, err error) {
	if o.noAudio && o.bpm <= 0 {
		return 0, 0, errors.New("--no-audio needs --bpm: there is no beat to follow")
	}
	if o.bpm < 0 || o.bpm > 400 {
		return 0, 0, fmt.Errorf("--bpm must be between 1 and 400, got %g", o.bpm)
	}
	if o.length < 0 {
		return 0, 0, fmt.Errorf("--length must be positive, got %v", o.length)
	}
	w, h, err = parseSetSize(o.size)
	return w, h, err
}

// parseSetSize is WxH, each even (as the video encoder needs) and 16–7680.
func parseSetSize(s string) (int, int, error) {
	ws, hs, ok := strings.Cut(strings.ToLower(s), "x")
	w, werr := strconv.Atoi(ws)
	h, herr := strconv.Atoi(hs)
	if !ok || werr != nil || herr != nil || w < 16 || h < 16 || w > 7680 || h > 7680 || w%2 != 0 || h%2 != 0 {
		return 0, 0, fmt.Errorf("--size must be WxH with even sizes from 16 to 7680, like 1920x1080, got %q", s)
	}
	return w, h, nil
}

// outputPath is nltl_animate_set_{set}_{audio|noaudio}[_preview]_{timestamp}.mp4
// next to the audio, or the Set file with --no-audio (or in dir).
func (o *setOptions) outputPath(dir string, at time.Time) string {
	if dir == "" {
		dir = filepath.Dir(o.audioPath)
		if o.noAudio {
			dir = filepath.Dir(o.setPath)
		}
	}
	name := strings.TrimSuffix(filepath.Base(o.setPath), filepath.Ext(o.setPath))
	suffix := "set_" + name
	if o.noAudio {
		suffix += "_noaudio"
	} else {
		suffix += "_audio"
	}
	if o.preview {
		suffix += "_preview"
	}
	return filepath.Join(dir, fmt.Sprintf("%s_%s_%s.mp4", outputPrefix, suffix, at.Format(timestampLayout)))
}

func renderSet(cmd *cobra.Command, o setOptions) error {
	out := cmd.OutOrStdout()
	w, h, err := o.validate()
	if err != nil {
		return err
	}
	s, err := set.Load(o.setPath)
	if err != nil {
		return err
	}
	dir, from := outdir.Resolve(o.outputDir)
	if dir != "" {
		if dir, err = outdir.Check(dir); err != nil {
			return fmt.Errorf("%w (from %s)", err, from)
		}
	}
	outPath := o.outputPath(dir, now())
	if err := confirmOverwrite(outPath, o.overwrite); err != nil {
		return err
	}

	ff := ffmpeg.Options{AudioPath: o.audioPath, OutputPath: outPath, Filter: "null", Preview: o.preview, Verbose: o.verbose}
	switch {
	case o.noAudio && o.length > 0:
		ff.NumFrames = max(1, int(o.length.Seconds()*video.FPS))
	case o.noAudio:
		ff.NumFrames = render.OnePass(s, o.bpm)
	default:
		if ff.Duration, err = ffmpeg.GetDuration(o.audioPath); err != nil {
			return fmt.Errorf("reading audio duration: %w", err)
		}
		if o.length > 0 {
			ff.Duration = min(ff.Duration, o.length.Seconds()) // the video ends with the audio
		}
	}

	font, _, ferr := text.Sans(setFontDirs)
	if s.Text != nil && ferr != nil {
		_, _ = fmt.Fprintf(out, "%s no text: %v\n", warnStyle.Render("Warning:"), ferr)
		s.Text = nil
	}
	a, err := assets.Load(s, w, h, font, nil)
	if err != nil {
		return err
	}

	var clk render.Clock = render.Fixed{BPM: o.bpm}
	tempoLine := valueStyle.Render(fmtFloat(o.bpm)) + labelStyle.Render(" (fixed)")
	if o.bpm == 0 {
		following, err := render.Follow(o.audioPath, s)
		if err != nil {
			return err
		}
		defer func() { _ = following.Close() }()
		clk = following
		tempoLine = valueStyle.Render("followed from the audio") +
			labelStyle.Render(fmt.Sprintf(" (%g–%g BPM; pass --bpm to fix it)", s.Beat.MinBPM, s.Beat.MaxBPM))
	}
	ff.Frames = render.New(s, a, clk, o.seed)

	length := ff.Duration
	if ff.NumFrames > 0 {
		length = float64(ff.NumFrames) / video.FPS
	}
	p := func(l, v string) { _, _ = fmt.Fprintln(out, label(l)+v) }
	_, _ = fmt.Fprintln(out)
	p("Set", valueStyle.Render(filepath.Base(o.setPath))+labelStyle.Render(fmt.Sprintf(" — %d scenes, then %s", len(s.Scenes), s.End)))
	p("BPM", tempoLine)
	p("Size", valueStyle.Render(fmt.Sprintf("%d×%d", w, h)))
	p("Length", valueStyle.Render(clockTime(length)))
	if o.preview {
		p("Preview", valueStyle.Render(fmt.Sprintf("%ds low-quality render", video.PreviewSeconds)))
	}
	p("Output", accentStyle.Render(outPath))
	_, _ = fmt.Fprintln(out)

	if err := ffmpeg.Render(ff); err != nil {
		return err
	}
	if following, ok := clk.(*render.Following); ok {
		return following.Close()
	}
	return nil
}

// clockTime is seconds as m:ss.
func clockTime(sec float64) string {
	d := time.Duration(sec * float64(time.Second)).Round(time.Second)
	return fmt.Sprintf("%d:%02d", int(d.Minutes()), int(d.Seconds())%60)
}
