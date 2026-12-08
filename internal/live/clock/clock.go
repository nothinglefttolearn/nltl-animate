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
}

func New(cfg Config) (*Clock, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	rng := rand.New(rand.NewPCG(cfg.Seed, 0x636c6f636b))     //nolint:gosec // visual randomness, not security
	c := &Clock{cfg: cfg, confidentSince: -1, freeWeight: 1} // it starts free
	for i := range c.noisePhases {
		c.noisePhases[i] = rng.Float64()
	}
	c.base = c.freeRate(0)
	return c, nil
}

// Observe takes the tracker's latest Snapshot.
func (c *Clock) Observe(s beat.Snapshot) {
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
		target = c.snap.BPM / 60
	case c.mode == Free:
		target = c.freeRate(c.t)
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
	}
}

func (c *Clock) confident() bool {
	return c.haveObservation && c.snap.Confident && c.snap.BPM > 0
}

func (c *Clock) updateMode() {
	switch c.mode {
	case Free:
		if c.confident() && c.snap.At-c.confidentSince >= lockBars*beatsPerBar*60/c.snap.BPM {
			c.mode = Locked
			// Count bars from the tracker's latest beat, in the clock's
			// beats: where the clock will be on that beat once the phase
			// error is made up.
			err := c.errorFromGrid()
			c.barOrigin = math.Round(c.beat + err - c.gridPhase())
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
	beats := (c.t + c.cfg.Offset - c.snap.BeatAt) * c.snap.BPM / 60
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
