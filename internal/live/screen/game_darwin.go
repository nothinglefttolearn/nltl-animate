//go:build darwin

package screen

import (
	"errors"
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/nothinglefttolearn/nltl-animate/internal/frames"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/scene"
)

// ErrQuit is returned by Run when the window was closed or Q or Escape
// pressed.
var ErrQuit = errors.New("quit")

// NextFrame gives the frame to draw on a w x h output, or ebiten.Termination
// to stop (the rehearsal's audio ended).
type NextFrame func(w, h int) (scene.Frame, error)

// Game draws one image as a scene says, through the look's shaders.
type Game struct {
	src  image.Image
	next NextFrame

	blur, grade *ebiten.Shader

	w, h   int // the output, in device pixels
	fitted *ebiten.Image
	layer  *ebiten.Image // the image placed, then blurred
	tmp    *ebiten.Image // between the blur passes

	frame  scene.Frame
	count  int
	haveIt bool
}

// NewGame compiles the shaders. src is the scene's image, fitted to the
// output when the output's size is known.
func NewGame(src image.Image, next NextFrame) (*Game, error) {
	blur, err := ebiten.NewShader(BlurSource)
	if err != nil {
		return nil, err
	}
	grade, err := ebiten.NewShader(GradeSource)
	if err != nil {
		return nil, err
	}
	return &Game{src: src, next: next, blur: blur, grade: grade}, nil
}

func (g *Game) Update() error {
	if ebiten.IsWindowBeingClosed() ||
		inpututil.IsKeyJustPressed(ebiten.KeyQ) || inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		return ErrQuit
	}
	if g.w == 0 {
		return nil // no size yet
	}
	f, err := g.next(g.w, g.h)
	if err != nil {
		return err
	}
	g.frame, g.haveIt = f, true
	g.count++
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
		return // the next Update makes a frame for this size
	}
	if !g.haveIt {
		return
	}

	// The image, where the scene puts it.
	g.layer.Clear()
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	q := g.frame.Image
	op.GeoM.Scale(q.Width/float64(g.w), q.Height/float64(g.h))
	op.GeoM.Translate(q.Left, q.Top)
	g.layer.DrawImage(g.fitted, op)

	// The blur, across then down.
	l := g.frame.Look
	if Blurs(l) {
		g.pass(g.tmp, g.blur, g.layer, BlurUniforms(l, true))
		g.pass(g.layer, g.blur, g.tmp, BlurUniforms(l, false))
	}

	// The rest of the grade, onto the screen.
	g.pass(screen, g.grade, g.layer, GradeUniforms(l, g.w, g.h, g.count))
}

func (g *Game) pass(dst *ebiten.Image, s *ebiten.Shader, src *ebiten.Image, uniforms map[string]any) {
	op := &ebiten.DrawRectShaderOptions{Uniforms: uniforms, Blend: ebiten.BlendCopy}
	op.Images[0] = src
	dst.DrawRectShader(g.w, g.h, s, op)
}

func (g *Game) resize(w, h int) {
	for _, img := range []*ebiten.Image{g.fitted, g.layer, g.tmp} {
		if img != nil {
			img.Deallocate()
		}
	}
	g.w, g.h = w, h
	g.fitted = ebiten.NewImageFromImage(frames.Cover(g.src, w, h))
	g.layer = ebiten.NewImage(w, h)
	g.tmp = ebiten.NewImage(w, h)
	g.haveIt = false
}
