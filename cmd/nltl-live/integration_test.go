//go:build integration

// Integration tests use the ffmpeg on PATH.
// Run with: mise run test:integration

package main

import (
	"bytes"
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestIntegrationTrackARecording(t *testing.T) {
	wav := filepath.Join(t.TempDir(), "kicks.wav")
	// A decaying 55 Hz thump on every beat at 131 BPM, for 25 s.
	gen := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi",
		"-i", "aevalsrc=0.8*sin(2*PI*55*t)*exp(-18*mod(t\\,60/131)):d=25:s=44100", wav)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Fatalf("making the recording: %v\n%s", err, out)
	}
	var out bytes.Buffer
	cmd := newRootCmd()
	cmd.SetArgs([]string{"track", "--every", "5", wav})
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Listened to 0:25.0") {
		t.Errorf("wrong length:\n%s", out.String())
	}
	if lo, hi := lockedTempos(t, out.String()); math.Abs(lo-131) > 0.3 || math.Abs(hi-131) > 0.3 {
		t.Errorf("tempo while locked %g–%g, want 131 ±0.3:\n%s", lo, hi, out.String())
	}
}
