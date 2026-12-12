// Package compose says what one frame of a Set is made of (Draw) and draws
// it on the CPU (Render). The GPU renderer (internal/live/screen) draws the
// same Draw in the same order with shaders; Render is its reference, makes
// stills (`nltl-live still`), and lets tests look at whole frames.
//
// Each scene is drawn on its own: the Set's background, then its images
// (bottom first), then the blur, then the text (after the blur, so it stays
// sharp), then the rest of the grade. The scenes are then mixed, bottom
// first, each over the ones below by its Mix, and last the whole frame
// fades toward the background by Blackout.
package compose

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"

	"golang.org/x/image/draw"

	"github.com/nothinglefttolearn/nltl-animate/internal/layout"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/director"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/look"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/scene"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
)

// Scene is one scene's part of a frame.
type Scene struct {
	// Index is the scene's place in the Set.
	Index int
	Frame scene.Frame
	// Mix is how opaque the scene is over the ones below it (the bottom one
	// is always 1).
	Mix float64
	// TextAlpha is how strongly the Set's text shows over it (0: not at
	// all), in TextColor.
	TextAlpha float64
	TextColor color.RGBA
}

// Draw is a whole frame: its scenes, bottom first.
type Draw struct {
	Background color.RGBA
	Scenes     []Scene
	// Blackout is how far the frame has faded to Background (0–1).
	Blackout float64
}

// Players keeps a scene.Player for each scene start the director has on
// screen, and makes each frame's Draw.
type Players struct {
	set     *set.Set
	players map[int]*scene.Player
}

func NewPlayers(s *set.Set) *Players {
	return &Players{set: s, players: map[int]*scene.Player{}}
}

// Draw advances the scenes now on screen to the clock state s and says
// what to draw on a w x h output.
func (p *Players) Draw(now director.Now, s clock.State, w, h int) Draw {
	d := Draw{Background: p.set.Background, Blackout: now.Blackout}
	showing := map[int]bool{}
	for i, sh := range now.Showing {
		showing[sh.Instance] = true
		pl, ok := p.players[sh.Instance]
		if !ok {
			pl = scene.NewPlayer(p.set.Scenes[sh.Scene])
			p.players[sh.Instance] = pl
		}
		pl.SetIntensity(now.Intensity)
		sc := Scene{Index: sh.Scene, Frame: pl.Frame(s, w, h), Mix: sh.Mix, TextColor: p.set.Scenes[sh.Scene].TextColor}
		if i == 0 {
			sc.Mix = 1
		}
		if now.TextInstance == sh.Instance {
			sc.TextAlpha = now.TextAlpha
		}
		d.Scenes = append(d.Scenes, sc)
	}
	// Players for scenes no longer on screen are done.
	for inst := range p.players {
		if !showing[inst] {
			delete(p.players, inst)
		}
	}
	return d
}

// Render draws d on the CPU, from a's images and text, with grain from rng
// (nil for none).
func Render(d Draw, a *assets.Assets, rng *rand.Rand) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, a.W, a.H))
	for i, sc := range d.Scenes {
		img := renderScene(d.Background, sc, a, rng)
		if i == 0 {
			draw.Copy(out, image.Point{}, img, img.Bounds(), draw.Src, nil)
			continue
		}
		drawFaded(out, img, sc.Mix)
	}
	if d.Blackout > 0 {
		bg := image.NewRGBA(out.Bounds())
		draw.Draw(bg, bg.Bounds(), image.NewUniform(d.Background), image.Point{}, draw.Src)
		drawFaded(out, bg, d.Blackout)
	}
	return out
}

func renderScene(bg color.RGBA, sc Scene, a *assets.Assets, rng *rand.Rand) *image.RGBA {
	canvas := image.NewRGBA(image.Rect(0, 0, a.W, a.H))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	for _, l := range sc.Frame.Layers {
		src := a.Mip(sc.Index, l.Image, l.Quad.Height)
		if l.Part != nil {
			// An RGBA's sub-image is always an RGBA.
			src = src.SubImage(l.Part.Rect(src.Bounds().Dx(), src.Bounds().Dy())).(*image.RGBA)
		}
		drawQuad(canvas, src, l.Quad, l.Clip, l.Gain, l.Mono, l.Alpha)
	}
	img := look.Blur(canvas, sc.Frame.Look)
	if sc.TextAlpha > 0 {
		if t := a.Text[sc.TextColor]; t != nil {
			drawQuad(img, t, sc.Frame.Text, nil, 1, false, sc.TextAlpha)
		}
	}
	return look.Grade(img, sc.Frame.Look, rng)
}

// drawQuad draws src scaled and moved to q, and mirrored and turned as q
// says, over dst, in black and white if mono, with its brightness times
// gain and its opacity times alpha (premultiplied, as the GPU's color scale
// does). Past its edges is
// transparent, which smooths them; with a clip, it is cut off there
// instead, its edge pixels filling the clip up to its edges (rounded to
// whole pixels, so a grid's tiles meet with neither a gap nor an overlap).
func drawQuad(dst, src *image.RGBA, q scene.Quad, clip *scene.Rect, gain float64, mono bool, alpha float64) {
	b := dst.Bounds()
	if clip != nil {
		b = image.Rect(int(math.Round(clip.Left)), int(math.Round(clip.Top)),
			int(math.Round(clip.Left+clip.Width)), int(math.Round(clip.Top+clip.Height)))
	}
	layout.DrawPlaced(dst, b, src, q.Placement(), gain, mono, alpha, clip != nil)
}

// drawFaded draws src over dst at opacity alpha.
func drawFaded(dst, src *image.RGBA, alpha float64) {
	for i := range dst.Pix {
		dst.Pix[i] = clamp8(float64(dst.Pix[i])*(1-alpha) + float64(src.Pix[i])*alpha)
	}
}

func clamp8(v float64) uint8 { return uint8(math.Round(min(255, max(0, v)))) }
