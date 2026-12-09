package audioin

import (
	"math"
	"testing"
	"time"
)

// pace runs a pacer for seconds of wall time at 60 frames a second, with
// audio arriving in blocks of block seconds from an interface whose clock
// runs speed times as fast as the computer's. It returns the frame times.
func pace(seconds, block, speed float64) (times []float64, audioAt func(wall float64) float64) {
	var p Pacer
	start := time.Unix(0, 0)
	audioAt = func(wall float64) float64 { return math.Floor(wall*speed/block) * block }
	for f := 0; f <= int(seconds*60); f++ {
		wall := float64(f) / 60
		times = append(times, p.At(start.Add(time.Duration(wall*float64(time.Second))), audioAt(wall)))
	}
	return times, audioAt
}

func TestPacerFollowsTheAudio(t *testing.T) {
	// An interface 0.01% fast, 1024-sample blocks at 44.1 kHz: after a
	// minute the frames' time is with the audio, not the wall clock (6 ms
	// apart by then), within a block.
	times, audioAt := pace(60, 1024/44100.0, 1.0001)
	end := times[len(times)-1]
	if d := end - audioAt(60); math.Abs(d) > 1024/44100.0 {
		t.Errorf("after a minute the frames are %.1f ms from the audio", d*1000)
	}
	// Smooth: every frame moves on by about a frame, never back.
	for i := 1; i < len(times); i++ {
		d := times[i] - times[i-1]
		if d < (1.0/60)*(1-paceMax)-1e-9 || d > (1.0/60)*(1+paceMax)+1e-9 {
			t.Fatalf("frame %d moved %.2f ms", i, d*1000)
		}
	}
}

func TestPacerAfterAStall(t *testing.T) {
	var p Pacer
	t0 := time.Unix(0, 0)
	p.At(t0, 10)
	// The frames stalled for 3 s while audio kept arriving: jump, rather
	// than run fast for a minute.
	if got := p.At(t0.Add(3*time.Second), 13); got != 13 {
		t.Errorf("after a stall: %g, want 13", got)
	}
	// No audio for a while (an input lost, before the silence fills in):
	// keeps going, a little slower.
	got := p.At(t0.Add(3*time.Second+500*time.Millisecond), 13)
	if got <= 13 || got > 13.5 {
		t.Errorf("without new audio: %g", got)
	}
	// Time going backwards changes nothing.
	if again := p.At(t0, 13); again < got {
		t.Errorf("went back to %g from %g", again, got)
	}
}
