// Package supervise keeps nltl-live's player running at a gig: the player
// runs as a child process, and if it crashes it is started again with
// --resume, carrying on from its saved state. A crash shows the projector
// the display's desktop for a moment instead of ending the visuals for the
// night. See docs/live.md, "Reliability".
package supervise

import (
	"errors"
	"fmt"
	"time"
)

const (
	// MaxCrashes in Window is when it stops restarting: something is
	// broken for good, and restarting forever would hide it.
	MaxCrashes = 5
	Window     = time.Minute
	// Pause is the wait before a restart, so a crash that happens at once
	// doesn't spin.
	Pause = 500 * time.Millisecond
)

// Exit is how one run of the player ended.
type Exit struct {
	// Code is its exit code, or -1 if a signal ended it (Signal names it).
	Code   int
	Signal string
	// Err is set if it couldn't be started at all.
	Err error
}

func (e Exit) String() string {
	if e.Signal != "" {
		return "killed by " + e.Signal
	}
	return fmt.Sprintf("exit code %d", e.Code)
}

// Config is what Loop needs.
type Config struct {
	// Run runs the player once and waits for it: afresh, or resuming from
	// the saved state.
	Run func(resume bool) Exit
	// Stopping reports whether the supervisor itself was asked to stop (an
	// interrupt or a terminate signal, passed on to the player), so its
	// exit isn't a crash.
	Stopping func() bool
	Log      func(string)
	Now      func() time.Time
	Sleep    func(time.Duration)
}

// ErrStartup is returned when the first run fails as the player does for
// a mistake in what it was given (exit code 1): it said why already, and
// trying again won't help.
var ErrStartup = errors.New("the player didn't start")

// Loop runs the player until it quits or can't be kept going.
func Loop(c Config) error {
	var crashes []time.Time
	resume := false
	for {
		e := c.Run(resume)
		switch {
		case e.Err != nil:
			return e.Err
		case e.Code == 0, c.Stopping != nil && c.Stopping():
			return nil
		case e.Signal == "interrupt" || e.Signal == "terminated":
			return nil // stopped on purpose, from outside
		case e.Code == 1 && !resume:
			return ErrStartup
		}
		now := c.Now()
		recent := crashes[:0]
		for _, t := range crashes {
			if now.Sub(t) < Window {
				recent = append(recent, t)
			}
		}
		recent = append(recent, now)
		crashes = recent
		if len(crashes) >= MaxCrashes {
			return fmt.Errorf("the player crashed %d times in %s (last: %s); not restarting it again. The log has the details", len(crashes), Window, e)
		}
		c.Log(fmt.Sprintf("the player crashed (%s): restarting it where it was", e))
		c.Sleep(Pause)
		resume = true
	}
}
