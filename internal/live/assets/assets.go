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
	type job struct{ scene, i int }
	var jobs []job
	for si, sc := range s.Scenes {
		a.Images[si] = make([]*image.RGBA, len(sc.Images))
		for i := range sc.Images {
			jobs = append(jobs, job{si, i})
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
				switch {
				case err != nil:
					mu.Lock()
					errs = append(errs, fmt.Errorf("scene %q: %w", sc.Name, err))
					mu.Unlock()
				case sc.Fit == set.Contain:
					a.Images[j.scene][j.i] = frames.Contain(img, w, h)
				default:
					a.Images[j.scene][j.i] = frames.Cover(img, w, h)
				}
				if progress != nil {
					mu.Lock()
					done++
					progress(done, len(jobs))
					mu.Unlock()
				}
			}
		})
	}
	for _, j := range jobs {
		work <- j
	}
	close(work)
	wg.Wait()
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}

	if s.Text != nil {
		if font == nil {
			return nil, errors.New("the Set has a text but no font was found")
		}
		a.Text = map[color.RGBA]*image.RGBA{}
		for _, sc := range s.Scenes {
			if _, ok := a.Text[sc.TextColor]; ok {
				continue
			}
			img, err := text.Render(font, s.Text.Words, sc.TextColor, w, h)
			if err != nil {
				return nil, fmt.Errorf("text: %w", err)
			}
			a.Text[sc.TextColor] = img
		}
	}
	return a, nil
}
