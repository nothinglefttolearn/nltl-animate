package main

import (
	"bytes"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
)

// kicks is seconds of a kick drum at bpm, after lead seconds of silence.
func kicks(bpm, lead, seconds float64) []float32 {
	n := int((lead + seconds) * beat.SampleRate)
	out := make([]float32, n)
	for at := lead + 0.1; at < lead+seconds; at += 60 / bpm {
		start := int(at * beat.SampleRate)
		for i := 0; i < beat.SampleRate*3/10 && start+i < n; i++ {
			t := float64(i) / beat.SampleRate
			out[start+i] += float32(0.9 * math.Sin(2*math.Pi*(50*t+60*(1-math.Exp(-t*30))/30)) * math.Exp(-t*12))
		}
	}
	return out
}

// feedIn hands samples over in blocks of size, as ffmpeg would.
func feedIn(samples []float32, size int) func(func([]float32) error) error {
	return func(fn func([]float32) error) error {
		for off := 0; off < len(samples); off += size {
			if err := fn(samples[off:min(off+size, len(samples))]); err != nil {
				return err
			}
		}
		return nil
	}
}

var techno = beat.Config{MinBPM: 125, MaxBPM: 145}

func TestTrackSummary(t *testing.T) {
	var out bytes.Buffer
	if err := track(&out, feedIn(kicks(132, 4, 30), 8192), techno, clock.DefaultConfig(), 2, false); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	for _, want := range []string{
		"time  clock", // header
		"locked ", "✓",
		"Listened to 0:34.0",
		"first locked at 0:1", // within the teens: 4 s silence, 6 s to estimate, 2 bars
		"longest free stretch: 0:1",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("output missing %q:\n%s", want, s)
		}
	}
	if lo, hi := lockedTempos(t, s); math.Abs(lo-132) > 0.3 || math.Abs(hi-132) > 0.3 {
		t.Errorf("tempo while locked %g–%g, want 132 ±0.3", lo, hi)
	}
	// A row every 2 s from 0 to 34 s.
	if rows := strings.Count(s, "\n  0:"); rows != 18 {
		t.Errorf("%d rows, want 18:\n%s", rows, s)
	}
}

func TestTrackNeverLocked(t *testing.T) {
	var out bytes.Buffer
	if err := track(&out, feedIn(make([]float32, 20*beat.SampleRate), 4096), techno, clock.DefaultConfig(), 5, false); err != nil {
		t.Fatal(err)
	}
	if s := out.String(); !strings.Contains(s, "free 100%") || !strings.Contains(s, "never locked") {
		t.Errorf("silence:\n%s", s)
	}
}

func TestTrackCSV(t *testing.T) {
	var out bytes.Buffer
	if err := track(&out, feedIn(kicks(128, 0, 10), 1000), techno, clock.DefaultConfig(), 1, true); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if lines[0] != "time,mode,clock_bpm,tracker_bpm,raw_bpm,contrast,confident,bar,phase_ms,level" {
		t.Errorf("header %q", lines[0])
	}
	// Every frame, 60 a second, from 0 to 10 s inclusive, with no summary.
	if got := len(lines) - 1; got != 601 {
		t.Errorf("%d rows for 10 s, want 601", got)
	}
	if strings.Contains(out.String(), "Listened") {
		t.Error("CSV should have no summary")
	}
}

func TestTrackFeedError(t *testing.T) {
	bad := errors.New("no such file")
	err := track(&bytes.Buffer{}, func(func([]float32) error) error { return bad }, techno, clock.DefaultConfig(), 1, false)
	if !errors.Is(err, bad) {
		t.Errorf("err = %v", err)
	}
}

func TestTrackOptions(t *testing.T) {
	for _, c := range []struct {
		args    []string
		wantErr string
	}{
		{[]string{"--bpm-range", "fast", "a.wav"}, "two tempos like 125-145"},
		{[]string{"--bpm-range", "100-200", "a.wav"}, "an octave or wider"},
		{[]string{"--wander", "120", "a.wav"}, "wander must be"},
		{[]string{"--every", "0", "a.wav"}, "--every"},
		{[]string{"--offset-ms", "5000", "a.wav"}, "offset must be"},
	} {
		cmd := newRootCmd()
		cmd.SetArgs(append([]string{"track"}, c.args...))
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})
		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("%v: err = %v, want %q", c.args, err, c.wantErr)
		}
	}
}

func TestParseBPMRange(t *testing.T) {
	cfg, err := parseBPMRange(" 122 - 140 ")
	if err != nil || cfg.MinBPM != 122 || cfg.MaxBPM != 140 {
		t.Errorf("got %+v, %v", cfg, err)
	}
}

func TestClockTime(t *testing.T) {
	for s, want := range map[float64]string{0: "0:00.0", 9.96: "0:10.0", 75.24: "1:15.2", 75.25: "1:15.3", 3725.5: "1:02:05.5"} {
		if got := clockTime(s); got != want {
			t.Errorf("clockTime(%g) = %q, want %q", s, got, want)
		}
	}
}

var lockedTempo = regexp.MustCompile(`tempo while locked: ([\d.]+)(?:–([\d.]+))? BPM`)

// lockedTempos reads the summary's tempo range while locked.
func lockedTempos(t *testing.T, out string) (lo, hi float64) {
	t.Helper()
	m := lockedTempo.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no tempo while locked in:\n%s", out)
	}
	lo, _ = strconv.ParseFloat(m[1], 64)
	hi = lo
	if m[2] != "" {
		hi, _ = strconv.ParseFloat(m[2], 64)
	}
	return lo, hi
}

type failingWriter struct{ writes int }

func (w *failingWriter) Write(p []byte) (int, error) {
	w.writes++
	return 0, errors.New("broken pipe")
}

func TestTrackStopsWhenOutputCloses(t *testing.T) {
	w := &failingWriter{}
	read := 0
	feed := func(fn func([]float32) error) error {
		samples := kicks(130, 0, 60)
		for off := 0; off < len(samples); off += 4096 {
			read += 4096
			if err := fn(samples[off:min(off+4096, len(samples))]); err != nil {
				return err
			}
		}
		return nil
	}
	err := track(w, feed, techno, clock.DefaultConfig(), 1, false)
	if err == nil || !strings.Contains(err.Error(), "broken pipe") {
		t.Errorf("err = %v", err)
	}
	if w.writes != 1 || read > 4096 {
		t.Errorf("kept going after the output closed: %d writes, %d samples read", w.writes, read)
	}
}
