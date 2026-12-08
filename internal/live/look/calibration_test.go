//go:build integration

// The calibration test compares Apply with what ffmpeg makes of the same
// image through nltl-animate's grade filters. Run with: mise run
// test:integration

package look

import (
	"bytes"
	"fmt"
	"math"
	"os/exec"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
)

const calW, calH = 320, 240

// The comparison is in YUV, where the filters work: the test image is
// converted once (rounded to 8 bits), both ffmpeg and ApplyYUV filter that,
// and the results are compared plane by plane. Converting back to RGB is
// left out, as in a real clip the video player does it.

func testYUV() [][3]float64 {
	img := testImage(calW, calH)
	yuv := make([][3]float64, calW*calH)
	for i := range yuv {
		v := toYUV(img.RGBAAt(i%calW, i/calW))
		yuv[i] = [3]float64{math.Round(v[0]), math.Round(v[1]), math.Round(v[2])}
	}
	return yuv
}

// ffmpegYUV runs yuv (calW x calH, 4:4:4) through filter in ffmpeg.
func ffmpegYUV(t *testing.T, yuv [][3]float64, filter string) [][3]float64 {
	t.Helper()
	n := calW * calH
	in := make([]byte, 3*n)
	for i, v := range yuv {
		in[i], in[n+i], in[2*n+i] = byte(v[0]), byte(v[1]), byte(v[2])
	}
	cmd := exec.Command("ffmpeg", "-loglevel", "error",
		"-f", "rawvideo", "-pix_fmt", "yuv444p", "-s", fmt.Sprintf("%dx%d", calW, calH), "-i", "pipe:0",
		"-vf", filter, "-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "yuv444p", "pipe:1")
	cmd.Stdin = bytes.NewReader(in)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ffmpeg %s: %v", filter, err)
	}
	if len(out) != 3*n {
		t.Fatalf("ffmpeg gave %d bytes, want %d", len(out), 3*n)
	}
	res := make([][3]float64, n)
	for i := range res {
		res[i] = [3]float64{float64(out[i]), float64(out[n+i]), float64(out[2*n+i])}
	}
	return res
}

// compare is the mean absolute difference over Y, U and V, and the worst
// 8x8 block's mean difference in any plane, in 8-bit levels.
func compare(a, b [][3]float64) (mean, worstBlock float64) {
	var total float64
	for i := range a {
		for c := range 3 {
			total += math.Abs(a[i][c] - b[i][c])
		}
	}
	for by := 0; by < calH; by += 8 {
		for bx := 0; bx < calW; bx += 8 {
			for c := range 3 {
				var d float64
				for y := by; y < by+8; y++ {
					for x := bx; x < bx+8; x++ {
						d += a[y*calW+x][c] - b[y*calW+x][c]
					}
				}
				worstBlock = max(worstBlock, math.Abs(d/64))
			}
		}
	}
	return total / float64(3*len(a)), worstBlock
}

func TestIntegrationCalibrateGrades(t *testing.T) {
	src := testYUV()
	for _, name := range grade.Names() {
		g, _ := grade.Get(name)
		g.Grain = 0 // compared separately: it's random
		p := ForGrade(g, ReferenceHeight)
		mean, worst := compare(ApplyYUV(src, calW, calH, p, nil), ffmpegYUV(t, src, g.Filter("0")))
		t.Logf("%-7s mean difference %.2f levels, worst 8x8 block %.2f", name, mean, worst)
		if mean > 1 || worst > 3 {
			t.Errorf("%s differs from ffmpeg: mean %.2f, worst block %.2f levels", name, mean, worst)
		}
	}
}

// The pulse is checked against ffmpeg's brightness with a looser limit:
// ffmpeg quantizes it and its SIMD code is a few levels off (see the
// package comment).
func TestIntegrationCalibratePulse(t *testing.T) {
	src := testYUV()
	g, _ := grade.Get("muted")
	g.Grain = 0
	for _, pulse := range []float64{-0.2, -0.12, -0.05, 0.05, 0.12, 0.2} {
		p := ForGrade(g, ReferenceHeight)
		p.Brightness = pulse
		mean, worst := compare(ApplyYUV(src, calW, calH, p, nil), ffmpegYUV(t, src, g.Filter(fmt.Sprintf("%g", pulse))))
		t.Logf("pulse %+.2f: mean difference %.2f levels, worst 8x8 block %.2f", pulse, mean, worst)
		if mean > 2 || worst > 5 {
			t.Errorf("pulse %g differs from ffmpeg: mean %.2f, worst block %.2f levels", pulse, mean, worst)
		}
	}
}

func TestIntegrationCalibrateGrain(t *testing.T) {
	src := testYUV()
	g, _ := grade.Get("grit") // grain 80
	clean := g
	clean.Grain = 0
	// Spread of the difference grain makes to luma, on mid-tones only (it
	// clips at black and white).
	spread := func(a, b [][3]float64) float64 {
		var sq, sum float64
		n := 0
		for i := range a {
			if b[i][0] < 60 || b[i][0] > 195 {
				continue
			}
			d := a[i][0] - b[i][0]
			sum += d
			sq += d * d
			n++
		}
		m := sum / float64(n)
		return math.Sqrt(sq/float64(n) - m*m)
	}
	ff := spread(ffmpegYUV(t, src, g.Filter("0")), ffmpegYUV(t, src, clean.Filter("0")))
	p := ForGrade(g, ReferenceHeight)
	cleanP := p
	cleanP.Grain = 0
	ours := spread(ApplyYUV(src, calW, calH, p, newRand()), ApplyYUV(src, calW, calH, cleanP, nil))
	t.Logf("grain spread on luma: ffmpeg %.1f, ApplyYUV %.1f levels", ff, ours)
	if math.Abs(ours-ff)/ff > 0.1 {
		t.Errorf("grain spread %.1f, ffmpeg's %.1f", ours, ff)
	}
}
