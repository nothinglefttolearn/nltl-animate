package layout

import (
	"errors"
	"image"
	"io"
	"math/rand/v2"
	"slices"

	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
)

// Mosaic is an n x n grid in which every tile shows its own image sequence.
// All tiles switch together every hold frames; at each switch every tile
// moves to a different image than it showed before, and, when there are at
// least as many images as tiles, no two tiles show the same image at once.
// A same mosaic (NewSameMosaic) instead shows one image in every tile at a
// time, in the order of Sequence. With a variety (shade, flip or reframe),
// each tile at each switch is a new appearance with its own.
// It implements ffmpeg.FrameSource; frames are n tiles wide and high, with
// no gaps (see MosaicFilter for the per-tile motion).
type Mosaic struct {
	// Loop makes the grid repeat: after one step per image (see
	// MosaicLoopSequence and LoopSequence), or with a single image after
	// the frames asked for. The appearances then repeat with the clip.
	Loop bool
	// Variety gives every tile its own shade, flip and reframe at every
	// switch.
	Variety motion.Variety

	n      int
	tw, th int
	images []*image.RGBA
	hold   int
	seed   uint64
	same   bool
}

// NewMosaic takes images that are already the tile size (see frames.Cover).
func NewMosaic(imgs []*image.RGBA, n, hold int, seed uint64) (*Mosaic, error) {
	if len(imgs) < 2 {
		return nil, errors.New("mixed tiles need at least 2 images")
	}
	return newMosaic(imgs, n, hold, seed, false)
}

// NewSameMosaic is a mosaic with the same image in every tile, switching
// together. It differs from the plain grid only with a variety, which
// gives every tile its own appearance.
func NewSameMosaic(imgs []*image.RGBA, n, hold int, seed uint64) (*Mosaic, error) {
	if len(imgs) < 1 {
		return nil, errors.New("grid needs at least 1 image")
	}
	return newMosaic(imgs, n, hold, seed, true)
}

func newMosaic(imgs []*image.RGBA, n, hold int, seed uint64, same bool) (*Mosaic, error) {
	if n < 1 {
		return nil, errors.New("grid must be at least 1x1")
	}
	if hold < 1 {
		return nil, errors.New("hold must be at least 1 frame")
	}
	b, err := sameSize("mosaic", imgs)
	if err != nil {
		return nil, err
	}
	return &Mosaic{n: n, tw: b.Dx(), th: b.Dy(), images: imgs, hold: hold, seed: seed, same: same}, nil
}

func (m *Mosaic) Size() (int, int) { return m.n * m.tw, m.n * m.th }

func (m *Mosaic) WriteFrames(w io.Writer, n int) error {
	fw, fh := m.Size()
	frame := image.NewRGBA(image.Rect(0, 0, fw, fh))
	nTiles := m.n * m.n
	nSteps := (n + m.hold - 1) / m.hold
	var steps [][]int
	switch {
	case m.same:
		seq := Sequence
		if m.Loop {
			seq = LoopSequence
		}
		for _, img := range seq(len(m.images), nSteps, 1, m.seed) {
			steps = append(steps, slices.Repeat([]int{img}, nTiles))
		}
	case m.Loop:
		steps = MosaicLoopSequence(len(m.images), nTiles, m.seed)
	default:
		steps = MosaicSequence(len(m.images), nTiles, nSteps, m.seed)
	}
	period := shadePeriod(m.Loop, n, m.hold, nTiles)
	var tile *image.RGBA
	if m.Variety.On() {
		tile = image.NewRGBA(image.Rect(0, 0, m.tw, m.th))
	}
	for i := range n {
		if step := i / m.hold; i%m.hold == 0 {
			m.compose(frame, tile, steps[step%len(steps)], step*nTiles, period)
		}
		if _, err := w.Write(frame.Pix); err != nil {
			return err
		}
	}
	return nil
}

// compose draws each tile's image into frame, row by row. With a variety,
// tile t is appearance first+t, made in tile (tile size) first.
func (m *Mosaic) compose(frame, tile *image.RGBA, tiles []int, first, period int) {
	rowBytes := 4 * m.tw
	for t, idx := range tiles {
		src := m.images[idx]
		if tile != nil {
			vary(tile, src, m.Variety.At(first+t, period))
			src = tile
		}
		x0, y0 := (t%m.n)*m.tw, (t/m.n)*m.th
		for y := range m.th {
			d := frame.PixOffset(x0, y0+y)
			copy(frame.Pix[d:d+rowBytes], src.Pix[y*src.Stride:y*src.Stride+rowBytes])
		}
	}
}

// MosaicSequence returns, for each of nSteps steps, the image index of each
// of nTiles tiles. A tile never keeps its image from one step to the next.
// Images are dealt from shuffled decks, so they are spread as evenly as
// possible across the tiles at every step: all different when
// nImages >= nTiles. The same seed always gives the same sequence.
func MosaicSequence(nImages, nTiles, nSteps int, seed uint64) [][]int {
	return mosaicSteps(nImages, nTiles, nSteps, false, seed)
}

// MosaicLoopSequence is MosaicSequence for a clip that loops: nImages steps,
// after which it starts again from the first. The last step also differs
// from the first in every tile, so the loop point looks like any other
// switch.
func MosaicLoopSequence(nImages, nTiles int, seed uint64) [][]int {
	return mosaicSteps(nImages, nTiles, nImages, true, seed)
}

// MosaicDealer deals the steps of MosaicSequence one at a time, for as
// many steps as asked: the first n steps it deals are MosaicSequence's for
// the same seed.
type MosaicDealer struct {
	r               *rand.Rand
	nImages, nTiles int
	prev            []int
}

// NewMosaicDealer deals nImages (at least 2) to nTiles tiles.
func NewMosaicDealer(nImages, nTiles int, seed uint64) *MosaicDealer {
	return &MosaicDealer{r: rand.New(rand.NewPCG(seed, 0x6d6f7361)), nImages: nImages, nTiles: nTiles} //nolint:gosec // visual randomness, not security
}

// Next is the next step: the image index of each tile.
func (d *MosaicDealer) Next() []int {
	d.prev = dealTiles(d.r, d.nImages, d.nTiles, d.prev, nil)
	return d.prev
}

func mosaicSteps(nImages, nTiles, nSteps int, loop bool, seed uint64) [][]int {
	r := rand.New(rand.NewPCG(seed, 0x6d6f7361)) //nolint:gosec // visual randomness, not security
	steps := make([][]int, nSteps)
	var prev []int
	for s := range steps {
		var next []int
		if loop && s > 0 && s == nSteps-1 {
			next = steps[0]
		}
		steps[s] = dealTiles(r, nImages, nTiles, prev, next)
		prev = steps[s]
	}
	return steps
}

// dealTiles deals images to tiles from shuffled decks, then repairs any tile
// that drew the image it shows in the step before (prev) or after (next) by
// swapping with a tile that can take it. Either may be nil.
func dealTiles(r *rand.Rand, nImages, nTiles int, prev, next []int) []int {
	deal := make([]int, 0, nTiles+nImages)
	for len(deal) < nTiles {
		deal = append(deal, r.Perm(nImages)...)
	}
	deal = deal[:nTiles]
	clashes := func(tile, img int) bool {
		return (prev != nil && prev[tile] == img) || (next != nil && next[tile] == img)
	}
	for i := range deal {
		if !clashes(i, deal[i]) {
			continue
		}
		swapped := false
		for _, j := range r.Perm(nTiles) {
			if j != i && !clashes(i, deal[j]) && !clashes(j, deal[i]) {
				deal[i], deal[j] = deal[j], deal[i]
				swapped = true
				break
			}
		}
		if !swapped {
			// No swap works (e.g. a single tile): pick any image that fits.
			// There is always one: next is only set with 3+ images, or
			// equal to prev.
			var fits []int
			for img := range nImages {
				if !clashes(i, img) {
					fits = append(fits, img)
				}
			}
			deal[i] = fits[r.IntN(len(fits))]
		}
	}
	return deal
}
