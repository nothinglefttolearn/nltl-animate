package director

import (
	"image/color"
	"math"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
)

func scenes(bars ...int) []set.Scene {
	var out []set.Scene
	for i, b := range bars {
		out = append(out, set.Scene{Name: string(rune('a' + i)), Bars: b, CrossfadeBeats: 8, Text: true})
	}
	return out
}

// under is the scene fading out under the current one, and its instance,
// or -1 and 0; mix is how far the current one has faded in.
func under(n Now) (scene, instance int) {
	if len(n.Showing) < 2 {
		return -1, 0
	}
	u := n.Showing[len(n.Showing)-2]
	return u.Scene, u.Instance
}

func mix(n Now) float64 { return n.Showing[len(n.Showing)-1].Mix }

// run plays d from beat 0 to to at a steady 2 beats a second, in mode,
// with bars counted from beat origin, calling fn every frame at 60 fps.
func run(d *Director, to, origin float64, mode clock.Mode, fn func(clock.State, Now)) {
	for beat := 0.0; beat <= to+1e-9; beat += 2.0 / 60 {
		s := clock.State{Beat: beat, Bar: (beat - origin) / 4, Mode: mode}
		fn(s, d.At(s))
	}
}

// changes lists the beats at which a new scene started, and which.
func changes(d *Director, to, origin float64, mode clock.Mode) (beats []float64, order []int) {
	inst := 0
	run(d, to, origin, mode, func(s clock.State, n Now) {
		if n.Instance != inst {
			inst = n.Instance
			beats = append(beats, math.Round(s.Beat*10)/10)
			order = append(order, n.Scene)
		}
	})
	return beats, order
}

func TestScenesChangeOnPhrasesWhenLocked(t *testing.T) {
	s := &set.Set{PhraseBars: 16, End: set.Loop, Scenes: scenes(20, 8, 16)}
	// Bars count from beat 6: phrase boundaries at beats 6, 70, 134, ...
	beats, order := changes(New(s), 400, 6, clock.Locked)
	// a: started at 0, 20 bars (80 beats) done at 80, next phrase at 134.
	// b: 8 bars from 134, done at 166, next phrase at 198.
	// c: 16 bars from 198, done at 262, which is a phrase: 262.
	// a again: 20 bars from 262 → 342, next phrase 390.
	want := []float64{0, 134, 198, 262, 390}
	if len(beats) != len(want) {
		t.Fatalf("changes at %v, want %v", beats, want)
	}
	for i := range want {
		if math.Abs(beats[i]-want[i]) > 0.1 {
			t.Fatalf("changes at %v, want %v", beats, want)
		}
	}
	if order[1] != 1 || order[2] != 2 || order[3] != 0 {
		t.Errorf("order %v", order)
	}
}

func TestFreeTimeDoesntWaitForPhrases(t *testing.T) {
	s := &set.Set{PhraseBars: 16, End: set.Loop, Scenes: scenes(5, 3)}
	beats, _ := changes(New(s), 40, 0, clock.Free)
	if len(beats) < 3 || math.Abs(beats[1]-20) > 0.1 || math.Abs(beats[2]-32) > 0.1 {
		t.Errorf("free-time changes at %v, want 0, 20, 32", beats)
	}
}

func TestALockIsNotAPhrase(t *testing.T) {
	s := &set.Set{PhraseBars: 4, End: set.Loop, Scenes: scenes(1, 1)}
	d := New(s)
	// Free, with bars counted from an old origin (7.9 bars); just before
	// the scene's bar is up it locks and bars are counted afresh from 0.
	// Without the guard the jump from 7.9 to 0 would cross a phrase.
	d.At(clock.State{Beat: 0, Bar: 6.9, Mode: clock.Free})
	d.At(clock.State{Beat: 3.9, Bar: 7.9, Mode: clock.Free})
	if n := d.At(clock.State{Beat: 4.2, Bar: 0.05, Mode: clock.Locked}); n.Instance != 1 {
		t.Error("changed scene at a lock")
	}
	if n := d.At(clock.State{Beat: 19.9, Bar: 3.99, Mode: clock.Locked}); n.Instance != 1 {
		t.Error("changed scene before the phrase")
	}
	if n := d.At(clock.State{Beat: 20, Bar: 4.0, Mode: clock.Locked}); n.Instance != 2 {
		t.Error("didn't change at the next real phrase")
	}
}

func TestCrossfade(t *testing.T) {
	s := &set.Set{PhraseBars: 1, End: set.Loop, Scenes: scenes(1, 1)}
	s.Scenes[1].CrossfadeBeats = 8
	d := New(s)
	var mixes []Now
	run(d, 20, 0, clock.Locked, func(st clock.State, n Now) {
		if st.Beat >= 4 && st.Beat < 12.5 {
			mixes = append(mixes, n)
		}
	})
	first := mixes[0]
	if ps, pi := under(first); first.Scene != 1 || ps != 0 || pi != 1 || mix(first) > 0.01 {
		t.Errorf("crossfade start: %+v", first)
	}
	mid := mixes[len(mixes)/2]
	if mix(mid) < 0.4 || mix(mid) > 0.6 {
		t.Errorf("half way: %+v", mid)
	}
	last := mixes[len(mixes)-1]
	if ps, _ := under(last); ps != -1 || mix(last) != 1 || len(last.Showing) != 1 {
		t.Errorf("after the crossfade: %+v", last)
	}
	// A crossfade of 0 is a cut.
	s.Scenes[1].CrossfadeBeats = 0
	d = New(s)
	run(d, 6, 0, clock.Locked, func(st clock.State, n Now) {
		if len(n.Showing) != 1 || mix(n) != 1 {
			t.Fatalf("a cut faded: %+v", n)
		}
	})
}

func TestEndOfTheList(t *testing.T) {
	_, order := changes(New(&set.Set{PhraseBars: 1, End: set.Hold, Scenes: scenes(1, 1, 1)}), 100, 0, clock.Locked)
	if len(order) != 3 {
		t.Errorf("hold should stay on the last scene: %v", order)
	}
	_, order = changes(New(&set.Set{PhraseBars: 1, End: set.Loop, Scenes: scenes(2)}), 100, 0, clock.Locked)
	if len(order) != 1 {
		t.Errorf("a single scene never restarts: %v", order)
	}
	_, order = changes(New(&set.Set{PhraseBars: 1, End: set.Shuffle, Scenes: scenes(1, 1, 1, 1)}), 400, 0, clock.Locked)
	// First pass in order; then each pass a shuffle, never repeating a
	// scene across the turn.
	if order[0] != 0 || order[1] != 1 || order[2] != 2 || order[3] != 3 {
		t.Errorf("first pass %v", order[:4])
	}
	seen := map[[4]int]bool{}
	for p := 4; p+4 <= len(order); p += 4 {
		var pass [4]int
		copy(pass[:], order[p:p+4])
		seen[pass] = true
		if order[p] == order[p-1] {
			t.Errorf("scene %d twice in a row at a turn: %v", order[p], order)
		}
	}
	if len(seen) < 2 {
		t.Errorf("shuffle should vary the order: %v", order)
	}
}

func TestText(t *testing.T) {
	s := &set.Set{PhraseBars: 4, End: set.Loop, Scenes: scenes(1000),
		Text: &set.Text{Words: "X", EveryBars: 8, Bars: 2, Color: color.RGBA{A: 255}}}
	d := New(s)
	var shown []float64 // beats at which the text appeared
	visible := false
	run(d, 100, 0, clock.Locked, func(st clock.State, n Now) {
		if n.TextAlpha > 0 && !visible {
			shown = append(shown, math.Round(st.Beat*10)/10)
		}
		visible = n.TextAlpha > 0
		if n.TextAlpha > 0 && n.TextInstance != n.Instance {
			t.Fatalf("text on another scene: %+v", n)
		}
		// Bars 8–10 of beat 32–40: in, held, out.
		if math.Abs(st.Beat-36) < 0.01 && n.TextAlpha != 1 {
			t.Errorf("text should be fully shown in the middle: %g", n.TextAlpha)
		}
		if st.Beat > 40.1 && st.Beat < 64 && n.TextAlpha != 0 {
			t.Errorf("text still showing at %g", st.Beat)
		}
	})
	if len(shown) != 3 || math.Abs(shown[0]-32) > 0.15 || math.Abs(shown[1]-64) > 0.15 {
		t.Errorf("text shown at %v, want every 8 bars (beats 32, 64, 96)", shown)
	}
}

func TestTextSkipsItsTurn(t *testing.T) {
	text := &set.Text{Words: "X", EveryBars: 8, Bars: 2}
	// A scene with text off: skipped, and not shown late when the next
	// scene (with text) starts.
	sc := scenes(9, 100)
	sc[0].Text = false
	sc[1].CrossfadeBeats = 0
	d := New(&set.Set{PhraseBars: 1, End: set.Loop, Scenes: sc, Text: text})
	run(d, 60, 0, clock.Locked, func(st clock.State, n Now) {
		if n.TextAlpha > 0 && st.Beat < 64 {
			t.Fatalf("text at %g: its turn at 32 was on a scene without text", st.Beat)
		}
	})
	// A turn during a crossfade waits for it to end, then shows on the
	// new scene. With phrase-aligned scene changes this is common: 32-bar
	// scenes in 16-bar phrases change at bar 64, exactly when the text is
	// due, every time.
	sc = scenes(8, 100) // the change at bar 8 (beat 32), fading 8 beats
	d = New(&set.Set{PhraseBars: 1, End: set.Loop, Scenes: sc, Text: text})
	first := -1.0
	run(d, 60, 0, clock.Locked, func(st clock.State, n Now) {
		if n.TextAlpha > 0 && first < 0 {
			first = st.Beat
			if n.TextInstance != n.Instance || len(n.Showing) != 1 {
				t.Errorf("text should be on the new scene, after the fade: %+v", n)
			}
		}
	})
	if math.Abs(first-40) > 0.15 {
		t.Errorf("text first at %g, want 40: when the crossfade from 32 ended", first)
	}
	// ...unless the new scene has no text: then the turn is skipped.
	sc = scenes(8, 100)
	sc[1].Text = false
	d = New(&set.Set{PhraseBars: 1, End: set.Loop, Scenes: sc, Text: text})
	run(d, 60, 0, clock.Locked, func(st clock.State, n Now) {
		if n.TextAlpha > 0 {
			t.Fatalf("text at %g on a scene without text", st.Beat)
		}
	})
	// No text in the Set: never, even asked for.
	d = New(&set.Set{PhraseBars: 1, End: set.Loop, Scenes: scenes(100)})
	d.ShowText()
	run(d, 60, 0, clock.Locked, func(st clock.State, n Now) {
		if n.TextAlpha > 0 {
			t.Fatal("text without a Set text")
		}
	})
}

func TestShowTextNow(t *testing.T) {
	sc := scenes(100)
	sc[0].Text = false
	d := New(&set.Set{PhraseBars: 1, End: set.Loop, Scenes: sc, Text: &set.Text{Words: "X", EveryBars: 64, Bars: 2}})
	d.At(clock.State{Beat: 0, Mode: clock.Locked})
	d.ShowText()
	d.At(clock.State{Beat: 0.1, Mode: clock.Locked})
	if n := d.At(clock.State{Beat: 4, Bar: 1, Mode: clock.Locked}); n.TextAlpha != 1 {
		t.Errorf("asked-for text not showing: %+v", n)
	}
	if n := d.At(clock.State{Beat: 9, Bar: 2.25, Mode: clock.Locked}); n.TextAlpha != 0 {
		t.Errorf("asked-for text should last its 2 bars: %+v", n)
	}
}

func TestTextLeavesWithItsScene(t *testing.T) {
	sc := scenes(9, 100) // changes at bar 9 (beat 36), fading 8 beats
	d := New(&set.Set{PhraseBars: 1, End: set.Loop, Scenes: sc, Text: &set.Text{Words: "X", EveryBars: 8, Bars: 4}})
	run(d, 60, 0, clock.Locked, func(st clock.State, n Now) {
		// The text starts at beat 32 on scene 1 and would run to 48; from
		// 36 scene 1 is fading out, and the text goes with it.
		if ps, _ := under(n); st.Beat > 37 && st.Beat < 44 && (n.TextInstance != 1 || ps != 0) {
			t.Fatalf("at %g the text should still be on the scene fading out: %+v", st.Beat, n)
		}
		if st.Beat > 44.1 && n.TextAlpha != 0 {
			t.Fatalf("at %g the text outlived its scene: %+v", st.Beat, n)
		}
	})
}
