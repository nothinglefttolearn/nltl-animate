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
	"runtime"
	"sync"

	"golang.org/x/image/font/sfnt"

	"github.com/nothinglefttolearn/nltl-animate/internal/frames"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/text"
)

// Assets are a Set's images and text at one output size.
type Assets struct {
	W, H int
	// Images[scene][i] is scene's image i, fitted to W x H.
	Images [][]*image.RGBA
	// Text is the Set's words in each color its scenes use (nil without a
	// text).
	Text map[color.RGBA]*image.RGBA
}

// Bytes is about how much memory the images take.
func (a *Assets) Bytes() int {
	n := 0
	for _, imgs := range a.Images {
		n += len(imgs)
	}
	n += len(a.Text)
	return n * a.W * a.H * 4
}

// Load decodes and fits every image in s to w x h, in parallel, and renders
// the text with font (needed only if s has a text). progress, if not nil,
// hears how many of the images are done, one call at a time. All failures
// are reported at once.
func Load(s *set.Set, w, h int, font *sfnt.Font, progress func(done, total int)) (*Assets, error) {
	a := &Assets{W: w, H: h, Images: make([][]*image.RGBA, len(s.Scenes))}
	err := load(s, w, h, font, 0, Loaded{
		Text:     func(t map[color.RGBA]*image.RGBA) { a.Text = t },
		Scene:    func(i int, imgs []*image.RGBA) { a.Images[i] = imgs },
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
				switch {
				case err != nil:
				case sc.Fit == set.Contain:
					fitted = frames.Contain(img, w, h)
				default:
					fitted = frames.Cover(img, w, h)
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
