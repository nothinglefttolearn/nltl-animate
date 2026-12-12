// Package assets prepares what a Set draws: every scene's images decoded
// and fitted to the output size, and the text rendered in each color the
// Set uses. It runs before the music starts, so nothing is decoded during
// a gig, and `nltl-live check` uses it to find broken files at home.
package assets

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/font/sfnt"

	"github.com/nothinglefttolearn/nltl-animate/internal/frames"
	"github.com/nothinglefttolearn/nltl-animate/internal/layout"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/text"
)

// Assets are a Set's images and text at one output size.
type Assets struct {
	W, H int
	// Images[scene][i] is scene's image i, fitted to W x H (single,
	// layers), to a tile (grid), as a W x H sheet with the image
	// cover-cropped to each patch (patchwork: layout.PatchworkSheet), or in
	// its own shape no taller than a car ever is (train).
	Images [][]*image.RGBA
	// Mips[scene][i] is a train's image i at every size down to about 16
	// pixels tall, halving, largest (Images[scene][i]) first; nil for the
	// other layouts. Cars far away are drawn from the smaller ones.
	Mips [][][]*image.RGBA
	// Text is the Set's words in each color its scenes use (nil without a
	// text).
	Text map[color.RGBA]*image.RGBA
}

// Bytes is about how much memory the images take.
func (a *Assets) Bytes() int {
	n := len(a.Text) * a.W * a.H * 4
	for si, imgs := range a.Images {
		for i, img := range imgs {
			if si < len(a.Mips) && a.Mips[si] != nil {
				for _, m := range a.Mips[si][i] {
					n += len(m.Pix)
				}
				continue
			}
			if img != nil {
				n += len(img.Pix)
			}
		}
	}
	return n
}

// Mip is scene's image i to draw height pixels tall: the smallest size at
// least that tall (a train's), or the image itself.
func (a *Assets) Mip(scene, i int, height float64) *image.RGBA {
	if scene < len(a.Mips) && a.Mips[scene] != nil {
		return layout.MipFor(a.Mips[scene][i], height)
	}
	return a.Images[scene][i]
}

// Load decodes and fits every image in s to w x h, in parallel, and renders
// the text with font (needed only if s has a text). progress, if not nil,
// hears how many of the images are done, one call at a time. All failures
// are reported at once.
func Load(s *set.Set, w, h int, font *sfnt.Font, progress func(done, total int)) (*Assets, error) {
	a := &Assets{W: w, H: h, Images: make([][]*image.RGBA, len(s.Scenes)), Mips: make([][][]*image.RGBA, len(s.Scenes))}
	err := load(s, w, h, font, 0, Loaded{
		Text: func(t map[color.RGBA]*image.RGBA) { a.Text = t },
		Scene: func(i int, imgs []*image.RGBA) {
			a.Images[i] = imgs
			if s.Scenes[i].Layout == set.Train {
				a.Mips[i] = make([][]*image.RGBA, len(imgs))
				for j, img := range imgs {
					a.Mips[i][j] = layout.MipChain(img)
				}
			}
		},
		Progress: progress,
	})
	if err != nil {
		return nil, err
	}
	return a, nil
}

// Loaded hears what Each has ready, one call at a time.
type Loaded struct {
	// Text is the Set's words in each color its scenes use (not called
	// without a text).
	Text func(map[color.RGBA]*image.RGBA)
	// Scene is scene i's images, fitted.
	Scene func(i int, imgs []*image.RGBA)
	// Progress, if not nil, is how many images are done.
	Progress func(done, total int)
}

// Each is Load handing over each scene as soon as its images are ready,
// the text first, then the scenes from first on, in the Set's order (round
// to the start), so a show can start before everything is loaded. A scene
// with a broken image is left out; all failures are reported at the end.
func Each(s *set.Set, w, h int, font *sfnt.Font, first int, to Loaded) error {
	return load(s, w, h, font, first, to)
}

func load(s *set.Set, w, h int, font *sfnt.Font, first int, to Loaded) error {
	if s.Text != nil {
		if font == nil {
			return errors.New("the Set has a text but no font was found")
		}
		t := map[color.RGBA]*image.RGBA{}
		for _, sc := range s.Scenes {
			if _, ok := t[sc.TextColor]; ok {
				continue
			}
			img, err := text.Render(font, s.Text.Words, sc.TextColor, w, h)
			if err != nil {
				return fmt.Errorf("text: %w", err)
			}
			t[sc.TextColor] = img
		}
		to.Text(t)
	}

	type job struct{ scene, i int }
	var jobs []job
	images := make([][]*image.RGBA, len(s.Scenes))
	left := make([]int, len(s.Scenes))    // images still to do
	broken := make([]bool, len(s.Scenes)) // a failure: not handed over
	n := len(s.Scenes)
	for k := range n {
		si := (max(0, first) + k) % n
		images[si] = make([]*image.RGBA, len(s.Scenes[si].Images))
		left[si] = len(images[si])
		for i := range s.Scenes[si].Images {
			jobs = append(jobs, job{si, i})
		}
		if left[si] == 0 {
			to.Scene(si, images[si])
		}
	}

	var (
		mu   sync.Mutex
		errs []error
		done int
		wg   sync.WaitGroup
	)
	work := make(chan job)
	for range runtime.NumCPU() {
		wg.Go(func() {
			for j := range work {
				sc := s.Scenes[j.scene]
				img, err := frames.Load(sc.Images[j.i])
				var fitted *image.RGBA
				if err == nil {
					fitted, err = fit(sc, img, w, h)
				}
				mu.Lock()
				if err != nil {
					errs = append(errs, fmt.Errorf("scene %q: %w", sc.Name, err))
					broken[j.scene] = true
				}
				images[j.scene][j.i] = fitted
				left[j.scene]--
				if left[j.scene] == 0 && !broken[j.scene] {
					to.Scene(j.scene, images[j.scene])
				}
				done++
				if to.Progress != nil {
					to.Progress(done, len(jobs))
				}
				mu.Unlock()
			}
		})
	}
	for _, j := range jobs {
		work <- j
	}
	close(work)
	wg.Wait()
	return errors.Join(errs...)
}

// fit is img as sc draws it on a w x h output: fitted to the output, or to
// a grid's tile, or to each of a patchwork's patches, or a train's car no
// taller than it is ever drawn (where it passes closest).
func fit(sc set.Scene, img image.Image, w, h int) (*image.RGBA, error) {
	tw, th := w, h
	switch sc.Layout {
	case set.Grid:
		tw, th = max(1, w/sc.GridN), max(1, h/sc.GridN)
	case set.Patchwork:
		// The cuts as the scene's player works them out for this size.
		patches := layout.Patches(sc.PatchN, sc.Uneven, float64(w)/float64(h), sc.Seed)
		return layout.PatchworkSheet(img, patches, w, h), nil
	case set.Train:
		track, err := layout.NewTrainTrack(sc.Aspects, w, h, sc.Train)
		if err != nil {
			return nil, err
		}
		b := img.Bounds()
		if float64(b.Dy()) <= track.MaxCarHeight() {
			return frames.ToRGBA(img), nil
		}
		ch := int(math.Ceil(track.MaxCarHeight()))
		cw := max(1, int(math.Round(float64(b.Dx())*float64(ch)/float64(b.Dy()))))
		dst := image.NewRGBA(image.Rect(0, 0, cw, ch))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
		return dst, nil
	}
	if sc.Fit == set.Contain {
		return frames.Contain(img, tw, th), nil
	}
	return frames.Cover(img, tw, th), nil
}
