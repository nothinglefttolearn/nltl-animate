// Package clock is nltl-live's one source of time: a position in beats
// that everything that moves runs from. It follows the beat tracker when
// it is confident (locked), keeps going through short breaks (coasting),
// and drifts around a loose tempo of its own when there is no beat (free).
// Whatever happens, the position only moves forward and never jumps. See
// docs/adr/0004-one-clock-locked-and-free.md and docs/live.md, "The clock".
package clock

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/beat"
)

// Mode is which kind of time the clock is keeping.
type Mode int

const (
	// Free: no confident beat. The clock drifts around Config.FreeBPM.
	Free Mode = iota
	// Locked: following the tracked tempo and easing onto its beat grid.
	Locked
	// Coasting: the beat was just lost; keeping the last tempo for a while.
	Coasting
)

func (m Mode) String() string {
	switch m {
	case Free:
		return "free"
	case Locked:
		return "locked"
	case Coasting:
		return "coasting"
	}
	return fmt.Sprintf("Mode(%d)", int(m))
}

const (
	beatsPerBar = 4
	// lockBars is how long the tracker must be confident before the clock
	// locks, so a few stray kicks don't count.
	lockBars = 2
	// coastBars is how long the clock keeps the last tempo after losing the
	// beat before it goes free, so a short break changes nothing.
	coastBars = 4

	// glideSeconds is the time constant with which the tempo follows its
	// target: about 95% of a change in three of them.
	glideSeconds = 1.0
	// freeFadeSeconds is how long the free weight takes from 0 to 1.
	freeFadeSeconds = 2.0

	// correctionGain is how much of the phase error is made up per beat
	// while locked, and maxCorrection the most the tempo is bent to do it
	// (as a fraction), so even half a beat off eases in over a few bars.
	correctionGain = 0.25
	maxCorrection  = 0.08

	// sameTempo is how close two tempos are, as a fraction, to count as the
	// same: a manual tempo stays until the tracker's moves further than this
	// from where it was (a new track), and a tapped one hands over to the
	// tracker once they agree this closely.
	sameTempo = 0.03
	// tapGap ends a run of taps: a longer pause starts a new one.
	tapGap = 2.0
	// minTaps is how many taps set a tempo, and maxTaps how many of the
	// latest are fitted.
	minTaps, maxTaps = 4, 8
	// gridJump is how far, in beats, the tracker's grid has to move between
	// snapshots to count as placed afresh rather than nudged.
	gridJump = 0.2
)

// Config is the Set's settings for the clock.
type Config struct {
	// FreeBPM is the loose tempo free time drifts around.
	FreeBPM float64
	// Wander is how far free time drifts from FreeBPM, as a fraction
	// (0.25 is ±25%).
	Wander float64
	// Offset shows beats this many seconds early, to make up for the delay
	// between the music and the picture (audio interface, analysis,
	// projector).
	Offset float64
	// Seed picks the free drift.
	Seed uint64
}

func DefaultConfig() Config {
	return Config{FreeBPM: 100, Wander: 0.25}
}

func (c Config) Validate() error {
	var problems []error
	if c.FreeBPM < 20 || c.FreeBPM > 300 {
		problems = append(problems, fmt.Errorf("free_bpm must be between 20 and 300, got %g", c.FreeBPM))
	}
	if c.Wander < 0 || c.Wander > 0.9 {
		problems = append(problems, fmt.Errorf("wander must be between 0 and 90%%, got %g%%", c.Wander*100))
	}
	if math.Abs(c.Offset) > 1 {
		problems = append(problems, fmt.Errorf("offset must be within ±1000 ms, got %g ms", c.Offset*1000))
	}
	return errors.Join(problems...)
}

// State is the clock at one moment.
type State struct {
	// T is the time this state is for, in seconds on the tracker's
	// timeline.
	T float64
	// Beat is the position in beats since the start. It only ever
	// increases, and never jumps.
	Beat float64
	// Rate is how fast Beat is moving, in beats per second (BPM/60).
	Rate float64
	Mode Mode
	// FreeWeight fades between 0 (locked) and 1 (free) over a couple of
	// seconds: scenes use it to blend to their free motion and fade the
	// pulse out. Coasting holds it where it was.
	FreeWeight float64
	// Bar is the position in bars, counted from where the beat was when the
	// clock last locked from free (before that, from the start). Whole bars
	// fall on the tracker's beats once locked.
	Bar float64
	// PhaseError is how far, in beats (-0.5 to 0.5), the clock is from the
	// tracker's beat grid while locked; 0 otherwise.
	PhaseError float64
	// Epoch counts the times bars were counted afresh (a lock from free,
	// BeatOne), so whoever counts phrases knows a jump in Bar is not a
	// boundary being crossed.
	Epoch int

	// Manual adjustments in effect: Factor is the tempo multiplier from
	// Double and Half (1 for none), Tapped is true while a tapped tempo
	// stands in for the tracker's, and HalfBeat while the grid is moved
	// half a beat.
	Factor   float64
	Tapped   bool
	HalfBeat bool
}

// Clock turns tracker Snapshots into a smooth State. Feed it every Snapshot
// (Observe) and ask for the State at each frame (Advance), on the same
// timeline: seconds since the tracker started listening.
type Clock struct {
	cfg Config

	t, beat, base float64 // base: the tempo (beats per second) before phase correction
	mode          Mode
	freeWeight    float64
	barOrigin     float64
	coastFrom     float64 // beat at which coasting began

	correction      float64 // the last step's phase correction, as a fraction of the tempo
	snap            beat.Snapshot
	confidentSince  float64 // snapshot time confidence began; <0 when not confident
	noisePhases     [3]float64
	phaseError      float64
	haveObservation bool
	epoch           int

	// Manual adjustments (see Double, Tap, BeatOne, HalfBeat).
	factor     float64 // tempo multiplier: 0.5, 1 or 2
	factorFrom float64 // the tracker's tempo when the factor was set
	// odd is whether the tracker's latest beat is an off-beat of the half
	// tempo, while the factor is 0.5.
	odd        bool
	tap        *tapped
	taps       []float64 // the current run of taps
	shift      float64   // added to the grid's phase: 0 or 0.5 beat
	userOrigin bool      // BeatOne in free time: keep its bars at the next lock
}

// tapped is a tempo and grid from tapping along.
type tapped struct {
	bpm, beatAt float64
	from        float64 // the tracker's tempo when it was tapped
}

func New(cfg Config) (*Clock, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	rng := rand.New(rand.NewPCG(cfg.Seed, 0x636c6f636b))                //nolint:gosec // visual randomness, not security
	c := &Clock{cfg: cfg, confidentSince: -1, freeWeight: 1, factor: 1} // it starts free
	for i := range c.noisePhases {
		c.noisePhases[i] = rng.Float64()
	}
	c.base = c.freeRate(0)
	return c, nil
}

// Observe takes the tracker's latest Snapshot.
func (c *Clock) Observe(s beat.Snapshot) {
	if s.Confident && s.BPM > 0 {
		c.release(s)
	}
	if c.snap.BPM > 0 && s.BPM > 0 {
		// Count the tracker's beats since the last snapshot, so the half
		// tempo keeps its own beats.
		if n := math.Round((s.BeatAt - c.snap.BeatAt) * c.snap.BPM / 60); math.Mod(n, 2) != 0 {
			c.odd = !c.odd
		}
	}
	if s.Confident && s.BPM > 0 {
		if c.confidentSince < 0 {
			c.confidentSince = s.At
		}
	} else {
		c.confidentSince = -1
	}
	c.snap = s
	c.haveObservation = true
}

// release ends manual adjustments the confident snapshot s makes
// unnecessary or out of date.
func (c *Clock) release(s beat.Snapshot) {
	moved := func(from float64) bool { return !near(s.BPM, from) }
	if c.factor != 1 && moved(c.factorFrom) {
		c.factor = 1 // a new track
	}
	if t := c.tap; t != nil {
		switch {
		case near(s.BPM, t.bpm):
			// The tracker agrees, and is more precise: it takes over. Keep
			// the beat where the taps put it, if the tracker's grid is on the
			// off-beat of it.
			c.tap = nil
			c.shift = 0
			if d := wrap((t.beatAt - s.BeatAt) * s.BPM / 60); math.Abs(d) > 0.25 {
				c.shift = 0.5
			}
		case moved(t.from):
			c.tap, c.shift = nil, 0 // a new track
		}
		return
	}
	// The tracker placing its grid afresh (after a breakdown, say) may put
	// it right this time: a half-beat correction no longer applies.
	if c.shift != 0 && c.snap.BPM > 0 && c.snap.Confident {
		if d := wrap((s.BeatAt - c.snap.BeatAt) * c.snap.BPM / 60); math.Abs(d) > gridJump {
			c.shift = 0
		}
	}
}

// near reports whether tempo a is within sameTempo of b.
func near(a, b float64) bool { return b > 0 && math.Abs(a-b) <= sameTempo*b }

func wrap(x float64) float64 { return x - math.Round(x) }

// Double doubles the tempo the clock follows, or undoes Half. It lasts until
// the tracker's tempo moves away from where it was (a new track).
func (c *Clock) Double() { c.setFactor(min(2, c.factor*2)) }

// Half halves the tempo the clock follows, or undoes Double.
func (c *Clock) Half() { c.setFactor(max(0.5, c.factor/2)) }

func (c *Clock) setFactor(f float64) {
	c.factor = f
	c.factorFrom = c.snap.BPM
	if f < 1 {
		// Of the tracker's beats, take every other one: the ones nearer the
		// clock's own beats, so it has less to catch up.
		c.odd = false
		even := math.Abs(c.errorFromGrid())
		c.odd = true
		if math.Abs(c.errorFromGrid()) >= even {
			c.odd = false
		}
	}
}

// Tap is a tap along with the beat at time t. From the fourth tap in a row
// (each within tapGap of the last), the clock follows the tapped tempo and
// beat instead of the tracker's, and locks to it straight away. That lasts
// until the tracker is confident of the same tempo (it is more precise, so
// it takes over), or of a tempo away from where it was (a new track).
func (c *Clock) Tap(t float64) {
	if n := len(c.taps); n > 0 && (t-c.taps[n-1] > tapGap || t <= c.taps[n-1]) {
		c.taps = c.taps[:0]
	}
	c.taps = append(c.taps, t)
	if len(c.taps) > maxTaps {
		c.taps = c.taps[len(c.taps)-maxTaps:]
	}
	if len(c.taps) < minTaps {
		return
	}
	// The straight line through the taps: its slope is the beat's length.
	n := float64(len(c.taps))
	var si, st, sii, sit float64
	for i, tt := range c.taps {
		x := float64(i)
		si, st, sii, sit = si+x, st+tt, sii+x*x, sit+x*tt
	}
	period := (n*sit - si*st) / (n*sii - si*si)
	bpm := 60 / period
	if bpm < 30 || bpm > 300 {
		return
	}
	last := (st-period*si)/n + period*(n-1)
	c.tap = &tapped{bpm: bpm, beatAt: last, from: c.snap.BPM}
	c.factor, c.shift = 1, 0
}

// BeatOne says the beat now is the first of a bar (and of a phrase): bars
// are counted afresh from the nearest beat. In free time there are no beats
// to snap to, so they count from this exact moment, and the clock keeps
// that when it next locks.
func (c *Clock) BeatOne() {
	switch c.mode {
	case Locked:
		c.barOrigin = math.Round(c.beat + c.errorFromGrid())
	case Coasting:
		c.barOrigin = math.Round(c.beat)
	case Free:
		c.barOrigin = c.beat
		c.userOrigin = true
	}
	c.epoch++
}

// HalfBeat moves the beat grid half a beat (or back), for a track whose
// beat the tracker found on the off-beat. The clock eases over to it as to
// any other phase error. It lasts until the tracker places its grid afresh.
func (c *Clock) HalfBeat() { c.shift = 0.5 - c.shift }

// Advance moves the clock to time t and returns its State there. t must not
// go backwards; an earlier t is treated as no time passing.
func (c *Clock) Advance(t float64) State {
	dt := max(0, t-c.t)

	// Decide everything for this step at the start of it, where the beat
	// and the time agree, then move both to t.
	c.updateMode()

	// While the tracker is confident but the clock hasn't locked yet (the
	// lockBars it must hold first), free time already moves towards the
	// tracker's tempo and grid, so it is in time by the moment it locks
	// instead of catching up for bars after. If the beat was a false alarm,
	// free time drifts back, which looks like any other drift.
	arming := c.mode == Free && c.confident()
	target := c.base
	switch {
	case c.mode == Locked, arming:
		target = c.bpm() / 60
	case c.mode == Free:
		target = c.freeRate(c.t) * c.factor
	default: // coasting: keep the tempo it had
	}
	c.base += (target - c.base) * (1 - math.Exp(-dt/glideSeconds))

	correction := 0.0
	if c.mode == Locked || arming {
		err := c.errorFromGrid()
		// About half a beat off, the short way round flips between catching
		// up and holding back as the error crosses ±0.5, which would swing
		// the speed by twice maxCorrection. Keep going the way it was until
		// it's close.
		if math.Abs(err) > 0.35 && c.correction != 0 && math.Signbit(err) != math.Signbit(c.correction) {
			err -= math.Copysign(1, err)
		}
		correction = max(-maxCorrection, min(maxCorrection, correctionGain*err))
	}
	c.correction = correction
	rate := c.base * (1 + correction)
	c.beat += rate * dt
	c.t += dt

	c.phaseError = 0
	if c.mode == Locked {
		c.phaseError = c.errorFromGrid()
	}

	fade := dt / freeFadeSeconds
	switch c.mode {
	case Free:
		c.freeWeight = min(1, c.freeWeight+fade)
	case Locked:
		c.freeWeight = max(0, c.freeWeight-fade)
	case Coasting:
	}

	return State{
		T:          c.t,
		Beat:       c.beat,
		Rate:       rate,
		Mode:       c.mode,
		FreeWeight: c.freeWeight,
		Bar:        (c.beat - c.barOrigin) / beatsPerBar,
		PhaseError: c.phaseError,
		Epoch:      c.epoch,
		Factor:     c.factor,
		Tapped:     c.tap != nil,
		HalfBeat:   c.shift != 0,
	}
}

// bpm and beatAt are the grid the clock follows: tapped, or the tracker's,
// times the factor.
func (c *Clock) bpm() float64 {
	if c.tap != nil {
		return c.tap.bpm * c.factor
	}
	return c.snap.BPM * c.factor
}

func (c *Clock) beatAt() float64 {
	if c.tap != nil {
		return c.tap.beatAt
	}
	if c.factor < 1 && c.odd && c.snap.BPM > 0 {
		return c.snap.BeatAt - 60/c.snap.BPM
	}
	return c.snap.BeatAt
}

func (c *Clock) confident() bool {
	return c.tap != nil || c.haveObservation && c.snap.Confident && c.snap.BPM > 0
}

func (c *Clock) updateMode() {
	switch c.mode {
	case Free:
		// A tapped beat is deliberate: it locks straight away.
		if c.tap != nil || c.confident() && c.snap.At-c.confidentSince >= lockBars*beatsPerBar*60/c.snap.BPM {
			c.mode = Locked
			err := c.errorFromGrid()
			if c.userOrigin {
				// Keep the bars BeatOne set, snapped to the nearest beat.
				c.barOrigin = math.Round(c.barOrigin + err)
			} else {
				// Count bars from the grid's latest beat, in the clock's
				// beats: where the clock will be on that beat once the phase
				// error is made up.
				c.barOrigin = math.Round(c.beat + err - c.gridPhase())
			}
			c.userOrigin = false
			c.epoch++
		}
	case Locked:
		if !c.confident() {
			c.mode = Coasting
			c.coastFrom = c.beat
		}
	case Coasting:
		switch {
		case c.confident():
			c.mode = Locked
		case c.beat-c.coastFrom >= coastBars*beatsPerBar:
			c.mode = Free
		}
	}
}

// gridPhase is how far through a beat the tracker's grid is at the clock's
// time, shifted early by the offset: 0 on a beat.
func (c *Clock) gridPhase() float64 {
	beats := (c.t+c.cfg.Offset-c.beatAt())*c.bpm()/60 + c.shift
	return beats - math.Floor(beats)
}

// errorFromGrid is how far the clock's beat is behind the grid's, in beats,
// the short way round (-0.5 to 0.5).
func (c *Clock) errorFromGrid() float64 {
	d := c.gridPhase() - (c.beat - math.Floor(c.beat))
	return d - math.Round(d)
}

// freeRate is free time's tempo at t, in beats per second: FreeBPM bent by
// up to Wander, by a smooth drift of three slow waves that never quite
// repeat.
func (c *Clock) freeRate(t float64) float64 {
	periods := [3]float64{13.7, 19.3, 29.9} // seconds
	var n float64
	for i, p := range periods {
		n += math.Sin(2 * math.Pi * (t/p + c.noisePhases[i]))
	}
	return c.cfg.FreeBPM / 60 * (1 + c.cfg.Wander*n/3)
}
