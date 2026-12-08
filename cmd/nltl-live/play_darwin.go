//go:build darwin

package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"

	"github.com/nothinglefttolearn/nltl-animate/internal/ffmpeg"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/compose"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/director"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/follow"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/screen"
)

// playbackRate is the speakers' sample rate.
const playbackRate = 44100

var errStopped = errors.New("stopped")

func runPlay(o playOptions) error {
	s := o.set
	font, warn := sansFont(s)
	if warn != "" {
		fmt.Println(warn)
		s.Text = nil
	}
	f, err := follow.New(s.Beat, s.Clock)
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
		decodeErr <- ffmpeg.StreamMono(o.audio, beat.SampleRate, func(b []float32) error {
			select {
			case blocks <- append([]float32(nil), b...):
				return nil
			case <-done:
				return errStopped
			}
		})
		close(blocks)
	}()
	defer close(done)

	dir := director.New(s)
	players := compose.NewPlayers(s)
	prepare := func(w, h int) (*assets.Assets, error) {
		start := time.Now()
		a, err := assets.Load(s, w, h, font, nil)
		if err == nil {
			fmt.Printf("loaded the Set's images at %dx%d in %.1f s (%d MB)\n",
				w, h, time.Since(start).Seconds(), a.Bytes()>>20)
		}
		return a, err
	}
	lastMode, lastInstance := clock.Mode(-1), 0
	started := false
	next := func(w, h int) (compose.Draw, error) {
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
		st := f.At(t)
		now := dir.At(st)
		if st.Mode != lastMode {
			lastMode = st.Mode
			fmt.Printf("%s  %-8s %.1f BPM\n", clockTime(t), st.Mode, st.Rate*60)
		}
		if now.Instance != lastInstance {
			lastInstance = now.Instance
			fmt.Printf("%s  scene %d/%d %q\n", clockTime(t), now.Scene+1, len(s.Scenes), s.Scenes[now.Scene].Name)
		}
		if !player.IsPlaying() && t > 0 {
			return compose.Draw{}, ebiten.Termination // the recording ended
		}
		return players.Draw(now, st, w, h), nil
	}

	game, err := screen.NewGame(prepare, next)
	if err != nil {
		return err
	}
	ebiten.SetWindowTitle("nltl-live")
	ebiten.SetWindowSize(1280, 720)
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
