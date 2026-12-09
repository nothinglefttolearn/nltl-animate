package compose

import (
	"image"
	"image/color"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/director"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/scene"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
)

// flat is a 64 x 36 image of one color, the tests' output size.
func flat(c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 64, 36))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return img
}

// plain is a frame with the scene's first image at q, and a neutral look.
func plain(q scene.Quad, gain, alpha float64) scene.Frame {
	f := scene.Frame{Layers: []scene.Layer{{Image: 0, Quad: q, Alpha: alpha, Gain: gain}}}
	f.Look.Contrast, f.Look.Saturation = 1, 1
	return f
}

var whole = scene.Quad{Width: 64, Height: 36}

// near reports whether c is within 3 levels of r, g, b.
func near(c color.RGBA, r, g, b uint8) bool {
	d := func(x, y uint8) bool { return int(x)-int(y) <= 3 && int(y)-int(x) <= 3 }
	return d(c.R, r) && d(c.G, g) && d(c.B, b)
}

func TestRenderLayersAndCrossfade(t *testing.T) {
	a := &assets.Assets{W: 64, H: 36, Images: [][]*image.RGBA{
		{flat(color.RGBA{200, 0, 0, 255})},
		{flat(color.RGBA{0, 0, 200, 255})},
	}}
	bg := color.RGBA{0, 60, 0, 255}
	// One scene, its image filling the frame.
	out := Render(Draw{Background: bg, Scenes: []Scene{{Index: 0, Frame: plain(whole, 1, 1), Mix: 1}}}, a, nil)
	if c := out.RGBAAt(30, 18); !near(c, 200, 0, 0) {
		t.Errorf("red scene: %v", c)
	}
	// Half the size, centered: the background around it.
	half := scene.Quad{Left: 16, Top: 9, Width: 32, Height: 18}
	out = Render(Draw{Background: bg, Scenes: []Scene{{Index: 0, Frame: plain(half, 1, 1), Mix: 1}}}, a, nil)
	if c := out.RGBAAt(2, 2); !near(c, 0, 60, 0) {
		t.Errorf("background: %v", c)
	}
	// A shade darkens; half opacity shows the background through.
	out = Render(Draw{Background: bg, Scenes: []Scene{{Index: 0, Frame: plain(whole, 0.5, 1), Mix: 1}}}, a, nil)
	if c := out.RGBAAt(30, 18); !near(c, 100, 0, 0) {
		t.Errorf("shade 0.5: %v", c)
	}
	out = Render(Draw{Background: bg, Scenes: []Scene{{Index: 0, Frame: plain(whole, 1, 0.5), Mix: 1}}}, a, nil)
	if c := out.RGBAAt(30, 18); !near(c, 100, 30, 0) {
		t.Errorf("alpha 0.5 over the background: %v", c)
	}
	// Two scenes, the top one half faded in.
	out = Render(Draw{Background: bg, Scenes: []Scene{
		{Index: 0, Frame: plain(whole, 1, 1), Mix: 1},
		{Index: 1, Frame: plain(whole, 1, 1), Mix: 0.5},
	}}, a, nil)
	if c := out.RGBAAt(30, 18); !near(c, 100, 0, 100) {
		t.Errorf("half way through a crossfade: %v", c)
	}
}

func TestRenderText(t *testing.T) {
	white := color.RGBA{255, 255, 255, 255}
	label := image.NewRGBA(image.Rect(0, 0, 64, 36))
	label.SetRGBA(32, 18, white)
	a := &assets.Assets{W: 64, H: 36, Images: [][]*image.RGBA{{flat(color.RGBA{0, 0, 0, 255})}},
		Text: map[color.RGBA]*image.RGBA{white: label}}
	f := plain(whole, 1, 1)
	f.Text = whole
	// The text is drawn after the blur: sharp under a soft grade.
	f.Look.BlurNu, f.Look.BlurRadius = 0.7, 18
	out := Render(Draw{Scenes: []Scene{{Index: 0, Frame: f, Mix: 1, TextAlpha: 1, TextColor: white}}}, a, nil)
	if c := out.RGBAAt(32, 18); c.R < 240 {
		t.Errorf("text pixel %v: the blur reached it", c)
	}
	if c := out.RGBAAt(33, 18); c.R > 10 {
		t.Errorf("next to the text %v: should be untouched", c)
	}
	out = Render(Draw{Scenes: []Scene{{Index: 0, Frame: f, Mix: 1, TextAlpha: 0, TextColor: white}}}, a, nil)
	if c := out.RGBAAt(32, 18); c.R > 10 {
		t.Errorf("text with alpha 0: %v", c)
	}
}

func TestPlayersFollowTheDirector(t *testing.T) {
	m, _ := motion.Get("steady")
	g, _ := grade.Get("muted")
	sc := func(name string) set.Scene {
		return set.Scene{Name: name, Layout: set.Single, Images: []string{"x"}, Motion: m, FreeMotion: m, Grade: g, HoldBeats: 4, Seed: 1, Bars: 3, CrossfadeBeats: 2, Text: true}
	}
	s := &set.Set{PhraseBars: 1, End: set.Loop, Scenes: []set.Scene{sc("a"), sc("b")},
		Text: &set.Text{Words: "X", EveryBars: 2, Bars: 1}}
	d := director.New(s)
	p := NewPlayers(s)
	sawFade, sawText := false, false
	// Scenes change every 3 bars, fading over 2 beats; the text comes round
	// every 2 bars, so some turns fall between changes.
	for beat := 0.0; beat < 40; beat += 1.0 / 30 {
		st := clock.State{Beat: beat, Bar: beat / 4, Mode: clock.Locked}
		now := d.At(st)
		dr := p.Draw(now, st, 64, 36)
		if len(now.Showing) > 1 {
			sawFade = true
		}
		if len(dr.Scenes) != len(now.Showing) || dr.Scenes[0].Mix != 1 || dr.Scenes[len(dr.Scenes)-1].Index != now.Scene {
			t.Fatalf("draw %+v for %+v", dr.Scenes, now)
		}
		for i := 1; i < len(dr.Scenes); i++ {
			if dr.Scenes[i].Index != now.Showing[i].Scene || dr.Scenes[i].Mix != now.Showing[i].Mix {
				t.Fatalf("draw %+v for %+v", dr.Scenes, now)
			}
		}
		for _, ds := range dr.Scenes {
			if ds.TextAlpha > 0 {
				sawText = true
			}
		}
		if len(p.players) > 2 {
			t.Fatalf("%d players kept", len(p.players))
		}
	}
	if !sawFade || !sawText {
		t.Errorf("crossfade seen %v, text seen %v", sawFade, sawText)
	}
}

func TestRenderBlackout(t *testing.T) {
	a := &assets.Assets{W: 64, H: 36, Images: [][]*image.RGBA{{flat(color.RGBA{200, 0, 0, 255})}}}
	bg := color.RGBA{0, 60, 0, 255}
	d := Draw{Background: bg, Scenes: []Scene{{Index: 0, Frame: plain(whole, 1, 1), Mix: 1}}, Blackout: 0.5}
	if c := Render(d, a, nil).RGBAAt(30, 18); !near(c, 100, 30, 0) {
		t.Errorf("half blacked out: %v", c)
	}
	d.Blackout = 1
	if c := Render(d, a, nil).RGBAAt(30, 18); !near(c, 0, 60, 0) {
		t.Errorf("blacked out: %v, want the background", c)
	}
}

func TestPlayersTakeTheControls(t *testing.T) {
	m, _ := motion.Get("nervous")
	g, _ := grade.Get("muted")
	sc := func(name string) set.Scene {
		return set.Scene{Name: name, Layout: set.Single, Images: []string{"x"}, Motion: m, FreeMotion: m, Grade: g, HoldBeats: 4, Seed: 1, Bars: 100, CrossfadeBeats: 4}
	}
	s := &set.Set{PhraseBars: 1, End: set.Loop, Scenes: []set.Scene{sc("a"), sc("b"), sc("c")}}
	d := director.New(s)
	p := NewPlayers(s)
	st := clock.State{Beat: 0, Mode: clock.Locked}
	p.Draw(d.At(st), st, 64, 36)
	// Next twice in quick succession: three scenes, three players.
	d.Next()
	st.Beat = 1
	p.Draw(d.At(st), st, 64, 36)
	d.Next()
	st.Beat = 2
	if dr := p.Draw(d.At(st), st, 64, 36); len(dr.Scenes) != 3 || len(p.players) != 3 {
		t.Errorf("%d scenes drawn, %d players", len(dr.Scenes), len(p.players))
	}
	// Intensity 0: every scene stands still; a blackout reaches the Draw.
	for range 10 {
		d.Intensity(-1)
	}
	d.ToggleBlackout()
	st.Beat = 6.5 // the last crossfade, from beat 2, is over
	dr := p.Draw(d.At(st), st, 64, 36)
	for _, ds := range dr.Scenes {
		if q := ds.Frame.Layers[0].Quad; q != whole {
			t.Errorf("scene %d moves at intensity 0: %+v", ds.Index, q)
		}
	}
	if dr.Blackout != 1 {
		t.Errorf("blackout %g", dr.Blackout)
	}
	if len(p.players) != 1 {
		t.Errorf("%d players kept after the crossfades", len(p.players))
	}
}

// A flipped quad draws the image mirrored, as the GPU does.
func TestRenderFlips(t *testing.T) {
	img := flat(color.RGBA{200, 0, 0, 255})
	for y := range 36 {
		for x := 32; x < 64; x++ {
			img.SetRGBA(x, y, color.RGBA{0, 0, 200, 255}) // red left, blue right
		}
	}
	a := &assets.Assets{W: 64, H: 36, Images: [][]*image.RGBA{{img}}}
	render := func(q scene.Quad) *image.RGBA {
		return Render(Draw{Scenes: []Scene{{Index: 0, Frame: plain(q, 1, 1), Mix: 1}}}, a, nil)
	}
	out := render(whole)
	if l, r := out.RGBAAt(8, 18), out.RGBAAt(56, 18); !near(l, 200, 0, 0) || !near(r, 0, 0, 200) {
		t.Errorf("plain: left %v right %v", l, r)
	}
	mirrored := whole
	mirrored.FlipX = true
	out = render(mirrored)
	if l, r := out.RGBAAt(8, 18), out.RGBAAt(56, 18); !near(l, 0, 0, 200) || !near(r, 200, 0, 0) {
		t.Errorf("mirrored: left %v right %v", l, r)
	}
	// Twice as big and mirrored, its left half off the left of the frame:
	// mirrored, that half is the image's right (blue) one, so the frame shows
	// its left (red) half.
	closer := scene.Quad{Left: -64, Width: 128, Height: 72, FlipX: true}
	out = render(closer)
	if c := out.RGBAAt(32, 18); !near(c, 200, 0, 0) {
		t.Errorf("closer and mirrored: %v", c)
	}
	closer.FlipX = false
	out = render(closer)
	if c := out.RGBAAt(32, 18); !near(c, 0, 0, 200) {
		t.Errorf("closer: %v", c)
	}
}
