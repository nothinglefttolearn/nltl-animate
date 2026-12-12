package variation

import (
	"math"
	"math/rand/v2"
)

// dealBlock is how many appearances one deal spans when the clip does not
// loop: the chances come out exactly within every block of this many.
const dealBlock = 100

// The random streams, one per dial, so turning one dial up never changes
// what another deals.
const (
	streamShade   = 0x7368616465
	streamFlip    = 0x666c6970
	streamFlipHow = 0x666c6970686f77
	streamReframe = 0x7265667261
	streamPlace   = 0x706c616365
	streamTilt    = 0x74696c74
	streamMono    = 0x6d6f6e6f
	streamFold    = 0x666f6c64
	streamFoldHow = 0x666f6c64686f77
)

// The steps of the sequences that spread the shade, tilt and reframe over
// their ranges: irrational, and different for each dial, so no two of them
// move together.
var (
	stepShade   = math.Sqrt(2) - 1       // 0.414…
	stepTilt    = (math.Sqrt(5) - 1) / 2 // 0.618…
	stepReframe = math.Sqrt(3) - 1       // 0.732…
)

// Deck deals the appearances of a variation (see Variation.Deck). The zero
// Deck deals plain appearances.
type Deck struct {
	shade   float64 // largest brightness change, as a fraction
	flip    float64 // chance of a flip, as a fraction
	reframe float64 // largest extra magnification, as a fraction
	tilt    float64 // largest turn, in degrees
	mono    float64 // chance of black and white, as a fraction
	fold    float64 // chance of a fold, as a fraction
	seed    uint64
}

// Deck returns the appearances for this variation's dials. The seed picks
// them.
func (v Variation) Deck(seed uint64) Deck {
	return Deck{
		shade: v.Shade / 100, flip: v.Flip / 100, reframe: v.Reframe / 100,
		tilt: v.Tilt, mono: v.Mono / 100, fold: v.Fold / 100, seed: seed,
	}
}

// On reports whether the appearances change anything.
func (d Deck) On() bool {
	return d.shade > 0 || d.flip > 0 || d.reframe > 0 || d.tilt > 0 || d.mono > 0 || d.fold > 0
}

// At is appearance i (any integer): the same for the same seed and i.
//
// The parts are dealt rather than rolled. A chance comes out exactly in
// every block of appearances (a 30% flip flips 3 in every 10), spread out
// rather than bunched. A shade, tilt or reframe walks its whole range so
// that one appearance is never close to the one before. Each dial deals
// from its own stream, so turning one up never changes what the others
// deal.
//
// For a clip that loops after period appearances, pass period so appearance
// i+period looks the same as appearance i, and the chances come out exactly
// over the loop. With period 0 they never repeat.
func (d Deck) At(i, period int) Appearance {
	a := Plain
	if period > 0 {
		i = posMod(i, period)
	}
	if d.shade > 0 {
		a.Gain = 1 + d.shade*(2*d.spread(streamShade, stepShade, i)-1)
	}
	if d.flip > 0 && d.dealt(streamFlip, d.flip, i, period) {
		switch d.rng(streamFlipHow, key(i)).IntN(3) {
		case 0:
			a.FlipX = true
		case 1:
			a.FlipY = true
		default:
			a.FlipX, a.FlipY = true, true
		}
	}
	if d.reframe > 0 {
		side := 1 / (1 + d.reframe*d.spread(streamReframe, stepReframe, i))
		r := d.rng(streamPlace, key(i))
		a.View = View{X: (1 - side) * r.Float64(), Y: (1 - side) * r.Float64(), W: side, H: side}
	}
	if d.tilt > 0 {
		a.Tilt = d.tilt * (2*d.spread(streamTilt, stepTilt, i) - 1)
	}
	if d.mono > 0 {
		a.Mono = d.dealt(streamMono, d.mono, i, period)
	}
	if d.fold > 0 && d.dealt(streamFold, d.fold, i, period) {
		a.Fold = []Fold{FoldLeft, FoldRight, FoldTop, FoldBottom}[d.rng(streamFoldHow, key(i)).IntN(4)]
	}
	return a
}

// dealt reports whether appearance i is one of the chance's share of its
// block: the block (the loop, or dealBlock appearances) is cut into as many
// equal runs as it has appearances to deal, and each run deals one, at a
// random place in it.
func (d Deck) dealt(stream uint64, chance float64, i, period int) bool {
	n := dealBlock
	if period > 0 {
		n = period
	}
	k := int(math.Round(chance * float64(n)))
	if k <= 0 {
		return false
	}
	if k >= n {
		return true
	}
	block, pos := floorDiv(i, n), posMod(i, n)
	start := func(run int) int { return run * n / k }
	run := pos * k / n
	for r := max(0, run-1); r <= min(k-1, run+1); r++ {
		lo, hi := start(r), start(r+1)
		if pos < lo || pos >= hi {
			continue
		}
		return lo+d.rng(stream, key(block), key(r)).IntN(hi-lo) == pos
	}
	return false
}

// spread is a value in [0, 1) for appearance i: a sequence that steps step
// round the range each time, from a start the seed picks, so the values
// cover the range evenly and neighbors are never close.
func (d Deck) spread(stream uint64, step float64, i int) float64 {
	v := d.rng(stream).Float64() + float64(i)*step
	return v - math.Floor(v)
}

func (d Deck) rng(stream uint64, xs ...uint64) *rand.Rand {
	h := stream
	for _, x := range xs {
		h = splitmix(h ^ x)
	}
	return rand.New(rand.NewPCG(d.seed, splitmix(h))) //nolint:gosec // visual randomness, not security
}

// splitmix scrambles x (SplitMix64's finalizer), so nearby inputs give
// unrelated streams.
func splitmix(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// posMod is a mod b in [0, b).
func posMod(a, b int) int { return ((a % b) + b) % b }

// floorDiv is a / b rounded down (toward minus infinity), for b > 0.
func floorDiv(a, b int) int { return (a - posMod(a, b)) / b }

// key is an appearance number as a stream key: only its bits matter, so a
// negative number is as good a key as any.
func key(i int) uint64 {
	return uint64(i) //nolint:gosec // a bit pattern for seeding, not a size
}
