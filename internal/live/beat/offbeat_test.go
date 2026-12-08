package beat

import (
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// offbeatTechno is kick on the beat, a strong short bass note and an open
// hat on every off-beat.
func offbeatTechno(seed uint64, bpm, seconds, bassAmp float64) ([]float32, []float64) {
	rng := rand.New(rand.NewPCG(seed, 3)) //nolint:gosec // test signal
	n := int(seconds * SampleRate)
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
	bass := func(t float64) float64 {
		return bassAmp * math.Sin(2*math.Pi*62*t) * math.Min(1, t*200) * math.Exp(-t*9)
	}
	hat := func(t float64) float64 { return 0.25 * (rng.Float64()*2 - 1) * math.Exp(-t*25) }
	var beats []float64
	beat := 60 / bpm
	for at := 0.1; at < seconds; at += beat {
		beats = append(beats, at)
		add(at, kick, 0.3)
		add(at+beat/2, bass, 0.2)
		add(at+beat/2, hat, 0.15)
	}
	f := make([]float32, n)
	for i, v := range out {
		f[i] = float32(v + 0.02*(rng.Float64()*2-1))
	}
	return f, beats
}

func TestOffBeatBassAndHatsDontMoveTheBeat(t *testing.T) {
	// Up to a bass as loud as the kick: the kick still marks the beat, and
	// the grid never flips to the off-beat.
	for _, amp := range []float64{0.4, 0.8, 0.95} {
		samples, beats := offbeatTechno(1, 126, 180, amp)
		for _, s := range track(t, techno, samples) {
			if s.At < 12 {
				continue
			}
			if !s.Confident {
				t.Fatalf("bass %g at %.1fs: lost confidence", amp, s.At)
			}
			if e := beatError(s.BeatAt, beats); e > 0.030 {
				t.Fatalf("bass %g at %.1fs: beat %.0f ms from the kick", amp, s.At, e*1000)
			}
		}
	}
}

func TestFollowsANewGrid(t *testing.T) {
	period := 60 / 128.0
	beatsOf := func(beats []float64, from float64) []float64 {
		var out []float64
		for _, b := range beats {
			if b > from {
				out = append(out, b)
			}
		}
		return out
	}
	// A track dropped in a third of a beat out of step: followed after a few
	// seconds, without a break.
	samples, beats := mix(8, section{seconds: 25, bpm: 128}, section{seconds: 30, bpm: 128})
	for _, s := range track(t, techno, samples) {
		if s.At > 25+12 {
			if e := beatError(s.BeatAt, beatsOf(beats, 25)); e > 0.020 {
				t.Errorf("a third of a beat later, at %.1fs: beat %.0f ms from the new grid", s.At, e*1000)
			}
		}
	}
	// Half a beat out of step is what a syncopated kick looks like, so
	// without a break the grid stays; after a breakdown it's placed afresh.
	half := 53.5 * period
	samples, beats = mix(8, section{seconds: half, bpm: 128}, section{seconds: 30, bpm: 128})
	for _, s := range track(t, techno, samples) {
		if s.At > half+12 {
			if e := beatError(s.BeatAt, beatsOf(beats, half)); e < 0.1 {
				t.Errorf("half a beat later with no break, at %.1fs: the grid jumped", s.At)
			}
		}
	}
	samples, beats = mix(8, section{seconds: half, bpm: 128}, section{seconds: 8}, section{seconds: 30, bpm: 128})
	for _, s := range track(t, techno, samples) {
		if s.At > half+8+12 {
			if e := beatError(s.BeatAt, beatsOf(beats, half+8)); e > 0.020 {
				t.Errorf("half a beat later after a breakdown, at %.1fs: beat %.0f ms from the new grid", s.At, e*1000)
			}
		}
	}
}

// groove is a drum pattern, as positions in beats within one 4-beat bar.
type groove struct {
	kicks []float64
	clap  bool // a clap on 2 and 4
}

// syncopated renders bars of grooves in turn (each groove for barsEach
// bars), with closed hats on every 8th, and returns the true beats.
func syncopated(seed uint64, bpm, seconds float64, barsEach int, grooves ...groove) ([]float32, []float64) {
	rng := rand.New(rand.NewPCG(seed, 4)) //nolint:gosec // test signal
	n := int(seconds * SampleRate)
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
	clap := func(t float64) float64 { return 0.5 * (rng.Float64()*2 - 1) * math.Exp(-t*18) }
	hat := func(t float64) float64 { return 0.12 * (rng.Float64()*2 - 1) * math.Exp(-t*60) }
	beat := 60 / bpm
	var beats []float64
	for bar := 0; ; bar++ {
		at := 0.1 + float64(bar)*4*beat
		if at >= seconds {
			break
		}
		g := grooves[(bar/barsEach)%len(grooves)]
		for b := range 4 {
			beats = append(beats, at+float64(b)*beat)
		}
		for _, k := range g.kicks {
			add(at+k*beat, kick, 0.3)
		}
		if g.clap {
			add(at+beat, clap, 0.2)
			add(at+3*beat, clap, 0.2)
		}
		for e := range 8 {
			add(at+float64(e)*beat/2, hat, 0.05)
		}
	}
	f := make([]float32, n)
	for i, v := range out {
		f[i] = float32(v + 0.02*(rng.Float64()*2-1))
	}
	return f, beats
}

var (
	straight = []float64{0, 1, 2, 3}
	broken   = []float64{0, 1.5, 2.5, 3}             // no kick on 2; two off-beat kicks
	threeTwo = []float64{0, 0.75, 1.5, 2, 2.75, 3.5} // 3-3-2 on 16ths, twice
	skippy   = []float64{0, 0.75, 2.5, 3.25}         // only the 1 on a beat
)

// A syncopated kick fits the off-beat grid about as well as the beat, so
// the best fit alone flips whenever the pattern changes. The grid must stay
// put while the beat carries on.
func TestSyncopatedKickDoesntFlipTheGrid(t *testing.T) {
	cases := map[string][]groove{
		"broken":                         {{kicks: broken}},
		"broken, clap":                   {{kicks: broken, clap: true}},
		"3-3-2":                          {{kicks: threeTwo}},
		"3-3-2, clap":                    {{kicks: threeTwo, clap: true}},
		"skippy":                         {{kicks: skippy}},
		"skippy, clap":                   {{kicks: skippy, clap: true}},
		"straight/broken by 4 bars":      {{kicks: straight}, {kicks: broken}},
		"straight/skippy by 4 bars":      {{kicks: straight}, {kicks: skippy}},
		"straight/3-3-2 by 8 bars, clap": {{kicks: straight, clap: true}, {kicks: threeTwo, clap: true}},
	}
	for _, name := range slices.Sorted(maps.Keys(cases)) {
		barsEach := 4
		if strings.Contains(name, "8 bars") {
			barsEach = 8
		}
		samples, beats := syncopated(1, 126, 180, barsEach, cases[name]...)
		placed := -1 // whether the grid is on the off-beat: 0 no, 1 yes
		for _, s := range track(t, techno, samples) {
			if s.At < 12 {
				continue
			}
			if !s.Confident || math.Abs(s.BPM-126) > 0.5 {
				t.Fatalf("%s at %.1fs: BPM %g, confident %v", name, s.At, s.BPM, s.Confident)
			}
			e := beatError(s.BeatAt, beats)
			off := 0
			if e > 0.06 {
				off = 1
			}
			if placed >= 0 && off != placed {
				t.Fatalf("%s at %.1fs: the grid moved between the beat and the off-beat", name, s.At)
			}
			placed = off
			// Starting on a straight bar, the beat is clear and the grid
			// lands on it. (A fully syncopated start could land on the
			// off-beat and stay there; these happen not to.)
			if off == 1 && strings.HasPrefix(name, "straight") {
				t.Fatalf("%s at %.1fs: on the off-beat", name, s.At)
			}
			if off == 0 && e > 0.030 {
				t.Fatalf("%s at %.1fs: beat %.0f ms out", name, s.At, e*1000)
			}
		}
	}
}
