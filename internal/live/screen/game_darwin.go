//go:build darwin

package screen

import (
	"errors"
	"image"
	"image/color"
	"math"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/colorm"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/compose"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/scene"
	"github.com/nothinglefttolearn/nltl-animate/internal/variation"
)

// ErrQuit is returned by ebiten.RunGame when the window was closed, or by
// NextFrame to quit.
var ErrQuit = errors.New("quit")

// Prepare makes the assets for a w x h output, handing each part to to as
// it's ready (as assets.Each does). It is slow (every image is decoded and
// fitted), so it runs off the main thread: the screen stays black until the
// first scene is on the GPU, and the others follow while it plays.
type Prepare func(w, h int, to assets.Loaded) error

// uploadPerTick is how many images go to the GPU each frame while loading:
// a few milliseconds' work, so the frames keep coming.
const uploadPerTick = 2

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
	first   int // the scene to show first: ready once it's loaded
	started bool
	ready   bool
	aw, ah  int // the size the assets were made for
	images  [][]*ebiten.Image
	loaded  []bool
	text    map[color.RGBA]*ebiten.Image

	// What Prepare has handed over, waiting for the GPU.
	mu       sync.Mutex
	incoming []piece
	textIn   map[color.RGBA]*image.RGBA
	finished bool
	err      error
	settled  bool // finished, all uploaded, and Done told
	// Done, if set, hears when Prepare has finished: nil, or what it
	// couldn't load (scenes with a broken image are never shown).
	Done func(error)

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

// piece is a scene's images, being uploaded from next on.
type piece struct {
	scene int
	imgs  []*image.RGBA
	next  int
}

// NewGame compiles the shaders. The Set has scenes, and it starts on first.
func NewGame(prepare Prepare, next NextFrame, scenes, first int) (*Game, error) {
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
	return &Game{prepare: prepare, next: next, blur: blur, grade: grade, solid: solid,
		first: first, images: make([][]*ebiten.Image, scenes), loaded: make([]bool, scenes)}, nil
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
	if err := g.load(); err != nil {
		return err
	}
	if !g.ready {
		return nil
	}
	d, err := g.next(g.w, g.h, keys)
	if err != nil {
		return err
	}
	g.draw, g.have = d, true
	g.count++
	return nil
}

// Loaded reports whether scene's images are on the GPU (call it from
// NextFrame).
func (g *Game) Loaded(scene int) bool { return scene >= 0 && scene < len(g.loaded) && g.loaded[scene] }

// load starts preparing the assets, and puts what's ready on the GPU, a
// little each frame (that has to happen on this thread).
func (g *Game) load() error {
	if !g.started {
		g.started = true
		g.aw, g.ah = g.w, g.h
		w, h := g.w, g.h
		go func() {
			err := g.prepare(w, h, assets.Loaded{
				Text: func(t map[color.RGBA]*image.RGBA) {
					g.mu.Lock()
					defer g.mu.Unlock()
					g.textIn = t
				},
				Scene: func(i int, imgs []*image.RGBA) {
					g.mu.Lock()
					defer g.mu.Unlock()
					g.incoming = append(g.incoming, piece{scene: i, imgs: imgs})
				},
			})
			g.mu.Lock()
			defer g.mu.Unlock()
			g.finished, g.err = true, err
		}()
		return nil
	}

	g.mu.Lock()
	text := g.textIn
	g.textIn = nil
	finished, err := g.finished, g.err
	g.mu.Unlock()
	if text != nil {
		g.text = map[color.RGBA]*ebiten.Image{}
		for c, img := range text {
			g.text[c] = ebiten.NewImageFromImage(img)
		}
	}
	for range uploadPerTick {
		if !g.upload() {
			break
		}
	}
	g.ready = g.ready || g.Loaded(g.first)
	if finished && !g.settled && !g.anyIncoming() {
		g.settled = true
		if !g.ready {
			if err == nil {
				err = errors.New("the first scene has no images")
			}
			return err
		}
		if g.Done != nil {
			g.Done(err)
		}
	}
	return nil
}

// upload puts one image on the GPU, and reports whether there was one.
// The CPU's copy goes once it's uploaded.
func (g *Game) upload() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.incoming) == 0 {
		return false
	}
	p := &g.incoming[0]
	if p.next < len(p.imgs) {
		g.images[p.scene] = append(g.images[p.scene], ebiten.NewImageFromImage(p.imgs[p.next]))
		p.imgs[p.next] = nil
		p.next++
	}
	if p.next >= len(p.imgs) {
		g.loaded[p.scene] = true
		g.incoming = g.incoming[1:]
	}
	return true
}

func (g *Game) anyIncoming() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.incoming) > 0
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
		img := g.images[sc.Index][l.Image]
		w, h := g.aw, g.ah
		if l.Part != nil {
			// A patch's part of its sheet, sampled only within it.
			b := img.Bounds()
			r := l.Part.Rect(b.Dx(), b.Dy())
			img = img.SubImage(r).(*ebiten.Image)
			w, h = r.Dx(), r.Dy()
		}
		dst := g.layer
		if l.Clip != nil {
			// Cut off at the clip, rounded to whole pixels as
			// compose.drawQuad does.
			c := *l.Clip
			dst = g.layer.SubImage(image.Rect(int(math.Round(c.Left)), int(math.Round(c.Top)),
				int(math.Round(c.Left+c.Width)), int(math.Round(c.Top+c.Height)))).(*ebiten.Image)
		}
		op := g.placedFrom(l.Quad, w, h)
		c := float32(l.Gain * l.Alpha)
		op.ColorScale.Scale(c, c, c, float32(l.Alpha))
		if l.Mono {
			colorm.DrawImage(dst, img, mono, &colorm.DrawImageOptions{GeoM: op.GeoM, ColorScale: op.ColorScale, Filter: op.Filter})
			continue
		}
		dst.DrawImage(img, op)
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

// mono is the color matrix for a layer in black and white: every channel
// becomes the luma (as compose.drawQuad does).
var mono = func() colorm.ColorM {
	var m colorm.ColorM
	for row := range 3 {
		for col, w := range variation.LumaWeights {
			m.SetElement(row, col, float64(w))
		}
	}
	return m
}()

// placed draws an asset (made for aw x ah) at q on the output, mirrored and
// turned as q says (as compose.drawQuad does).
func (g *Game) placed(q scene.Quad) *ebiten.DrawImageOptions {
	return g.placedFrom(q, g.aw, g.ah)
}

// placedFrom is placed for an image (or part of one) w x h pixels.
func (g *Game) placedFrom(q scene.Quad, w, h int) *ebiten.DrawImageOptions {
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	sx, sy := q.Width/float64(w), q.Height/float64(h)
	tx, ty := q.Left, q.Top
	if q.FlipX {
		sx, tx = -sx, q.Left+q.Width
	}
	if q.FlipY {
		sy, ty = -sy, q.Top+q.Height
	}
	op.GeoM.Scale(sx, sy)
	op.GeoM.Translate(tx, ty)
	if q.Turn != 0 {
		op.GeoM.Translate(-q.PivotX, -q.PivotY)
		op.GeoM.Rotate(q.Turn)
		op.GeoM.Translate(q.PivotX, q.PivotY)
	}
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
