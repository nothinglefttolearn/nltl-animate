package assets

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"

	"github.com/nothinglefttolearn/nltl-animate/internal/layout"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
)

func writePNG(t *testing.T, path string, w, h int, c color.RGBA) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	red := writePNG(t, filepath.Join(dir, "red.png"), 40, 40, color.RGBA{255, 0, 0, 255})
	blue := writePNG(t, filepath.Join(dir, "blue.png"), 80, 20, color.RGBA{0, 0, 255, 255})
	pink, cream := color.RGBA{0xdf, 0xa4, 0xe3, 0xff}, color.RGBA{0xf3, 0xee, 0xe3, 0xff}
	s := &set.Set{
		Text: &set.Text{Words: "X", Color: pink},
		Scenes: []set.Scene{
			{Name: "a", Images: []string{red, blue}, Fit: set.Cover, TextColor: pink},
			{Name: "b", Images: []string{red}, Fit: set.Contain, TextColor: cream},
			{Name: "c", Images: []string{blue}, Fit: set.Cover, TextColor: pink},
		},
	}
	font, _ := sfnt.Parse(goregular.TTF)
	calls := 0
	a, err := Load(s, 160, 90, font, func(done, total int) {
		calls++
		if total != 4 || done < 1 || done > 4 {
			t.Errorf("progress %d/%d", done, total)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 4 {
		t.Errorf("progress called %d times", calls)
	}
	for si, imgs := range a.Images {
		for i, img := range imgs {
			if img.Bounds() != image.Rect(0, 0, 160, 90) {
				t.Errorf("scene %d image %d is %v", si, i, img.Bounds())
			}
		}
	}
	// Cover fills; contain leaves the sides clear.
	if c := a.Images[0][0].RGBAAt(2, 45); c.A != 255 {
		t.Errorf("cover left edge %v", c)
	}
	if c := a.Images[1][0].RGBAAt(2, 45); c.A != 0 {
		t.Errorf("contain left edge %v", c)
	}
	if len(a.Text) != 2 || a.Text[pink] == nil || a.Text[cream] == nil {
		t.Errorf("text in %d colors, want pink and cream", len(a.Text))
	}
	if a.Bytes() != 6*160*90*4 {
		t.Errorf("bytes %d", a.Bytes())
	}
}

// A patchwork's images are sheets for its cuts at the output's size, as
// its player works them out.
func TestLoadPatchwork(t *testing.T) {
	dir := t.TempDir()
	red := writePNG(t, filepath.Join(dir, "red.png"), 40, 40, color.RGBA{255, 0, 0, 255})
	sc := set.Scene{Name: "p", Layout: set.Patchwork, Images: []string{red}, PatchN: 6, Uneven: 50, Seed: 4, Patches: set.Same}
	a, err := Load(&set.Set{Scenes: []set.Scene{sc}}, 160, 90, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	src, _ := os.Open(red)
	defer func() { _ = src.Close() }()
	img, _ := png.Decode(src)
	want := layout.PatchworkSheet(img, layout.Patches(6, 50, 160.0/90, 4), 160, 90)
	if got := a.Images[0][0]; !got.Bounds().Eq(want.Bounds()) || string(got.Pix) != string(want.Pix) {
		t.Error("the image isn't the patchwork's sheet")
	}
}

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.png")
	if err := os.WriteFile(bad, []byte("not a png"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &set.Set{Scenes: []set.Scene{
		{Name: "a", Images: []string{bad, filepath.Join(dir, "gone.png")}},
	}}
	_, err := Load(s, 16, 9, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "bad.png") || !strings.Contains(err.Error(), "gone.png") {
		t.Errorf("want both files reported, got %v", err)
	}
	good := writePNG(t, filepath.Join(dir, "good.png"), 4, 4, color.RGBA{A: 255})
	s = &set.Set{Text: &set.Text{Words: "X"}, Scenes: []set.Scene{{Name: "a", Images: []string{good}}}}
	if _, err := Load(s, 16, 9, nil, nil); err == nil || !strings.Contains(err.Error(), "no font") {
		t.Errorf("text without a font: %v", err)
	}
}

func TestEach(t *testing.T) {
	dir := t.TempDir()
	red := writePNG(t, filepath.Join(dir, "red.png"), 40, 40, color.RGBA{255, 0, 0, 255})
	bad := filepath.Join(dir, "bad.png")
	if err := os.WriteFile(bad, []byte("not a png"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &set.Set{
		Text: &set.Text{Words: "X"},
		Scenes: []set.Scene{
			{Name: "a", Images: []string{red}},
			{Name: "b", Images: []string{red, bad}},
			{Name: "c", Images: []string{red, red}},
			{Name: "empty"},
		},
	}
	font, _ := sfnt.Parse(goregular.TTF)
	var got []string // what was handed over, in order
	scenes := map[int]int{}
	err := Each(s, 16, 9, font, 2, Loaded{
		Text: func(t map[color.RGBA]*image.RGBA) { got = append(got, "text") },
		Scene: func(i int, imgs []*image.RGBA) {
			got = append(got, s.Scenes[i].Name)
			scenes[i] = len(imgs)
		},
	})
	// The text first; every scene but the broken one; the error at the end.
	if err == nil || !strings.Contains(err.Error(), `scene "b"`) {
		t.Errorf("error %v", err)
	}
	if len(got) != 4 || got[0] != "text" || scenes[0] != 1 || scenes[2] != 2 || scenes[3] != 0 {
		t.Errorf("handed over %v (%v)", got, scenes)
	}
	if _, ok := scenes[1]; ok {
		t.Error("a scene with a broken image was handed over")
	}
	// A broken text stops it before any image.
	big := &set.Set{Text: &set.Text{Words: "X"}, Scenes: s.Scenes[:1]}
	if err := Each(big, 16, 9, nil, 0, Loaded{}); err == nil {
		t.Error("no error without a font")
	}
}
