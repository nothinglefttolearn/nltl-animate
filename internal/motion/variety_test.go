package motion

import (
	"math"
	"strings"
	"testing"
)

func varied(shade, flip, reframe float64) Motion {
	m, _ := Get("steady")
	m.Shade, m.Flip, m.Reframe = shade, flip, reframe
	return m
}

func TestVariesAndOn(t *testing.T) {
	for _, c := range []struct {
		m    Motion
		want bool
	}{
		{varied(0, 0, 0), false},
		{varied(10, 0, 0), true},
		{varied(0, 10, 0), true},
		{varied(0, 0, 10), true},
	} {
		if c.m.Varies() != c.want || c.m.Variety(1).On() != c.want {
			t.Errorf("%+v: Varies %v, On %v, want %v", c.m, c.m.Varies(), c.m.Variety(1).On(), c.want)
		}
	}
	if !(Variety{}).At(3, 0).IsPlain() {
		t.Error("the zero Variety should give plain appearances")
	}
}

// Each dial has its own random stream: turning on a flip or a reframe never
// changes the shades, and so never changes a clip made before they existed.
func TestDialsAreIndependent(t *testing.T) {
	shadeOnly := varied(15, 0, 0).Variety(9)
	all := varied(15, 50, 100).Variety(9)
	flipOnly := varied(0, 50, 0).Variety(9)
	for i := range 100 {
		a, b, f := shadeOnly.At(i, 0), all.At(i, 0), flipOnly.At(i, 0)
		if a.Gain != b.Gain || a.Gain != shadeOnly.Gain(i, 0) {
			t.Fatalf("appearance %d: gain %v with only a shade, %v with all three", i, a.Gain, b.Gain)
		}
		if b.FlipX != f.FlipX || b.FlipY != f.FlipY {
			t.Fatalf("appearance %d: the flip changed with the other dials", i)
		}
		if a.View != Whole || a.FlipX || a.FlipY {
			t.Fatalf("appearance %d: a shade alone flipped or reframed: %+v", i, a)
		}
	}
}

func TestFlipChance(t *testing.T) {
	count := func(flip float64) (flipped int, kinds map[[2]bool]int) {
		v := varied(0, flip, 0).Variety(4)
		kinds = map[[2]bool]int{}
		for i := range 3000 {
			a := v.At(i, 0)
			if a.FlipX || a.FlipY {
				flipped++
				kinds[[2]bool{a.FlipX, a.FlipY}]++
			}
			if a.View != Whole || a.Gain != 1 {
				t.Fatalf("a flip alone changed more: %+v", a)
			}
		}
		return flipped, kinds
	}
	if n, _ := count(0); n != 0 {
		t.Errorf("flip 0: %d flipped", n)
	}
	n, kinds := count(100)
	if n != 3000 {
		t.Errorf("flip 100: %d of 3000 flipped", n)
	}
	for _, k := range [][2]bool{{true, false}, {false, true}, {true, true}} {
		if kinds[k] < 800 {
			t.Errorf("flip 100: mirror %v, upside down %v only %d times of 3000", k[0], k[1], kinds[k])
		}
	}
	if n, _ := count(30); n < 750 || n > 1050 {
		t.Errorf("flip 30: %d of 3000 flipped, want about 900", n)
	}
}

func TestReframeViews(t *testing.T) {
	for _, reframe := range []float64{25, 100, MaxReframe} {
		v := varied(0, 0, reframe).Variety(8)
		var closest, xs, ys float64
		for i := range 2000 {
			a := v.At(i, 0)
			w := a.View
			if w.W != w.H {
				t.Fatalf("reframe %g: view %+v changes the shape", reframe, w)
			}
			if w.X < 0 || w.Y < 0 || w.X+w.W > 1+1e-12 || w.Y+w.H > 1+1e-12 {
				t.Fatalf("reframe %g: view %+v leaves the image", reframe, w)
			}
			zoom := 1 / w.W
			if zoom < 1 || zoom > 1+reframe/100+1e-9 {
				t.Fatalf("reframe %g: %gx closer", reframe, zoom)
			}
			closest = max(closest, zoom)
			xs += w.X + w.W/2
			ys += w.Y + w.H/2
		}
		if closest < 1+0.9*reframe/100 {
			t.Errorf("reframe %g: never closer than %gx", reframe, closest)
		}
		if math.Abs(xs/2000-0.5) > 0.03 || math.Abs(ys/2000-0.5) > 0.03 {
			t.Errorf("reframe %g: views lean to one side (mean center %g, %g)", reframe, xs/2000, ys/2000)
		}
	}
}

func TestAppearancesRepeatWithThePeriod(t *testing.T) {
	v := varied(15, 50, 100).Variety(2)
	for i := -20; i < 20; i++ {
		if v.At(i, 7) != v.At(i+7, 7) || v.At(i, 0) != v.At(i, 0) {
			t.Fatalf("appearance %d does not repeat", i)
		}
	}
	if v.At(0, 0) == varied(15, 50, 100).Variety(3).At(0, 0) {
		t.Error("a different seed should give a different appearance")
	}
}

func TestAppearanceScale(t *testing.T) {
	a := Appearance{Gain: 1.2, FlipX: true, View: View{X: 0.5, Y: 0, W: 0.5, H: 0.5}} // 2x, top right
	if a.Scale(1) != a {
		t.Error("intensity 1 should change nothing")
	}
	if !a.Scale(0).IsPlain() {
		t.Errorf("intensity 0 should be plain: %+v", a.Scale(0))
	}
	h := a.Scale(0.5) // 1.5x, still at the top right
	if math.Abs(h.Gain-1.1) > 1e-12 || !h.FlipX || h.FlipY {
		t.Errorf("half: %+v", h)
	}
	if math.Abs(h.View.W-1/1.5) > 1e-12 || math.Abs(h.View.X+h.View.W-1) > 1e-12 || h.View.Y != 0 {
		t.Errorf("half: view %+v, want 1.5x closer at the top right", h.View)
	}
}

func TestAppearancePlace(t *testing.T) {
	approx := func(got, want [4]float64) bool {
		for i := range got {
			if math.Abs(got[i]-want[i]) > 1e-9 {
				return false
			}
		}
		return true
	}
	place := func(a Appearance) [4]float64 {
		l, t, w, h := a.Place(10, 20, 100, 50)
		return [4]float64{l, t, w, h}
	}
	if got := place(Plain); got != [4]float64{10, 20, 100, 50} {
		t.Errorf("plain: %v", got)
	}
	// The top-left quarter fills the rectangle: the image is twice as big,
	// its corner on the rectangle's.
	tl := Plain
	tl.View = View{W: 0.5, H: 0.5}
	if got := place(tl); !approx(got, [4]float64{10, 20, 200, 100}) {
		t.Errorf("top-left quarter: %v", got)
	}
	// Mirrored, the top-left quarter is the mirrored image's top-right one.
	tl.FlipX = true
	if got := place(tl); !approx(got, [4]float64{-90, 20, 200, 100}) {
		t.Errorf("top-left quarter mirrored: %v", got)
	}
	// Upside down, it is the bottom-left one.
	tl.FlipX, tl.FlipY = false, true
	if got := place(tl); !approx(got, [4]float64{10, -30, 200, 100}) {
		t.Errorf("top-left quarter upside down: %v", got)
	}
}

func TestFlipAndReframeValidateAndSummary(t *testing.T) {
	for _, m := range []Motion{varied(0, -1, 0), varied(0, 101, 0), varied(0, 0, -1), varied(0, 0, MaxReframe+1)} {
		if m.Validate() == nil {
			t.Errorf("flip %g reframe %g should be rejected", m.Flip, m.Reframe)
		}
	}
	if err := varied(0, 100, MaxReframe).Validate(); err != nil {
		t.Error(err)
	}
	s := varied(0, 40, 100).Summary()
	if !strings.Contains(s, "40% of images flipped") || !strings.Contains(s, "up to 2x closer") {
		t.Errorf("summary %q", s)
	}
	m, _ := Get("still")
	m.Flip = 10
	if strings.HasPrefix(m.Summary(), "no breath") {
		t.Errorf("a still motion with a flip: %q", m.Summary())
	}
}
