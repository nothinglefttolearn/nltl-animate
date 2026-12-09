// Package render makes a video of a Set: every frame as nltl-live would
// show it at that moment, drawn on the CPU (compose.Render), for
// nltl-animate's `set` command to hand to ffmpeg. Nothing is pressed: no
// hold, blackout or intensity, so it plays as a rehearsal left alone does.
package render

import (
	"errors"
	"image"
	"io"
	"math/rand/v2"
	"runtime"
	"sync"

	"github.com/nothinglefttolearn/nltl-animate/internal/ffmpeg"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/compose"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/director"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/follow"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/video"
)

// Clock is the clock's state at each frame's time, in seconds from the
// start. Times only go forward.
type Clock interface {
	At(t float64) clock.State
}

// Fixed is a clock locked to one tempo from the start, with bar one on
// the first beat.
type Fixed struct{ BPM float64 }

// beatsPerBar is how bars are counted, as the clock counts them.
const beatsPerBar = 4

func (f Fixed) At(t float64) clock.State {
	b := t * f.BPM / 60
	return clock.State{T: t, Beat: b, Rate: f.BPM / 60, Mode: clock.Locked, Bar: b / beatsPerBar, Factor: 1}
}

// Following is a clock following a recording's beat, as `nltl-live play
// --audio` follows it: free time until the tracker is confident, then
// locked, coasting and free again as the music goes. Close it when done.
type Following struct {
	follow *follow.Follower
	audio  chan []float32
	stop   chan struct{}
	errc   chan error
	err    error
}

// errStopped ends the decoding when Close is called early.
var errStopped = errors.New("stopped")

// Follow starts decoding the recording at path for the tracker, with the
// Set's tempo range and clock settings. Its offset (for a projector's
// latency) doesn't apply to a video: picture and sound play together.
func Follow(path string, s *set.Set) (*Following, error) {
	cc := s.Clock
	cc.Offset = 0
	f, err := follow.New(s.Beat, cc)
	if err != nil {
		return nil, err
	}
	fl := &Following{follow: f, audio: make(chan []float32, 4), stop: make(chan struct{}), errc: make(chan error, 1)}
	go func() {
		err := ffmpeg.StreamMono(path, beat.SampleRate, func(samples []float32) error {
			select {
			case fl.audio <- append([]float32(nil), samples...):
				return nil
			case <-fl.stop:
				return errStopped
			}
		})
		close(fl.audio)
		fl.errc <- err
	}()
	return fl, nil
}

// At lets the tracker hear the recording up to t and advances the clock
// there. After the end of the recording, the clock goes on without it.
func (fl *Following) At(t float64) clock.State {
	for fl.follow.Missing(t) > 0 {
		samples, ok := <-fl.audio
		if !ok {
			break
		}
		fl.follow.Feed(samples)
	}
	return fl.follow.At(t)
}

// Close stops decoding, and reports whether the decoding failed.
func (fl *Following) Close() error {
	select {
	case <-fl.stop:
	default:
		close(fl.stop)
	}
	if fl.errc != nil {
		fl.err = <-fl.errc
		fl.errc = nil
	}
	if errors.Is(fl.err, errStopped) {
		return nil
	}
	return fl.err
}

// Frames are the Set's frames, one every 1/video.FPS seconds by the clock,
// as RGBA for ffmpeg (an ffmpeg.FrameSource).
type Frames struct {
	assets  *assets.Assets
	clock   Clock
	seed    uint64
	dir     *director.Director
	players *compose.Players
	next    int // the next frame to draw
}

// New draws s, from its assets a, in time with c. seed picks the grain.
func New(s *set.Set, a *assets.Assets, c Clock, seed uint64) *Frames {
	return &Frames{assets: a, clock: c, seed: seed, dir: director.New(s), players: compose.NewPlayers(s)}
}

func (f *Frames) Size() (int, int) { return f.assets.W, f.assets.H }

// draw is what the next frame shows: the director and the scenes go
// forward one frame.
func (f *Frames) draw() compose.Draw {
	st := f.clock.At(float64(f.next) / video.FPS)
	f.next++
	return f.players.Draw(f.dir.At(st), st, f.assets.W, f.assets.H)
}

// WriteFrames writes the next n frames to w, in order. What each frame
// shows is worked out in order, a batch at a time; the batch is drawn in
// parallel.
func (f *Frames) WriteFrames(w io.Writer, n int) error {
	batch := 2 * runtime.NumCPU()
	draws := make([]compose.Draw, batch)
	imgs := make([]*image.RGBA, batch)
	for done := 0; done < n; {
		k := min(batch, n-done)
		first := f.next
		for i := range k {
			draws[i] = f.draw()
		}
		var wg sync.WaitGroup
		for i := range k {
			wg.Go(func() {
				rng := rand.New(rand.NewPCG(f.seed, uint64(first+i))) //nolint:gosec // grain, not security
				imgs[i] = compose.Render(draws[i], f.assets, rng)
			})
		}
		wg.Wait()
		for i := range k {
			if _, err := w.Write(imgs[i].Pix); err != nil {
				return err
			}
			imgs[i] = nil
		}
		done += k
	}
	return nil
}

// maxPassSeconds caps OnePass, should a Set never come round.
const maxPassSeconds = 4 * 60 * 60

// OnePass is how many frames it takes to play every scene of s once at a
// fixed tempo: until the first comes round again, or a Set that holds on
// its last scene has played that one's bars.
func OnePass(s *set.Set, bpm float64) int {
	d := director.New(s)
	c := Fixed{BPM: bpm}
	for i := 0; i < maxPassSeconds*video.FPS; i++ {
		now := d.At(c.At(float64(i) / video.FPS))
		if now.Instance > len(s.Scenes) || d.Done() {
			return i
		}
	}
	return maxPassSeconds * video.FPS
}
