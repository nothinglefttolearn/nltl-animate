//go:build darwin

package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"

	"github.com/nothinglefttolearn/nltl-animate/internal/ffmpeg"
	"github.com/nothinglefttolearn/nltl-animate/internal/frames"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/follow"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/scene"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/screen"
)

// playbackRate is the speakers' sample rate.
const playbackRate = 44100

var errStopped = errors.New("stopped")

func runPlay(o playOptions) error {
	img, err := frames.Load(o.image)
	if err != nil {
		return err
	}
	f, err := follow.New(o.beat, o.clock)
	if err != nil {
		return err
	}

	// The speakers play one decoding of the recording...
	pcm, err := ffmpeg.PCMReader(o.audio, playbackRate)
	if err != nil {
		return err
	}
	defer func() { _ = pcm.Close() }()
	player, err := audio.NewContext(playbackRate).NewPlayer(pcm)
	if err != nil {
		return err
	}

	// ...and the tracker hears another, handed over in Update so the
	// follower stays on one goroutine. The decoder runs ahead and waits
	// when the channel is full.
	blocks := make(chan []float32, 64)
	done := make(chan struct{})
	decodeErr := make(chan error, 1)
	go func() {
		decodeErr <- ffmpeg.StreamMono(o.audio, beat.SampleRate, func(s []float32) error {
			select {
			case blocks <- append([]float32(nil), s...):
				return nil
			case <-done:
				return errStopped
			}
		})
		close(blocks)
	}()
	defer close(done)

	sc := scene.NewPlayer(o.scene)
	var last clock.Mode = -1
	started := false
	game, err := screen.NewGame(img, func(w, h int) (scene.Frame, error) {
		if !started {
			player.Play()
			started = true
		}
	drain:
		for {
			select {
			case b, ok := <-blocks:
				if !ok {
					break drain
				}
				f.Feed(b)
			default:
				break drain
			}
		}
		t := player.Position().Seconds()
		s := f.At(t)
		if s.Mode != last {
			last = s.Mode
			fmt.Printf("%s  %-8s %.1f BPM\n", clockTime(t), s.Mode, s.Rate*60)
		}
		if !player.IsPlaying() && t > 0 {
			return scene.Frame{}, ebiten.Termination // the recording ended
		}
		return sc.Frame(s, w, h), nil
	})
	if err != nil {
		return err
	}

	ebiten.SetWindowTitle("nltl-live")
	ebiten.SetWindowSize(1280, 720)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetFullscreen(o.fullscreen)
	ebiten.SetTPS(60)
	start := time.Now()
	err = ebiten.RunGame(game)
	if errors.Is(err, screen.ErrQuit) {
		err = nil
	}
	player.PauseAndStopReading()
	select {
	case derr := <-decodeErr:
		if derr != nil && !errors.Is(derr, errStopped) && err == nil {
			err = derr
		}
	default:
	}
	fmt.Printf("played %s\n", clockTime(time.Since(start).Seconds()))
	return err
}
