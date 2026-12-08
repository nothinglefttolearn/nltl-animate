package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nothinglefttolearn/nltl-animate/internal/ffmpeg"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
)

// frameRate is how often the clock is advanced, as the live tool's display
// will.
const frameRate = 60

type trackOptions struct {
	bpmRange string
	clock    clock.Config
	wander   float64 // percent, for the flag
	offsetMS float64
	every    float64 // seconds between rows
	csv      bool
}

func trackCmd() *cobra.Command {
	o := trackOptions{bpmRange: "125-145", clock: clock.DefaultConfig(), every: 1}
	o.wander = o.clock.Wander * 100
	cmd := &cobra.Command{
		Use:   "track <audio>",
		Short: "Show how the beat tracker and clock follow a recording",
		Long: `Plays a recording (a DJ mix, say) through the beat tracker and the clock as
if it were coming in live, as fast as it can, and prints a timeline: the
clock's mode (locked to the beat, coasting through a break, or free), its
tempo, what the tracker heard and how sure it was, the bar count and how
far the clock is from the beat. A summary follows.

Use it to see how well the tracking holds up on real music before a gig,
and to tune --bpm-range.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			cfg, err := o.config()
			if err != nil {
				return err
			}
			feed := func(fn func([]float32) error) error {
				return ffmpeg.StreamMono(args[0], beat.SampleRate, fn)
			}
			return track(cmd.OutOrStdout(), feed, cfg, o.clock, o.every, o.csv)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.bpmRange, "bpm-range", o.bpmRange, "the tempos the music is in, low-high: half and double tempos are folded into it, so the top must be less than twice the bottom")
	f.Float64Var(&o.clock.FreeBPM, "free-bpm", o.clock.FreeBPM, "the loose tempo free time drifts around")
	f.Float64Var(&o.wander, "wander", o.wander, "how far free time drifts from --free-bpm, ±%")
	f.Float64Var(&o.offsetMS, "offset-ms", 0, "show beats this many milliseconds early")
	f.Float64Var(&o.every, "every", o.every, "seconds between timeline rows")
	f.BoolVar(&o.csv, "csv", false, "print every row as CSV, with no summary")
	return cmd
}

func (o *trackOptions) config() (beat.Config, error) {
	cfg, err := parseBPMRange(o.bpmRange)
	if err != nil {
		return cfg, err
	}
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	o.clock.Wander = o.wander / 100
	o.clock.Offset = o.offsetMS / 1000
	if err := o.clock.Validate(); err != nil {
		return cfg, err
	}
	if o.every <= 0 {
		return cfg, errors.New("--every must be more than 0")
	}
	return cfg, nil
}

func parseBPMRange(s string) (beat.Config, error) {
	lo, hi, ok := strings.Cut(s, "-")
	minBPM, err1 := strconv.ParseFloat(strings.TrimSpace(lo), 64)
	maxBPM, err2 := strconv.ParseFloat(strings.TrimSpace(hi), 64)
	if !ok || err1 != nil || err2 != nil {
		return beat.Config{}, fmt.Errorf("--bpm-range must be two tempos like 125-145, got %q", s)
	}
	return beat.Config{MinBPM: minBPM, MaxBPM: maxBPM}, nil
}

// track feeds audio from feed through a tracker and clock, advancing the
// clock frameRate times a second of audio, and writes the timeline and a
// summary (or CSV) to w.
func track(w io.Writer, feed func(func([]float32) error) error, cfg beat.Config, cc clock.Config, every float64, csv bool) error {
	tr, err := beat.New(cfg)
	if err != nil {
		return err
	}
	clk, err := clock.New(cc)
	if err != nil {
		return err
	}
	t := &timeline{w: w, csv: csv, every: every}
	t.header()

	var pending []float32
	heard := 0 // samples given to the tracker
	frame := 0
	err = feed(func(samples []float32) error {
		pending = append(pending, samples...)
		for {
			// Give the tracker the audio up to this frame, then advance the
			// clock to it, as the display would.
			upTo := (frame*beat.SampleRate + frameRate - 1) / frameRate
			need := upTo - heard
			if need > len(pending) {
				break
			}
			for _, s := range tr.Write(pending[:need]) {
				clk.Observe(s)
				t.snap = s
			}
			pending = pending[need:]
			heard = upTo
			t.add(clk.Advance(float64(frame) / frameRate))
			frame++
		}
		if t.err != nil {
			return t.err // e.g. piped into head, which has closed
		}
		// Keep what's left at the front, so pending stays short.
		pending = append(pending[:0:0], pending...)
		return nil
	})
	if err != nil {
		return err
	}
	t.summary()
	return t.err
}

// timeline prints rows and gathers the summary.
type timeline struct {
	w     io.Writer
	err   error // the first error writing to w
	csv   bool
	every float64

	snap    beat.Snapshot
	nextRow float64
	last    clock.State
	n       int

	modeTime     [3]float64 // seconds in each mode
	firstLock    float64    // -1 until locked
	lockedMin    float64
	lockedMax    float64
	freeFrom     float64 // start of the current free stretch, or -1
	longestFree  float64
	longestStart float64
}

// printf writes to w until a write fails, and remembers that error.
func (t *timeline) printf(format string, args ...any) {
	if t.err == nil {
		_, t.err = fmt.Fprintf(t.w, format, args...)
	}
}

func (t *timeline) header() {
	t.firstLock, t.freeFrom = -1, 0
	t.lockedMin, t.lockedMax = math.Inf(1), math.Inf(-1)
	if t.csv {
		t.printf("%s\n", "time,mode,clock_bpm,tracker_bpm,raw_bpm,contrast,confident,bar,phase_ms,level")
		return
	}
	t.printf("%8s  %-8s  %6s  %7s  %6s  %9s  %7s  %8s  %5s\n",
		"time", "clock", "BPM", "tracker", "heard", "contrast", "bar", "off by", "level")
}

func (t *timeline) add(s clock.State) {
	if t.n > 0 {
		dt := s.T - t.last.T
		t.modeTime[t.last.Mode] += dt
	}
	t.n++
	if s.Mode == clock.Locked {
		if t.firstLock < 0 {
			t.firstLock = s.T
		}
		t.lockedMin, t.lockedMax = min(t.lockedMin, t.snap.BPM), max(t.lockedMax, t.snap.BPM)
	}
	switch {
	case s.Mode == clock.Free && t.freeFrom < 0:
		t.freeFrom = s.T
	case s.Mode != clock.Free && t.freeFrom >= 0:
		t.endFree(s.T)
	}
	t.last = s

	if s.T+1e-9 < t.nextRow && !t.csv {
		return
	}
	t.nextRow += t.every
	t.row(s)
}

func (t *timeline) endFree(at float64) {
	if d := at - t.freeFrom; d > t.longestFree {
		t.longestFree, t.longestStart = d, t.freeFrom
	}
	t.freeFrom = -1
}

func (t *timeline) row(s clock.State) {
	offMS := 0.0
	if s.Mode == clock.Locked && s.Rate > 0 {
		offMS = s.PhaseError / s.Rate * 1000
	}
	if t.csv {
		t.printf("%.4f,%s,%.2f,%.1f,%.1f,%.2f,%t,%.3f,%.1f,%.4f\n",
			s.T, s.Mode, s.Rate*60, t.snap.BPM, t.snap.Raw, t.snap.Contrast, t.snap.Confident, s.Bar, offMS, t.snap.Level)
		return
	}
	confident := " "
	if t.snap.Confident {
		confident = "✓"
	}
	off := ""
	if s.Mode == clock.Locked {
		off = fmt.Sprintf("%+.0f ms", offMS)
	}
	t.printf("%8s  %-8s  %6.1f  %7s  %6s  %7.1f %s  %7.1f  %8s  %5.2f\n",
		clockTime(s.T), s.Mode, s.Rate*60, bpmOrDash(t.snap.BPM), bpmOrDash(t.snap.Raw),
		t.snap.Contrast, confident, s.Bar, off, t.snap.Level)
}

func (t *timeline) summary() {
	if t.csv || t.n == 0 {
		return
	}
	total := t.last.T
	if t.freeFrom >= 0 {
		t.endFree(total)
	}
	pct := func(m clock.Mode) string {
		if total <= 0 {
			return "0%"
		}
		return fmt.Sprintf("%.0f%%", t.modeTime[m]/total*100)
	}
	t.printf("\nListened to %s\n", clockTime(total))
	t.printf("  locked %s, coasting %s, free %s\n", pct(clock.Locked), pct(clock.Coasting), pct(clock.Free))
	if t.firstLock < 0 {
		t.printf("%s\n", "  never locked onto a beat: check --bpm-range covers the music")
		return
	}
	t.printf("  first locked at %s\n", clockTime(t.firstLock))
	if t.lockedMin == t.lockedMax {
		t.printf("  tempo while locked: %.1f BPM\n", t.lockedMin)
	} else {
		t.printf("  tempo while locked: %.1f–%.1f BPM\n", t.lockedMin, t.lockedMax)
	}
	t.printf("  longest free stretch: %s, from %s\n", clockTime(t.longestFree), clockTime(t.longestStart))
}

func bpmOrDash(bpm float64) string {
	if bpm <= 0 {
		return "–"
	}
	return fmt.Sprintf("%.1f", bpm)
}

// clockTime formats seconds as m:ss.s, or h:mm:ss.s from an hour.
func clockTime(seconds float64) string {
	tenths := int(math.Round(seconds * 10))
	h, m, s := tenths/36000, tenths/600%60, float64(tenths%600)/10
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%04.1f", h, m, s)
	}
	return fmt.Sprintf("%d:%04.1f", m, s)
}
