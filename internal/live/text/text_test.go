package text

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

// fontDir installs the Go fonts (family "Go") as a font directory would
// hold them.
func fontDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range map[string][]byte{"Go-Bold.ttf": gobold.TTF, "Go-Regular.ttf": goregular.TTF, "notes.txt": []byte("x")} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestFindFont(t *testing.T) {
	dir := fontDir(t)
	f, family, err := FindFont([]string{"Helvetica Neue", "-apple-system", "Go", "sans-serif"}, []string{"/nonexistent", dir})
	if err != nil {
		t.Fatal(err)
	}
	var buf sfnt.Buffer
	style, _ := f.Name(&buf, sfnt.NameIDSubfamily)
	if family != "Go" || style != "Regular" {
		t.Errorf("found %q %q, want Go Regular (not Bold)", family, style)
	}
	if _, _, err := FindFont([]string{"Helvetica Neue", "sans-serif"}, []string{dir}); err == nil {
		t.Error("no listed font is installed: should fail")
	}
}

func goFont(t *testing.T) *sfnt.Font {
	t.Helper()
	f, err := sfnt.Parse(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// extent is the bounding box of pixels at least min alpha.
func extent(img *image.RGBA, minAlpha uint8) image.Rectangle {
	var r image.Rectangle
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.RGBAAt(x, y).A >= minAlpha {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

func TestRenderOneLine(t *testing.T) {
	pink := color.RGBA{0xdf, 0xa4, 0xe3, 0xff}
	img, err := Render(goFont(t), "NOTHING LEFT TO LEARN", pink, 960, 540)
	if err != nil {
		t.Fatal(err)
	}
	letters := extent(img, 250)
	// About half the width, centered.
	if w := letters.Dx(); w < 430 || w > 490 {
		t.Errorf("letters %d px wide, want about 480 (half of 960)", w)
	}
	if c := (letters.Min.X + letters.Max.X) / 2; c < 470 || c > 490 {
		t.Errorf("letters centered at x %d, want about 480", c)
	}
	if c := (letters.Min.Y + letters.Max.Y) / 2; c < 255 || c > 285 {
		t.Errorf("letters centered at y %d, want about 270", c)
	}
	// Solid letters are the color.
	found := false
	for y := letters.Min.Y; y < letters.Max.Y && !found; y++ {
		for x := letters.Min.X; x < letters.Max.X; x++ {
			if c := img.RGBAAt(x, y); c.A == 255 {
				if c != pink {
					t.Fatalf("solid letter pixel %v, want %v", c, pink)
				}
				found = true
				break
			}
		}
	}
	// The glow reaches past the letters, dark and faint, and fades out.
	glow := extent(img, 1)
	if !glow.In(img.Bounds()) || glow.Dx() <= letters.Dx() {
		t.Errorf("glow %v should be wider than the letters %v", glow, letters)
	}
	edge := img.RGBAAt(letters.Min.X-3, (letters.Min.Y+letters.Max.Y)/2)
	if edge.A == 0 || edge.A > 110 || edge.R != 0 {
		t.Errorf("glow just left of the letters: %v, want faint black", edge)
	}
	if c := img.RGBAAt(5, 5); c.A != 0 {
		t.Errorf("corner %v, want clear", c)
	}
}

func TestRenderLines(t *testing.T) {
	one, _ := Render(goFont(t), "DJ", color.RGBA{255, 255, 255, 255}, 960, 540)
	two, _ := Render(goFont(t), "DJ\nNAME", color.RGBA{255, 255, 255, 255}, 960, 540)
	// Short words are limited by height: two lines can't be as big.
	if a, b := extent(one, 250), extent(two, 250); b.Dy() > 540/4+10 || a.Dy() <= b.Dy()/2 {
		t.Errorf("one line %v, two lines %v", a, b)
	}
	if extent(one, 250).Dy() > 540/4+5 {
		t.Errorf("a short word should be capped at a quarter of the height: %v", extent(one, 250))
	}
	if _, err := Render(goFont(t), "  \n ", color.RGBA{}, 960, 540); err == nil {
		t.Error("no words should fail")
	}
}
