// Package follow keeps a beat clock with incoming audio: the beat tracker
// hears the audio up to a moment, and the clock is advanced to it. Both
// `nltl-live track` (a file, as fast as it decodes) and playback (in step
// with the speakers) run on it.
package follow

import (
	"math"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
)

// Follower holds the tracker, the clock and the audio that has arrived but
// not yet been heard. It is not safe for concurrent use: whoever receives
// the audio hands it over with Feed on the goroutine that calls At.
type Follower struct {
	tracker *beat.Tracker
	clock   *clock.Clock
	pending []float32
	heard   int // samples given to the tracker
	last    beat.Snapshot
}

func New(bc beat.Config, cc clock.Config) (*Follower, error) {
	tr, err := beat.New(bc)
	if err != nil {
		return nil, err
	}
	clk, err := clock.New(cc)
	if err != nil {
		return nil, err
	}
	return &Follower{tracker: tr, clock: clk}, nil
}

// Feed adds mono audio at beat.SampleRate, following what came before.
func (f *Follower) Feed(samples []float32) {
	f.pending = append(f.pending, samples...)
}

// samplesAt is how many samples cover the audio up to t seconds.
func samplesAt(t float64) int { return int(math.Ceil(t*beat.SampleRate - 1e-9)) }

// Missing is how many samples of the audio up to t haven't arrived yet: 0
// when At(t) would hear all of it.
func (f *Follower) Missing(t float64) int {
	return max(0, samplesAt(t)-f.heard-len(f.pending))
}

// At lets the tracker hear the audio up to t seconds (as much of it as has
// arrived) and advances the clock to t. t must not go backwards.
func (f *Follower) At(t float64) clock.State {
	n := min(max(0, samplesAt(t)-f.heard), len(f.pending))
	for _, s := range f.tracker.Write(f.pending[:n]) {
		f.clock.Observe(s)
		f.last = s
	}
	f.heard += n
	// Keep the rest at the front, so pending stays short.
	f.pending = f.pending[:copy(f.pending, f.pending[n:])]
	return f.clock.Advance(t)
}

// Clock is the clock being advanced, for its manual adjustments (Double,
// Tap, ...). They take effect from the next At.
func (f *Follower) Clock() *clock.Clock { return f.clock }

// Snapshot is the tracker's latest.
func (f *Follower) Snapshot() beat.Snapshot { return f.last }
