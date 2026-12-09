// Package status is nltl-live's terminal status: what is playing, how the
// clock follows the music, and the live controls' settings, redrawn about
// ten times a second in the terminal that started it (Bubble Tea). Keys
// typed there are actions, as in the visuals' window. See docs/live.md,
// "Controls and status".
package status

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/control"
)

// Snapshot is everything the status shows, at one moment. Bars are as the
// clock counts them.
type Snapshot struct {
	// Set is the Set file's path.
	Set string

	// Scene is the current scene's place (from 0) among Scenes, and Look
	// its layout, grade and motion.
	Scene, Scenes   int
	SceneName, Look string
	// Next is the name of the scene that comes next, "" if it isn't known
	// (a shuffle) or there is none; NextAt is the bar it's due at, NaN if
	// it isn't (held, or the end of a Set that holds there).
	Next   string
	NextAt float64
	Hold   bool

	Mode clock.Mode
	// BPM is the clock's tempo now; FreeBPM the one free time drifts
	// around.
	BPM, FreeBPM float64
	// Contrast is the tracker's confidence in the beat (about 1 for none,
	// 5–10 for a steady one).
	Contrast float64
	Bar      float64
	// Factor, Tapped and HalfBeat are the clock's manual adjustments.
	Factor           float64
	Tapped, HalfBeat bool

	// Source is where the audio comes from (a recording or an input);
	// Position how far into it. InputLost is true while a live input is
	// lost and being looked for.
	Source    string
	Position  float64
	InputLost bool
	// Level is the loudness of the last half second (RMS).
	Level float64

	Intensity float64
	Blackout  bool
	// TextAt is the bar of the text's next turn, NaN for no text;
	// TextShowing whether it shows now.
	TextAt      float64
	TextShowing bool

	// QuitArmed is true when one more Q quits.
	QuitArmed bool
}

const (
	defaultWidth = 76
	// levels is how many of the latest levels the meter shows.
	levels = 12
)

var (
	amber = lipgloss.NewStyle().Foreground(lipgloss.Color("3")) // the terminal's own yellow
	red   = lipgloss.NewStyle().Foreground(lipgloss.Color("1")) // and red
	bold  = lipgloss.NewStyle().Bold(true)
	faint = lipgloss.NewStyle().Faint(true)
)

// View draws s, with the latest levels (oldest first), at wall-clock time
// now, width columns wide (0 for a default).
func View(s Snapshot, recent []float64, now time.Time, width int) string {
	if width <= 0 {
		width = defaultWidth
	}
	var b strings.Builder
	line := func(format string, args ...any) {
		_, _ = fmt.Fprintf(&b, format, args...)
		b.WriteByte('\n')
	}
	rule := faint.Render(" " + strings.Repeat("─", max(10, width-2)))
	title := " nltl-live · " + filepath.Base(s.Set)
	clockNow := now.Format("15:04:05")
	line("%s%s%s", bold.Render(title), strings.Repeat(" ", max(1, width-len([]rune(title))-len(clockNow)-1)), clockNow)
	line("%s", rule)

	line(" %s  %d/%d  %-16s %s", bold.Render("SCENE"), s.Scene+1, s.Scenes, s.SceneName, s.Look)
	hold := "HOLD off"
	if s.Hold {
		hold = amber.Render("HOLD on")
	}
	line("        %-22s %-36s %s", "next: "+orDash(s.Next), when(s), hold)

	line(" %s  %s", bold.Render("CLOCK"), clockLine(s))
	if s.InputLost {
		line(" %s  %s", bold.Render("AUDIO"), red.Render(filepath.Base(s.Source)+" LOST: looking for it every 2 s"))
	} else {
		line(" %s  %-22s %s", bold.Render("AUDIO"), filepath.Base(s.Source)+" at "+minutes(s.Position), "level "+meter(recent))
	}

	text := "no text"
	switch {
	case s.TextShowing:
		text = "text showing"
	case !math.IsNaN(s.TextAt):
		text = fmt.Sprintf("text at bar %.0f", s.TextAt)
	}
	blackout := "blackout off"
	if s.Blackout {
		blackout = amber.Render("BLACKOUT on")
	}
	line(" %s   %-22s %-17s %s", bold.Render("LOOK"), fmt.Sprintf("intensity %.0f%%", s.Intensity*100), blackout, text)
	line("%s", rule)
	if s.QuitArmed {
		line(" %s", amber.Render("press Q again to quit"))
	} else {
		for _, h := range strings.Split(control.Help, "\n") {
			line(" %s", faint.Render(h))
		}
	}
	return b.String()
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// when says when the next scene is due.
func when(s Snapshot) string {
	switch {
	case s.Hold:
		return "held"
	case math.IsNaN(s.NextAt):
		return "stays on this scene"
	}
	in := max(0, s.NextAt-s.Bar)
	if s.Mode == clock.Free {
		return fmt.Sprintf("in %.0f bars", math.Ceil(in))
	}
	return fmt.Sprintf("in %.0f bars (phrase at bar %.0f)", math.Ceil(in), s.NextAt)
}

func clockLine(s Snapshot) string {
	var parts []string
	switch s.Mode {
	case clock.Free:
		parts = append(parts, fmt.Sprintf("FREE · drifting around %.0f, now %5.1f BPM", s.FreeBPM*s.Factor, s.BPM))
	default:
		parts = append(parts, fmt.Sprintf("%-8s %5.1f BPM", strings.ToUpper(s.Mode.String()), s.BPM))
	}
	switch {
	case s.Factor > 1:
		parts = append(parts, "×2")
	case s.Factor < 1 && s.Factor > 0:
		parts = append(parts, "÷2")
	}
	if s.Tapped {
		parts = append(parts, "tapped")
	}
	if s.HalfBeat {
		parts = append(parts, "½ beat")
	}
	parts = append(parts, fmt.Sprintf("confidence %4.1f %s", s.Contrast, bar(s.Contrast/10, 10)), fmt.Sprintf("bar %.1f", s.Bar))
	out := strings.Join(parts, "  ")
	switch {
	case s.InputLost:
		return red.Render(out)
	case s.Mode == clock.Coasting:
		return amber.Render(out)
	}
	return out
}

// bar is a meter n cells wide, filled to x (0–1).
func bar(x float64, n int) string {
	full := int(math.Round(min(1, max(0, x)) * float64(n)))
	return strings.Repeat("█", full) + strings.Repeat("░", n-full)
}

// meter shows the latest levels as a sparkline, from -48 dB to full scale.
func meter(recent []float64) string {
	const steps = "▁▂▃▄▅▆▇█"
	cells := []rune(steps)
	if len(recent) > levels {
		recent = recent[len(recent)-levels:]
	}
	var b strings.Builder
	for _, l := range recent {
		db := -48.0
		if l > 0 {
			db = max(-48, 20*math.Log10(l))
		}
		i := int(math.Round((db + 48) / 48 * float64(len(cells)-1)))
		b.WriteRune(cells[min(len(cells)-1, max(0, i))])
	}
	return b.String()
}

// minutes is seconds as m:ss.
func minutes(seconds float64) string {
	s := int(max(0, seconds))
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// Refresh is how often the status is redrawn.
const Refresh = 100 * time.Millisecond

// Model is the Bubble Tea program: every Refresh it takes a Snapshot from
// get and redraws, prints the log's new lines above the status, and it
// sends the actions of keys typed in the terminal.
type Model struct {
	get    func() Snapshot
	log    func() []string
	send   func(control.Action)
	snap   Snapshot
	levels []float64
	width  int
}

// NewModel shows what get gives, prints the lines log gives (each only
// once), and sends the terminal's keys' actions to send. All three are
// called on Bubble Tea's goroutine.
func NewModel(get func() Snapshot, log func() []string, send func(control.Action)) Model {
	return Model{get: get, log: log, send: send, snap: get()}
}

type tick struct{}

func refresh() tea.Cmd { return tea.Tick(Refresh, func(time.Time) tea.Msg { return tick{} }) }

func (m Model) Init() tea.Cmd { return refresh() }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tick:
		m.snap = m.get()
		m.levels = append(m.levels, m.snap.Level)
		if len(m.levels) > levels {
			m.levels = m.levels[len(m.levels)-levels:]
		}
		if lines := m.log(); len(lines) > 0 {
			return m, tea.Batch(tea.Println(strings.Join(lines, "\n")), refresh())
		}
		return m, refresh()
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			m.send(control.QuitNow)
		} else if a, ok := control.ForKey(msg.String()); ok {
			m.send(a)
		}
	case tea.WindowSizeMsg:
		m.width = msg.Width
	}
	return m, nil
}

func (m Model) View() string { return View(m.snap, m.levels, time.Now(), m.width) }
