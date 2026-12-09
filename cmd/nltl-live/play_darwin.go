//go:build darwin

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"

	"github.com/nothinglefttolearn/nltl-animate/internal/ffmpeg"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/audioin"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/compose"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/control"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/screen"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/show"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/status"
)

// playbackRate is the speakers' sample rate when rehearsing.
const playbackRate = 44100

var errStopped = errors.New("stopped")

// source is where the music comes from: a recording played through the
// speakers, or a live input.
type source interface {
	// name is the recording's or the input's, for the status.
	name() string
	// start begins playing (the recording), on the first frame.
	start()
	// take is the audio that has arrived since the last take: mono, at
	// beat.SampleRate.
	take() []float32
	// at is the frames' time at wall-clock time now: seconds into the
	// audio.
	at(now time.Time) float64
	// ended reports whether the music is over (only a recording ends).
	ended(t float64) bool
	// lost reports whether a live input is lost.
	lost() bool
	close() error
}

// recording plays a file through the speakers, and hands the tracker a
// second decoding of it.
type recording struct {
	path      string
	pcm       interface{ Close() error }
	player    *audio.Player
	blocks    chan []float32
	done      chan struct{}
	decodeErr chan error
}

func newRecording(path string) (*recording, error) {
	pcm, err := ffmpeg.PCMReader(path, playbackRate)
	if err != nil {
		return nil, err
	}
	player, err := audio.NewContext(playbackRate).NewPlayer(pcm)
	if err != nil {
		_ = pcm.Close()
		return nil, err
	}
	r := &recording{path: path, pcm: pcm, player: player,
		blocks: make(chan []float32, 64), done: make(chan struct{}), decodeErr: make(chan error, 1)}
	// The decoder runs ahead and waits when the channel is full.
	go func() {
		r.decodeErr <- ffmpeg.StreamMono(path, beat.SampleRate, func(b []float32) error {
			select {
			case r.blocks <- append([]float32(nil), b...):
				return nil
			case <-r.done:
				return errStopped
			}
		})
		close(r.blocks)
	}()
	return r, nil
}

func (r *recording) name() string { return filepath.Base(r.path) }
func (r *recording) start()       { r.player.Play() }
func (r *recording) lost() bool   { return false }

func (r *recording) take() []float32 {
	var out []float32
	for {
		select {
		case b, ok := <-r.blocks:
			if !ok {
				return out
			}
			out = append(out, b...)
		default:
			return out
		}
	}
}

func (r *recording) at(time.Time) float64 { return r.player.Position().Seconds() }
func (r *recording) ended(t float64) bool { return !r.player.IsPlaying() && t > 0 }

func (r *recording) close() error {
	r.player.PauseAndStopReading()
	close(r.done)
	_ = r.pcm.Close()
	select {
	case err := <-r.decodeErr:
		if err != nil && !errors.Is(err, errStopped) {
			return err
		}
	default:
	}
	return nil
}

// live listens to an audio input, its time paced by the audio arriving.
type live struct {
	in    *audioin.Input
	pacer audioin.Pacer
}

func (l *live) name() string             { return l.in.Name() }
func (l *live) start()                   {}
func (l *live) take() []float32          { return l.in.Take() }
func (l *live) at(now time.Time) float64 { return l.pacer.At(now, l.in.Seconds()) }
func (l *live) ended(float64) bool       { return false }
func (l *live) lost() bool               { return l.in.Lost() }
func (l *live) close() error             { return l.in.Close() }

func runPlay(o playOptions) error {
	s := o.set
	font, warn := sansFont(s)
	if warn != "" {
		fmt.Println(warn)
		s.Text = nil
	}

	// Where the picture goes: chosen before anything starts, so a wrong
	// --display stops here.
	monitors := ebiten.AppendMonitors(nil)
	mi, err := chooseDisplay(len(monitors), o.display, o.live())
	if err != nil {
		return err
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
	useTerm := isTerminal(os.Stdin) && isTerminal(os.Stdout)
	if useTerm {
		logf = func(t float64, line string) {
			logMu.Lock()
			defer logMu.Unlock()
			logLines = append(logLines, clockTime(t)+"  "+line)
		}
	}

	// The music.
	var src source
	startedAt := time.Now()
	if o.live() {
		b, err := audioin.CoreAudio()
		if err != nil {
			return err
		}
		in, err := audioin.Open(b, o.input, func(line string) { logf(time.Since(startedAt).Seconds(), line) })
		if err != nil {
			return err
		}
		src = &live{in: in}
	} else {
		r, err := newRecording(o.audio)
		if err != nil {
			return err
		}
		src = r
	}

	// The show logs through logf, whichever it ends up being. Its first
	// status is there before the terminal's status asks for one.
	sh, err := show.New(s, src.name(), func(t float64, line string) { logf(t, line) })
	if err != nil {
		_ = src.close()
		return err
	}
	first := sh.Status(time.Now())
	current.Store(&first)
	if useTerm {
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
	}

	// Awake for as long as this runs.
	if err := exec.Command("caffeinate", caffeinateArgs(os.Getpid())...).Start(); err != nil {
		logf(0, "couldn't keep the Mac awake (caffeinate): "+err.Error())
	}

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
			src.start()
			started = true
		}
		sh.Feed(src.take())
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
		t := src.at(now)
		d := sh.Frame(t, w, h)
		st := sh.Status(now)
		st.Source, st.InputLost = src.name(), src.lost()
		current.Store(&st)
		if src.ended(t) {
			return compose.Draw{}, ebiten.Termination // the recording ended
		}
		return d, nil
	}

	game, err := screen.NewGame(prepare, next)
	if err != nil {
		_ = src.close()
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
	ebiten.SetTPS(60)
	if mi >= 0 {
		ebiten.SetMonitor(monitors[mi])
		logf(0, fmt.Sprintf("on display %d, %q", mi+1, monitors[mi].Name()))
	}
	if o.live() || o.fullscreen {
		ebiten.SetFullscreen(true)
		ebiten.SetCursorMode(ebiten.CursorModeHidden)
	}
	start := time.Now()
	err = ebiten.RunGame(game)
	if errors.Is(err, screen.ErrQuit) {
		err = nil
	}
	if cerr := src.close(); cerr != nil && err == nil {
		err = cerr
	}
	if term != nil {
		term.Quit()
		<-termDone
		for _, line := range takeLog() {
			fmt.Println(line)
		}
	}
	fmt.Printf("played %s\n", clockTime(time.Since(start).Seconds()))
	return err
}
