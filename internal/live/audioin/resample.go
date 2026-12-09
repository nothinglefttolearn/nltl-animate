package audioin

import "math"

// filterTaps is the length of the low-pass filter in front of the
// resampling: long enough to stop well short of the new rate's Nyquist
// frequency, short enough to add well under a millisecond of delay.
const filterTaps = 63

// Resampler turns interleaved audio at one rate into mono at a lower one:
// the channels averaged, low-passed below the new Nyquist frequency (so
// hats and cymbals don't fold down into the kick's range), then
// interpolated. Writing the same audio in blocks of any size gives the same
// output.
type Resampler struct {
	channels int
	step     float64 // input samples per output sample
	taps     []float64
	hist     []float64 // the last len(taps) mono samples, a ring
	at       int       // where the next one goes in hist
	n        int       // filtered samples so far
	prev     float64   // the filtered samples n-2 and n-1
	cur      float64
	pos      float64 // the next output's position, in input samples
}

// NewResampler resamples channels-channel audio at inRate to mono at
// outRate (which must not be higher).
func NewResampler(inRate, outRate float64, channels int) *Resampler {
	r := &Resampler{
		channels: max(1, channels),
		step:     inRate / outRate,
		taps:     lowPass(filterTaps, 0.45*outRate/inRate),
		hist:     make([]float64, filterTaps),
	}
	return r
}

// lowPass is a windowed-sinc (Blackman) low-pass filter of n taps with its
// cutoff at fc, as a fraction of the sample rate, and unity gain at 0 Hz.
func lowPass(n int, fc float64) []float64 {
	taps := make([]float64, n)
	mid := float64(n-1) / 2
	var sum float64
	for i := range taps {
		x := float64(i) - mid
		s := 2 * fc
		if x != 0 {
			s = math.Sin(2*math.Pi*fc*x) / (math.Pi * x)
		}
		w := 0.42 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n-1)) + 0.08*math.Cos(4*math.Pi*float64(i)/float64(n-1))
		taps[i] = s * w
		sum += taps[i]
	}
	for i := range taps {
		taps[i] /= sum
	}
	return taps
}

// Write takes interleaved frames and appends the mono output to out.
func (r *Resampler) Write(interleaved []float32, out []float32) []float32 {
	ch := r.channels
	for i := 0; i+ch <= len(interleaved); i += ch {
		var m float64
		for c := range ch {
			m += float64(interleaved[i+c])
		}
		r.hist[r.at] = m / float64(ch)
		r.at = (r.at + 1) % len(r.hist)
		var y float64
		for k, t := range r.taps {
			y += t * r.hist[(r.at-1-k+2*len(r.hist))%len(r.hist)]
		}
		r.prev, r.cur = r.cur, y
		r.n++
		// Outputs between filtered samples n-2 and n-1.
		for r.n >= 2 && r.pos <= float64(r.n-1) {
			f := r.pos - float64(r.n-2)
			out = append(out, float32(r.prev+(r.cur-r.prev)*f))
			r.pos += r.step
		}
	}
	return out
}
