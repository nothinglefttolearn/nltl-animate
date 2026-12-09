package render

import (
	"bytes"
	"image"
	"math"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/video"
)

func TestFixed(t *testing.T) {
	s := Fixed{BPM: 120}.At(3)
	if s.Beat != 6 || s.Bar != 1.5 || s.Rate != 2 || s.Mode != clock.Locked || s.FreeWeight != 0 || s.Factor != 1 {
		t.Errorf("Fixed{120}.At(3) = %+v", s)
	}
}

// scenes is a Set of n scenes of bars each, in phrases of 4 bars.
func scenes(n, bars int, end string) *set.Set {
	s, _ := benchSet(set.Single)
	s.PhraseBars, s.End = 4, end
	sc := s.Scenes[0]
	sc.Bars = bars
	s.Scenes = nil
	for range n {
		s.Scenes = append(s.Scenes, sc)
	}
	return s
}

func TestOnePass(t *testing.T) {
	const perBar = 2 * video.FPS // a bar at 120 BPM is 2 s
	for _, c := range []struct {
		name string
		set  *set.Set
		want int
	}{
		{"two scenes, looping", scenes(2, 4, set.Loop), 8 * perBar},
		{"three, shuffled", scenes(3, 4, set.Shuffle), 12 * perBar},
		{"bars rounded up to the phrase", scenes(2, 3, set.Loop), 8 * perBar},
		{"holding on the last", scenes(2, 4, set.Hold), 8 * perBar},
		{"one scene", scenes(1, 8, set.Loop), 8 * perBar},
	} {
		got := OnePass(c.set, 120)
		// The change lands on the first frame past the boundary.
		if math.Abs(float64(got-c.want)) > 1 {
			t.Errorf("%s: %d frames, want %d", c.name, got, c.want)
		}
	}
}

// Frames writes every frame whole and in order, whatever the batches,
// and the same every time.
func TestFrames(t *testing.T) {
	s, _ := benchSet(set.Grid)
	a := small()
	var once, inParts bytes.Buffer
	if err := New(s, a, Fixed{BPM: 128}, 3).WriteFrames(&once, 45); err != nil {
		t.Fatal(err)
	}
	f := New(s, a, Fixed{BPM: 128}, 3)
	for _, n := range []int{1, 7, 37} {
		if err := f.WriteFrames(&inParts, n); err != nil {
			t.Fatal(err)
		}
	}
	if once.Len() != 45*a.W*a.H*4 {
		t.Fatalf("%d bytes, want %d frames of %dx%d", once.Len(), 45, a.W, a.H)
	}
	if !bytes.Equal(once.Bytes(), inParts.Bytes()) {
		t.Error("frames written in parts differ")
	}
	if w, h := f.Size(); w != a.W || h != a.H {
		t.Errorf("size %dx%d", w, h)
	}
	// The frames move: the first and last differ.
	fr := a.W * a.H * 4
	if bytes.Equal(once.Bytes()[:fr], once.Bytes()[44*fr:]) {
		t.Error("the first and last frames are the same")
	}
}

// small is benchSet's grid at 64 x 36.
func small() *assets.Assets {
	_, big := benchSet(set.Grid)
	a := &assets.Assets{W: 64, H: 36}
	for _, imgs := range big.Images {
		var out []*image.RGBA
		for _, img := range imgs {
			out = append(out, img.SubImage(image.Rect(0, 0, 21, 12)).(*image.RGBA))
		}
		a.Images = append(a.Images, out)
	}
	return a
}
