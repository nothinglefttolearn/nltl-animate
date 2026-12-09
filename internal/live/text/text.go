// Package text draws the Set's words (CONTEXT.md: Text): it finds the
// nltl-values sans font among the installed ones and renders the words,
// centered and large, with a soft dark glow behind them, into an image the
// size of the output. The renderer draws that image as part of the picture
// (after the blur, before the rest of the grade). See docs/live.md.
package text

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	values "github.com/nothinglefttolearn/nltl-values/go"
)

// MacFontDirs are where macOS keeps fonts. ~ is the user's home.
var MacFontDirs = []string{
	"/System/Library/Fonts",
	"/System/Library/Fonts/Supplemental",
	"/Library/Fonts",
	"~/Library/Fonts",
}

// generic font names in CSS stacks, and what stands in for them.
var generic = map[string]string{
	"sans-serif":         "Helvetica",
	"-apple-system":      "",
	"blinkmacsystemfont": "",
	"system-ui":          "",
}

// Sans is nltl-values' sans font, the first of its stack installed in
// dirs, and its family's name.
func Sans(dirs []string) (*sfnt.Font, string, error) {
	stack, err := values.Font("sans")
	if err != nil {
		return nil, "", err
	}
	return FindFont(stack, dirs)
}

// FindFont is the regular face of the first family in stack (a CSS-style
// font stack, as nltl-values' sans) installed in dirs.
func FindFont(stack, dirs []string) (*sfnt.Font, string, error) {
	installed := map[string]face{}
	for _, dir := range dirs {
		if strings.HasPrefix(dir, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				continue
			}
			dir = filepath.Join(home, dir[2:])
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if e.IsDir() || (ext != ".ttf" && ext != ".otf" && ext != ".ttc") {
				continue
			}
			addFaces(installed, filepath.Join(dir, e.Name()))
		}
	}
	for _, name := range stack {
		key := strings.ToLower(name)
		if stand, ok := generic[key]; ok {
			if stand == "" {
				continue
			}
			key = strings.ToLower(stand)
		}
		if f, ok := installed[key]; ok {
			return f.font, f.family, nil
		}
	}
	return nil, "", fmt.Errorf("none of the fonts %s is installed", strings.Join(stack, ", "))
}

type face struct {
	font    *sfnt.Font
	family  string
	regular bool
}

// addFaces records the faces in a font file by family, preferring each
// family's regular face.
func addFaces(installed map[string]face, path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var fonts []*sfnt.Font
	if c, err := sfnt.ParseCollection(data); err == nil {
		for i := range c.NumFonts() {
			if f, err := c.Font(i); err == nil {
				fonts = append(fonts, f)
			}
		}
	} else if f, err := sfnt.Parse(data); err == nil {
		fonts = append(fonts, f)
	}
	var buf sfnt.Buffer
	for _, f := range fonts {
		family, err := f.Name(&buf, sfnt.NameIDFamily)
		if err != nil {
			continue
		}
		style, _ := f.Name(&buf, sfnt.NameIDSubfamily)
		regular := strings.EqualFold(style, "Regular")
		key := strings.ToLower(family)
		if have, ok := installed[key]; !ok || (regular && !have.regular) {
			installed[key] = face{font: f, family: family, regular: regular}
		}
	}
}

// Layout sizes: the longest line spans this much of the width, but the
// block is never taller than this much of the height. Lines are this far
// apart, in sizes.
const (
	widthShare  = 0.5
	heightShare = 0.25
	lineSpacing = 1.15
)

// Glow: a blurred copy of the letters behind them, spread by this much of
// the font size, and boosted (blurring thin strokes thins them out) so it
// reaches glowOpacity around the letters before fading.
const (
	glowOpacity = 0.4
	glowSpread  = 0.15
	glowBoost   = 3
)

// Render draws words (line breaks kept) centered on a transparent w x h
// image, in c, over their glow.
func Render(f *sfnt.Font, words string, c color.RGBA, w, h int) (*image.RGBA, error) {
	lines := strings.Split(strings.TrimSpace(words), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	if slices.Equal(lines, []string{""}) {
		return nil, errors.New("no words")
	}

	// Measure at size 100, then scale to fit.
	widest, err := widestAt(f, lines, 100)
	if err != nil {
		return nil, err
	}
	size := 100 * widthShare * float64(w) / widest
	size = min(size, heightShare*float64(h)/(lineSpacing*float64(len(lines))))
	ff, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil, err
	}
	defer func() { _ = ff.Close() }()

	// The letters' coverage, centered.
	mask := image.NewAlpha(image.Rect(0, 0, w, h))
	d := font.Drawer{Dst: mask, Src: image.Opaque, Face: ff}
	m := ff.Metrics()
	lineH := size * lineSpacing
	top := float64(h)/2 - lineH*float64(len(lines))/2
	for i, line := range lines {
		adv := float64(d.MeasureString(line)) / 64
		// Baseline: the line box's center, nudged so the letters' height
		// (ascent minus descent) sits centered in it.
		mid := top + lineH*(float64(i)+0.5)
		base := mid + (float64(m.Ascent)-float64(m.Descent))/64/2
		d.Dot = fixed.Point26_6{X: fixed.Int26_6((float64(w)/2 - adv/2) * 64), Y: fixed.Int26_6(base * 64)}
		d.DrawString(line)
	}

	glow := blurAlpha(mask, max(1, int(math.Round(glowSpread*size))))
	out := image.NewRGBA(mask.Bounds())
	for i, a := range mask.Pix {
		ga := min(1, float64(glow[i])/255*glowBoost) * glowOpacity
		ta := float64(a) / 255
		// The letters over the glow (black), premultiplied.
		alpha := ta + ga*(1-ta)
		out.Pix[4*i] = uint8(math.Round(float64(c.R) * ta))
		out.Pix[4*i+1] = uint8(math.Round(float64(c.G) * ta))
		out.Pix[4*i+2] = uint8(math.Round(float64(c.B) * ta))
		out.Pix[4*i+3] = uint8(math.Round(alpha * 255))
	}
	return out, nil
}

func widestAt(f *sfnt.Font, lines []string, size float64) (float64, error) {
	ff, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return 0, err
	}
	defer func() { _ = ff.Close() }()
	var widest float64
	for _, line := range lines {
		widest = max(widest, float64(font.MeasureString(ff, line))/64)
	}
	if widest <= 0 {
		return 0, errors.New("the words have no width in this font")
	}
	return widest, nil
}

// blurAlpha is a box blur of radius r, three times (close to a Gaussian),
// across then down.
func blurAlpha(a *image.Alpha, r int) []uint8 {
	w, h := a.Bounds().Dx(), a.Bounds().Dy()
	cur := make([]float64, w*h)
	for i, v := range a.Pix {
		cur[i] = float64(v)
	}
	tmp := make([]float64, w*h)
	box := func(src, dst []float64, n, stride, count, step int) {
		for line := range count {
			base := line * step
			var sum float64
			for k := -r; k <= r; k++ {
				sum += src[base+clampInt(k, 0, n-1)*stride]
			}
			for i := range n {
				dst[base+i*stride] = sum / float64(2*r+1)
				sum += src[base+clampInt(i+r+1, 0, n-1)*stride] - src[base+clampInt(i-r, 0, n-1)*stride]
			}
		}
	}
	for range 3 {
		box(cur, tmp, w, 1, h, w) // across
		box(tmp, cur, h, w, w, 1) // down
	}
	out := make([]uint8, w*h)
	for i, v := range cur {
		out[i] = uint8(math.Round(min(255, max(0, v))))
	}
	return out
}

func clampInt(v, lo, hi int) int { return min(hi, max(lo, v)) }
