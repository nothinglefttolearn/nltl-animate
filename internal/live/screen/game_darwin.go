//go:build darwin

package screen

import (
	"errors"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/compose"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/scene"
)

// ErrQuit is returned by ebiten.RunGame when the window was closed, or by
// NextFrame to quit.
var ErrQuit = errors.New("quit")

// Prepare makes the assets for a w x h output. It is slow (every image is
// decoded and fitted), so it runs off the main thread while the screen
// stays black.
type Prepare func(w, h int) (*assets.Assets, error)

// NextFrame gives the frame to draw on a w x h output once the assets are
// ready, or ebiten.Termination to stop (the rehearsal's audio ended), or
// ErrQuit. keys are the keys pressed in the window since the last frame, as
// typed: characters, or "right" and "left" for the arrows.
type NextFrame func(w, h int, keys []string) (compose.Draw, error)

// Game draws a Set's frames (compose.Draw) as compose.Render does, with the
// look's shaders.
type Game struct {
	prepare Prepare
	next    NextFrame

	blur, grade *ebiten.Shader

	w, h    int // the output, in device pixels
	loading chan loaded
	ready   bool
	aw, ah  int // the size the assets were made for
	images  [][]*ebiten.Image
	text    map[color.RGBA]*ebiten.Image

	layer *ebiten.Image // a scene: background, images, blur, text
	tmp   *ebiten.Image // between the blur passes
	out   *ebiten.Image // a graded scene, before mixing over the one below
	solid *ebiten.Image // one white pixel, for the blackout

	keys  []string
	chars []rune

	draw  compose.Draw
	have  bool
	count int
}

type loaded struct {
	a   *assets.Assets
	err error
}

// NewGame compiles the shaders.
func NewGame(prepare Prepare, next NextFrame) (*Game, error) {
	blur, err := ebiten.NewShader(BlurSource)
	if err != nil {
		return nil, err
	}
	grade, err := ebiten.NewShader(GradeSource)
	if err != nil {
		return nil, err
	}
	solid := ebiten.NewImage(1, 1)
	solid.Fill(color.White)
	return &Game{prepare: prepare, next: next, blur: blur, grade: grade, solid: solid}, nil
}

// typed is the keys pressed since the last tick: the arrows, and the
// characters typed (so the keyboard's own layout decides where ] is).
func (g *Game) typed() []string {
	g.keys = g.keys[:0]
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) {
		g.keys = append(g.keys, "right")
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) {
		g.keys = append(g.keys, "left")
	}
	g.chars = ebiten.AppendInputChars(g.chars[:0])
	for _, r := range g.chars {
		g.keys = append(g.keys, string(r))
	}
	return g.keys
}

func (g *Game) Update() error {
	if ebiten.IsWindowBeingClosed() {
		return ErrQuit
	}
	keys := g.typed()
	if g.w == 0 {
		return nil // no size yet
	}
	if !g.ready {
		return g.load()
	}
	d, err := g.next(g.w, g.h, keys)
	if err != nil {
		return err
	}
	g.draw, g.have = d, true
	g.count++
	return nil
}

// load starts preparing the assets, and once they're ready puts them on the
// GPU (which has to happen on this thread).
func (g *Game) load() error {
	if g.loading == nil {
		g.loading = make(chan loaded, 1)
		w, h := g.w, g.h
		go func() {
			a, err := g.prepare(w, h)
			g.loading <- loaded{a, err}
		}()
		return nil
	}
	select {
	case l := <-g.loading:
		if l.err != nil {
			return l.err
		}
		g.aw, g.ah = l.a.W, l.a.H
		g.images = make([][]*ebiten.Image, len(l.a.Images))
		for si, imgs := range l.a.Images {
			for _, img := range imgs {
				g.images[si] = append(g.images[si], ebiten.NewImageFromImage(img))
			}
		}
		g.text = map[color.RGBA]*ebiten.Image{}
		for c, img := range l.a.Text {
			g.text[c] = ebiten.NewImageFromImage(img)
		}
		g.ready = true
	default:
	}
	return nil
}

// Layout renders at the display's own resolution: on a Retina screen, twice
// the window's size in points. (Ebitengine calls LayoutF when a game has
// it; Layout is the same, rounded.)
func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	w, h := g.LayoutF(float64(outsideWidth), float64(outsideHeight))
	return int(w), int(h)
}

func (g *Game) LayoutF(outsideWidth, outsideHeight float64) (float64, float64) {
	s := ebiten.Monitor().DeviceScaleFactor()
	return outsideWidth * s, outsideHeight * s
}

func (g *Game) Draw(screen *ebiten.Image) {
	b := screen.Bounds()
	if w, h := b.Dx(), b.Dy(); w != g.w || h != g.h {
		g.resize(w, h)
	}
	if !g.have {
		screen.Fill(color.Black) // still loading
		return
	}
	for i, sc := range g.draw.Scenes {
		g.drawScene(g.draw.Background, sc)
		if i == 0 {
			g.pass(screen, g.grade, g.layer, GradeUniforms(sc.Frame.Look, g.w, g.h, g.count))
			continue
		}
		g.pass(g.out, g.grade, g.layer, GradeUniforms(sc.Frame.Look, g.w, g.h, g.count))
		op := &ebiten.DrawImageOptions{}
		op.ColorScale.ScaleAlpha(float32(sc.Mix))
		screen.DrawImage(g.out, op)
	}
	if a := float32(g.draw.Blackout); a > 0 {
		bg := g.draw.Background
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Scale(float64(g.w), float64(g.h))
		op.ColorScale.Scale(float32(bg.R)/255*a, float32(bg.G)/255*a, float32(bg.B)/255*a, a)
		screen.DrawImage(g.solid, op)
	}
}

// drawScene draws a scene into g.layer, up to the grade: the background,
// its images, the blur, and the text.
func (g *Game) drawScene(bg color.RGBA, sc compose.Scene) {
	g.layer.Fill(bg)
	for _, l := range sc.Frame.Layers {
		op := g.placed(l.Quad)
		c := float32(l.Gain * l.Alpha)
		op.ColorScale.Scale(c, c, c, float32(l.Alpha))
		g.layer.DrawImage(g.images[sc.Index][l.Image], op)
	}
	look := sc.Frame.Look
	if Blurs(look) {
		g.pass(g.tmp, g.blur, g.layer, BlurUniforms(look, true))
		g.pass(g.layer, g.blur, g.tmp, BlurUniforms(look, false))
	}
	if t := g.text[sc.TextColor]; sc.TextAlpha > 0 && t != nil {
		op := g.placed(sc.Frame.Text)
		op.ColorScale.ScaleAlpha(float32(sc.TextAlpha))
		g.layer.DrawImage(t, op)
	}
}

// placed draws an asset (made for aw x ah) at q on the output.
func (g *Game) placed(q scene.Quad) *ebiten.DrawImageOptions {
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(q.Width/float64(g.aw), q.Height/float64(g.ah))
	op.GeoM.Translate(q.Left, q.Top)
	return op
}

func (g *Game) pass(dst *ebiten.Image, s *ebiten.Shader, src *ebiten.Image, uniforms map[string]any) {
	op := &ebiten.DrawRectShaderOptions{Uniforms: uniforms, Blend: ebiten.BlendCopy}
	op.Images[0] = src
	dst.DrawRectShader(g.w, g.h, s, op)
}

func (g *Game) resize(w, h int) {
	for _, img := range []*ebiten.Image{g.layer, g.tmp, g.out} {
		if img != nil {
			img.Deallocate()
		}
	}
	g.w, g.h = w, h
	g.layer = ebiten.NewImage(w, h)
	g.tmp = ebiten.NewImage(w, h)
	g.out = ebiten.NewImage(w, h)
	g.have = false
}
