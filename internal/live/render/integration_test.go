//go:build integration

package render

import (
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/video"
)

// kicks writes seconds of a kick drum at bpm to a WAV file.
func kicks(t *testing.T, bpm, seconds float64) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kicks.wav")
	beat := 60 / bpm
	expr := "0.9*sin(2*PI*(50*mod(t\\," + ftoa(beat) + ")+40*(1-exp(-mod(t\\," + ftoa(beat) + ")*30))))*exp(-mod(t\\," + ftoa(beat) + ")*12)"
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi",
		"-i", "aevalsrc="+expr+":s=44100:d="+ftoa(seconds), path).CombinedOutput(); err != nil {
		t.Fatalf("making kicks: %v\n%s", err, out)
	}
	return path
}

func ftoa(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func TestIntegrationFollowing(t *testing.T) {
	s, _ := benchSet(set.Single)
	fl, err := Follow(kicks(t, 132, 30), s)
	if err != nil {
		t.Fatal(err)
	}
	var st clock.State
	for i := range 40 * video.FPS { // on past the end of the recording
		st = fl.At(float64(i) / video.FPS)
		if i == 25*video.FPS {
			if st.Mode != clock.Locked || math.Abs(st.Rate*60-132) > 1 {
				t.Errorf("after 25 s of kicks at 132 BPM: %v at %.1f BPM", st.Mode, st.Rate*60)
			}
		}
	}
	if st.Beat <= 0 {
		t.Errorf("the clock went nowhere: %+v", st)
	}
	if err := fl.Close(); err != nil {
		t.Errorf("close: %v", err)
	}

	// Stopping early is no error.
	fl, err = Follow(kicks(t, 132, 30), s)
	if err != nil {
		t.Fatal(err)
	}
	fl.At(1)
	if err := fl.Close(); err != nil {
		t.Errorf("close early: %v", err)
	}
	fl, err = Follow(filepath.Join(t.TempDir(), "none.wav"), s)
	if err != nil {
		t.Fatal(err) // the decoding fails later, and says so at Close
	}
	fl.At(1)
	if err := fl.Close(); err == nil {
		t.Error("a missing recording should fail")
	}
}
