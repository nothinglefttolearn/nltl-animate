package variation

import "math"

// Appearance is how one appearance of an image is shown.
type Appearance struct {
	// Gain is the shade: a brightness gain, 1 for none.
	Gain float64
	// FlipX mirrors the picture left to right, FlipY turns it upside down;
	// both together turn it half way round.
	FlipX, FlipY bool
	// View is the part of the image that fills the picture, before any
	// flip.
	View View
	// Tilt turns the picture, in degrees: clockwise when positive. It is
	// enlarged so that its corners never show.
	Tilt float64
	// Mono shows it in black and white.
	Mono bool
	// Fold mirrors one half of what is seen onto the other.
	Fold Fold
}

// View is a part of an image, as fractions of its width and height: its
// top-left corner and size. Whole is all of it.
type View struct {
	X, Y, W, H float64
}

// Whole is the whole image.
var Whole = View{W: 1, H: 1}

// Fold is which half of what is seen is mirrored onto the other.
type Fold uint8

const (
	NoFold     Fold = iota
	FoldLeft        // the left half, mirrored onto the right
	FoldRight       // the right half, mirrored onto the left
	FoldTop         // the top half, mirrored onto the bottom
	FoldBottom      // the bottom half, mirrored onto the top
)

// Plain is an appearance that changes nothing.
var Plain = Appearance{Gain: 1, View: Whole}

// IsPlain reports whether a changes nothing.
func (a Appearance) IsPlain() bool { return a == Plain }

// Moves reports whether a moves or cuts the picture, rather than only
// changing its colors: a closer view, a tilt or a fold. Such an appearance
// must be cut off at the edges of what it fills.
func (a Appearance) Moves() bool { return a.View != Whole || a.Tilt != 0 || a.Fold != NoFold }

// Scale is a at strength k (nltl-live's intensity): 1 as it is, 0 plain.
// The shade, the tilt and how much closer the view is scale with k, the
// view keeping its place in the image; a flip, mono or fold stays until k
// reaches 0.
func (a Appearance) Scale(k float64) Appearance {
	if k == 1 {
		return a
	}
	if k <= 0 {
		return Plain
	}
	a.Gain = 1 + (a.Gain-1)*k
	a.Tilt *= k
	scaleView := func(at, side float64) (float64, float64) {
		if side >= 1 {
			return 0, 1
		}
		place := at / (1 - side) // 0 at the left or top edge, 1 at the other
		side = 1 / (1 + (1/side-1)*k)
		return place * (1 - side), side
	}
	a.View.X, a.View.W = scaleView(a.View.X, a.View.W)
	a.View.Y, a.View.H = scaleView(a.View.Y, a.View.H)
	return a
}

// Place is where the whole image goes, and whether it is mirrored, so that
// a's view of it, flipped, fills the rectangle (left, top, width, height).
// The rest of the image lies outside the rectangle. It leaves out the tilt
// and fold: see Pieces.
func (a Appearance) Place(left, top, width, height float64) (l, t, w, h float64) {
	x, y := a.View.X, a.View.Y
	if a.FlipX {
		x = 1 - a.View.X - a.View.W
	}
	if a.FlipY {
		y = 1 - a.View.Y - a.View.H
	}
	w, h = width/a.View.W, height/a.View.H
	return left - x*w, top - y*h, w, h
}

// Rect is a rectangle: its top-left corner and size, in pixels.
type Rect struct {
	Left, Top, Width, Height float64
}

// Placement is where the whole image goes: into Rect, mirrored within it as
// FlipX and FlipY say, and then turned Turn radians clockwise about
// (PivotX, PivotY). Without a turn the pivot is left at 0.
type Placement struct {
	Rect
	FlipX, FlipY   bool
	Turn           float64
	PivotX, PivotY float64
}

// Piece is one part of an appearance: the image placed, shown only within
// Clip.
type Piece struct {
	Placement
	Clip Rect
}

// Pieces is how appearance a fills r: the image placed so that a's view of
// it, flipped and tilted about r's middle, covers r, shown within r. A fold
// gives two pieces, each filling its half of r, the second the first
// mirrored about r's middle.
func (a Appearance) Pieces(r Rect) []Piece {
	l, t, w, h := a.Place(r.Left, r.Top, r.Width, r.Height)
	p := Placement{Rect: Rect{Left: l, Top: t, Width: w, Height: h}, FlipX: a.FlipX, FlipY: a.FlipY}
	cx, cy := r.Left+r.Width/2, r.Top+r.Height/2
	if a.Tilt != 0 {
		p.PivotX, p.PivotY = cx, cy
		s := cover(r.Width, r.Height, a.Tilt)
		p.Left, p.Top = cx-(cx-p.Left)*s, cy-(cy-p.Top)*s
		p.Width, p.Height = p.Width*s, p.Height*s
		p.Turn = a.Tilt * math.Pi / 180
	}
	left, right := r, r
	left.Width = r.Width / 2
	right.Left, right.Width = cx, r.Left+r.Width-cx
	top, bottom := r, r
	top.Height = r.Height / 2
	bottom.Top, bottom.Height = cy, r.Top+r.Height-cy
	switch a.Fold {
	case FoldLeft:
		return []Piece{{p, left}, {p.mirrorX(cx), right}}
	case FoldRight:
		return []Piece{{p, right}, {p.mirrorX(cx), left}}
	case FoldTop:
		return []Piece{{p, top}, {p.mirrorY(cy), bottom}}
	case FoldBottom:
		return []Piece{{p, bottom}, {p.mirrorY(cy), top}}
	}
	return []Piece{{p, r}}
}

// Magnification is how many times taller than a width x height picture
// the whole image is drawn for a: a closer view and a tilt enlarge it.
func (a Appearance) Magnification(width, height float64) float64 {
	m := 1 / a.View.H
	if a.Tilt != 0 {
		m *= cover(width, height, a.Tilt)
	}
	return m
}

// cover is how much a width x height picture, turned deg degrees about its
// middle, must be enlarged to still cover its own rectangle.
func cover(width, height, deg float64) float64 {
	if width <= 0 || height <= 0 {
		return 1
	}
	sin, cos := math.Sincos(math.Abs(deg) * math.Pi / 180)
	return cos + max(width/height, height/width)*sin
}

// mirrorX is p mirrored about the vertical line at x.
func (p Placement) mirrorX(x float64) Placement {
	p.Left = 2*x - p.Left - p.Width
	p.FlipX = !p.FlipX
	if p.Turn != 0 {
		p.Turn = -p.Turn
		p.PivotX = 2*x - p.PivotX
	}
	return p
}

// mirrorY is p mirrored about the horizontal line at y.
func (p Placement) mirrorY(y float64) Placement {
	p.Top = 2*y - p.Top - p.Height
	p.FlipY = !p.FlipY
	if p.Turn != 0 {
		p.Turn = -p.Turn
		p.PivotY = 2*y - p.PivotY
	}
	return p
}

// Source is the point of the image, as fractions of its width and height
// (0 to 1 across it), that p puts at (x, y). Drawing samples there.
func (p Placement) Source(x, y float64) (u, v float64) {
	if p.Turn != 0 {
		sin, cos := math.Sincos(-p.Turn)
		dx, dy := x-p.PivotX, y-p.PivotY
		x, y = p.PivotX+dx*cos-dy*sin, p.PivotY+dx*sin+dy*cos
	}
	u, v = (x-p.Left)/p.Width, (y-p.Top)/p.Height
	if p.FlipX {
		u = 1 - u
	}
	if p.FlipY {
		v = 1 - v
	}
	return u, v
}

// LumaWeights are how much red, green and blue count towards a color's
// brightness for mono (Rec. 709).
var LumaWeights = [3]float32{0.2126, 0.7152, 0.0722}

// Luma is the brightness of a color for mono: what every channel becomes.
func Luma(r, g, b float32) float32 {
	return LumaWeights[0]*r + LumaWeights[1]*g + LumaWeights[2]*b
}
