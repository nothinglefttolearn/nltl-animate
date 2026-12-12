// Package variation is the part of a clip's treatment that makes each
// appearance of an image differ from its source image, fixed for as long as
// it is on screen: its shade (lighter or darker), flip (mirrored or upside
// down), reframe (a closer view of one part), tilt (turned a little), mono
// (black and white) and fold (half of it mirrored onto the other half). It
// is what gets many different-looking appearances out of few images. See
// CONTEXT.md and docs/adr/0008-variation-leaves-motion.md.
package variation

import (
	"fmt"
	"sort"
	"strings"
)

// Variation is a named set of the six variation dials, each a percentage
// except the tilt, in degrees.
type Variation struct {
	Name        string  `yaml:"name"`
	Description string  `yaml:"description"`
	Shade       float64 `yaml:"shade"`   // lighter or darker, %
	Flip        float64 `yaml:"flip"`    // chance an appearance is mirrored or upside down, %
	Reframe     float64 `yaml:"reframe"` // closest view of one part, % closer
	Tilt        float64 `yaml:"tilt"`    // largest turn either way, degrees
	Mono        float64 `yaml:"mono"`    // chance an appearance is black and white, %
	Fold        float64 `yaml:"fold"`    // chance half of what is seen is mirrored onto the other half, %
}

// Default is the variation used when none is chosen.
const Default = "plain"

// MaxShade is the largest shade: half as bright, or half as bright again.
const MaxShade = 50

// MaxReframe is the largest reframe: a part of the image 3x closer. Further
// in, the picture is too soft, as images are fitted to the frame first.
const MaxReframe = 200

// MaxTilt is the largest tilt, in degrees. A tilt enlarges the picture to
// hide its corners (about 1.55x at 20° on a 16:9 screen), on top of any
// reframe, so further than this is too soft.
const MaxTilt = 20

var BuiltIn = map[string]Variation{
	"plain": {
		Name: "plain", Description: "Every image as it is",
	},
	"shifting": {
		Name: "shifting", Description: "Every image a little lighter or darker",
		Shade: 15,
	},
	"scattered": {
		Name: "scattered", Description: "Images often flipped and seen closer up",
		Flip: 50, Reframe: 60,
	},
	"askew": {
		Name: "askew", Description: "Images turned a little and seen a little closer",
		Reframe: 30, Tilt: 8,
	},
	"mirrored": {
		Name: "mirrored", Description: "Symmetrical pictures, often flipped",
		Flip: 30, Fold: 40,
	},
	"faded": {
		Name: "faded", Description: "Some images in black and white, all a little lighter or darker",
		Shade: 10, Mono: 30,
	},
	"plenty": {
		Name: "plenty", Description: "A bit of everything, for one or two images",
		Shade: 10, Flip: 40, Reframe: 60, Tilt: 6, Mono: 20, Fold: 20,
	},
}

func Get(name string) (Variation, bool) {
	v, ok := BuiltIn[name]
	return v, ok
}

func Names() []string {
	names := make([]string, 0, len(BuiltIn))
	for k := range BuiltIn {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// Varies reports whether each appearance of an image can look different.
// Layouts that would otherwise show one still image then show a new
// appearance on every switch.
func (v Variation) Varies() bool {
	return v.Shade > 0 || v.Flip > 0 || v.Reframe > 0 || v.Tilt > 0 || v.Mono > 0 || v.Fold > 0
}

// Summary states the dial values in plain words.
func (v Variation) Summary() string {
	var parts []string
	if v.Shade > 0 {
		parts = append(parts, fmt.Sprintf("%g%% shade", v.Shade))
	}
	if v.Flip > 0 {
		parts = append(parts, fmt.Sprintf("%g%% of images flipped", v.Flip))
	}
	if v.Reframe > 0 {
		parts = append(parts, fmt.Sprintf("a part of each image up to %gx closer", 1+v.Reframe/100))
	}
	if v.Tilt > 0 {
		parts = append(parts, fmt.Sprintf("turned up to %g° either way", v.Tilt))
	}
	if v.Mono > 0 {
		parts = append(parts, fmt.Sprintf("%g%% in black and white", v.Mono))
	}
	if v.Fold > 0 {
		parts = append(parts, fmt.Sprintf("%g%% folded", v.Fold))
	}
	if len(parts) == 0 {
		return "no shade, flip, reframe, tilt, mono or fold"
	}
	return strings.Join(parts, ", ")
}

// Validate reports every dial outside its range.
func (v Variation) Validate() error {
	var problems []string
	check := func(ok bool, format string, args ...any) {
		if !ok {
			problems = append(problems, fmt.Sprintf(format, args...))
		}
	}
	check(v.Name != "", "name is required")
	check(v.Shade >= 0 && v.Shade <= MaxShade, "shade must be between 0 and %d, got %g", MaxShade, v.Shade)
	check(v.Flip >= 0 && v.Flip <= 100, "flip must be between 0 and 100, got %g", v.Flip)
	check(v.Reframe >= 0 && v.Reframe <= MaxReframe, "reframe must be between 0 and %d, got %g", MaxReframe, v.Reframe)
	check(v.Tilt >= 0 && v.Tilt <= MaxTilt, "tilt must be between 0 and %d, got %g", MaxTilt, v.Tilt)
	check(v.Mono >= 0 && v.Mono <= 100, "mono must be between 0 and 100, got %g", v.Mono)
	check(v.Fold >= 0 && v.Fold <= 100, "fold must be between 0 and 100, got %g", v.Fold)
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("variation %q:\n  - %s", v.Name, strings.Join(problems, "\n  - "))
}
