// Package beat follows the tempo and beat of live audio for nltl-live: a
// streaming version of internal/tempo's detector. Audio goes in as it
// arrives; every half second out comes a Snapshot with the tempo, where the
// beats fall and how sure it is. See docs/live.md, "The beat tracker".
package beat

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nothinglefttolearn/nltl-animate/internal/tempo"
)

// SampleRate is the rate Write expects: mono, like tempo.Detect.
const SampleRate = tempo.SampleRate

const (
	// every is how often, in seconds of audio, the tracker estimates.
	every = 0.5
	// window is how much recent audio the tempo is estimated from, in
	// seconds. Long enough for a clear autocorrelation, short enough to
	// follow a mix.
	window = 12.0
	// firstWindow is how much audio the first estimate needs.
	firstWindow = 6.0
	// phaseWindow is how much recent audio places the beat grid: shorter
	// than window, so a small tempo error moves the grid less by the end.
	phaseWindow = 8.0
	// recentWindow is how much of the latest audio must have a clear beat
	// too, so a breakdown counts as soon as it starts rather than once the
	// beats before it have left the window.
	recentWindow = 4.0

	// agree is how far apart, in BPM, estimates may be and still count as
	// the same tempo.
	agree = 1.0
	// agreeCount is how many estimates in a row must agree before their
	// tempo is adopted: 2 s of audio.
	agreeCount = 4

	// step is the tempo search resolution, in BPM.
	step = 0.1
	// tie is how much worse, as a fraction, a tempo's fit may be and still
	// count as tied with the best.
	tie = 0.002

	// kickMargin is how much more kick the half-beat-later grid must have
	// to be taken as the beat instead.
	kickMargin = 1.1
	// jump is how far, in beats, a new grid may be from the one carried on
	// before it counts as a jump rather than a nudge; switchAfter is how
	// many estimates in a row (4 s) it must win before the grid jumps to
	// it. near is how close, in beats, a grid counts as the same one: the
	// window a carried-on grid is nudged within, and how near half a beat
	// a jump counts as half a beat.
	jump        = 0.2
	switchAfter = 8
	near        = 0.06
	// freshAfter is how many estimates in a row (2 s) without confidence
	// let the grid be placed afresh, as after a breakdown.
	freshAfter = 4
)

// Config is what the tracker needs to know about the music.
type Config struct {
	// MinBPM and MaxBPM are the Set's tempo range. Every estimate lands in
	// it: a track at half or double a tempo in the range is reported at
	// that tempo. MaxBPM must be less than twice MinBPM, so no tempo has
	// two candidates in the range.
	MinBPM, MaxBPM float64
}

func (c Config) Validate() error {
	var problems []string
	if c.MinBPM < 40 || c.MaxBPM > 300 || c.MinBPM >= c.MaxBPM {
		problems = append(problems, fmt.Sprintf("the tempo range must be within 40–300 BPM, low to high, got %g–%g", c.MinBPM, c.MaxBPM))
	} else if c.MaxBPM >= 2*c.MinBPM {
		problems = append(problems, fmt.Sprintf("the tempo range %g–%g is an octave or wider: the top must be less than twice the bottom, or half and double tempos can't be told apart", c.MinBPM, c.MaxBPM))
	}
	if len(problems) == 0 {
		return nil
	}
	return errors.New(problems[0])
}

// Snapshot is what the tracker knows after one estimate. Times are in
// seconds from the start of the audio.
type Snapshot struct {
	// At is how much audio had been heard.
	At float64
	// BPM is the tempo the tracker has settled on, kept through breaks; 0
	// until estimates first agree.
	BPM float64
	// BeatAt is when the latest beat at or before At fell, on the grid at
	// BPM. It is 0 while BPM is 0 or the window heard no onsets, and only
	// to be relied on when Confident. It tends to be about 8 ms early, as an
	// attack shows in the onsets a little before the middle of the frame
	// they are timed at; like any other constant delay, the Set's offset_ms
	// absorbs it.
	BeatAt float64
	// Raw is this window's own estimate, 0 if it heard no onsets.
	Raw float64
	// Contrast is how clearly onsets line up on the grid (tempo.BeatContrast)
	// at BPM, or at Raw while there is no BPM: about 1 for no beat, 5–10 for
	// a steady one.
	Contrast float64
	// Confident is true when this window, and its last few seconds on
	// their own, have a clear beat at BPM.
	Confident bool
	// Level is the loudness of the last half second, as RMS (0 silent, about
	// 0.7 for a full-scale sine).
	Level float64
}

// Tracker turns audio into Snapshots. Feeding it the same audio in any
// number of Writes gives the same Snapshots.
type Tracker struct {
	cfg    Config
	onsets *tempo.OnsetDetector

	flux      []tempo.BandFlux // the last window of envelope steps
	fluxStart int              // index of flux[0] since the start

	heard     int // samples since the start
	estimates int // estimates made so far
	nextAt    int // sample count of the next estimate
	sumSq     float64
	sumSqN    int
	recent    []float64 // the latest clear estimates, oldest first
	settled   float64   // the adopted tempo, 0 until there is one

	// The grid as last placed: the step of its latest beat (counting from
	// the start), or -1 when there is none to carry on from.
	beatStep float64
	// challenges counts estimates in a row whose best grid is a jump away
	// from the one carried on.
	challenges int
	// doubts counts estimates in a row that weren't confident.
	doubts int
}

func New(cfg Config) (*Tracker, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &Tracker{
		cfg:      cfg,
		onsets:   tempo.NewOnsetDetector(),
		nextAt:   samplesIn(every),
		beatStep: -1,
	}, nil
}

func samplesIn(seconds float64) int { return int(math.Round(seconds * SampleRate)) }

// steps is how many envelope steps cover seconds of audio.
func steps(seconds float64) int { return int(seconds * tempo.EnvelopeRate) }

// Write takes mono samples at SampleRate and returns a Snapshot for every
// estimate they complete, if any.
func (t *Tracker) Write(samples []float32) []Snapshot {
	var out []Snapshot
	for len(samples) > 0 {
		n := min(len(samples), t.nextAt-t.heard)
		t.listen(samples[:n])
		samples = samples[n:]
		if t.heard == t.nextAt {
			out = append(out, t.estimate())
			t.estimates++
			// From the count, not by adding, so rounding never accumulates.
			t.nextAt = samplesIn(float64(t.estimates+1) * every)
		}
	}
	return out
}

func (t *Tracker) listen(samples []float32) {
	t.heard += len(samples)
	for _, s := range samples {
		t.sumSq += float64(s) * float64(s)
	}
	t.sumSqN += len(samples)
	t.flux = append(t.flux, t.onsets.Write(samples)...)
	if keep := steps(window); len(t.flux) > keep {
		drop := len(t.flux) - keep
		t.fluxStart += drop
		// Copy down instead of reslicing, so the backing array stays small.
		t.flux = t.flux[:copy(t.flux, t.flux[drop:])]
	}
}

func (t *Tracker) estimate() Snapshot {
	s := Snapshot{At: float64(t.heard) / SampleRate, BPM: t.settled}
	if t.sumSqN > 0 {
		s.Level = math.Sqrt(t.sumSq / float64(t.sumSqN))
	}
	t.sumSq, t.sumSqN = 0, 0

	if float64(len(t.flux)) < firstWindow*tempo.EnvelopeRate {
		return s
	}
	env := tempo.Envelope(t.flux)
	if env == nil {
		return s
	}

	s.Raw = t.tempoOf(env)
	recent := env[len(env)-min(len(env), steps(recentWindow)):]
	// Only estimates with a beat right now count towards the tempo: in a
	// breakdown the window still holds the beats before it, slightly off.
	clear := tempo.ClearBeat(env, s.Raw) && tempo.ClearBeat(recent, s.Raw)
	if clear {
		t.recent = append(t.recent, s.Raw)
		if len(t.recent) > agreeCount {
			t.recent = t.recent[1:]
		}
		if bpm, ok := agreed(t.recent); ok {
			t.settled = bpm
		}
	}
	s.BPM = t.settled
	if s.BPM > 0 {
		s.Contrast = tempo.BeatContrast(env, s.BPM)
		s.Confident = clear && math.Abs(s.Raw-s.BPM) <= agree
	} else {
		s.Contrast = tempo.BeatContrast(env, s.Raw)
	}
	t.placeBeat(&s, env)
	return s
}

// agreed is the median of recent once there are agreeCount of them, all
// within agree of it.
func agreed(recent []float64) (float64, bool) {
	if len(recent) < agreeCount {
		return 0, false
	}
	sorted := slices.Sorted(slices.Values(recent))
	median := (sorted[(len(sorted)-1)/2] + sorted[len(sorted)/2]) / 2
	for _, v := range recent {
		if math.Abs(v-median) > agree {
			return 0, false
		}
	}
	return math.Round(median/step) * step, true
}

// tempoOf is the tempo in the configured range that best explains env: the
// autocorrelation at one to four beats picks a tempo to within a step, and
// the beat grid's fit refines it nearby. Searching only the range is what
// folds half and double tempos into it.
func (t *Tracker) tempoOf(env []float64) float64 {
	maxLag := min(int(math.Ceil(4*60/t.cfg.MinBPM*tempo.EnvelopeRate))+2, len(env)-1)
	acf := make([]float64, maxLag+1)
	for lag := 1; lag <= maxLag; lag++ {
		var sum float64
		for i := 0; i+lag < len(env); i++ {
			sum += env[i] * env[i+lag]
		}
		acf[lag] = sum / float64(len(env)-lag)
	}
	at := func(lag float64) float64 { // linear interpolation
		i := int(lag)
		if i+1 > maxLag {
			return 0
		}
		f := lag - float64(i)
		return acf[i]*(1-f) + acf[i+1]*f
	}

	coarse, bestScore := t.cfg.MinBPM, -1.0
	for bpm := t.cfg.MinBPM; bpm <= t.cfg.MaxBPM+1e-9; bpm += step {
		period := 60 / bpm * tempo.EnvelopeRate
		var score float64
		for k := 1.0; k <= 4; k++ {
			score += at(k * period)
		}
		if score > bestScore {
			coarse, bestScore = bpm, score
		}
	}

	// The grid's fit tolerates a little timing error, so over a window of
	// a few seconds neighboring tempos fit equally well: take the middle of
	// the run of best fits, not its first (which would read low).
	var cands, fits []float64
	for d := -0.5; d <= 0.5+1e-9; d += step {
		if bpm := coarse + d; bpm >= t.cfg.MinBPM-1e-9 && bpm <= t.cfg.MaxBPM+1e-9 {
			cands = append(cands, bpm)
			fits = append(fits, tempo.BestPhaseScore(env, bpm))
		}
	}
	best := 0
	for i, f := range fits {
		if f > fits[best] {
			best = i
		}
	}
	lo, hi := best, best
	for lo > 0 && fits[lo-1] >= fits[best]*(1-tie) {
		lo--
	}
	for hi < len(fits)-1 && fits[hi+1] >= fits[best]*(1-tie) {
		hi++
	}
	return math.Round((cands[lo]+cands[hi])/2/step) * step
}

// placeBeat sets s.BeatAt from where the grid at s.BPM best fits the last
// phaseWindow of env, which covers t.flux:
//
//  1. The full envelope's best fit gives the timing.
//  2. The kick decides beat or off-beat: off-beat hats and bass can outweigh
//     the kick in the full envelope, so if the grid half a beat later has
//     clearly more kick, that's the beat.
//  3. The grid carries on. In a DJ set the beat never jumps half a beat while
//     it keeps going (incoming tracks are beatmatched), but with a
//     syncopated kick the off-beat grid often fits about as well, and the
//     best fit would flip whenever the pattern changes. So while the beat
//     carries on, a half-beat jump is never taken: the grid is only nudged.
//     Any other jump must win switchAfter estimates in a row (4 s), in case
//     a track was dropped in out of step. After freshAfter estimates without
//     confidence (a breakdown), the grid is placed afresh.
//
// A grid placed afresh on a fully syncopated kick can land half a beat off,
// and then stays there: steady, unlike a flip.
func (t *Tracker) placeBeat(s *Snapshot, env []float64) {
	if s.Confident {
		t.doubts = 0
	} else {
		t.doubts++
	}
	if s.BPM == 0 || env == nil || t.doubts >= freshAfter {
		t.beatStep, t.challenges = -1, 0
	}
	if s.BPM == 0 || env == nil {
		return
	}
	period := 60 / s.BPM * tempo.EnvelopeRate
	tail := min(len(env), steps(phaseWindow))
	offset := len(env) - tail
	start := float64(t.fluxStart + offset) // step of win[0]
	win := env[offset:]

	phase, _ := tempo.BestPhase(win, s.BPM)
	if kick := tempo.KickEnvelope(t.flux); kick != nil {
		k := kick[offset:]
		other := math.Mod(phase+period/2, period)
		if tempo.PhaseScore(k, period, other) > kickMargin*tempo.PhaseScore(k, period, phase) {
			phase = bestPhaseNear(win, period, other, near*period)
		}
	}

	if t.beatStep >= 0 {
		predicted := posMod(t.beatStep-start, period)
		d := wrap((phase - predicted) / period)
		halfBeat := math.Abs(math.Abs(d)-0.5) < near
		switch {
		case math.Abs(d) <= jump:
			t.challenges = 0
			phase = bestPhaseNear(win, period, predicted, near*period)
		case halfBeat:
			// The off-beat of the grid carried on: no evidence against it.
			t.challenges = 0
			phase = bestPhaseNear(win, period, predicted, near*period)
		case t.challenges+1 >= switchAfter:
			t.challenges = 0 // the new grid has won: take it
		default:
			t.challenges++
			phase = bestPhaseNear(win, period, predicted, near*period)
		}
	}

	last := float64(tail - 1)
	beats := math.Floor((last - phase) / period)
	t.beatStep = start + phase + beats*period
	s.BeatAt = tempo.StepTime(t.beatStep)
}

// bestPhaseNear nudges a carried-on grid: the phase within radius of
// center (all in envelope steps, on a grid of the given period) that
// collects the most onset strength, the middle of the run of ties like
// tempo.BestPhase. If the best is at the edge of the window, something
// further away is pulling, and following it step by step would walk the
// grid off the beat, so the grid stays at center.
func bestPhaseNear(env []float64, period, center, radius float64) float64 {
	var best, first, last float64
	inRun := false
	for d := -radius; d <= radius+1e-9; d += 0.5 {
		s := tempo.PhaseScore(env, period, posMod(center+d, period))
		switch {
		case s > best:
			best, first, last, inRun = s, d, d, true
		case s == best && inRun:
			last = d
		default:
			inRun = false
		}
	}
	if first <= -radius+0.5 || last >= radius-0.5 {
		return posMod(center, period)
	}
	return posMod(center+(first+last)/2, period)
}

// posMod is a mod b in [0, b).
func posMod(a, b float64) float64 { return a - b*math.Floor(a/b) }

// wrap brings x to [-0.5, 0.5), the short way round a cycle.
func wrap(x float64) float64 { return x - math.Floor(x+0.5) }
