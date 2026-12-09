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
	"golang.org/x/image/math/f64"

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
		placed := modulate(a.Mip(sc.Index, l.Image, l.Quad.Height), l.Gain, l.Alpha)
		dst := canvas
		if l.Clip != nil {
			dst = clip(canvas, *l.Clip)
		}
		drawQuad(dst, placed, l.Quad)
	}
	img := look.Blur(canvas, sc.Frame.Look)
	if sc.TextAlpha > 0 {
		if t := a.Text[sc.TextColor]; t != nil {
			drawQuad(img, modulate(t, 1, sc.TextAlpha), sc.Frame.Text)
		}
	}
	return look.Grade(img, sc.Frame.Look, rng)
}

// clip is the part of img inside r, its edges rounded to whole pixels
// (so a grid's tiles meet with neither a gap nor an overlap), sharing img's
// pixels.
func clip(img *image.RGBA, r scene.Rect) *image.RGBA {
	px := image.Rect(int(math.Round(r.Left)), int(math.Round(r.Top)),
		int(math.Round(r.Left+r.Width)), int(math.Round(r.Top+r.Height)))
	return img.SubImage(px).(*image.RGBA)
}

// drawQuad draws src scaled and moved to q, and mirrored as q says, over
// dst (within dst's bounds).
func drawQuad(dst, src *image.RGBA, q scene.Quad) {
	sx := q.Width / float64(src.Bounds().Dx())
	sy := q.Height / float64(src.Bounds().Dy())
	tx, ty := q.Left, q.Top
	if q.FlipX {
		sx, tx = -sx, q.Left+q.Width
	}
	if q.FlipY {
		sy, ty = -sy, q.Top+q.Height
	}
	m := f64.Aff3{sx, 0, tx, 0, sy, ty}
	draw.BiLinear.Transform(dst, m, src, src.Bounds(), draw.Over, nil)
}

// modulate is src with its brightness times gain and its opacity times
// alpha (premultiplied, as the GPU's color scale does).
func modulate(src *image.RGBA, gain, alpha float64) *image.RGBA {
	if gain == 1 && alpha == 1 {
		return src
	}
	out := image.NewRGBA(src.Bounds())
	c, a := gain*alpha, alpha
	for i := 0; i < len(src.Pix); i += 4 {
		out.Pix[i] = clamp8(float64(src.Pix[i]) * c)
		out.Pix[i+1] = clamp8(float64(src.Pix[i+1]) * c)
		out.Pix[i+2] = clamp8(float64(src.Pix[i+2]) * c)
		out.Pix[i+3] = clamp8(float64(src.Pix[i+3]) * a)
	}
	return out
}

// drawFaded draws src over dst at opacity alpha.
func drawFaded(dst, src *image.RGBA, alpha float64) {
	for i := range dst.Pix {
		dst.Pix[i] = clamp8(float64(dst.Pix[i])*(1-alpha) + float64(src.Pix[i])*alpha)
	}
}

func clamp8(v float64) uint8 { return uint8(math.Round(min(255, max(0, v)))) }
