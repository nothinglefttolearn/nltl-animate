package look

import "math/rand/v2"

func newRand() *rand.Rand { return rand.New(rand.NewPCG(7, 7)) } //nolint:gosec // test noise
