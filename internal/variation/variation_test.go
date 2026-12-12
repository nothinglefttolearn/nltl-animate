package variation

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func dials(shade, flip, reframe, tilt, mono, fold float64) Variation {
	return Variation{Name: "test", Shade: shade, Flip: flip, Reframe: reframe, Tilt: tilt, Mono: mono, Fold: fold}
}

func TestNamesSortedAndComplete(t *testing.T) {
	names := Names()
	if !slices.IsSorted(names) || len(names) != len(BuiltIn) {
		t.Errorf("Names() = %v", names)
	}
	for _, n := range names {
		v, _ := Get(n)
		if v.Name != n || v.Description == "" {
			t.Errorf("%s: name %q, description %q", n, v.Name, v.Description)
		}
		if err := v.Validate(); err != nil {
			t.Error(err)
		}
	}
	plain, ok := Get(Default)
	if !ok || plain.Varies() {
		t.Errorf("the default %q should vary nothing: %+v", Default, plain)
	}
}

// Every dial is the main feature of at least one built-in, at a strength you
// clearly see.
func TestBuiltInsShowEveryDial(t *testing.T) {
	stars := map[string]func(Variation) bool{
		"shade":   func(v Variation) bool { return v.Shade >= 10 },
		"flip":    func(v Variation) bool { return v.Flip >= 25 },
		"reframe": func(v Variation) bool { return v.Reframe >= 50 },
		"tilt":    func(v Variation) bool { return v.Tilt >= 5 },
		"mono":    func(v Variation) bool { return v.Mono >= 20 },
		"fold":    func(v Variation) bool { return v.Fold >= 20 },
	}
	for what, ok := range stars {
		if !slices.ContainsFunc(Names(), func(n string) bool { v, _ := Get(n); return ok(v) }) {
			t.Errorf("no built-in variation shows off %s", what)
		}
	}
}

func TestVariesAndOn(t *testing.T) {
	for i, c := range []struct {
		v    Variation
		want bool
	}{
		{dials(0, 0, 0, 0, 0, 0), false},
		{dials(10, 0, 0, 0, 0, 0), true},
		{dials(0, 10, 0, 0, 0, 0), true},
		{dials(0, 0, 10, 0, 0, 0), true},
		{dials(0, 0, 0, 10, 0, 0), true},
		{dials(0, 0, 0, 0, 10, 0), true},
		{dials(0, 0, 0, 0, 0, 10), true},
	} {
		if c.v.Varies() != c.want || c.v.Deck(1).On() != c.want {
			t.Errorf("%d: Varies %v, On %v, want %v", i, c.v.Varies(), c.v.Deck(1).On(), c.want)
		}
	}
	if !(Deck{}).At(3, 0).IsPlain() {
		t.Error("the zero Deck should give plain appearances")
	}
}

func TestValidateAndSummary(t *testing.T) {
	for _, v := range []Variation{
		dials(-1, 0, 0, 0, 0, 0), dials(MaxShade+1, 0, 0, 0, 0, 0),
		dials(0, 101, 0, 0, 0, 0), dials(0, 0, MaxReframe+1, 0, 0, 0),
		dials(0, 0, 0, MaxTilt+1, 0, 0), dials(0, 0, 0, -1, 0, 0),
		dials(0, 0, 0, 0, 101, 0), dials(0, 0, 0, 0, 0, 101),
	} {
		if v.Validate() == nil {
			t.Errorf("%+v should be rejected", v)
		}
	}
	if err := dials(MaxShade, 100, MaxReframe, MaxTilt, 100, 100).Validate(); err != nil {
		t.Error(err)
	}
	if err := (Variation{}).Validate(); err == nil || !strings.Contains(err.Error(), "name") {
		t.Errorf("no name: %v", err)
	}
	s := dials(15, 40, 100, 8, 30, 20).Summary()
	for _, want := range []string{"15% shade", "40% of images flipped", "up to 2x closer", "8° either way", "30% in black and white", "20% folded"} {
		if !strings.Contains(s, want) {
			t.Errorf("summary %q lacks %q", s, want)
		}
	}
	if got := dials(0, 0, 0, 0, 0, 0).Summary(); !strings.HasPrefix(got, "no shade") {
		t.Errorf("plain summary %q", got)
	}
}

// Each dial deals from its own stream: turning one up never changes what
// the others deal.
func TestDialsAreIndependent(t *testing.T) {
	all := dials(15, 50, 100, 10, 30, 30).Deck(9)
	for i := range 300 {
		a := all.At(i, 0)
		alone := []Appearance{
			dials(15, 0, 0, 0, 0, 0).Deck(9).At(i, 0),
			dials(0, 50, 0, 0, 0, 0).Deck(9).At(i, 0),
			dials(0, 0, 100, 0, 0, 0).Deck(9).At(i, 0),
			dials(0, 0, 0, 10, 0, 0).Deck(9).At(i, 0),
			dials(0, 0, 0, 0, 30, 0).Deck(9).At(i, 0),
			dials(0, 0, 0, 0, 0, 30).Deck(9).At(i, 0),
		}
		if a.Gain != alone[0].Gain || a.FlipX != alone[1].FlipX || a.FlipY != alone[1].FlipY ||
			a.View != alone[2].View || a.Tilt != alone[3].Tilt || a.Mono != alone[4].Mono || a.Fold != alone[5].Fold {
			t.Fatalf("appearance %d changed with the other dials: %+v", i, a)
		}
		if alone[0].FlipX || alone[0].View != Whole || alone[0].Tilt != 0 || alone[0].Mono || alone[0].Fold != NoFold {
			t.Fatalf("appearance %d: a shade alone changed more: %+v", i, alone[0])
		}
	}
}

// A chance is dealt, not rolled: exactly its share of every block, never
// bunched up.
func TestChancesAreDealt(t *testing.T) {
	for _, chance := range []float64{0, 5, 30, 50, 73, 100} {
		d := dials(0, chance, 0, 0, chance, chance).Deck(4)
		var flips, monos, folds, run, longest int
		for i := range 10 * dealBlock {
			a := d.At(i, 0)
			if a.FlipX || a.FlipY {
				flips++
				run++
				longest = max(longest, run)
			} else {
				run = 0
			}
			if a.Mono {
				monos++
			}
			if a.Fold != NoFold {
				folds++
			}
		}
		want := int(math.Round(chance/100*dealBlock)) * 10
		if flips != want || monos != want || folds != want {
			t.Errorf("chance %g: %d flips, %d monos, %d folds in %d, want %d each", chance, flips, monos, folds, 10*dealBlock, want)
		}
		// One per run of 100/chance appearances: two can meet across runs,
		// never three, until there are more than half.
		if chance > 0 && chance <= 50 && longest > 2 {
			t.Errorf("chance %g: %d flips in a row", chance, longest)
		}
	}
	// Over a loop the chance comes out exactly over the loop.
	d := dials(0, 30, 0, 0, 0, 0).Deck(5)
	var n int
	for i := range 20 {
		if a := d.At(i, 20); a.FlipX || a.FlipY {
			n++
		}
	}
	if n != 6 {
		t.Errorf("30%% over a loop of 20: %d flipped, want 6", n)
	}
}

func TestFlipAndFoldKinds(t *testing.T) {
	d := dials(0, 100, 0, 0, 0, 100).Deck(4)
	flips := map[[2]bool]int{}
	folds := map[Fold]int{}
	for i := range 3000 {
		a := d.At(i, 0)
		flips[[2]bool{a.FlipX, a.FlipY}]++
		folds[a.Fold]++
	}
	for _, k := range [][2]bool{{true, false}, {false, true}, {true, true}} {
		if flips[k] < 800 {
			t.Errorf("mirror %v, upside down %v only %d times of 3000", k[0], k[1], flips[k])
		}
	}
	for _, f := range []Fold{FoldLeft, FoldRight, FoldTop, FoldBottom} {
		if folds[f] < 600 {
			t.Errorf("fold %d only %d times of 3000", f, folds[f])
		}
	}
}

// A shade, tilt or reframe walks its whole range: evenly, and never close
// to the appearance before.
func TestSpreadOverTheRange(t *testing.T) {
	d := dials(20, 0, 100, 10, 0, 0).Deck(3)
	var lighter, clockwise, closer, prev Appearance
	var nLighter, nClockwise int
	for i := range 1000 {
		a := d.At(i, 0)
		if a.Gain < 0.8 || a.Gain > 1.2 || math.Abs(a.Tilt) > 10 || 1/a.View.W > 2+1e-9 {
			t.Fatalf("appearance %d out of range: %+v", i, a)
		}
		if a.Gain > 1 {
			nLighter++
			lighter = a
		}
		if a.Tilt > 0 {
			nClockwise++
			clockwise = a
		}
		if 1/a.View.W > 1/closer.View.W || closer.View.W == 0 {
			closer = a
		}
		if i > 0 {
			if math.Abs(a.Gain-prev.Gain) < 0.04 || math.Abs(a.Tilt-prev.Tilt) < 2 {
				t.Fatalf("appearance %d is close to the one before: %+v, %+v", i, prev, a)
			}
		}
		prev = a
	}
	if nLighter < 450 || nLighter > 550 || nClockwise < 450 || nClockwise > 550 {
		t.Errorf("%d lighter, %d clockwise of 1000: want about half each (%+v, %+v)", nLighter, nClockwise, lighter, clockwise)
	}
	if 1/closer.View.W < 1.95 {
		t.Errorf("never closer than %gx", 1/closer.View.W)
	}
}

func TestReframeViews(t *testing.T) {
	for _, reframe := range []float64{25, 100, MaxReframe} {
		d := dials(0, 0, reframe, 0, 0, 0).Deck(8)
		var xs, ys float64
		for i := range 2000 {
			w := d.At(i, 0).View
			if w.W != w.H {
				t.Fatalf("reframe %g: view %+v changes the shape", reframe, w)
			}
			if w.X < 0 || w.Y < 0 || w.X+w.W > 1+1e-12 || w.Y+w.H > 1+1e-12 {
				t.Fatalf("reframe %g: view %+v leaves the image", reframe, w)
			}
			xs += w.X + w.W/2
			ys += w.Y + w.H/2
		}
		if math.Abs(xs/2000-0.5) > 0.03 || math.Abs(ys/2000-0.5) > 0.03 {
			t.Errorf("reframe %g: views lean to one side (mean center %g, %g)", reframe, xs/2000, ys/2000)
		}
	}
}

func TestAppearancesRepeatWithThePeriod(t *testing.T) {
	d := dials(15, 50, 100, 10, 30, 30).Deck(2)
	for i := -20; i < 20; i++ {
		if d.At(i, 7) != d.At(i+7, 7) || d.At(i, 0) != d.At(i, 0) {
			t.Fatalf("appearance %d does not repeat", i)
		}
	}
	if d.At(0, 0) == dials(15, 50, 100, 10, 30, 30).Deck(3).At(0, 0) {
		t.Error("a different seed should give a different appearance")
	}
}

func TestAppearanceScale(t *testing.T) {
	a := Appearance{Gain: 1.2, FlipX: true, View: View{X: 0.5, Y: 0, W: 0.5, H: 0.5}, Tilt: -8, Mono: true, Fold: FoldTop}
	if a.Scale(1) != a {
		t.Error("intensity 1 should change nothing")
	}
	if !a.Scale(0).IsPlain() {
		t.Errorf("intensity 0 should be plain: %+v", a.Scale(0))
	}
	h := a.Scale(0.5) // 1.5x, still at the top right
	if math.Abs(h.Gain-1.1) > 1e-12 || !h.FlipX || h.FlipY || h.Tilt != -4 || !h.Mono || h.Fold != FoldTop {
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
	tl := Plain
	tl.View = View{W: 0.5, H: 0.5}
	if got := place(tl); !approx(got, [4]float64{10, 20, 200, 100}) {
		t.Errorf("top-left quarter: %v", got)
	}
	tl.FlipX = true
	if got := place(tl); !approx(got, [4]float64{-90, 20, 200, 100}) {
		t.Errorf("top-left quarter mirrored: %v", got)
	}
	tl.FlipX, tl.FlipY = false, true
	if got := place(tl); !approx(got, [4]float64{10, -30, 200, 100}) {
		t.Errorf("top-left quarter upside down: %v", got)
	}
}

// A plain or flipped appearance is one piece over the whole rectangle,
// sampling the image as Place puts it.
func TestPiecesPlain(t *testing.T) {
	r := Rect{Left: 10, Top: 20, Width: 100, Height: 50}
	for _, a := range []Appearance{Plain, {Gain: 1, View: Whole, FlipX: true}} {
		ps := a.Pieces(r)
		if len(ps) != 1 || ps[0].Clip != r || ps[0].Turn != 0 {
			t.Fatalf("%+v: pieces %+v", a, ps)
		}
		u, v := ps[0].Source(10, 20)
		wantU := 0.0
		if a.FlipX {
			wantU = 1
		}
		if math.Abs(u-wantU) > 1e-12 || math.Abs(v) > 1e-12 {
			t.Errorf("%+v: top-left corner samples (%g, %g)", a, u, v)
		}
	}
}

// A tilt turns the picture about the rectangle's middle and enlarges it
// just enough that every point of the rectangle still samples the image.
func TestPiecesTiltCovers(t *testing.T) {
	for _, r := range []Rect{{Width: 100, Height: 100}, {Left: 5, Top: 7, Width: 192, Height: 108}, {Width: 30, Height: 90}} {
		for _, deg := range []float64{-20, -7, 3, 15, 20} {
			a := Plain
			a.Tilt = deg
			ps := a.Pieces(r)
			if len(ps) != 1 {
				t.Fatalf("pieces %+v", ps)
			}
			p := ps[0]
			corners := [][2]float64{{r.Left, r.Top}, {r.Left + r.Width, r.Top}, {r.Left, r.Top + r.Height}, {r.Left + r.Width, r.Top + r.Height}}
			edge := false
			for _, c := range corners {
				u, v := p.Source(c[0], c[1])
				if u < -1e-9 || u > 1+1e-9 || v < -1e-9 || v > 1+1e-9 {
					t.Errorf("rect %+v, %g°: corner %v samples (%g, %g), outside the image", r, deg, c, u, v)
				}
				edge = edge || math.Abs(u) < 1e-9 || math.Abs(u-1) < 1e-9 || math.Abs(v) < 1e-9 || math.Abs(v-1) < 1e-9
			}
			if !edge {
				t.Errorf("rect %+v, %g°: enlarged more than needed", r, deg)
			}
			u, v := p.Source(r.Left+r.Width/2, r.Top+r.Height/2)
			if math.Abs(u-0.5) > 1e-9 || math.Abs(v-0.5) > 1e-9 {
				t.Errorf("rect %+v, %g°: the middle samples (%g, %g)", r, deg, u, v)
			}
			if got, want := a.Magnification(r.Width, r.Height), p.Height/r.Height; math.Abs(got-want) > 1e-9 {
				t.Errorf("Magnification %g, drawn %g times taller", got, want)
			}
		}
	}
	// Clockwise: a point right of the middle samples from above it.
	a := Plain
	a.Tilt = 10
	u, v := a.Pieces(Rect{Width: 100, Height: 100})[0].Source(90, 50)
	if !(u > 0.5 && v < 0.5) {
		t.Errorf("clockwise turn: right of the middle samples (%g, %g)", u, v)
	}
}

// A fold shows the same thing at mirrored points, each piece in its own
// half, whatever the view, flip and tilt.
func TestPiecesFoldIsSymmetrical(t *testing.T) {
	r := Rect{Left: 4, Top: 6, Width: 160, Height: 90}
	base := Appearance{Gain: 1, View: View{X: 0.1, Y: 0.3, W: 0.6, H: 0.6}, FlipY: true, Tilt: 9}
	for _, f := range []Fold{FoldLeft, FoldRight, FoldTop, FoldBottom} {
		a := base
		a.Fold = f
		ps := a.Pieces(r)
		if len(ps) != 2 {
			t.Fatalf("fold %d: %d pieces", f, len(ps))
		}
		kept, mirrored := ps[0], ps[1]
		horizontal := f == FoldLeft || f == FoldRight
		for _, pt := range [][2]float64{{20, 30}, {50, 80}, {70, 11}} {
			x, y := pt[0], pt[1]
			if !horizontal {
				x, y = pt[1]*1.5, pt[0]*0.8
			}
			mx, my := 2*(r.Left+r.Width/2)-x, y
			if !horizontal {
				mx, my = x, 2*(r.Top+r.Height/2)-y
			}
			u1, v1 := kept.Source(x, y)
			u2, v2 := mirrored.Source(mx, my)
			if math.Abs(u1-u2) > 1e-9 || math.Abs(v1-v2) > 1e-9 {
				t.Errorf("fold %d: (%g,%g) samples (%g,%g), its mirror (%g,%g)", f, x, y, u1, v1, u2, v2)
			}
		}
		// The kept piece draws what the unfolded appearance draws there.
		plain := base.Pieces(r)[0]
		u1, v1 := kept.Source(kept.Clip.Left+3, kept.Clip.Top+3)
		u2, v2 := plain.Source(kept.Clip.Left+3, kept.Clip.Top+3)
		if math.Abs(u1-u2) > 1e-12 || math.Abs(v1-v2) > 1e-12 {
			t.Errorf("fold %d: the kept half changed", f)
		}
		total := kept.Clip.Width*kept.Clip.Height + mirrored.Clip.Width*mirrored.Clip.Height
		if math.Abs(total-r.Width*r.Height) > 1e-9 {
			t.Errorf("fold %d: halves %+v and %+v do not make up the rectangle", f, kept.Clip, mirrored.Clip)
		}
	}
	if !(Appearance{Gain: 1, View: Whole, Fold: FoldLeft}).Moves() || Plain.Moves() || (Appearance{Gain: 2, View: Whole, Mono: true}).Moves() {
		t.Error("Moves should be true only for a closer view, a tilt or a fold")
	}
}
