package scene

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/layout"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
	"github.com/nothinglefttolearn/nltl-animate/internal/variation"
)

func get(t *testing.T, name string) motion.Motion {
	t.Helper()
	m, ok := motion.Get(name)
	if !ok {
		t.Fatalf("no motion %s", name)
	}
	return m
}

// With a steady clock, the oscillators give exactly nltl-animate's motion.
func TestOscillatorsMatchAFixedTempo(t *testing.T) {
	m := get(t, "restless")
	var o Oscillators
	beat := 0.0
	for range 500 {
		o.Advance(0.137, m.Periods())
		beat += 0.137
		want := m.TurnsAt(beat, 0)
		got := o.Turns(0)
		if math.Abs(got.Breath-want.Breath) > 1e-9 || math.Abs(got.ShakeY-want.ShakeY) > 1e-9 || math.Abs(got.Pulse-want.Pulse) > 1e-9 {
			t.Fatalf("at beat %g: %+v, want %+v", beat, got, want)
		}
	}
	if p := o.Turns(0.25); math.Abs(p.Breath-o.Turns(0).Breath-0.25) > 1e-12 {
		t.Error("a phase should offset every cycle")
	}
}

// Changing the periods mid-cycle changes speed, not position.
func TestChangingPeriodsDoesntJump(t *testing.T) {
	a, b := get(t, "steady"), get(t, "drift") // breath every 8 beats, then 32
	var o Oscillators
	for range 37 {
		o.Advance(0.1, a.Periods())
	}
	before := a.PoseFromTurns(o.Turns(0), 1920, 1080)
	o.Advance(0.001, b.Periods())
	after := a.PoseFromTurns(o.Turns(0), 1920, 1080)
	if math.Abs(after.Zoom-before.Zoom) > 1e-5 || math.Abs(after.X-before.X) > 0.01 {
		t.Errorf("pose jumped: %+v → %+v", before, after)
	}
}

func TestBlend(t *testing.T) {
	a, b := get(t, "steady"), get(t, "drift")
	if Blend(a, b, 0) != a {
		t.Error("weight 0 should be a")
	}
	end := Blend(a, b, 1)
	if end.Breath != b.Breath || end.BreathBeats != b.BreathBeats || end.Pulse != b.Pulse || end.Name != a.Name {
		t.Errorf("weight 1 = %+v", end)
	}
	if mid := Blend(a, b, 0.5); mid.Breath != (a.Breath+b.Breath)/2 || mid.BreathBeats != (a.BreathBeats+b.BreathBeats)/2 {
		t.Errorf("weight 0.5 = %+v", mid)
	}
	if FreeMotion(get(t, "pound")).Pulse != 0 {
		t.Error("free motion should have no pulse")
	}
}

func TestPlace(t *testing.T) {
	// No movement at zoom 1: the image fills the frame exactly.
	if q := Place(motion.Pose{Zoom: 1}, 1920, 1080); q != (Quad{Width: 1920, Height: 1080}) {
		t.Errorf("still: %+v", q)
	}
	// Zoomed in 10% about the center.
	q := Place(motion.Pose{Zoom: 1.1}, 1920, 1080)
	if math.Abs(q.Left+96) > 1e-9 || math.Abs(q.Top+54) > 1e-9 || math.Abs(q.Width-2112) > 1e-9 {
		t.Errorf("zoomed: %+v", q)
	}
	// Moving the view right moves the image left.
	if q := Place(motion.Pose{Zoom: 1, X: 10}, 1920, 1080); q.Left != -10 {
		t.Errorf("shifted: %+v", q)
	}
	// The motion's crop-in always keeps the image's edges out of view.
	m := get(t, "nervous")
	var o Oscillators
	for range 2000 {
		o.Advance(0.05, m.Periods())
		q := Place(m.PoseFromTurns(o.Turns(0), 1920, 1080), 1920, 1080)
		if q.Left > 0 || q.Top > 0 || q.Left+q.Width < 1920 || q.Top+q.Height < 1080 {
			t.Fatalf("an edge shows: %+v", q)
		}
	}
}

// varied is sc with the built-in variation called name.
func varied(t *testing.T, name string, sc set.Scene) set.Scene {
	t.Helper()
	v, ok := variation.Get(name)
	if !ok {
		t.Fatalf("no variation %s", name)
	}
	sc.Variation = v
	return sc
}

func single(t *testing.T, motionName string, images int) set.Scene {
	m := get(t, motionName)
	g, _ := grade.Get("muted")
	sc := set.Scene{Layout: set.Single, Motion: m, FreeMotion: FreeMotion(m), Grade: g, HoldBeats: 4, Seed: 7, Spread: 1}
	for i := range images {
		sc.Images = append(sc.Images, fmt.Sprintf("%d.png", i))
	}
	return sc
}

func TestPlayerFollowsTheClock(t *testing.T) {
	p := NewPlayer(single(t, "pound", 1)) // 12% pulse every beat
	// Locked: a quarter beat in, the pulse is at its brightest.
	p.Frame(clock.State{Beat: 0}, 1920, 1080)
	if f := p.Frame(clock.State{Beat: 0.25}, 1920, 1080); math.Abs(f.Look.Brightness-0.12) > 1e-9 {
		t.Errorf("pulse a quarter beat in: %g", f.Look.Brightness)
	}
	if f := p.Frame(clock.State{Beat: 0.25}, 1920, 1080); f.Look.Contrast != 1.15 || f.Look.BlurNu == 0 {
		t.Errorf("muted look: %+v", f.Look)
	}
	// Free: no pulse at all.
	if f := p.Frame(clock.State{Beat: 1.25, FreeWeight: 1}, 1920, 1080); f.Look.Brightness != 0 {
		t.Errorf("pulse in free time: %g", f.Look.Brightness)
	}
	// Half way to free: half the pulse.
	if f := p.Frame(clock.State{Beat: 2.25, FreeWeight: 0.5}, 1920, 1080); math.Abs(f.Look.Brightness-0.06) > 1e-9 {
		t.Errorf("pulse half free: %g", f.Look.Brightness)
	}
	// The same beat twice gives the same frame.
	a := p.Frame(clock.State{Beat: 3}, 1920, 1080)
	if b := p.Frame(clock.State{Beat: 3}, 1920, 1080); !reflect.DeepEqual(a, b) {
		t.Error("the same beat twice should give the same frame")
	}
}

func TestSingleSwitchesLikeNltlAnimate(t *testing.T) {
	sc := varied(t, "shifting", single(t, "steady", 5)) // shade 15%
	// nltl-animate's order, one frame per switch, and its shades.
	want := layout.Sequence(5, 40, 1, sc.Seed)
	shader := sc.Variation.Deck(sc.Seed)
	// The scene starts at beat 10: appearances count from its start.
	p := NewPlayer(sc)
	p.Frame(clock.State{Beat: 10}, 1920, 1080)
	for k := range 40 {
		f := p.Frame(clock.State{Beat: 10 + float64(k)*4 + 1}, 1920, 1080)
		if len(f.Layers) != 1 {
			t.Fatalf("appearance %d: %d layers", k, len(f.Layers))
		}
		l := f.Layers[0]
		if l.Image != want[k] || l.Gain != shader.At(k, 0).Gain || l.Alpha != 1 {
			t.Fatalf("appearance %d: image %d gain %g, want image %d gain %g", k, l.Image, l.Gain, want[k], shader.At(k, 0).Gain)
		}
	}
	// One image: always it, still a new shade each time.
	p = NewPlayer(varied(t, "shifting", single(t, "steady", 1)))
	p.Frame(clock.State{Beat: 0}, 1920, 1080)
	a := p.Frame(clock.State{Beat: 1}, 1920, 1080).Layers[0]
	b := p.Frame(clock.State{Beat: 5}, 1920, 1080).Layers[0]
	if a.Image != 0 || b.Image != 0 || a.Gain == b.Gain {
		t.Errorf("one image: %+v then %+v", a, b)
	}
}

func TestSingleDissolvesInFreeTime(t *testing.T) {
	p := NewPlayer(single(t, "steady", 3))
	p.Frame(clock.State{Beat: 0, FreeWeight: 1}, 1920, 1080)
	// Half a beat after the switch at beat 4: the new image half in, over
	// the old one.
	f := p.Frame(clock.State{Beat: 4.5, FreeWeight: 1}, 1920, 1080)
	if len(f.Layers) != 2 || f.Layers[0].Alpha != 1 || math.Abs(f.Layers[1].Alpha-0.5) > 1e-9 {
		t.Fatalf("dissolve: %+v", f.Layers)
	}
	if f.Layers[0].Image == f.Layers[1].Image {
		t.Error("the dissolve should be between two images")
	}
	// After the beat, only the new one.
	if f := p.Frame(clock.State{Beat: 5.1, FreeWeight: 1}, 1920, 1080); len(f.Layers) != 1 {
		t.Errorf("after the dissolve: %+v", f.Layers)
	}
	// Locked: a cut.
	q := NewPlayer(single(t, "steady", 3))
	q.Frame(clock.State{Beat: 0}, 1920, 1080)
	if f := q.Frame(clock.State{Beat: 4.01}, 1920, 1080); len(f.Layers) != 1 {
		t.Errorf("locked switch should cut: %+v", f.Layers)
	}
}

func TestLayers(t *testing.T) {
	sc := varied(t, "shifting", single(t, "steady", 3))
	sc.Layout = set.Layers
	p := NewPlayer(sc)
	p.Frame(clock.State{Beat: 0}, 1920, 1080)
	f := p.Frame(clock.State{Beat: 1.3}, 1920, 1080)
	if len(f.Layers) != 3 {
		t.Fatalf("%d layers", len(f.Layers))
	}
	shader := sc.Variation.Deck(sc.Seed)
	for i, l := range f.Layers {
		// Each layer is its own image, a third of a cycle behind the last,
		// with its own shade, as nltl-animate's layers.
		want := Place(sc.Motion.PoseFromTurns(sc.Motion.TurnsAt(1.3, layout.LayerPhase(i, 3, 1)), 1920, 1080), 1920, 1080)
		if l.Image != i || l.Gain != shader.At(i, 0).Gain || math.Abs(l.Quad.Left-want.Left) > 1e-6 || math.Abs(l.Quad.Width-want.Width) > 1e-6 {
			t.Errorf("layer %d: %+v, want quad %+v", i, l, want)
		}
	}
	if f.Layers[0].Quad == f.Layers[1].Quad {
		t.Error("layers should move against each other")
	}
}

func TestTextQuad(t *testing.T) {
	sc := single(t, "nervous", 1) // strong shake
	p := NewPlayer(sc)
	p.Frame(clock.State{Beat: 0}, 1920, 1080)
	f := p.Frame(clock.State{Beat: 0.7}, 1920, 1080)
	img, text := f.Layers[0].Quad, f.Text
	// Same zoom (the breath), half the shake.
	if img.Width != text.Width {
		t.Errorf("text zoom %g, image %g", text.Width, img.Width)
	}
	center := func(q Quad) float64 { return q.Left + q.Width/2 }
	if d, dt := center(img)-960, center(text)-960; math.Abs(dt-d/2) > 1e-6 || d == 0 {
		t.Errorf("text shake %g, image %g", dt, d)
	}
}

func TestIntensity(t *testing.T) {
	sc := single(t, "nervous", 3)
	sc.Variation = variation.Variation{Name: "lighter", Shade: 20}
	frame := func(k float64) Frame {
		p := NewPlayer(sc)
		p.SetIntensity(k)
		p.Frame(clock.State{Beat: 0}, 1920, 1080)
		return p.Frame(clock.State{Beat: 0.7}, 1920, 1080)
	}
	as, half, still := frame(1), frame(0.5), frame(0)
	// Still: the frame exactly, no pulse, no shade.
	l := still.Layers[0]
	if l.Quad != (Quad{Width: 1920, Height: 1080}) || l.Gain != 1 || still.Look.Brightness != 0 {
		t.Errorf("intensity 0: %+v, brightness %g", l, still.Look.Brightness)
	}
	// Half: half the pulse and the shade, and the same cycles (the periods
	// aren't scaled).
	if math.Abs(half.Look.Brightness-as.Look.Brightness/2) > 1e-12 || as.Look.Brightness == 0 {
		t.Errorf("pulse at half intensity %g, as designed %g", half.Look.Brightness, as.Look.Brightness)
	}
	if g, a := half.Layers[0].Gain-1, as.Layers[0].Gain-1; math.Abs(g-a/2) > 1e-12 || a == 0 {
		t.Errorf("shade at half intensity %g, as designed %g", g, a)
	}
	if s := Scale(sc.Motion, 0.5); s.BreathBeats != sc.Motion.BreathBeats || s.Breath != sc.Motion.Breath/2 || s.Shake != sc.Motion.Shake/2 {
		t.Errorf("scaled motion %+v", s)
	}
	p := NewPlayer(sc)
	p.SetIntensity(-1)
	if p.intensity != 0 {
		t.Error("negative intensity")
	}
}

// Flips and reframes come from the same appearances as nltl-animate's, and
// the intensity scales them like the shade.
func TestSingleFlipsAndReframes(t *testing.T) {
	sc := varied(t, "scattered", single(t, "steady", 3))
	v := sc.Variation.Deck(sc.Seed)
	p := NewPlayer(sc)
	p.Frame(clock.State{Beat: 0}, 1920, 1080)
	var flipped, closer int
	for k := range 40 {
		f := p.Frame(clock.State{Beat: float64(k)*4 + 1}, 1920, 1080)
		l, a := f.Layers[0], v.At(k, 0)
		move := Place(get(t, "steady").PoseFromTurns(p.osc.Turns(0), 1920, 1080), 1920, 1080)
		if l.Quad != Show(l.Image, a, move, nil)[0].Quad || l.Gain != a.Gain {
			t.Fatalf("appearance %d: %+v, want the motion's quad showing %+v", k, l.Quad, a)
		}
		// The view fills the motion's quad: the image reaches past it.
		if l.Quad.Left > move.Left+1e-9 || l.Quad.Top > move.Top+1e-9 ||
			l.Quad.Left+l.Quad.Width < move.Left+move.Width-1e-9 || l.Quad.Top+l.Quad.Height < move.Top+move.Height-1e-9 {
			t.Fatalf("appearance %d: %+v doesn't cover %+v", k, l.Quad, move)
		}
		if l.Quad.FlipX || l.Quad.FlipY {
			flipped++
		}
		if l.Quad.Width > move.Width+1e-9 {
			closer++
		}
	}
	if flipped < 10 || flipped > 30 || closer < 35 {
		t.Errorf("40 appearances: %d flipped (want about half), %d closer", flipped, closer)
	}

	// At intensity 0, plain.
	p.SetIntensity(0)
	l := p.Frame(clock.State{Beat: 200}, 1920, 1080).Layers[0]
	if l.Quad.FlipX || l.Quad.FlipY || l.Gain != 1 || l.Quad != (Quad{Width: 1920, Height: 1080}) {
		t.Errorf("intensity 0: %+v", l)
	}
}

func TestShow(t *testing.T) {
	q := Quad{Left: 10, Top: 20, Width: 100, Height: 50}
	if got := Show(2, variation.Plain, q, nil); len(got) != 1 || got[0].Quad != q || got[0].Image != 2 || got[0].Clip != nil || got[0].Gain != 1 {
		t.Errorf("plain: %+v", got)
	}
	a := variation.Plain
	a.FlipX, a.View = true, variation.View{W: 0.5, H: 0.5}
	if got, want := Show(0, a, q, nil)[0].Quad, (Quad{Left: -90, Top: 20, Width: 200, Height: 100, FlipX: true}); got != want {
		t.Errorf("top-left quarter mirrored: %+v, want %+v", got, want)
	}
	// A tilt turns the image about q's middle; mono rides along.
	a = variation.Plain
	a.Tilt, a.Mono = 10, true
	l := Show(0, a, q, nil)[0]
	if math.Abs(l.Quad.Turn-10*math.Pi/180) > 1e-12 || l.Quad.PivotX != 60 || l.Quad.PivotY != 45 || !l.Mono || l.Quad.Width <= 100 {
		t.Errorf("tilted: %+v", l)
	}
	// A fold is two layers, each cut off at its half of q, within the clip.
	a = variation.Plain
	a.Fold = variation.FoldLeft
	clip := Rect{Left: 0, Top: 25, Width: 200, Height: 30}
	ls := Show(1, a, q, &clip)
	if len(ls) != 2 {
		t.Fatalf("fold: %d layers", len(ls))
	}
	if *ls[0].Clip != (Rect{Left: 10, Top: 25, Width: 50, Height: 30}) || *ls[1].Clip != (Rect{Left: 60, Top: 25, Width: 50, Height: 30}) {
		t.Errorf("fold clips %+v, %+v", *ls[0].Clip, *ls[1].Clip)
	}
	if ls[0].Quad.FlipX == ls[1].Quad.FlipX || ls[1].Quad.Left != 10 {
		t.Errorf("fold quads %+v, %+v: the second should mirror the first about the middle", ls[0].Quad, ls[1].Quad)
	}
}

func grid(t *testing.T, motionName string, images, n int, tiles string) set.Scene {
	sc := single(t, motionName, images)
	sc.Layout, sc.GridN, sc.Tiles = set.Grid, n, tiles
	return sc
}

// The tiles cover the frame, each clipped to its own cell, every one
// moving the same way within it.
func TestGridTiles(t *testing.T) {
	const w, h, n = 1920, 1080, 3
	p := NewPlayer(grid(t, "nervous", 1, n, set.Same))
	p.Frame(clock.State{}, w, h)
	f := p.Frame(clock.State{Beat: 1.3}, w, h)
	if len(f.Layers) != n*n {
		t.Fatalf("%d layers, want %d", len(f.Layers), n*n)
	}
	area := 0.0
	first := f.Layers[0]
	for i, l := range f.Layers {
		c := *l.Clip
		area += c.Width * c.Height
		if want := (Rect{Left: float64(i%n) * w / n, Top: float64(i/n) * h / n, Width: w / n, Height: h / n}); c != want {
			t.Errorf("tile %d clip %+v, want %+v", i, c, want)
		}
		// The image covers its tile: the motion's crop-in keeps its edges
		// out of view, as in single.
		q := l.Quad
		if q.Left > c.Left || q.Top > c.Top || q.Left+q.Width < c.Left+c.Width || q.Top+q.Height < c.Top+c.Height {
			t.Errorf("tile %d: an edge shows: %+v in %+v", i, q, c)
		}
		if dx, dy := q.Left-c.Left-(first.Quad.Left-first.Clip.Left), q.Top-c.Top-(first.Quad.Top-first.Clip.Top); math.Abs(dx) > 1e-9 || math.Abs(dy) > 1e-9 {
			t.Errorf("tile %d moves differently from tile 0", i)
		}
	}
	if math.Abs(area-w*h) > 1e-6 {
		t.Errorf("tiles cover %g px², want %d", area, w*h)
	}
}

// Same tiles all show single's image for each switch; mixed tiles are dealt
// as nltl-animate's MosaicSequence deals them. Each tile at each switch is
// its own appearance, as in layout.Mosaic.
func TestGridImages(t *testing.T) {
	const n = 2
	same := NewPlayer(varied(t, "shifting", grid(t, "steady", 4, n, set.Same)))
	mixed := NewPlayer(varied(t, "shifting", grid(t, "steady", 4, n, set.Mixed)))
	want := layout.MosaicSequence(4, n*n, 6, 7)
	seq := layout.Sequence(4, 6, 1, 7)
	v, _ := variation.Get("shifting")
	deck := v.Deck(7)
	for k := range 6 {
		st := clock.State{Beat: float64(k)*4 + 0.5}
		for i, l := range same.Frame(st, 64, 36).Layers {
			if l.Image != seq[k] {
				t.Errorf("same, switch %d, tile %d: image %d, want %d", k, i, l.Image, seq[k])
			}
			if want := deck.At(k*n*n+i, 0).Gain; math.Abs(l.Gain-want) > 1e-12 {
				t.Errorf("same, switch %d, tile %d: shade %g, want %g", k, i, l.Gain, want)
			}
		}
		var got []int
		for _, l := range mixed.Frame(st, 64, 36).Layers {
			got = append(got, l.Image)
		}
		if !reflect.DeepEqual(got, want[k]) {
			t.Errorf("mixed, switch %d: %v, want %v", k, got, want[k])
		}
	}
}

// In free time a switch dissolves in every tile: the tile before under the
// new one.
func TestGridDissolves(t *testing.T) {
	p := NewPlayer(grid(t, "steady", 3, 2, set.Mixed))
	p.Frame(clock.State{}, 64, 36)
	f := p.Frame(clock.State{Beat: 4.25, FreeWeight: 1, Mode: clock.Free}, 64, 36)
	if len(f.Layers) != 8 {
		t.Fatalf("%d layers, want 8", len(f.Layers))
	}
	for i := 0; i < 8; i += 2 {
		under, over := f.Layers[i], f.Layers[i+1]
		if under.Alpha != 1 || math.Abs(over.Alpha-0.25) > 1e-12 || *under.Clip != *over.Clip || under.Image == over.Image {
			t.Errorf("tile %d: %+v under %+v", i/2, under, over)
		}
	}
}

// The live train is nltl-animate's: at a steady tempo its cars are where
// layout.Train puts them, showing the same images with the same
// appearances.
func TestTrainMatchesNltlAnimate(t *testing.T) {
	const w, h, bpm = 1920, 1080, 120
	sc := single(t, "still", 3)
	sc.Layout, sc.Motion, sc.FreeMotion = set.Train, motion.Motion{Name: "still", BreathBeats: 8, PulseBeats: 1}, motion.Motion{}
	sc.Variation = variation.Variation{Name: "everything", Shade: 15, Flip: 50, Reframe: 60, Tilt: 8, Mono: 30, Fold: 30}
	sc.Train = layout.DefaultTrainOptions()
	sc.Train.Beats = 2
	sc.Aspects = []float64{1, 1.5, 0.75}

	opts := sc.Train
	opts.Variation, opts.Seed = sc.Variation.Deck(sc.Seed), sc.Seed
	track, err := layout.NewTrainTrack(sc.Aspects, w, h, opts)
	if err != nil {
		t.Fatal(err)
	}
	perSecond := float64(bpm) / 60 / opts.Beats // as layout.Train moves at --bpm
	p := NewPlayer(sc)
	for frame := 0; frame < 300; frame += 7 {
		sec := float64(frame) / 30
		f := p.Frame(clock.State{Beat: sec * bpm / 60}, w, h)
		cars := track.Cars(sec * perSecond * opts.Spacing)
		// Each car as nltl-animate draws it: its appearance filling its
		// rectangle, cut off there if it moves the picture, a fold in two.
		var want []Layer
		for _, c := range cars {
			car := Rect{Left: c.Left, Top: c.Top, Width: c.Width, Height: c.Height}
			var cut *Rect
			if c.Look.Moves() {
				cut = &car
			}
			want = append(want, withAlpha(Show(c.Image, c.Look, Quad{Left: c.Left, Top: c.Top, Width: c.Width, Height: c.Height}, cut), c.Alpha)...)
		}
		if len(f.Layers) != len(want) || len(cars) == 0 {
			t.Fatalf("frame %d: %d layers, want %d for %d cars", frame, len(f.Layers), len(want), len(cars))
		}
		near := func(a, b float64) bool { return math.Abs(a-b) < 1e-6 }
		for i, w := range want {
			l := f.Layers[i]
			if (l.Clip == nil) != (w.Clip == nil) || l.Clip != nil && !(near(l.Clip.Left, w.Clip.Left) && near(l.Clip.Width, w.Clip.Width)) {
				t.Fatalf("frame %d layer %d: clip %v, want %v", frame, i, l.Clip, w.Clip)
			}
			q, wq := l.Quad, w.Quad
			if l.Image != w.Image || l.Gain != w.Gain || l.Mono != w.Mono || !near(l.Alpha, w.Alpha) ||
				!near(q.Left, wq.Left) || !near(q.Top, wq.Top) || !near(q.Width, wq.Width) || !near(q.Turn, wq.Turn) ||
				q.FlipX != wq.FlipX || q.FlipY != wq.FlipY {
				t.Fatalf("frame %d layer %d: %+v, want %+v", frame, i, l, w)
			}
		}
	}
}

func patchwork(t *testing.T, motionName string, images, n int, patches string) set.Scene {
	sc := single(t, motionName, images)
	sc.Layout, sc.PatchN, sc.Uneven, sc.Patches = set.Patchwork, n, 60, patches
	return sc
}

// The patches cover the frame in whole pixels, each clipped to its own
// rectangle and showing its part of the image's sheet, with the image
// covering the patch as it moves.
func TestPatchworkPatches(t *testing.T) {
	const w, h, n = 1920, 1080, 9
	sc := patchwork(t, "nervous", 1, n, set.Same)
	p := NewPlayer(sc)
	p.Frame(clock.State{}, w, h)
	f := p.Frame(clock.State{Beat: 1.3}, w, h)
	if len(f.Layers) != n {
		t.Fatalf("%d layers, want %d", len(f.Layers), n)
	}
	want := layout.Patches(n, sc.Uneven, float64(w)/h, sc.Seed)
	area := 0.0
	for i, l := range f.Layers {
		c := *l.Clip
		area += c.Width * c.Height
		r := want[i].Rect(w, h)
		if c != (Rect{Left: float64(r.Min.X), Top: float64(r.Min.Y), Width: float64(r.Dx()), Height: float64(r.Dy())}) {
			t.Errorf("patch %d clip %+v, want %v", i, c, r)
		}
		if l.Part == nil || *l.Part != want[i] {
			t.Errorf("patch %d part %v, want %+v", i, l.Part, want[i])
		}
		q := l.Quad
		if q.Left > c.Left || q.Top > c.Top || q.Left+q.Width < c.Left+c.Width || q.Top+q.Height < c.Top+c.Height {
			t.Errorf("patch %d: an edge shows: %+v in %+v", i, q, c)
		}
	}
	if area != w*h {
		t.Errorf("patches cover %g px², want %d", area, w*h)
	}
}

// Same patches all show single's image for each switch; mixed patches are
// dealt as nltl-animate's MosaicSequence deals them. Each patch at each
// switch is its own appearance, as in layout.Patchwork.
func TestPatchworkImages(t *testing.T) {
	const n = 5
	same := NewPlayer(varied(t, "shifting", patchwork(t, "steady", 4, n, set.Same)))
	mixed := NewPlayer(varied(t, "shifting", patchwork(t, "steady", 4, n, set.Mixed)))
	want := layout.MosaicSequence(4, n, 6, 7)
	seq := layout.Sequence(4, 6, 1, 7)
	v, _ := variation.Get("shifting")
	deck := v.Deck(7)
	for k := range 6 {
		st := clock.State{Beat: float64(k)*4 + 0.5}
		for i, l := range same.Frame(st, 64, 36).Layers {
			if l.Image != seq[k] {
				t.Errorf("same, switch %d, patch %d: image %d, want %d", k, i, l.Image, seq[k])
			}
			if want := deck.At(k*n+i, 0).Gain; math.Abs(l.Gain-want) > 1e-12 {
				t.Errorf("same, switch %d, patch %d: shade %g, want %g", k, i, l.Gain, want)
			}
		}
		var got []int
		for _, l := range mixed.Frame(st, 64, 36).Layers {
			got = append(got, l.Image)
		}
		if !reflect.DeepEqual(got, want[k]) {
			t.Errorf("mixed, switch %d: %v, want %v", k, got, want[k])
		}
	}
}

// In free time a switch dissolves in every patch: the patch before under
// the new one.
func TestPatchworkDissolves(t *testing.T) {
	p := NewPlayer(patchwork(t, "steady", 3, 4, set.Mixed))
	p.Frame(clock.State{}, 64, 36)
	f := p.Frame(clock.State{Beat: 4.25, FreeWeight: 1, Mode: clock.Free}, 64, 36)
	if len(f.Layers) != 8 {
		t.Fatalf("%d layers, want 8", len(f.Layers))
	}
	for i := 0; i < 8; i += 2 {
		under, over := f.Layers[i], f.Layers[i+1]
		if under.Alpha != 1 || math.Abs(over.Alpha-0.25) > 1e-12 || *under.Clip != *over.Clip || under.Image == over.Image {
			t.Errorf("patch %d: %+v under %+v", i/2, under, over)
		}
	}
}
