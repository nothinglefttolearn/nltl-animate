package audioin

import "time"

const (
	// paceGain is how much of the gap between the frames' time and the
	// audio's is made up per second, and paceMax the most the frames'
	// time runs fast or slow to do it (as a fraction).
	paceGain = 0.5
	paceMax  = 0.05
	// paceJump is how far behind the audio the frames' time may fall (a
	// long stall) before it jumps to it instead of catching up.
	paceJump = 1.0
)

// Pacer is the frames' time for live audio: seconds of audio, running
// smoothly at the speed of the wall clock but kept with the audio as it
// arrives. Audio comes in blocks, and an audio interface's clock runs a
// little fast or slow against the computer's (enough to drift almost a beat
// over a gig), so neither alone will do: the wall clock is smooth, the
// audio is right, and the pacer bends one gently toward the other.
type Pacer struct {
	t       float64
	last    time.Time
	started bool
}

// At is the frames' time at wall-clock time now, given that audio seconds
// of audio have arrived. It never goes backwards.
func (p *Pacer) At(now time.Time, audio float64) float64 {
	if !p.started {
		p.started, p.t, p.last = true, audio, now
		return p.t
	}
	dt := max(0, now.Sub(p.last).Seconds())
	p.last = now
	gap := audio - p.t
	if gap > paceJump {
		p.t = audio // a long stall: catching up would take minutes
		return p.t
	}
	p.t += dt * (1 + max(-paceMax, min(paceMax, paceGain*gap)))
	return p.t
}
