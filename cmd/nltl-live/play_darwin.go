//go:build darwin

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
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
	"github.com/nothinglefttolearn/nltl-animate/internal/live/runlog"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/screen"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/show"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/state"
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
	// device is the live input, to look for again on resume.
	device() audioin.Device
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

func (r *recording) device() audioin.Device { return audioin.Device{} }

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
func (l *live) device() audioin.Device   { return l.in.Device() }
func (l *live) close() error             { return l.in.Close() }

func runPlay(o playOptions) error {
	s := o.set
	font, warn := sansFont(s)
	if warn != "" {
		fmt.Println(warn)
		s.Text = nil
	}
	file := openLog()
	defer func() { _ = file.Close() }()
	setPath, err := filepath.Abs(o.setPath)
	if err != nil {
		return err
	}

	// After a crash: where it was.
	var resumed *state.State
	statePath, err := state.Path()
	if err != nil {
		statePath = "" // nowhere to save: no resume
	}
	if o.resume && statePath != "" {
		if st, err := state.Load(statePath); err == nil && st.Set == setPath {
			resumed = &st
			if st.BPM >= 20 && st.BPM <= 300 {
				s.Clock.FreeBPM = st.BPM // free time drifts around the last tempo
			}
		}
	}
	first := 0
	if resumed != nil && resumed.Scene >= 0 && resumed.Scene < len(s.Scenes) {
		first = resumed.Scene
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
	logf := func(t float64, line string) {
		fmt.Printf("%s  %s\n", clockTime(t), line)
		file.Line(clockTime(t) + "  " + line)
	}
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
			file.Line(clockTime(t) + "  " + line)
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
		inputLog := func(line string) { logf(time.Since(startedAt).Seconds(), line) }
		var in *audioin.Input
		if resumed != nil && resumed.InputUID != "" {
			// Even if it isn't there now: it's looked for.
			in = audioin.Resume(b, audioin.Device{UID: resumed.InputUID, Name: resumed.InputName}, inputLog)
		} else if in, err = audioin.Open(b, o.input, inputLog); err != nil {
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
	if resumed != nil {
		sh.Resume(*resumed)
		logf(0, fmt.Sprintf("resumed after a crash, at scene %d/%d %q", first+1, len(s.Scenes), s.Scenes[first].Name))
	} else if o.resume {
		logf(0, "resumed after a crash, from the start (no saved state for this Set)")
	}
	firstStatus := sh.Status(time.Now())
	current.Store(&firstStatus)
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

	// Live, the state is saved whenever it changes (and every 10 s for the
	// tempo), off the drawing thread.
	saves := make(chan state.State, 1)
	savingDone := make(chan struct{})
	go func() {
		defer close(savingDone)
		for st := range saves {
			if err := state.Save(statePath, st); err != nil {
				logf(0, "couldn't save the state: "+err.Error())
			}
		}
	}()
	var lastSaved state.State
	var lastSaveAt time.Time
	save := func(now time.Time) {
		if !o.live() || statePath == "" {
			return
		}
		st := sh.State()
		st.Set = setPath
		d := src.device()
		st.InputUID, st.InputName = d.UID, d.Name
		bpm := st.BPM
		st.BPM = lastSaved.BPM // compared without the tempo
		if st == lastSaved && now.Sub(lastSaveAt) < 10*time.Second {
			return
		}
		st.BPM = bpm
		lastSaved, lastSaveAt = st, now
		st.Saved = now
		select {
		case <-saves: // an older one not written yet: this replaces it
		default:
		}
		saves <- st
	}

	var loadStart time.Time
	prepare := func(w, h int, to assets.Loaded) error {
		loadStart = time.Now()
		return assets.Each(s, w, h, font, first, to)
	}
	frames := runlog.Frames{Memory: memoryInUse}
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
		save(now)
		if line, ok := frames.Frame(now); ok {
			logf(t, line)
		}
		if src.ended(t) {
			return compose.Draw{}, ebiten.Termination // the recording ended
		}
		return d, nil
	}

	game, err := screen.NewGame(prepare, next, len(s.Scenes), first)
	if err != nil {
		_ = src.close()
		return err
	}
	sh.Ready(game.Loaded)
	game.Done = func(err error) {
		if err != nil {
			logf(0, "some scenes won't show: "+err.Error())
			return
		}
		logf(0, fmt.Sprintf("loaded every scene's images in %.1f s", time.Since(loadStart).Seconds()))
	}
	// A panic while drawing goes to the log with the show's state, so it
	// can be reproduced at home. (The supervisor then restarts the player.)
	crash := func(r any) {
		var snap any
		if c := current.Load(); c != nil {
			snap = c
		}
		file.Crash(r, debug.Stack(), snap)
		if term != nil {
			term.Kill() // the terminal as it was
		}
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
	err = ebiten.RunGame(guarded{game, crash})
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
	if err != nil {
		err = playingError{err}
	}
	close(saves)
	<-savingDone
	file.Line(frames.Summary())
	fmt.Printf("played %s\n", clockTime(time.Since(start).Seconds()))
	return err
}

// guarded is the game, with panics in Update and Draw handed to crash
// before they end the program.
type guarded struct {
	*screen.Game
	crash func(any)
}

func (g guarded) Update() error {
	defer g.recover()
	return g.Game.Update()
}

func (g guarded) Draw(screen *ebiten.Image) {
	defer g.recover()
	g.Game.Draw(screen)
}

func (g guarded) recover() {
	if r := recover(); r != nil {
		g.crash(r)
		panic(r)
	}
}

// memoryInUse is the memory the Go runtime holds from the system and hasn't
// given back.
func memoryInUse() uint64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.Sys - m.HeapReleased
}
