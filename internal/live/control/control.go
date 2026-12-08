// Package control names nltl-live's live controls (actions) and maps keys
// to them. The keyboard in either window, and later MIDI, triggers the same
// actions; see docs/live.md, "Controls and status".
package control

import (
	"fmt"
	"strings"
	"time"
)

// Action is one live control.
type Action int

const (
	// Next and Previous start the crossfade to the next or previous scene
	// now.
	Next Action = iota + 1
	Previous
	// Hold toggles hold: the current scene plays on until released.
	Hold
	// Blackout toggles a 2-beat fade to the background and back.
	Blackout
	// TempoDouble and TempoHalf double or halve the tempo followed.
	TempoDouble
	TempoHalf
	// Tap is a tap along with the beat: 4 or more set the tempo.
	Tap
	// BeatOne says the beat now is the first of a bar.
	BeatOne
	// HalfBeat moves the beat grid half a beat, for a track the tracker
	// followed on the off-beat.
	HalfBeat
	// Text shows the text now, for its usual bars.
	Text
	// IntensityUp and IntensityDown step intensity by 10%.
	IntensityUp
	IntensityDown
	// Quit quits when pressed twice within QuitWithin.
	Quit
	// QuitNow quits at once (Ctrl+C in the terminal).
	QuitNow
)

var names = map[Action]string{
	Next: "next", Previous: "previous", Hold: "hold", Blackout: "blackout",
	TempoDouble: "tempo_double", TempoHalf: "tempo_half", Tap: "tap",
	BeatOne: "beat_one", HalfBeat: "half_beat", Text: "text",
	IntensityUp: "intensity_up", IntensityDown: "intensity_down",
	Quit: "quit", QuitNow: "quit_now",
}

func (a Action) String() string {
	if n, ok := names[a]; ok {
		return n
	}
	return fmt.Sprintf("Action(%d)", int(a))
}

// keys are the keys for each action, as typed: a character, or "right" and
// "left" for the arrows. Letters work in either case.
var keys = map[string]Action{
	"right": Next, "left": Previous,
	"h": Hold, "b": Blackout,
	"]": TempoDouble, "[": TempoHalf,
	"t": Tap, "1": BeatOne, "2": HalfBeat, "n": Text,
	"=": IntensityUp, "+": IntensityUp, "-": IntensityDown,
	"q": Quit,
}

// ForKey is the action for a key, as typed: a character ("h", "]") or an
// arrow ("right", "left").
func ForKey(key string) (Action, bool) {
	a, ok := keys[strings.ToLower(key)]
	return a, ok
}

// Help is the keys, in two lines: the scenes and the look, then the clock.
const Help = "←/→ scene  H hold  B blackout  N text  -/= intensity  Q Q quit\n" +
	"[/] tempo ÷2/×2  T tap  1 beat one  2 half beat"

// QuitWithin is how soon the second Q has to follow the first.
const QuitWithin = 2 * time.Second

// Quitter asks for Q twice, so a stray press doesn't end a gig. The zero
// value is ready.
type Quitter struct {
	first time.Time
}

// Press is a press of Q at now: it reports whether to quit.
func (q *Quitter) Press(now time.Time) bool {
	if q.Armed(now) {
		return true
	}
	q.first = now
	return false
}

// Armed reports whether one more press would quit.
func (q *Quitter) Armed(now time.Time) bool {
	return !q.first.IsZero() && now.Sub(q.first) <= QuitWithin && !now.Before(q.first)
}
