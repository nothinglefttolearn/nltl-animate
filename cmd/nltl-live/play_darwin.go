//go:build darwin

package main

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"

	"github.com/nothinglefttolearn/nltl-animate/internal/ffmpeg"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/compose"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/control"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/screen"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/show"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/status"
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

	// The terminal: a status with its keys when it's a terminal, else just
	// the log.
	actions := make(chan control.Action, 64)
	var current atomic.Pointer[status.Snapshot]
	var term *tea.Program
	logf := func(t float64, line string) { fmt.Printf("%s  %s\n", clockTime(t), line) }
	// The log's lines wait here for the status to print them, so drawing
	// never waits for the terminal.
	var logMu sync.Mutex
	var logLines []string
	takeLog := func() []string {
		logMu.Lock()
		defer logMu.Unlock()
		out := logLines
		logLines = nil
		return out
	}
	// The show logs through logf, whichever it ends up being. Its first
	// status is there before the terminal's status asks for one.
	sh, err := show.New(s, o.audio, func(t float64, line string) { logf(t, line) })
	if err != nil {
		return err
	}
	first := sh.Status(time.Now())
	current.Store(&first)

	if isTerminal(os.Stdin) && isTerminal(os.Stdout) {
		term = tea.NewProgram(status.NewModel(
			func() status.Snapshot {
				if s := current.Load(); s != nil {
					return *s
				}
				return status.Snapshot{}
			},
			takeLog,
			func(a control.Action) {
				select {
				case actions <- a:
				default: // keys faster than frames: drop
				}
			}))
		logf = func(t float64, line string) {
			logMu.Lock()
			defer logMu.Unlock()
			logLines = append(logLines, clockTime(t)+"  "+line)
		}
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

	// ...and the tracker hears another, handed over in Update so the show
	// stays on one goroutine. The decoder runs ahead and waits when the
	// channel is full.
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

	prepare := func(w, h int) (*assets.Assets, error) {
		start := time.Now()
		a, err := assets.Load(s, w, h, font, nil)
		if err == nil {
			logf(0, fmt.Sprintf("loaded the Set's images at %dx%d in %.1f s (%d MB)",
				w, h, time.Since(start).Seconds(), a.Bytes()>>20))
		}
		return a, err
	}
	started := false
	next := func(w, h int, keys []string) (compose.Draw, error) {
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
				sh.Feed(b)
			default:
				break drain
			}
		}
		// Keys from the window, then from the terminal.
		now := time.Now()
		for _, k := range keys {
			if a, ok := control.ForKey(k); ok && sh.Act(a, now) {
				return compose.Draw{}, screen.ErrQuit
			}
		}
	actions:
		for {
			select {
			case a := <-actions:
				if sh.Act(a, now) {
					return compose.Draw{}, screen.ErrQuit
				}
			default:
				break actions
			}
		}
		t := player.Position().Seconds()
		d := sh.Frame(t, w, h)
		st := sh.Status(now)
		current.Store(&st)
		if !player.IsPlaying() && t > 0 {
			return compose.Draw{}, ebiten.Termination // the recording ended
		}
		return d, nil
	}

	game, err := screen.NewGame(prepare, next)
	if err != nil {
		return err
	}
	termDone := make(chan struct{})
	if term != nil {
		go func() {
			_, _ = term.Run()
			close(termDone)
		}()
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
	if term != nil {
		term.Quit()
		<-termDone
		for _, line := range takeLog() {
			fmt.Println(line)
		}
	}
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
