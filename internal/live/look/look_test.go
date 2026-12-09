package look

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
)

// testImage has a gray ramp, a hue sweep, saturated patches, and pure
// black and white, so clipping and chroma both get exercised.
func testImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			fx, fy := float64(x)/float64(w), float64(y)/float64(h)
			var c color.RGBA
			switch {
			case fy < 0.25: // gray ramp
				v := uint8(fx * 255)
				c = color.RGBA{v, v, v, 255}
			case fy < 0.5: // hue sweep
				r := 0.5 + 0.5*math.Cos(2*math.Pi*fx)
				g := 0.5 + 0.5*math.Cos(2*math.Pi*(fx-1.0/3))
				b := 0.5 + 0.5*math.Cos(2*math.Pi*(fx-2.0/3))
				c = color.RGBA{uint8(r * 255), uint8(g * 255), uint8(b * 255), 255}
			case fy < 0.75: // patches
				patches := []color.RGBA{{230, 40, 40, 255}, {40, 200, 60, 255}, {30, 60, 220, 255}, {223, 164, 227, 255}, {135, 155, 135, 255}, {250, 240, 200, 255}}
				c = patches[int(fx*float64(len(patches)))]
			default: // black, then white
				if fx < 0.5 {
					c = color.RGBA{0, 0, 0, 255}
				} else {
					c = color.RGBA{255, 255, 255, 255}
				}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func TestForGrade(t *testing.T) {
	dream, _ := grade.Get("dream") // contrast -10, saturation +10, softness 40, vignette 40, grain 10
	p := ForGrade(dream, 1080)
	if p.Contrast != 0.9 || p.Saturation != 1.1 || p.Grain != 10 || p.Brightness != 0 {
		t.Errorf("dream = %+v", p)
	}
	if want := 0.4 * math.Pi / 2; math.Abs(p.Vignette-want) > 1e-12 {
		t.Errorf("vignette angle %g, want %g", p.Vignette, want)
	}
	// Softness 40 is sigma 4 at 1080; at 2160 the blur is twice as wide.
	nu1080, _ := BlurKernel(4)
	nu2160, _ := BlurKernel(8)
	if p.BlurNu != nu1080 || ForGrade(dream, 2160).BlurNu != nu2160 {
		t.Errorf("blur at 1080 %g (want %g), at 2160 %g (want %g)", p.BlurNu, nu1080, ForGrade(dream, 2160).BlurNu, nu2160)
	}
	if clean, _ := grade.Get("clean"); ForGrade(clean, 1080).BlurNu == 0 {
		t.Error("clean has a little softness")
	}
}

func TestBlurKernel(t *testing.T) {
	if nu, r := BlurKernel(0); nu != 0 || r != 0 {
		t.Errorf("no blur: %g, %d", nu, r)
	}
	// Softness 100 (sigma 10 at 1080) must fit in MaxBlurRadius.
	if _, r := BlurKernel(10); r >= MaxBlurRadius {
		t.Errorf("sigma 10 needs %d taps, more than %d", r, MaxBlurRadius)
	}
	// The kernel's variance is sigma squared, as gblur's.
	for _, sigma := range []float64{0.6, 2, 4, 10} {
		nu, r := BlurKernel(sigma)
		p := Params{BlurNu: nu, BlurRadius: r}
		var sum, variance float64
		for k := -r; k <= r; k++ {
			sum += p.BlurWeight(k)
			variance += p.BlurWeight(k) * float64(k*k)
		}
		if math.Abs(sum-1) > 1e-9 || math.Abs(math.Sqrt(variance)-sigma)/sigma > 0.05 {
			t.Errorf("sigma %g: weights sum %g, spread %g", sigma, sum, math.Sqrt(variance))
		}
	}
}

func TestVignetteFactor(t *testing.T) {
	p := Params{Vignette: math.Pi / 4}
	if f := p.VignetteFactor(960, 540, 1920, 1080); f != 1 {
		t.Errorf("center %g", f)
	}
	corner := math.Pow(math.Cos(math.Pi/4), 4)
	if f := p.VignetteFactor(0, 0, 1920, 1080); math.Abs(f-corner) > 0.01 {
		t.Errorf("corner %g, want about %g", f, corner)
	}
	if (Params{}).VignetteFactor(0, 0, 1920, 1080) != 1 {
		t.Error("no vignette should be 1 everywhere")
	}
}

func TestUntouchedLookLeavesTheImage(t *testing.T) {
	src := testImage(64, 64)
	out := Apply(src, Params{Contrast: 1, Saturation: 1}, nil)
	for i := range src.Pix {
		// YUV and back, plus the vignette's half-level dither, can move a
		// channel by a level or two; the clipped extremes stay put.
		if d := math.Abs(float64(src.Pix[i]) - float64(out.Pix[i])); d > 2 {
			t.Fatalf("byte %d: %d became %d", i, src.Pix[i], out.Pix[i])
		}
	}
}

func TestNoSaturationIsOneChroma(t *testing.T) {
	src := testImage(64, 64)
	yuv := make([][3]float64, 64*64)
	for i := range yuv {
		yuv[i] = toYUV(src.RGBAAt(i%64, i/64))
	}
	// Saturation 0 leaves one chroma everywhere: ffmpeg's 126.5 (eq centers
	// on 127 and rounds down), a hair off neutral 128, so mono has the same
	// faint green cast in both tools.
	for i, v := range ApplyYUV(yuv, 64, 64, Params{Contrast: 1, Saturation: 0}, nil) {
		if v[1] != 126.5 || v[2] != 126.5 {
			t.Fatalf("pixel %d: chroma %g, %g", i, v[1], v[2])
		}
	}
}

func TestGrainSpread(t *testing.T) {
	src := testImage(64, 64)
	p := Params{Contrast: 1, Saturation: 1, Grain: 40}
	clean := Apply(src, p, nil)
	grainy := Apply(src, p, rand.New(rand.NewPCG(1, 2))) //nolint:gosec // test noise
	// On mid-gray areas the grain is uniform noise of width 40 on luma,
	// about 40/sqrt(12) = 11.5 levels standard deviation, times 1.164 in RGB
	// plus chroma's share.
	var sum, sq float64
	n := 0
	for y := 0; y < 16; y++ {
		for x := 20; x < 44; x++ {
			d := float64(grainy.RGBAAt(x, y).G) - float64(clean.RGBAAt(x, y).G)
			sum += d
			sq += d * d
			n++
		}
	}
	mean := sum / float64(n)
	std := math.Sqrt(sq/float64(n) - mean*mean)
	if std < 10 || std > 22 || math.Abs(mean) > 2 {
		t.Errorf("grain on gray: mean %.1f, spread %.1f levels", mean, std)
	}
}

func TestBlurThenGradeIsApply(t *testing.T) {
	src := testImage(64, 48)
	dream, _ := grade.Get("dream")
	p := ForGrade(dream, 200) // a strong blur on this small image
	whole := Apply(src, p, nil)
	split := Grade(Blur(src, p), p, nil)
	for i := range whole.Pix {
		// Blur rounds to 8 bits before the grade; a level or so apart.
		if d := math.Abs(float64(whole.Pix[i]) - float64(split.Pix[i])); d > 2 {
			t.Fatalf("byte %d: %d vs %d", i, whole.Pix[i], split.Pix[i])
		}
	}
	if Blur(src, Params{}).RGBAAt(10, 10) != src.RGBAAt(10, 10) {
		t.Error("no blur should leave the image")
	}
}

// Blur and Grade are Apply's arithmetic, done row by row: the same bytes,
// grain included, from any part of an image.
func TestBlurAndGradeAreApplyExactly(t *testing.T) {
	big := testImage(90, 70)
	src := big.SubImage(image.Rect(13, 7, 77, 55)).(*image.RGBA)
	for _, name := range []string{"dream", "muted", "grit", "tunnel"} {
		g, _ := grade.Get(name)
		p := ForGrade(g, 400)

		// The blur as Apply does it, rounded to 8 bits.
		b := src.Bounds()
		w, h := b.Dx(), b.Dy()
		px := make([][3]float64, w*h)
		for y := range h {
			for x := range w {
				c := src.RGBAAt(b.Min.X+x, b.Min.Y+y)
				px[y*w+x] = [3]float64{float64(c.R), float64(c.G), float64(c.B)}
			}
		}
		px = blur(px, w, h, p)
		blurred := Blur(src, p)
		for i, v := range px {
			got := blurred.RGBAAt(i%w, i/w)
			want := color.RGBA{uint8(math.Round(clip(v[0]))), uint8(math.Round(clip(v[1]))), uint8(math.Round(clip(v[2]))), 255}
			if got != want {
				t.Fatalf("%s: blur at %d: %v, want %v", name, i, got, want)
			}
		}

		noBlur := p
		noBlur.BlurNu, noBlur.BlurRadius = 0, 0
		want := Apply(src, noBlur, rand.New(rand.NewPCG(3, 4))) //nolint:gosec // grain, not security
		got := Grade(src, p, rand.New(rand.NewPCG(3, 4)))       //nolint:gosec // grain, not security
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("%s: Grade differs from Apply without the blur", name)
		}
	}
}
