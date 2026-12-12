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
	sc := single(t, "shifting", 5) // shade 15%
	// nltl-animate's order, one frame per switch, and its shades.
	want := layout.Sequence(5, 40, 1, sc.Seed)
	shader := sc.Motion.Variety(sc.Seed)
	// The scene starts at beat 10: appearances count from its start.
	p := NewPlayer(sc)
	p.Frame(clock.State{Beat: 10}, 1920, 1080)
	for k := range 40 {
		f := p.Frame(clock.State{Beat: 10 + float64(k)*4 + 1}, 1920, 1080)
		if len(f.Layers) != 1 {
			t.Fatalf("appearance %d: %d layers", k, len(f.Layers))
		}
		l := f.Layers[0]
		if l.Image != want[k] || l.Gain != shader.Gain(k, 0) || l.Alpha != 1 {
			t.Fatalf("appearance %d: image %d gain %g, want image %d gain %g", k, l.Image, l.Gain, want[k], shader.Gain(k, 0))
		}
	}
	// One image: always it, still a new shade each time.
	p = NewPlayer(single(t, "shifting", 1))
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
	sc := single(t, "shifting", 3)
	sc.Layout = set.Layers
	p := NewPlayer(sc)
	p.Frame(clock.State{Beat: 0}, 1920, 1080)
	f := p.Frame(clock.State{Beat: 1.3}, 1920, 1080)
	if len(f.Layers) != 3 {
		t.Fatalf("%d layers", len(f.Layers))
	}
	shader := sc.Motion.Variety(sc.Seed)
	for i, l := range f.Layers {
		// Each layer is its own image, a third of a cycle behind the last,
		// with its own shade, as nltl-animate's layers.
		want := Place(sc.Motion.PoseFromTurns(sc.Motion.TurnsAt(1.3, layout.LayerPhase(i, 3, 1)), 1920, 1080), 1920, 1080)
		if l.Image != i || l.Gain != shader.Gain(i, 0) || math.Abs(l.Quad.Left-want.Left) > 1e-6 || math.Abs(l.Quad.Width-want.Width) > 1e-6 {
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
	sc.Motion.Shade = 20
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
	sc := single(t, "scattered", 3)
	v := sc.Motion.Variety(sc.Seed)
	p := NewPlayer(sc)
	p.Frame(clock.State{Beat: 0}, 1920, 1080)
	var flipped, closer int
	for k := range 40 {
		f := p.Frame(clock.State{Beat: float64(k)*4 + 1}, 1920, 1080)
		l, a := f.Layers[0], v.At(k, 0)
		move := Place(get(t, "scattered").PoseFromTurns(p.osc.Turns(0), 1920, 1080), 1920, 1080)
		if l.Quad != move.Show(a) || l.Gain != a.Gain {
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

func TestQuadShow(t *testing.T) {
	q := Quad{Left: 10, Top: 20, Width: 100, Height: 50}
	if got := q.Show(motion.Plain); got != q {
		t.Errorf("plain: %+v", got)
	}
	a := motion.Plain
	a.FlipX, a.View = true, motion.View{W: 0.5, H: 0.5}
	if got, want := q.Show(a), (Quad{Left: -90, Top: 20, Width: 200, Height: 100, FlipX: true}); got != want {
		t.Errorf("top-left quarter mirrored: %+v, want %+v", got, want)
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
	same := NewPlayer(grid(t, "shifting", 4, n, set.Same))
	mixed := NewPlayer(grid(t, "shifting", 4, n, set.Mixed))
	want := layout.MosaicSequence(4, n*n, 6, 7)
	seq := layout.Sequence(4, 6, 1, 7)
	v := get(t, "shifting").Variety(7)
	for k := range 6 {
		st := clock.State{Beat: float64(k)*4 + 0.5}
		for i, l := range same.Frame(st, 64, 36).Layers {
			if l.Image != seq[k] {
				t.Errorf("same, switch %d, tile %d: image %d, want %d", k, i, l.Image, seq[k])
			}
			if want := v.At(k*n*n+i, 0).Gain; math.Abs(l.Gain-want) > 1e-12 {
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
	m := get(t, "scattered")
	sc := single(t, "still", 3)
	sc.Layout, sc.Motion, sc.FreeMotion = set.Train, motion.Motion{Name: "still-but-varied", BreathBeats: 8, PulseBeats: 1, Flip: m.Flip, Reframe: m.Reframe, Shade: m.Shade}, motion.Motion{}
	sc.Train = layout.DefaultTrainOptions()
	sc.Train.Beats = 2
	sc.Aspects = []float64{1, 1.5, 0.75}

	opts := sc.Train
	opts.Variety, opts.Seed = sc.Motion.Variety(sc.Seed), sc.Seed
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
		if len(f.Layers) != len(cars) || len(cars) == 0 {
			t.Fatalf("frame %d: %d layers, %d cars", frame, len(f.Layers), len(cars))
		}
		for i, c := range cars {
			l := f.Layers[i]
			got := carRect(l)
			if (l.Clip == nil) != (c.Look.View == motion.Whole) {
				t.Fatalf("frame %d car %d: clip %v for view %+v: only a closer view is cut off", frame, i, l.Clip, c.Look.View)
			}
			if l.Image != c.Image || math.Abs(got.Left-c.Left) > 1e-6 || math.Abs(got.Top-c.Top) > 1e-6 ||
				math.Abs(got.Width-c.Width) > 1e-6 || math.Abs(l.Alpha-c.Alpha) > 1e-9 || math.Abs(l.Gain-c.Look.Gain) > 1e-12 {
				t.Fatalf("frame %d car %d: %+v (clip %+v), want %+v", frame, i, l, got, c)
			}
			if want := (Quad{Left: c.Left, Top: c.Top, Width: c.Width, Height: c.Height}).Show(c.Look); math.Abs(l.Quad.Width-want.Width) > 1e-6 || l.Quad.FlipX != want.FlipX {
				t.Fatalf("frame %d car %d: quad %+v, want %+v", frame, i, l.Quad, want)
			}
		}
	}
}

// The motion moves the whole train, as nltl-animate moves its frame.
func TestTrainMovesWithTheMotion(t *testing.T) {
	sc := single(t, "drift", 1)
	sc.Layout, sc.Train, sc.Aspects = set.Train, layout.DefaultTrainOptions(), []float64{1}
	still := sc
	still.Motion, still.FreeMotion = get(t, "still"), get(t, "still")
	a, b := NewPlayer(sc), NewPlayer(still)
	a.Frame(clock.State{}, 640, 360)
	b.Frame(clock.State{}, 640, 360)
	st := clock.State{Beat: 6}
	fa, fb := a.Frame(st, 640, 360), b.Frame(st, 640, 360)
	pose := Place(sc.Motion.PoseFromTurns(a.osc.Turns(0), 640, 360), 640, 360)
	sx := pose.Width / 640
	for i := range fa.Layers {
		ca, cb := carRect(fa.Layers[i]), carRect(fb.Layers[i])
		if math.Abs(ca.Left-(pose.Left+cb.Left*sx)) > 1e-9 || math.Abs(ca.Width-cb.Width*sx) > 1e-9 {
			t.Fatalf("car %d: %+v, want %+v moved by %+v", i, ca, cb, pose)
		}
	}
}

// carRect is where a train's car is: its clip, or for the whole image, its
// quad.
func carRect(l Layer) Rect {
	if l.Clip != nil {
		return *l.Clip
	}
	return Rect{Left: l.Quad.Left, Top: l.Quad.Top, Width: l.Quad.Width, Height: l.Quad.Height}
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
	same := NewPlayer(patchwork(t, "shifting", 4, n, set.Same))
	mixed := NewPlayer(patchwork(t, "shifting", 4, n, set.Mixed))
	want := layout.MosaicSequence(4, n, 6, 7)
	seq := layout.Sequence(4, 6, 1, 7)
	v := get(t, "shifting").Variety(7)
	for k := range 6 {
		st := clock.State{Beat: float64(k)*4 + 0.5}
		for i, l := range same.Frame(st, 64, 36).Layers {
			if l.Image != seq[k] {
				t.Errorf("same, switch %d, patch %d: image %d, want %d", k, i, l.Image, seq[k])
			}
			if want := v.At(k*n+i, 0).Gain; math.Abs(l.Gain-want) > 1e-12 {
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
