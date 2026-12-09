package runlog

import (
	"fmt"
	"time"
)

const (
	// Slow is a frame that took long enough to show as a stutter: two
	// frames' time at 60 Hz.
	Slow = 33 * time.Millisecond
	// warmUp is how long after the start slow frames don't count (the
	// images still going to the GPU, say).
	warmUp = 10 * time.Second
	// reportEvery is how often Frames reports.
	reportEvery = time.Minute
)

// Frames keeps an eye on how smoothly frames come and how much memory is
// in use, for the log: a line every minute, and a summary at the end. A
// 2-hour run with no slow frame after warm-up and memory that doesn't grow
// is the soak test (docs/live.md, "Testing").
type Frames struct {
	// Memory says how much memory the process uses, in bytes.
	Memory func() uint64

	start, last, since time.Time
	n                  int
	worst, worstAll    time.Duration
	slow, slowAll      int
	memStart, memLast  uint64
}

// Frame notes a frame drawn at now. Once a minute it returns a line to log.
func (f *Frames) Frame(now time.Time) (string, bool) {
	if f.start.IsZero() {
		f.start, f.last, f.since = now, now, now
		f.memStart = f.mem()
		f.memLast = f.memStart
		return "", false
	}
	d := now.Sub(f.last)
	f.last = now
	f.n++
	if now.Sub(f.start) >= warmUp {
		f.worst = max(f.worst, d)
		f.worstAll = max(f.worstAll, d)
		if d > Slow {
			f.slow++
			f.slowAll++
		}
	}
	if now.Sub(f.since) < reportEvery {
		return "", false
	}
	f.memLast = f.mem()
	line := fmt.Sprintf("frames: %d in the last minute, worst %s, %d slow (over %s); memory %d MB",
		f.n, ms(f.worst), f.slow, ms(Slow), f.memLast>>20)
	f.since, f.n, f.worst, f.slow = now, 0, 0, 0
	return line, true
}

// Summary is the whole run in one line.
func (f *Frames) Summary() string {
	if f.start.IsZero() {
		return "frames: none drawn"
	}
	return fmt.Sprintf("frames over %s: %s, %d slow after warm-up, worst %s; memory %d MB at the start, %d MB at the end",
		ms(Slow), (f.last.Sub(f.start)).Round(time.Second), f.slowAll, ms(f.worstAll), f.memStart>>20, f.mem()>>20)
}

func (f *Frames) mem() uint64 {
	if f.Memory == nil {
		return 0
	}
	return f.Memory()
}

func ms(d time.Duration) string { return fmt.Sprintf("%.0f ms", float64(d)/float64(time.Millisecond)) }
