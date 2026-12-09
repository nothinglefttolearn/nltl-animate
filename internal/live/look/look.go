// Package look is a grade (and the motion's pulse) as numbers for
// nltl-live's shaders, plus Apply, a CPU version of the same arithmetic.
//
// The look is defined by what nltl-animate's ffmpeg filters do
// (grade.Filter): an exponential blur (gblur with steps=1), then eq's
// brightness, contrast and saturation, a vignette, and uniform grain, all
// on 8-bit BT.601 limited-range YUV. Params and Apply reproduce those
// formulas in continuous arithmetic, with ffmpeg's rounding folded in as
// its average (half a level where it rounds down), and a calibration test
// compares Apply with ffmpeg's output for every built-in grade. The shaders
// port Apply, so they look the same as a rendered clip.
//
// One thing is deliberately not copied: ffmpeg's eq quantizes brightness
// to 1% steps and its SIMD code adds a few levels of error that vary with
// the value (+0.12 brightens by 27 levels, +0.20 by 50). In a clip the
// pulse moves every frame, so that is noise; Apply uses the intended 255
// levels per unit of brightness.
package look

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"

	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
)

// ReferenceHeight is the frame height grade dials are defined at: softness
// is a blur in pixels of a 1080-pixel frame.
const ReferenceHeight = 1080

// MaxBlurRadius is the most taps each side of a pixel the blur samples,
// enough for the heaviest softness at 1080 pixels (shaders loop to it).
const MaxBlurRadius = 64

// Params is everything the grade passes need, in the units of ffmpeg's
// filters.
type Params struct {
	// BlurNu is how much each pixel's weight falls per pixel of distance in
	// the blur (0: no blur). The kernel is two-sided exponential,
	// proportional to BlurNu^|x|, horizontally then vertically.
	BlurNu float64
	// BlurRadius is how many taps each side are worth sampling: beyond it
	// the weights are negligible. At most MaxBlurRadius.
	BlurRadius int
	// Brightness is added to luma, as a fraction of full scale (-1 to 1):
	// the motion's pulse.
	Brightness float64
	// Contrast scales luma around the middle (1: unchanged).
	Contrast float64
	// Saturation scales chroma around neutral (1: unchanged, 0: gray).
	Saturation float64
	// Vignette is the falloff angle in radians (0: none): at distance d
	// from the center, as a fraction of the half diagonal, luma is scaled by
	// cos(Vignette*d)^4 and chroma moves toward neutral as much.
	Vignette float64
	// Grain is the width of the uniform noise added to each of Y, U and V,
	// in 8-bit levels: values in [-Grain/2, Grain/2).
	Grain float64
}

// ForGrade is g's look at a frame height pixels tall, with no pulse. The
// dials are rounded as grade.Filter writes them, so both tools start from
// the same numbers.
func ForGrade(g grade.Grade, height int) Params {
	sigma := math.Round(g.Softness/10*10) / 10 * float64(height) / ReferenceHeight
	nu, radius := BlurKernel(sigma)
	return Params{
		BlurNu:     nu,
		BlurRadius: radius,
		Contrast:   round2(1 + g.Contrast/100),
		Saturation: round2(1 + g.Saturation/100),
		Vignette:   g.Vignette / 100 * math.Pi / 2,
		Grain:      math.Round(g.Grain),
	}
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// BlurKernel is gblur's decay for sigma with one step, and the radius
// beyond which the weights fall below 1/500 of the center's.
func BlurKernel(sigma float64) (nu float64, radius int) {
	if sigma <= 0 {
		return 0, 0
	}
	lambda := sigma * sigma / 2
	nu = (1 + 2*lambda - math.Sqrt(1+4*lambda)) / (2 * lambda)
	if nu <= 0 || math.IsNaN(nu) {
		return 0, 0
	}
	radius = int(math.Ceil(math.Log(1.0/500) / math.Log(nu)))
	return nu, min(radius, MaxBlurRadius)
}

// BlurWeight is the weight of the tap k pixels away, normalized so the
// weights from -radius to radius sum to 1.
func (p Params) BlurWeight(k int) float64 {
	if p.BlurNu == 0 {
		if k == 0 {
			return 1
		}
		return 0
	}
	var sum float64
	for i := -p.BlurRadius; i <= p.BlurRadius; i++ {
		sum += math.Pow(p.BlurNu, math.Abs(float64(i)))
	}
	return math.Pow(p.BlurNu, math.Abs(float64(k))) / sum
}

// VignetteFactor is how much the vignette scales luma at pixel (x, y) of a
// w x h frame (pixel centers at integer coordinates, as ffmpeg counts).
func (p Params) VignetteFactor(x, y, w, h float64) float64 {
	if p.Vignette == 0 {
		return 1
	}
	dmax := math.Hypot(w/2, h/2)
	d := math.Hypot(x-math.Floor(w/2), y-math.Floor(h/2)) / dmax
	if d > 1 {
		return 0
	}
	c := math.Cos(p.Vignette * d)
	return c * c * c * c
}

// Apply is the look applied to src on the CPU: the reference the shaders
// port. rng, if not nil, draws the grain; with nil the grain is left out
// (for comparing the rest exactly).
func Apply(src *image.RGBA, p Params, rng *rand.Rand) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	yuv := make([][3]float64, w*h)
	for y := range h {
		for x := range w {
			yuv[y*w+x] = toYUV(src.RGBAAt(b.Min.X+x, b.Min.Y+y))
		}
	}
	yuv = ApplyYUV(yuv, w, h, p, rng)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for i, v := range yuv {
		dst.SetRGBA(i%w, i/w, toRGB(v))
	}
	return dst
}

// Blur is the look's blur alone, the renderer's first pass (anything drawn
// after it, like the text, stays sharp). The blur is linear, so blurring
// RGB is blurring YUV. src is taken as opaque. It is the blur in Apply,
// done with less memory: one pass across into a buffer, then one down
// straight into the result.
func Blur(src *image.RGBA, p Params) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if p.BlurNu == 0 {
		for y := range h {
			row := src.Pix[src.PixOffset(b.Min.X, b.Min.Y+y):][:4*w]
			out := dst.Pix[y*dst.Stride:][:4*w]
			copy(out, row)
			for i := 3; i < len(out); i += 4 {
				out[i] = 255
			}
		}
		return dst
	}
	r := p.BlurRadius
	weights := make([]float64, 2*r+1)
	for k := -r; k <= r; k++ {
		weights[k+r] = p.BlurWeight(k)
	}
	across := make([]float64, 3*w*h)
	for y := range h {
		row := src.Pix[src.PixOffset(b.Min.X, b.Min.Y+y):][:4*w]
		for x := range w {
			var acc [3]float64
			for k := -r; k <= r; k++ {
				// Past the edge, the edge pixel repeats.
				o := 4 * min(max(x+k, 0), w-1)
				wt := weights[k+r]
				acc[0] += wt * float64(row[o])
				acc[1] += wt * float64(row[o+1])
				acc[2] += wt * float64(row[o+2])
			}
			copy(across[3*(y*w+x):], acc[:])
		}
	}
	to8 := func(v float64) uint8 { return uint8(math.Round(clip(v))) }
	for y := range h {
		out := dst.Pix[y*dst.Stride:][:4*w]
		for x := range w {
			var acc [3]float64
			for k := -r; k <= r; k++ {
				s := across[3*(min(max(y+k, 0), h-1)*w+x):][:3]
				wt := weights[k+r]
				acc[0] += wt * s[0]
				acc[1] += wt * s[1]
				acc[2] += wt * s[2]
			}
			out[4*x], out[4*x+1], out[4*x+2], out[4*x+3] = to8(acc[0]), to8(acc[1]), to8(acc[2]), 255
		}
	}
	return dst
}

// Grade is the rest of the look after the blur: the renderer's second
// pass. Apply is Grade of Blur. It is Apply without the blur, pixel by
// pixel, with the grain drawn in the same order.
func Grade(src *image.RGBA, p Params, rng *rand.Rand) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	fw, fh := float64(w), float64(h)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		row := src.Pix[src.PixOffset(b.Min.X, b.Min.Y+y):][:4*w]
		out := dst.Pix[y*dst.Stride:][:4*w]
		for x := range w {
			c := color.RGBA{R: row[4*x], G: row[4*x+1], B: row[4*x+2], A: row[4*x+3]}
			v := toRGB(p.pixel(toYUV(c), float64(x), float64(y), fw, fh, rng))
			out[4*x], out[4*x+1], out[4*x+2], out[4*x+3] = v.R, v.G, v.B, v.A
		}
	}
	return dst
}

// ApplyYUV is Apply on a w x h frame of 8-bit-scale YUV, row by row: the
// filters alone, without converting from and to RGB.
func ApplyYUV(yuv [][3]float64, w, h int, p Params, rng *rand.Rand) [][3]float64 {
	yuv = blur(yuv, w, h, p)
	out := make([][3]float64, len(yuv))
	for y := range h {
		for x := range w {
			out[y*w+x] = p.pixel(yuv[y*w+x], float64(x), float64(y), float64(w), float64(h), rng)
		}
	}
	return out
}

// pixel is the look after the blur for one pixel of YUV at (x, y) in a
// w x h frame, drawing its grain from rng: pixels must come row by row.
func (p Params) pixel(v [3]float64, x, y, w, h float64, rng *rand.Rand) [3]float64 {
	v = p.adjust(v)
	if p.Vignette != 0 {
		// ffmpeg adds a dither in [0, 1) and rounds down: on average, no
		// change.
		f := p.VignetteFactor(x, y, w, h)
		v = [3]float64{
			clip(f * v[0]),
			clip(f*(v[1]-127) + 127),
			clip(f*(v[2]-127) + 127),
		}
	}
	if rng != nil && p.Grain >= 1 {
		for i := range v {
			v[i] = clip(v[i] + math.Floor(rng.Float64()*p.Grain) - math.Floor(p.Grain/2))
		}
	}
	return v
}

// adjust is eq: brightness and contrast on luma, saturation on chroma.
// ffmpeg leaves a plane untouched when its setting is neutral; otherwise it
// computes c*(v-128) + 127 and rounds down, half a level less on average.
func (p Params) adjust(v [3]float64) [3]float64 {
	if p.Contrast != 1 || p.Brightness != 0 {
		v[0] = clip(p.Contrast*(v[0]-128) + 127 - 0.5 + 255*p.Brightness)
	}
	if p.Saturation != 1 {
		v[1] = clip(p.Saturation*(v[1]-128) + 127 - 0.5)
		v[2] = clip(p.Saturation*(v[2]-128) + 127 - 0.5)
	}
	return v
}

func blur(in [][3]float64, w, h int, p Params) [][3]float64 {
	if p.BlurNu == 0 {
		return in
	}
	weights := make([]float64, 2*p.BlurRadius+1)
	for k := -p.BlurRadius; k <= p.BlurRadius; k++ {
		weights[k+p.BlurRadius] = p.BlurWeight(k)
	}
	pass := func(src [][3]float64, dx, dy int) [][3]float64 {
		dst := make([][3]float64, len(src))
		for y := range h {
			for x := range w {
				var acc [3]float64
				for k := -p.BlurRadius; k <= p.BlurRadius; k++ {
					// Past the edge, the edge pixel repeats.
					sx := min(max(x+k*dx, 0), w-1)
					sy := min(max(y+k*dy, 0), h-1)
					s := src[sy*w+sx]
					wt := weights[k+p.BlurRadius]
					acc[0] += wt * s[0]
					acc[1] += wt * s[1]
					acc[2] += wt * s[2]
				}
				dst[y*w+x] = acc
			}
		}
		return dst
	}
	return pass(pass(in, 1, 0), 0, 1)
}

func clip(v float64) float64 { return min(255, max(0, v)) }

// toYUV is 8-bit RGB to BT.601 limited-range YUV, the color space the
// filters work in.
func toYUV(c color.RGBA) [3]float64 {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	return [3]float64{
		16 + 65.481*r + 128.553*g + 24.966*b,
		128 - 37.797*r - 74.203*g + 112.0*b,
		128 + 112.0*r - 93.786*g - 18.214*b,
	}
}

// toRGB is the inverse of toYUV, rounded to 8 bits.
func toRGB(v [3]float64) color.RGBA {
	y, u, w := v[0]-16, v[1]-128, v[2]-128
	r := 1.164383*y + 1.596027*w
	g := 1.164383*y - 0.391762*u - 0.812968*w
	b := 1.164383*y + 2.017232*u
	to8 := func(x float64) uint8 { return uint8(math.Round(min(255, max(0, x)))) }
	return color.RGBA{R: to8(r), G: to8(g), B: to8(b), A: 255}
}
