package audioin

import (
	"math"
	"testing"
)

// sine is n stereo frames of a sine at freq Hz, the same on both channels.
func sine(freq, rate float64, n int) []float32 {
	out := make([]float32, 2*n)
	for i := range n {
		v := float32(0.5 * math.Sin(2*math.Pi*freq*float64(i)/rate))
		out[2*i], out[2*i+1] = v, v
	}
	return out
}

func rms(x []float32) float64 {
	var s float64
	for _, v := range x {
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(len(x)))
}

func TestResamplerRateAndBands(t *testing.T) {
	for _, in := range []float64{44100, 48000, 96000} {
		r := NewResampler(in, 11025, 2)
		out := r.Write(sine(100, in, int(in)), nil) // one second
		if n := len(out); math.Abs(float64(n)-11025) > 1 {
			t.Errorf("%g Hz: %d samples for a second", in, n)
		}
		// A kick's 100 Hz passes untouched (0.5/√2 RMS)...
		if g := rms(out[200:]); math.Abs(g-0.5/math.Sqrt2) > 0.01 {
			t.Errorf("%g Hz: 100 Hz came out at %.3f RMS", in, g)
		}
		// ...and 9 kHz, above the new Nyquist frequency, is gone rather than
		// folded down to 2 kHz.
		high := NewResampler(in, 11025, 2).Write(sine(9000, in, int(in)), nil)
		if g := rms(high[200:]); g > 0.01 {
			t.Errorf("%g Hz: 9 kHz leaked through at %.3f RMS", in, g)
		}
	}
}

func TestResamplerBlocksDontMatter(t *testing.T) {
	in := sine(440, 48000, 48000)
	whole := NewResampler(48000, 11025, 2).Write(in, nil)
	r := NewResampler(48000, 11025, 2)
	var pieces []float32
	for i, size := 0, 1; i < len(in); i, size = i+2*size, size%997+1 {
		end := min(len(in), i+2*size)
		pieces = r.Write(in[i:end], pieces)
	}
	if len(pieces) != len(whole) {
		t.Fatalf("%d samples in pieces, %d whole", len(pieces), len(whole))
	}
	for i := range whole {
		if pieces[i] != whole[i] {
			t.Fatalf("sample %d: %g in pieces, %g whole", i, pieces[i], whole[i])
		}
	}
}

func TestResamplerMixesToMono(t *testing.T) {
	// Left only: half the level in mono. A mono input passes as it is.
	in := sine(100, 44100, 44100)
	for i := 1; i < len(in); i += 2 {
		in[i] = 0
	}
	if g := rms(NewResampler(44100, 11025, 2).Write(in, nil)[200:]); math.Abs(g-0.25/math.Sqrt2) > 0.01 {
		t.Errorf("left only: %.3f RMS", g)
	}
	mono := make([]float32, 44100)
	for i := range mono {
		mono[i] = float32(0.5 * math.Sin(2*math.Pi*100*float64(i)/44100))
	}
	if g := rms(NewResampler(44100, 11025, 1).Write(mono, nil)[200:]); math.Abs(g-0.5/math.Sqrt2) > 0.01 {
		t.Errorf("mono: %.3f RMS", g)
	}
}
