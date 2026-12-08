package follow

import (
	"math"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
)

func kicks(bpm, seconds float64) []float32 {
	n := int(seconds * beat.SampleRate)
	out := make([]float32, n)
	for at := 0.1; at < seconds; at += 60 / bpm {
		start := int(at * beat.SampleRate)
		for i := 0; i < beat.SampleRate*3/10 && start+i < n; i++ {
			t := float64(i) / beat.SampleRate
			out[start+i] += float32(0.9 * math.Sin(2*math.Pi*(50*t+60*(1-math.Exp(-t*30))/30)) * math.Exp(-t*12))
		}
	}
	return out
}

var techno = beat.Config{MinBPM: 125, MaxBPM: 145}

func TestFollowsAndLocks(t *testing.T) {
	f, err := New(techno, clock.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	f.Feed(kicks(132, 20))
	var s clock.State
	for frame := 0; frame <= 20*60; frame++ {
		s = f.At(float64(frame) / 60)
	}
	if s.Mode != clock.Locked || math.Abs(s.Rate*60-132) > 0.5 {
		t.Errorf("after 20 s: %v at %.1f BPM", s.Mode, s.Rate*60)
	}
	if snap := f.Snapshot(); math.Abs(snap.BPM-132) > 0.5 || !snap.Confident {
		t.Errorf("snapshot %+v", snap)
	}
}

// Audio that arrives late is heard when it arrives; the clock keeps time
// meanwhile.
func TestAudioArrivingInPieces(t *testing.T) {
	audio := kicks(130, 12)
	whole, _ := New(techno, clock.DefaultConfig())
	whole.Feed(audio)
	pieces, _ := New(techno, clock.DefaultConfig())
	fed := 0
	for frame := 0; frame <= 12*60; frame++ {
		at := float64(frame) / 60
		if pieces.Missing(at) > 0 {
			// Arrives in blocks of 4096, just in time.
			for pieces.Missing(at) > 0 && fed < len(audio) {
				end := min(fed+4096, len(audio))
				pieces.Feed(audio[fed:end])
				fed = end
			}
		}
		a, b := whole.At(at), pieces.At(at)
		if a != b {
			t.Fatalf("at %.3fs: %+v vs %+v", at, a, b)
		}
	}
	if pieces.Missing(12) != 0 || len(pieces.pending) > 4096 {
		t.Errorf("missing %d, %d pending", pieces.Missing(12), len(pieces.pending))
	}
	// Nothing arrived for this moment yet: the clock still moves.
	starved, _ := New(techno, clock.DefaultConfig())
	if starved.Missing(1) != beat.SampleRate || starved.At(1).Beat <= 0 {
		t.Error("with no audio the clock should still run")
	}
}
