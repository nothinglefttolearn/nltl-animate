// Package show runs a Set as it plays: the audio heard so far moves the
// clock, the director says what's on screen, the live controls' actions
// act on both, and the terminal gets a log and a status. It knows nothing
// about windows or speakers; `nltl-live play` feeds it audio and keys and
// draws its frames.
package show

import (
	"fmt"
	"strings"
	"time"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/compose"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/control"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/director"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/follow"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/state"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/status"
)

// Logger takes a line for the terminal's log, at t seconds into the audio.
type Logger func(t float64, line string)

// Show is a Set being played. It is not safe for concurrent use: everything
// happens on the goroutine that draws.
type Show struct {
	set     *set.Set
	source  string
	follow  *follow.Follower
	dir     *director.Director
	players *compose.Players
	log     Logger

	quit    control.Quitter
	pending []control.Action

	t            float64
	st           clock.State
	now          director.Now
	lastMode     clock.Mode
	lastInstance int
	lastTapped   bool
	// bpm is the last tempo the clock kept with a beat (0: none yet).
	bpm float64
}

// New plays s, with the audio from source (a file name or an input's name,
// for the status), logging to log.
func New(s *set.Set, source string, log Logger) (*Show, error) {
	f, err := follow.New(s.Beat, s.Clock)
	if err != nil {
		return nil, err
	}
	return &Show{
		set: s, source: source, follow: f, log: log,
		dir: director.New(s), players: compose.NewPlayers(s),
		lastMode: clock.Mode(-1),
	}, nil
}

// Ready tells the show which scenes' images are loaded: it only moves to
// those (see director.Director.Ready).
func (sh *Show) Ready(ready func(scene int) bool) { sh.dir.Ready(ready) }

// Resume carries on from a saved state: its scene, hold, blackout and
// intensity. Call it before the first Frame. (Its tempo is for the Set's
// free time, set before New.)
func (sh *Show) Resume(st state.State) {
	sh.dir.Resume(st.Scene, st.Hold, st.Blackout, st.Intensity)
	sh.bpm = st.BPM
}

// State is the show as of the last Frame, to save for a resume.
func (sh *Show) State() state.State {
	ctl := sh.dir.Controls()
	return state.State{Set: sh.set.Path, Scene: sh.now.Scene, Hold: ctl.Hold, Blackout: ctl.Blackout, Intensity: ctl.Intensity, BPM: sh.bpm}
}

// Feed adds mono audio at beat.SampleRate, following what came before.
func (sh *Show) Feed(samples []float32) { sh.follow.Feed(samples) }

// Missing is how many samples of the audio up to t haven't arrived yet.
func (sh *Show) Missing(t float64) int { return sh.follow.Missing(t) }

// Act takes an action, at wall-clock time at. It reports whether to quit:
// at once for QuitNow, on the second Quit within control.QuitWithin.
// Everything else takes effect in the next Frame.
func (sh *Show) Act(a control.Action, at time.Time) bool {
	switch a {
	case control.QuitNow:
		return true
	case control.Quit:
		return sh.quit.Press(at)
	}
	sh.pending = append(sh.pending, a)
	return false
}

// Frame moves on to t seconds into the audio (it must not go backwards) and
// says what to draw on a w x h output.
func (sh *Show) Frame(t float64, w, h int) compose.Draw {
	sh.t = t
	st := sh.follow.At(t)
	// Actions come after the clock has moved, so a tap or beat one is timed
	// at this frame. The clock's take effect from the next frame, the
	// director's now.
	for _, a := range sh.pending {
		sh.apply(a)
	}
	sh.pending = sh.pending[:0]
	now := sh.dir.At(st)
	sh.st, sh.now = st, now
	if st.Mode != clock.Free {
		sh.bpm = st.Rate * 60
	}
	if b := sh.dir.Blocked(); b >= 0 {
		sh.log(t, fmt.Sprintf("scene %d/%d %q is still loading", b+1, len(sh.set.Scenes), sh.set.Scenes[b].Name))
	}

	if st.Mode != sh.lastMode {
		sh.lastMode = st.Mode
		sh.log(t, fmt.Sprintf("%-8s %.1f BPM", st.Mode, st.Rate*60))
	}
	if st.Tapped != sh.lastTapped {
		sh.lastTapped = st.Tapped
		if !st.Tapped {
			sh.log(t, "the tracker takes over from the taps")
		}
	}
	if now.Instance != sh.lastInstance {
		sh.lastInstance = now.Instance
		sh.log(t, fmt.Sprintf("scene %d/%d %q", now.Scene+1, len(sh.set.Scenes), sh.set.Scenes[now.Scene].Name))
	}
	return sh.players.Draw(now, st, w, h)
}

func (sh *Show) apply(a control.Action) {
	c := sh.follow.Clock()
	switch a {
	case control.Next:
		sh.dir.Next()
	case control.Previous:
		sh.dir.Previous()
	case control.Hold:
		sh.dir.ToggleHold()
		sh.log(sh.t, onOff("hold", sh.dir.Controls().Hold))
	case control.Blackout:
		sh.dir.ToggleBlackout()
		sh.log(sh.t, onOff("blackout", sh.dir.Controls().Blackout))
	case control.Text:
		sh.dir.ShowText()
	case control.IntensityUp:
		sh.dir.Intensity(1)
	case control.IntensityDown:
		sh.dir.Intensity(-1)
	case control.TempoDouble:
		c.Double()
		sh.log(sh.t, "tempo ×2")
	case control.TempoHalf:
		c.Half()
		sh.log(sh.t, "tempo ÷2")
	case control.Tap:
		c.Tap(sh.t)
	case control.BeatOne:
		c.BeatOne()
		sh.log(sh.t, "beat one")
	case control.HalfBeat:
		c.HalfBeat()
		sh.log(sh.t, "half a beat over")
	default:
	}
}

func onOff(what string, on bool) string {
	if on {
		return what + " on"
	}
	return what + " off"
}

// Status is what the terminal status shows, as of the last Frame, at
// wall-clock time at.
func (sh *Show) Status(at time.Time) status.Snapshot {
	s := sh.set
	cur := s.Scenes[sh.now.Scene]
	ctl := sh.dir.Controls()
	snap := sh.follow.Snapshot()
	out := status.Snapshot{
		Set:    s.Path,
		Scene:  sh.now.Scene,
		Scenes: len(s.Scenes), SceneName: cur.Name,
		Look:     strings.Join([]string{cur.Layout, cur.Grade.Name, cur.Motion.Name}, " · "),
		Hold:     ctl.Hold,
		Mode:     sh.st.Mode,
		BPM:      sh.st.Rate * 60,
		FreeBPM:  s.Clock.FreeBPM,
		Contrast: snap.Contrast,
		Bar:      sh.st.Bar,
		Factor:   sh.st.Factor,
		Tapped:   sh.st.Tapped, HalfBeat: sh.st.HalfBeat,
		Source: sh.source, Position: sh.t, Level: snap.Level,
		Intensity: ctl.Intensity, Blackout: ctl.Blackout,
		TextAt:      sh.dir.TextDue(),
		TextShowing: sh.now.TextAlpha > 0,
		QuitArmed:   sh.quit.Armed(at),
	}
	next, nextAt := sh.dir.Upcoming()
	out.NextAt = nextAt
	if next >= 0 {
		out.Next = s.Scenes[next].Name
	}
	return out
}
