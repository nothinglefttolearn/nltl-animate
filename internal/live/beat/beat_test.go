package beat

import (
	"math"
	"math/rand/v2"
	"testing"
)

// section is part of a synthetic DJ mix.
type section struct {
	seconds float64
	bpm     float64 // 0: no beat, only a pad and noise
	// halfTime puts the kick on every other beat; the hats still mark
	// every beat.
	halfTime bool
}

// mix renders sections one after another, with a sustained pad and a
// little noise throughout, and returns the samples and the true beat times.
// Each section with a beat starts its grid 0.1 s in.
func mix(seed uint64, sections ...section) ([]float32, []float64) {
	rng := rand.New(rand.NewPCG(seed, 2)) //nolint:gosec // deterministic test signal
	var total float64
	for _, s := range sections {
		total += s.seconds
	}
	n := int(total * SampleRate)
	out := make([]float64, n)
	add := func(at float64, f func(t float64) float64, length float64) {
		start := int(at * SampleRate)
		for i := 0; i < int(length*SampleRate) && start+i < n; i++ {
			out[start+i] += f(float64(i) / SampleRate)
		}
	}
	kick := func(t float64) float64 {
		return 0.9 * math.Sin(2*math.Pi*(50*t+60*(1-math.Exp(-t*30))/30)) * math.Exp(-t*12)
	}
	hat := func(t float64) float64 { return 0.2 * (rng.Float64()*2 - 1) * math.Exp(-t*60) }

	var beats []float64
	start := 0.0
	for _, s := range sections {
		if s.bpm > 0 {
			beat := 60 / s.bpm
			for i, at := 0, start+0.1; at < start+s.seconds; i, at = i+1, at+beat {
				beats = append(beats, at)
				if !s.halfTime || i%2 == 0 {
					add(at, kick, 0.3)
				}
				add(at+beat/2, hat, 0.06)
			}
		}
		start += s.seconds
	}
	for i := range out {
		t := float64(i) / SampleRate
		out[i] += 0.12*(math.Sin(2*math.Pi*220*t)+math.Sin(2*math.Pi*277*t)) + 0.02*(rng.Float64()*2-1)
	}
	f := make([]float32, n)
	for i, v := range out {
		f[i] = float32(v)
	}
	return f, beats
}

var techno = Config{MinBPM: 125, MaxBPM: 145}

func track(t *testing.T, cfg Config, samples []float32) []Snapshot {
	t.Helper()
	tr, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return tr.Write(samples)
}

// beatError is how far BeatAt is from the nearest true beat, in seconds.
func beatError(at float64, beats []float64) float64 {
	best := math.Inf(1)
	for _, b := range beats {
		best = min(best, math.Abs(at-b))
	}
	return best
}

func TestLocksOntoASteadyBeat(t *testing.T) {
	for _, bpm := range []float64{125, 128, 132.5, 138, 145} {
		samples, beats := mix(1, section{seconds: 30, bpm: bpm})
		for _, s := range track(t, techno, samples) {
			if s.At < 9 {
				continue
			}
			if !s.Confident || math.Abs(s.BPM-bpm) > 0.5 {
				t.Fatalf("%g BPM at %.1fs: BPM %g, confident %v (raw %g, contrast %.1f)", bpm, s.At, s.BPM, s.Confident, s.Raw, s.Contrast)
			}
			// Beats land about 8 ms early (see Snapshot.BeatAt), plus a few
			// ms of jitter.
			if e := beatError(s.BeatAt, beats); e > 0.020 || s.BeatAt > s.At {
				t.Fatalf("%g BPM at %.1fs: beat placed at %.3fs, %.0f ms from a real one", bpm, s.At, s.BeatAt, e*1000)
			}
		}
	}
}

func TestSnapshotsEveryHalfSecond(t *testing.T) {
	samples, _ := mix(2, section{seconds: 10, bpm: 130})
	snaps := track(t, techno, samples)
	if len(snaps) != 20 {
		t.Fatalf("%d snapshots from 10 s, want 20", len(snaps))
	}
	for i, s := range snaps {
		if want := float64(i+1) * 0.5; math.Abs(s.At-want) > 1.0/SampleRate {
			t.Errorf("snapshot %d at %g s, want %g", i, s.At, want)
		}
		if s.At < firstWindow && (s.BPM != 0 || s.Confident) {
			t.Errorf("at %g s, before enough audio: %+v", s.At, s)
		}
	}
}

func TestFoldsHalfAndDoubleTimeIntoTheRange(t *testing.T) {
	for name, c := range map[string]struct {
		s    section
		want float64
	}{
		"70 BPM, felt at 140":           {section{seconds: 30, bpm: 70}, 140},
		"half-time kicks at 128":        {section{seconds: 30, bpm: 128, halfTime: true}, 128},
		"128 in a range that holds 256": {section{seconds: 30, bpm: 128}, 128},
	} {
		cfg := techno
		if c.want == 128 && c.s.halfTime == false {
			cfg = Config{MinBPM: 100, MaxBPM: 190}
		}
		samples, _ := mix(3, c.s)
		snaps := track(t, cfg, samples)
		if last := snaps[len(snaps)-1]; math.Abs(last.BPM-c.want) > 0.5 || !last.Confident {
			t.Errorf("%s: BPM %g, confident %v; want %g", name, last.BPM, last.Confident, c.want)
		}
	}
}

func TestBreakdownLosesAndRegainsConfidence(t *testing.T) {
	samples, _ := mix(4,
		section{seconds: 20, bpm: 130},
		section{seconds: 16}, // breakdown: pad and noise
		section{seconds: 20, bpm: 130},
	)
	var before float64
	for _, s := range track(t, techno, samples) {
		if math.Abs(s.At-19.5) < 0.01 {
			before = s.BPM
		}
		switch {
		case s.At >= 12 && s.At < 20:
			if !s.Confident {
				t.Errorf("at %.1fs, before the breakdown: not confident", s.At)
			}
		case s.At >= 25 && s.At < 36:
			if s.Confident {
				t.Errorf("at %.1fs, %.1f s into the breakdown: still confident", s.At, s.At-20)
			}
			if s.BPM != before || math.Abs(s.BPM-130) > 0.5 {
				t.Errorf("at %.1fs the tempo moved in the breakdown: %g, was %g", s.At, s.BPM, before)
			}
		case s.At >= 44:
			if !s.Confident || math.Abs(s.BPM-130) > 0.5 {
				t.Errorf("at %.1fs, %.1f s after the beat returned: BPM %g, confident %v", s.At, s.At-36, s.BPM, s.Confident)
			}
		}
	}
}

func TestFollowsATempoChange(t *testing.T) {
	samples, _ := mix(5, section{seconds: 25, bpm: 128}, section{seconds: 25, bpm: 134})
	for _, s := range track(t, techno, samples) {
		if s.At >= 38 && (math.Abs(s.BPM-134) > 0.5 || !s.Confident) {
			t.Errorf("at %.1fs, %.1f s after moving to 134: BPM %g, confident %v", s.At, s.At-25, s.BPM, s.Confident)
		}
	}
}

func TestNoBeatIsNeverConfident(t *testing.T) {
	samples, _ := mix(6, section{seconds: 30})
	for _, s := range track(t, techno, samples) {
		if s.Confident || s.BPM != 0 {
			t.Fatalf("pad and noise at %.1fs: %+v", s.At, s)
		}
	}
	silence := track(t, techno, make([]float32, 10*SampleRate))
	if s := silence[len(silence)-1]; s.Confident || s.BPM != 0 || s.Level != 0 || s.Raw != 0 {
		t.Errorf("silence: %+v", s)
	}
}

func TestSameSnapshotsWhateverTheBlockSize(t *testing.T) {
	samples, _ := mix(7, section{seconds: 15, bpm: 136})
	want := track(t, techno, samples)
	for _, block := range []int{1, 441, 4096} {
		tr, _ := New(techno)
		var got []Snapshot
		for off := 0; off < len(samples); off += block {
			got = append(got, tr.Write(samples[off:min(off+block, len(samples))])...)
		}
		if len(got) != len(want) {
			t.Fatalf("blocks of %d: %d snapshots, want %d", block, len(got), len(want))
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("blocks of %d: snapshot %d = %+v, want %+v", block, i, got[i], want[i])
			}
		}
	}
}

func TestLevel(t *testing.T) {
	sine := make([]float32, SampleRate)
	for i := range sine {
		sine[i] = float32(0.5 * math.Sin(2*math.Pi*440*float64(i)/SampleRate))
	}
	snaps := track(t, techno, sine)
	if got := snaps[0].Level; math.Abs(got-0.5/math.Sqrt2) > 0.01 {
		t.Errorf("level of a 0.5 sine = %g, want %g", got, 0.5/math.Sqrt2)
	}
}

func TestConfigValidate(t *testing.T) {
	for _, bad := range []Config{{}, {MinBPM: 140, MaxBPM: 125}, {MinBPM: 100, MaxBPM: 200}, {MinBPM: 30, MaxBPM: 50}} {
		if _, err := New(bad); err == nil {
			t.Errorf("%+v: no error", bad)
		}
	}
	if err := techno.Validate(); err != nil {
		t.Error(err)
	}
}
