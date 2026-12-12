package layout

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
	"github.com/nothinglefttolearn/nltl-animate/internal/variation"
)

func TestPatchesFillTheFrame(t *testing.T) {
	for _, aspect := range []float64{1, 16.0 / 9, 9.0 / 16} {
		for _, uneven := range []float64{0, 50, 100} {
			for n := MinPatches; n <= MaxPatches; n++ {
				for seed := range uint64(5) {
					patches := Patches(n, uneven, aspect, seed)
					if len(patches) != n {
						t.Fatalf("aspect %g uneven %g seed %d: %d patches, want %d", aspect, uneven, seed, len(patches), n)
					}
					area := 0.0
					minSide := minPatchSide * math.Min(aspect, 1)
					for _, p := range patches {
						w, h := (p.Right-p.Left)*aspect, p.Bottom-p.Top
						if w < minSide-1e-9 || h < minSide-1e-9 {
							t.Errorf("aspect %g uneven %g n %d seed %d: patch %+v is narrower than %g", aspect, uneven, n, seed, p, minSide)
						}
						area += (p.Right - p.Left) * (p.Bottom - p.Top)
					}
					if math.Abs(area-1) > 1e-9 {
						t.Errorf("aspect %g uneven %g n %d seed %d: patches cover %g of the frame", aspect, uneven, n, seed, area)
					}
				}
			}
		}
	}
}

func TestPatchRectsMeetWithoutGapsOrOverlaps(t *testing.T) {
	for _, size := range []image.Point{{1080, 1080}, {1920, 1080}, {1283, 721}} {
		patches := Patches(MaxPatches, 100, float64(size.X)/float64(size.Y), 7)
		count := make([]int, size.X*size.Y)
		for _, p := range patches {
			r := p.Rect(size.X, size.Y)
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					count[y*size.X+x]++
				}
			}
		}
		for i, c := range count {
			if c != 1 {
				t.Fatalf("%v: pixel (%d, %d) is in %d patches", size, i%size.X, i/size.X, c)
			}
		}
	}
}

func TestPatchesAreTheSameForTheSameSeed(t *testing.T) {
	a := Patches(9, 50, 16.0/9, 3)
	b := Patches(9, 50, 16.0/9, 3)
	c := Patches(9, 50, 16.0/9, 4)
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("patch %d: %+v, then %+v", i, a[i], b[i])
		}
	}
	same := true
	for i := range a {
		same = same && a[i] == c[i]
	}
	if same {
		t.Error("seeds 3 and 4 give the same patchwork")
	}
}

func TestPatchesRowByRow(t *testing.T) {
	patches := Patches(12, 50, 1, 1)
	for i := 1; i < len(patches); i++ {
		a, b := patches[i-1], patches[i]
		if b.Top < a.Top || b.Top == a.Top && b.Left < a.Left {
			t.Fatalf("patch %d %+v comes after %+v", i, b, a)
		}
	}
}

// spread is the largest patch's area over the smallest's.
func spread(patches []Patch) float64 {
	lo, hi := math.Inf(1), 0.0
	for _, p := range patches {
		a := (p.Right - p.Left) * (p.Bottom - p.Top)
		lo, hi = math.Min(lo, a), math.Max(hi, a)
	}
	return hi / lo
}

func TestUnevenSpreadsThePatchSizes(t *testing.T) {
	var even, uneven float64
	for seed := range uint64(20) {
		even += spread(Patches(8, 0, 1, seed))
		uneven += spread(Patches(8, 100, 1, seed))
	}
	if even/20 > 1.01 { // 8 is a power of two: halving gives equal patches
		t.Errorf("uneven 0: largest / smallest patch is %.2f on average, want 1", even/20)
	}
	if uneven/20 < 4 {
		t.Errorf("uneven 100: largest / smallest patch is %.2f on average, want a wide spread", uneven/20)
	}
}

func TestValidatePatchwork(t *testing.T) {
	if err := ValidatePatchwork(DefaultPatches, DefaultUneven); err != nil {
		t.Errorf("defaults: %v", err)
	}
	for _, c := range []struct {
		n      int
		uneven float64
		want   string
	}{
		{1, 50, "n must be between 2 and 32"},
		{33, 50, "n must be between 2 and 32"},
		{7, -1, "uneven must be between 0 and 100"},
		{7, 101, "uneven must be between 0 and 100"},
	} {
		err := ValidatePatchwork(c.n, c.uneven)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("n %d uneven %g: %v, want %q", c.n, c.uneven, err, c.want)
		}
	}
}

// redRamp is w x h with red rising from 0 at the left to 255 at the right.
func redRamp(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{R: uint8(255 * x / (w - 1)), A: 255}) //nolint:gosec // 0–255
		}
	}
	return img
}

func TestPatchworkSheetCoversEachPatch(t *testing.T) {
	const size = 400
	patches := Patches(9, 100, 1, 2)
	sheet := PatchworkSheet(redRamp(1000, 1000), patches, size, size)
	for _, p := range patches {
		r := p.Rect(size, size)
		mid := (r.Min.Y + r.Max.Y) / 2
		left, right := sheet.RGBAAt(r.Min.X, mid).R, sheet.RGBAAt(r.Max.X-1, mid).R
		if r.Dx() >= r.Dy() {
			// As wide as it is tall or wider: the image's whole width.
			if left > 8 || right < 247 {
				t.Errorf("wide patch %v: red %d to %d, want the whole gradient", r, left, right)
			}
			continue
		}
		// Taller: a strip from the middle, as wide as the patch is.
		want := 255 * float64(r.Dx()) / float64(r.Dy())
		if got := float64(right) - float64(left); math.Abs(got-want) > 12 {
			t.Errorf("tall patch %v: red %d to %d, want a middle strip %.0f wide", r, left, right, want)
		}
		if c := (float64(left) + float64(right)) / 2; math.Abs(c-127.5) > 6 {
			t.Errorf("tall patch %v: strip centered at red %.0f, want the middle", r, c)
		}
	}
}

func newTestPatchwork(t *testing.T, m string, mixed bool, imgs ...color.RGBA) *Patchwork {
	t.Helper()
	const size = 120
	patches := Patches(5, 50, 1, 1)
	var sheets []*image.RGBA
	for _, c := range imgs {
		sheets = append(sheets, PatchworkSheet(solid(size, size, c), patches, size, size))
	}
	p, err := NewPatchwork(sheets, patches, 3, 1, mixed)
	if err != nil {
		t.Fatal(err)
	}
	p.Motion, _ = motion.Get(m)
	p.BPM = 120
	return p
}

// frames renders n frames of p.
func renderFrames(t *testing.T, p *Patchwork, n int) []*image.RGBA {
	t.Helper()
	var buf bytes.Buffer
	if err := p.WriteFrames(&buf, n); err != nil {
		t.Fatal(err)
	}
	w, h := p.Size()
	var out []*image.RGBA
	for i := range n {
		f := image.NewRGBA(image.Rect(0, 0, w, h))
		copy(f.Pix, buf.Bytes()[i*len(f.Pix):(i+1)*len(f.Pix)])
		out = append(out, f)
	}
	return out
}

// patchColors is each patch's color in frame, or a failure if a patch isn't
// one color throughout.
func patchColors(t *testing.T, p *Patchwork, frame *image.RGBA) []color.RGBA {
	t.Helper()
	var colors []color.RGBA
	for _, r := range p.rects {
		c := frame.RGBAAt(r.Min.X, r.Min.Y)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if got := frame.RGBAAt(x, y); got != c {
					t.Fatalf("patch %v: (%d, %d) is %v, (%d, %d) %v", r, r.Min.X, r.Min.Y, c, x, y, got)
				}
			}
		}
		colors = append(colors, c)
	}
	return colors
}

func TestPatchworkSameShowsOneImageEverywhere(t *testing.T) {
	p := newTestPatchwork(t, "steady", false, red, blue)
	frames := renderFrames(t, p, 6)
	first := patchColors(t, p, frames[0])
	for _, c := range first {
		if c != first[0] {
			t.Fatalf("patches show %v, want one image in every patch", first)
		}
	}
	if next := patchColors(t, p, frames[3])[0]; next == first[0] {
		t.Errorf("after the hold, still %v: want the other image", next)
	}
}

func TestPatchworkMixedKeepsEachPatchToItsOwnImage(t *testing.T) {
	// A strong shake: each patch moves, but only ever shows its own image.
	p := newTestPatchwork(t, "nervous", true, red, blue)
	frames := renderFrames(t, p, 9)
	for i, f := range frames {
		colors := patchColors(t, p, f)
		reds := 0
		for _, c := range colors {
			if c == red {
				reds++
			}
		}
		if reds == 0 || reds == len(colors) {
			t.Fatalf("frame %d: patches %v, want both images", i, colors)
		}
	}
	a, b := patchColors(t, p, frames[0]), patchColors(t, p, frames[3])
	for k := range a {
		if a[k] == b[k] {
			t.Errorf("patch %d kept %v over a switch", k, a[k])
		}
	}
}

func TestPatchworkShadesEachPatch(t *testing.T) {
	p := newTestPatchwork(t, "steady", false, color.RGBA{R: 128, G: 128, B: 128, A: 255})
	p.Variation = variation.Variation{Shade: 40}.Deck(3)
	colors := patchColors(t, p, renderFrames(t, p, 1)[0])
	differ := false
	for _, c := range colors {
		differ = differ || c != colors[0]
	}
	if !differ {
		t.Errorf("patches %v: want each its own shade", colors)
	}
}

func TestPatchworkLoops(t *testing.T) {
	p := newTestPatchwork(t, "still", true, red, blue, color.RGBA{G: 255, A: 255})
	p.Loop = true
	frames := renderFrames(t, p, 12) // one pass is 3 images x 3 frames
	if !bytes.Equal(frames[0].Pix, frames[9].Pix) {
		t.Error("the frame after one pass differs from the first")
	}
}

func TestNewPatchworkNeedsTwoImagesToMix(t *testing.T) {
	sheet := solid(10, 10, red)
	if _, err := NewPatchwork([]*image.RGBA{sheet}, Patches(3, 50, 1, 1), 1, 1, true); err == nil {
		t.Error("mixed with one image: no error")
	}
}
