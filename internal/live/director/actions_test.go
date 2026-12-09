package director

import (
	"math"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
)

func locked(beat float64) clock.State {
	return clock.State{Beat: beat, Bar: beat / 4, Mode: clock.Locked}
}

func TestNextAndPrevious(t *testing.T) {
	s := &set.Set{PhraseBars: 16, End: set.Loop, Scenes: scenes(100, 100, 100)}
	d := New(s)
	d.At(locked(0))
	d.Next()
	n := d.At(locked(1))
	if n.Scene != 1 || n.Instance != 2 || len(n.Showing) != 2 || mix(n) > 0.01 {
		t.Fatalf("next: %+v", n)
	}
	// Previous during the crossfade fades over it: three on screen.
	d.At(locked(5)) // half way
	d.Previous()
	n = d.At(locked(5))
	if n.Scene != 0 || n.Instance != 3 || len(n.Showing) != 3 || n.Showing[1].Mix < 0.4 || n.Showing[1].Mix > 0.6 {
		t.Fatalf("previous during a crossfade: %+v", n)
	}
	// Once the top one is in, the others go.
	if n = d.At(locked(13.1)); len(n.Showing) != 1 || n.Scene != 0 {
		t.Fatalf("after the crossfade: %+v", n)
	}
	// Previous from the first goes round to the last; next from the last to
	// the first.
	d.Previous()
	if n = d.At(locked(14)); n.Scene != 2 {
		t.Errorf("previous from the first: %+v", n)
	}
	d.Next()
	if n = d.At(locked(15)); n.Scene != 0 {
		t.Errorf("next from the last: %+v", n)
	}
	// Pressed faster than scenes fade, the bottom one goes.
	for range 5 {
		d.Next()
	}
	if n = d.At(locked(16)); len(n.Showing) != maxShowing || n.Showing[0].Mix != 1 {
		t.Errorf("five nexts at once: %+v", n)
	}
	// A manual change plays its bars from when it started.
	d = New(&set.Set{PhraseBars: 1, End: set.Loop, Scenes: scenes(2, 2)})
	d.At(locked(0))
	d.Next()
	d.At(locked(3))
	if n = d.At(locked(8.5)); n.Instance != 2 {
		t.Errorf("the scene moved on early: %+v", n)
	}
	if n = d.At(locked(12.01)); n.Instance != 3 {
		t.Errorf("the scene should end at its 2 bars from beat 3, on the bar at 12: %+v", n)
	}
	// A Set of one scene has nowhere to go.
	d = New(&set.Set{PhraseBars: 1, End: set.Loop, Scenes: scenes(2)})
	d.At(locked(0))
	d.Next()
	if n = d.At(locked(1)); n.Instance != 1 {
		t.Errorf("next with one scene: %+v", n)
	}
}

func TestNextAfterTheEndHolds(t *testing.T) {
	d := New(&set.Set{PhraseBars: 1, End: set.Hold, Scenes: scenes(1, 1)})
	var n Now
	run(d, 40, 0, clock.Locked, func(_ clock.State, now Now) { n = now })
	if n.Scene != 1 || n.Instance != 2 {
		t.Fatalf("should hold on the last scene: %+v", n)
	}
	if sc, at := d.Upcoming(); sc != -1 || !math.IsNaN(at) {
		t.Errorf("upcoming at the held end: %d at %g", sc, at)
	}
	d.Next()
	if n = d.At(locked(41)); n.Scene != 0 {
		t.Errorf("next at the held end should go round: %+v", n)
	}
	// ...and the Set plays on from there.
	run(d, 0, 0, clock.Locked, func(clock.State, Now) {})
	for b := 41.0; b < 60; b += 0.5 {
		n = d.At(locked(b))
	}
	if n.Scene != 1 {
		t.Errorf("didn't play on after next: %+v", n)
	}
}

func TestHold(t *testing.T) {
	d := New(&set.Set{PhraseBars: 4, End: set.Loop, Scenes: scenes(4, 4)})
	d.At(locked(0))
	d.ToggleHold()
	var n Now
	for b := 0.0; b < 40; b += 0.5 {
		n = d.At(locked(b))
	}
	if n.Instance != 1 || !d.Controls().Hold {
		t.Fatalf("held scene changed: %+v", n)
	}
	if _, at := d.Upcoming(); !math.IsNaN(at) {
		t.Errorf("a held scene has no end, got bar %g", at)
	}
	// Released at bar 10: it ends at the next phrase, bar 12 (beat 48).
	d.ToggleHold()
	if sc, at := d.Upcoming(); sc != 1 || at != 12 {
		t.Errorf("released: next %d at bar %g, want 1 at 12", sc, at)
	}
	for b := 40.0; b < 47.9; b += 0.5 {
		if n = d.At(locked(b)); n.Instance != 1 {
			t.Fatalf("changed at %g, before the phrase", b)
		}
	}
	if n = d.At(locked(48)); n.Instance != 2 {
		t.Errorf("didn't change at the phrase after release: %+v", n)
	}
}

func TestUpcoming(t *testing.T) {
	d := New(&set.Set{PhraseBars: 16, End: set.Loop, Scenes: scenes(20, 8)})
	d.At(clock.State{Beat: 0, Bar: -1.5, Mode: clock.Locked})
	// 20 bars from bar -1.5 end at 18.5; the next phrase is at 32.
	if sc, at := d.Upcoming(); sc != 1 || at != 32 {
		t.Errorf("next %d at %g, want 1 at bar 32", sc, at)
	}
	d.At(clock.State{Beat: 1, Bar: 0, Mode: clock.Free})
	if _, at := d.Upcoming(); at != 19.75 {
		t.Errorf("free: at %g, want bar 19.75 (no phrases)", at)
	}
	sh := New(&set.Set{PhraseBars: 1, End: set.Shuffle, Scenes: scenes(1, 1)})
	sh.At(locked(0))
	if sc, _ := sh.Upcoming(); sc != 1 {
		t.Errorf("shuffle, first pass: next %d", sc)
	}
	sh.At(locked(4.01)) // on the last scene: the next pass isn't shuffled yet
	if sc, _ := sh.Upcoming(); sc != -1 {
		t.Errorf("shuffle at the end of a pass: next %d, want unknown", sc)
	}
}

func TestBlackout(t *testing.T) {
	d := New(&set.Set{PhraseBars: 1, End: set.Loop, Scenes: scenes(100), Text: textEvery(4)})
	d.At(locked(0))
	d.ToggleBlackout()
	if n := d.At(locked(1)); math.Abs(n.Blackout-0.5) > 1e-9 {
		t.Errorf("one beat into a blackout: %g, want half", n.Blackout)
	}
	if n := d.At(locked(3)); n.Blackout != 1 {
		t.Errorf("blackout after 2 beats: %g", n.Blackout)
	}
	// The text's turn at bar 4 (beat 16) is skipped.
	for b := 3.0; b < 20; b += 0.25 {
		if n := d.At(locked(b)); n.TextAlpha > 0 {
			t.Fatalf("text during a blackout at %g", b)
		}
	}
	// Back, from where it was if toggled half way.
	d.At(locked(20))
	d.ToggleBlackout()
	d.At(locked(21))
	d.ToggleBlackout()
	if n := d.At(locked(21.5)); math.Abs(n.Blackout-0.75) > 1e-9 {
		t.Errorf("toggled back half way: %g, want 0.75", n.Blackout)
	}
}

func textEvery(bars int) *set.Text { return &set.Text{Words: "X", EveryBars: bars, Bars: 1} }

func TestIntensity(t *testing.T) {
	d := New(&set.Set{PhraseBars: 1, End: set.Loop, Scenes: scenes(100)})
	if n := d.At(locked(0)); n.Intensity != 1 {
		t.Fatalf("intensity starts at %g", n.Intensity)
	}
	for range 10 {
		d.Intensity(1)
	}
	if c := d.Controls(); c.Intensity != MaxIntensity {
		t.Errorf("up 10 steps: %g, want the most, %g", c.Intensity, MaxIntensity)
	}
	// It eases there, not jumps.
	if n := d.At(locked(0.5)); math.Abs(n.Intensity-1.2) > 1e-9 {
		t.Errorf("half a beat later: %g, want 1.2", n.Intensity)
	}
	if n := d.At(locked(2)); n.Intensity != 1.5 {
		t.Errorf("later: %g", n.Intensity)
	}
	for range 20 {
		d.Intensity(-1)
	}
	if c := d.Controls(); c.Intensity != 0 {
		t.Errorf("down 20 steps: %g", c.Intensity)
	}
	d.Intensity(1)
	d.Intensity(1)
	d.Intensity(1)
	if c := d.Controls(); c.Intensity != 0.3 {
		t.Errorf("0 then up 3 steps: %v, want exactly 0.3", c.Intensity)
	}
}

func TestBeatOneIsNotAPhrase(t *testing.T) {
	d := New(&set.Set{PhraseBars: 4, End: set.Loop, Scenes: scenes(1, 1), Text: textEvery(4)})
	d.At(clock.State{Beat: 0, Bar: 2, Mode: clock.Locked})
	d.At(clock.State{Beat: 7.9, Bar: 3.98, Mode: clock.Locked})
	// Bars counted afresh: 3.98 → 0.01 would cross a phrase.
	if n := d.At(clock.State{Beat: 8, Bar: 0.01, Mode: clock.Locked, Epoch: 1}); n.Instance != 1 || n.TextAlpha > 0 {
		t.Errorf("beat one counted as a phrase: %+v", n)
	}
	if sc, at := d.Upcoming(); sc != 1 || at != 4 {
		t.Errorf("next %d at bar %g, want at 4", sc, at)
	}
	if at := d.TextDue(); at != 4 {
		t.Errorf("text due at bar %g, want 4", at)
	}
	if !math.IsNaN(New(&set.Set{Scenes: scenes(1)}).TextDue()) {
		t.Error("text due without a Set text")
	}
}

func TestResume(t *testing.T) {
	s := &set.Set{PhraseBars: 1, End: set.Loop, Scenes: scenes(2, 2, 2)}
	d := New(s)
	d.Resume(1, true, true, 0.7)
	n := d.At(locked(0))
	if n.Scene != 1 || n.Blackout != 1 || math.Abs(n.Intensity-0.7) > 1e-9 || len(n.Showing) != 1 {
		t.Fatalf("resumed: %+v (blackout and intensity already there, no fade)", n)
	}
	if c := d.Controls(); !c.Hold || !c.Blackout || c.Intensity != 0.7 {
		t.Errorf("controls %+v", c)
	}
	// Held: it stays; released, it carries on from there.
	if n = d.At(locked(40)); n.Scene != 1 {
		t.Errorf("held: %+v", n)
	}
	d.ToggleHold()
	if n = d.At(locked(44)); n.Scene != 2 {
		t.Errorf("released: %+v", n)
	}
	// A scene that's no longer in the Set (it was edited): the first.
	d = New(s)
	d.Resume(7, false, false, 2)
	if n = d.At(locked(0)); n.Scene != 0 || n.Intensity != MaxIntensity {
		t.Errorf("out of range: %+v", n)
	}
}

func TestWaitsForScenesToLoad(t *testing.T) {
	loaded := map[int]bool{0: true}
	ready := func(sc int) bool { return loaded[sc] }

	// By itself: it stays until the next scene is ready, then moves at the
	// next chance (here, the next phrase: every bar).
	d := New(&set.Set{PhraseBars: 1, End: set.Loop, Scenes: scenes(1, 1, 1)})
	d.Ready(ready)
	var at []float64
	inst := 0
	for beat := 0.0; beat < 30; beat += 0.5 {
		if beat == 10 {
			loaded[1] = true
		}
		if n := d.At(locked(beat)); n.Instance != inst {
			inst = n.Instance
			at = append(at, beat)
		}
		if d.Blocked() != -1 {
			t.Fatal("only moves by hand are blocked")
		}
	}
	// a from 0; b once loaded, at the bar after beat 10 (12); then waits for c.
	if len(at) != 2 || at[1] != 12 {
		t.Errorf("changes at %v, want 0 and 12", at)
	}

	// By hand: dropped, and said so once.
	d.Next()
	if n := d.At(locked(31)); n.Scene != 1 || d.Blocked() != 2 || d.Blocked() != -1 {
		t.Errorf("next to an unloaded scene: %+v", n)
	}
	// Shuffle at the end of a pass: the order only changes once the move
	// can be made.
	clear(loaded)
	loaded[0] = true
	d = New(&set.Set{PhraseBars: 1, End: set.Shuffle, Scenes: scenes(1, 1)})
	d.Ready(ready)
	d.At(locked(0))
	d.Previous() // to the last scene: not loaded
	if n := d.At(locked(1)); n.Scene != 0 || d.Blocked() != 1 {
		t.Errorf("previous to an unloaded scene: %+v", n)
	}
	loaded[1] = true
	d.Next()
	d.At(locked(2))
	d.Next() // round to a new pass, shuffled
	if n := d.At(locked(3)); n.Scene != 0 || n.Instance != 3 {
		t.Errorf("after the shuffle: %+v", n)
	}
}
