// Package tempo estimates a track's tempo from mono PCM samples.
//
// The method is the usual onset-strength one: a spectral-flux onset envelope
// (how much new energy appears at each moment, which peaks on kicks, snares
// and other attacks), then
//
//  1. a coarse search over 60–200 BPM scoring each tempo by the envelope's
//     autocorrelation at one to four beat periods, weighted by a broad prior
//     around 120 BPM to settle half/double-tempo ties, and
//  2. a fine pass that tries whole BPM values around the coarse estimate and
//     keeps the one whose beat grid lines up best with the onsets across the
//     whole track. Small tempo errors accumulate along a long track, so this
//     is far more precise than the autocorrelation peak.
//
// It works best on music with a steady pulse (electronic, rock, pop). Like
// any detector it can land on half or double the felt tempo, e.g. 87 for
// drum & bass at 174; beat-synced visuals still line up with the music then,
// just at half or twice the rate.
package tempo

import (
	"errors"
	"math"
	"math/cmplx"
)

const (
	// SampleRate is the rate Detect expects. Onsets need no more than this.
	SampleRate = 11025

	MinBPM = 60
	MaxBPM = 200

	frameSize = 512 // FFT size (~46 ms)
	hop       = 128 // envelope step (~11.6 ms, ~86 Hz)

	// EnvelopeRate is the onset envelope's sample rate, in values per
	// second.
	EnvelopeRate = float64(SampleRate) / hop

	// MinSeconds is the shortest audio Detect accepts: enough for several
	// beats at the slowest tempo.
	MinSeconds = 8
)

// ErrNoBeat is returned when the audio has no usable rhythmic content
// (silence, or a drone with no attacks).
var ErrNoBeat = errors.New("no clear beat found")

// Detect returns the estimated tempo in whole BPM of mono samples at
// SampleRate.
func Detect(samples []float32) (int, error) {
	if len(samples) < MinSeconds*SampleRate {
		return 0, errors.New("audio too short to detect a tempo")
	}
	env := Envelope(NewOnsetDetector().Write(samples))
	if env == nil {
		return 0, ErrNoBeat
	}
	bpm := fineTempo(env, coarseTempo(env))
	if !ClearBeat(env, float64(bpm)) {
		return 0, ErrNoBeat
	}
	return bpm, nil
}

// MinBeatContrast is how much stronger onsets must be on the best beat grid
// than on a grid at a random phase for a clear beat (see BeatContrast).
// Steady beats score 5–10, noise and drones about 1.2.
const MinBeatContrast = 2

// ClearBeat reports whether onsets in the envelope line up on the bpm grid
// clearly better than on the same grid at an arbitrary phase.
func ClearBeat(env []float64, bpm float64) bool {
	return BeatContrast(env, bpm) >= MinBeatContrast
}

// BeatContrast is how much more onset strength the bpm grid collects at its
// best phase than on average over all its phases: about 1 when onsets
// ignore the grid, 5–10 for a steady beat on it. It is 0 for an envelope
// with no onsets on any phase.
func BeatContrast(env []float64, bpm float64) float64 {
	period := 60 / bpm * EnvelopeRate
	var best, sum float64
	n := 0
	for p := 0.0; p < period; p += 0.5 {
		s := PhaseScore(env, period, p)
		best = max(best, s)
		sum += s
		n++
	}
	if sum <= 0 {
		return 0
	}
	return best / (sum / float64(n))
}

// bands splits the spectrum for the onset envelope: kick, body, and
// cymbals/noise. Each band's flux is normalized separately, then the low
// band is weighted up, because in most music the kick carries the beat
// while hi-hats and noise would otherwise dominate a broadband sum.
var bands = [...]struct {
	lo, hi int // FFT bins, inclusive (21.5 Hz each)
	weight float64
}{
	{1, 7, 2},    // ~20–160 Hz
	{8, 93, 1},   // ~160 Hz–2 kHz
	{94, 256, 1}, // ~2–5.5 kHz
}

// StepTime is when the audio that envelope step i (counting from 0 at the
// start of the audio) responds to happens, in seconds: the middle of its
// FFT frame, where an onset gives that step its strongest flux. i may be
// fractional, for a time between steps.
func StepTime(i float64) float64 {
	return (i*hop + frameSize/2) / SampleRate
}

// BandFlux is the onset strength of one envelope step in each of the
// bands: the half-wave rectified spectral flux of log magnitudes, before
// Envelope evens it out.
type BandFlux [len(bands)]float64

// OnsetDetector computes band flux from audio that arrives in pieces, as it
// does when listening live: feeding it a recording in any number of Writes
// gives the same flux as feeding it all at once. The zero value is not
// usable; use NewOnsetDetector.
type OnsetDetector struct {
	window  []float64
	pending []float32 // samples not yet consumed by a full frame
	prev    []float64 // log magnitudes of the previous frame
	cur     []float64
	buf     []complex128
	started bool // whether prev holds a frame
}

func NewOnsetDetector() *OnsetDetector {
	window := make([]float64, frameSize)
	for i := range window {
		window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/frameSize)
	}
	nBins := frameSize/2 + 1
	return &OnsetDetector{
		window: window,
		prev:   make([]float64, nBins),
		cur:    make([]float64, nBins),
		buf:    make([]complex128, frameSize),
	}
}

// Write takes mono samples at SampleRate and returns the band flux of every
// envelope step they complete, if any. Steps are hop samples apart; the
// first step's flux is zero, as there is nothing before it to compare.
func (d *OnsetDetector) Write(samples []float32) []BandFlux {
	d.pending = append(d.pending, samples...)
	var out []BandFlux
	off := 0
	for ; off+frameSize <= len(d.pending); off += hop {
		out = append(out, d.step(d.pending[off:off+frameSize]))
	}
	// Keep the unconsumed tail at the front, so pending stays short.
	n := copy(d.pending, d.pending[off:])
	d.pending = d.pending[:n]
	return out
}

func (d *OnsetDetector) step(frame []float32) BandFlux {
	for i := range frameSize {
		d.buf[i] = complex(float64(frame[i])*d.window[i], 0)
	}
	fft(d.buf)
	for k := range d.cur {
		// log(1 + C*|X|) compresses dynamics so quieter attacks count.
		d.cur[k] = math.Log1p(1000 * cmplx.Abs(d.buf[k]) / frameSize)
	}
	var flux BandFlux
	if d.started {
		for b, band := range bands {
			var sum float64
			for k := band.lo; k <= band.hi; k++ {
				sum += max(0, d.cur[k]-d.prev[k])
			}
			flux[b] = sum
		}
	}
	d.started = true
	d.prev, d.cur = d.cur, d.prev
	return flux
}

// Envelope is the onset envelope of a stretch of band flux: each band with
// its slowly varying level removed, so loud sections do not dominate, then
// weighted and summed. Its values are relative to the stretch given (unit
// mean per band), so a live listener passes a recent window. It returns nil
// when there are no onsets at all.
func Envelope(flux []BandFlux) []float64 {
	env := make([]float64, len(flux))
	perBand := make([]float64, len(flux))
	used := false
	for b, band := range bands {
		for i, f := range flux {
			perBand[i] = f[b]
		}
		e := detrend(perBand)
		if e == nil {
			continue
		}
		used = true
		for i, v := range e {
			env[i] += band.weight * v
		}
	}
	if !used {
		return nil
	}
	return env
}

// KickEnvelope is the onset envelope of the lowest band alone (about
// 20–160 Hz, where the kick drum is), evened out as Envelope does. Off-beat
// hats and other sharp high sounds can outweigh the kick in the full
// envelope; this tells the beat from the off-beat. It returns nil when the
// band has no onsets.
func KickEnvelope(flux []BandFlux) []float64 {
	low := make([]float64, len(flux))
	for i, f := range flux {
		low[i] = f[0]
	}
	return detrend(low)
}

// detrend subtracts a ~0.4 s moving average and rectifies, keeping the
// peaks and dropping sustained energy, then scales to unit mean. It returns
// nil for a flat signal.
func detrend(flux []float64) []float64 {
	n := len(flux)
	half := int(math.Round(0.2 * EnvelopeRate))
	cum := make([]float64, n+1)
	for i, v := range flux {
		cum[i+1] = cum[i] + v
	}
	env := make([]float64, n)
	var total float64
	for i := range flux {
		lo, hi := max(0, i-half), min(n, i+half+1)
		mean := (cum[hi] - cum[lo]) / float64(hi-lo)
		env[i] = max(0, flux[i]-mean)
		total += env[i]
	}
	if total <= 1e-9 {
		return nil
	}
	scale := float64(n) / total
	for i := range env {
		env[i] *= scale
	}
	return env
}

// coarseTempo picks the best tempo on a 0.5 BPM grid from the envelope's
// autocorrelation.
func coarseTempo(env []float64) float64 {
	maxLag := int(math.Ceil(4*60/MinBPM*EnvelopeRate)) + 2
	maxLag = min(maxLag, len(env)-1)
	acf := make([]float64, maxLag+1)
	for lag := 1; lag <= maxLag; lag++ {
		var s float64
		for i := 0; i+lag < len(env); i++ {
			s += env[i] * env[i+lag]
		}
		acf[lag] = s / float64(len(env)-lag)
	}
	at := func(lag float64) float64 { // linear interpolation
		i := int(lag)
		if i+1 > maxLag {
			return 0
		}
		f := lag - float64(i)
		return acf[i]*(1-f) + acf[i+1]*f
	}

	best, bestScore := 120.0, 0.0
	for bpm := float64(MinBPM); bpm <= MaxBPM; bpm += 0.5 {
		period := 60 / bpm * EnvelopeRate
		var s float64
		for k := 1.0; k <= 4; k++ {
			s += at(k * period)
		}
		// Broad log-normal prior around 120 BPM, about an octave wide.
		s *= math.Exp(-0.5 * math.Pow(math.Log2(bpm/120)/1.0, 2))
		if s > bestScore {
			best, bestScore = bpm, s
		}
	}
	return best
}

// fineTempo returns the whole BPM near coarse whose beat grid, at its best
// phase, collects the most onset strength over the whole envelope.
func fineTempo(env []float64, coarse float64) int {
	c := int(math.Round(coarse))
	best, bestScore := c, -1.0
	for bpm := max(MinBPM, c-2); bpm <= min(MaxBPM, c+2); bpm++ {
		if s := BestPhaseScore(env, float64(bpm)); s > bestScore {
			best, bestScore = bpm, s
		}
	}
	return best
}

// fft is an in-place iterative radix-2 FFT; len(x) must be a power of two.
func fft(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j |= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		step := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			w := complex(1, 0)
			for k := range size / 2 {
				a, b := x[start+k], x[start+k+size/2]*w
				x[start+k], x[start+k+size/2] = a+b, a-b
				w *= step
			}
		}
	}
}

// BestPhaseScore is the most onset strength the beat grid at bpm collects
// over all phases.
func BestPhaseScore(env []float64, bpm float64) float64 {
	_, score := BestPhase(env, bpm)
	return score
}

// BestPhase is the phase at which the beat grid at bpm collects the most
// onset strength, and that strength. The phase is in envelope values (see
// EnvelopeRate) from the start of env, at least 0 and less than one beat,
// in steps of half a value.
//
// PhaseScore's timing tolerance makes neighboring phases tie, so the best
// is a short run of equal scores; BestPhase returns its middle. (The first
// of the run would place beats about one envelope step early.)
func BestPhase(env []float64, bpm float64) (phase, score float64) {
	period := 60 / bpm * EnvelopeRate
	var first, last float64 // the run of phases with the best score
	inRun := false
	for p := 0.0; p < period; p += 0.5 {
		s := PhaseScore(env, period, p)
		switch {
		case s > score:
			score, first, last, inRun = s, p, p, true
		case s == score && inRun:
			last = p
		default:
			inRun = false
		}
	}
	return (first + last) / 2, score
}

// PhaseScore is the mean of the envelope's local maxima on the grid phase,
// phase+period, ..., with phase and period in envelope values (see
// EnvelopeRate). Taking the maximum within ±1 frame tolerates timing
// jitter and frame quantization without letting a wrong tempo stay aligned
// for long, since small tempo errors accumulate along the track.
func PhaseScore(env []float64, period, phase float64) float64 {
	const tol = 1
	var s float64
	n := 0
	for t := phase; int(t)+tol < len(env); t += period {
		c := int(math.Round(t))
		m := 0.0
		for i := max(0, c-tol); i <= c+tol && i < len(env); i++ {
			m = max(m, env[i])
		}
		s += m
		n++
	}
	if n == 0 {
		return 0
	}
	return s / float64(n)
}
