package layout

import (
	"image"

	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
)

// vary writes appearance a of src to dst, both the same size and tightly
// packed: a's view of src filling dst, flipped, with its shade. A flip of
// the whole image is an exact copy; a closer view is resampled.
func vary(dst, src *image.RGBA, a motion.Appearance) {
	switch {
	case a.View != motion.Whole:
		clear(dst.Pix)
		geometry := a
		geometry.Gain = 1
		w, h := float64(dst.Bounds().Dx()), float64(dst.Bounds().Dy())
		drawAppearance(dst, src, geometry, 0, 0, w, h, 1)
	case a.FlipX || a.FlipY:
		flipCopy(dst, src, a.FlipX, a.FlipY)
	default:
		copy(dst.Pix, src.Pix)
	}
	if a.Gain != 1 {
		newShadeTable(a.Gain).copy(dst.Pix, dst.Pix)
	}
}

// flipCopy copies src to dst mirrored left to right (x), upside down (y) or
// both.
func flipCopy(dst, src *image.RGBA, x, y bool) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	for row := range h {
		from := row
		if y {
			from = h - 1 - row
		}
		s := src.Pix[from*src.Stride : from*src.Stride+4*w]
		d := dst.Pix[row*dst.Stride : row*dst.Stride+4*w]
		if !x {
			copy(d, s)
			continue
		}
		for col := range w {
			copy(d[4*col:4*col+4], s[4*(w-1-col):4*(w-1-col)+4])
		}
	}
}

// shadeTable is one shade as a lookup, so applying it while copying an image
// costs three table lookups per pixel and no stored copy.
type shadeTable [256]uint8

func newShadeTable(gain float64) *shadeTable {
	var t shadeTable
	for v := range 256 {
		t[v] = to8(float32(float64(v) * gain))
	}
	return &t
}

// copy writes the RGBA pixels of src, shaded, to dst. Alpha is kept as is.
func (t *shadeTable) copy(dst, src []byte) {
	_ = dst[len(src)-1]
	for i := 0; i+3 < len(src); i += 4 {
		dst[i] = t[src[i]]
		dst[i+1] = t[src[i+1]]
		dst[i+2] = t[src[i+2]]
		dst[i+3] = src[i+3]
	}
}

// noShade leaves brightness as it is.
const noShade float32 = 1

// shadePeriod is how many appearances one pass of a looping clip holds, for
// motion.Variety.At: n frames of hold frames each, times perStep
// appearances per switch. 0 (shades never repeat) when the clip does not
// loop.
func shadePeriod(loop bool, n, hold, perStep int) int {
	if !loop {
		return 0
	}
	return (n + hold - 1) / hold * perStep
}
