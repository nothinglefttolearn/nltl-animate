// Package screen draws nltl-live's frames with Ebitengine: the images where
// internal/live/scene puts them, then the look (internal/live/look) in two
// shaders, blur.kage and grade.kage. Only the drawing needs macOS; the
// shaders' sources and uniforms are here for every platform, so they can be
// checked anywhere.
package screen

import (
	_ "embed"

	"github.com/nothinglefttolearn/nltl-animate/internal/live/look"
)

// BlurSource and GradeSource are the Kage shaders.
var (
	//go:embed blur.kage
	BlurSource []byte
	//go:embed grade.kage
	GradeSource []byte
)

// Blurs reports whether p needs the blur passes at all.
func Blurs(p look.Params) bool { return p.BlurNu > 0 && p.BlurRadius > 0 }

// BlurUniforms are blur.kage's uniforms for one pass of p's blur.
func BlurUniforms(p look.Params, horizontal bool) map[string]any {
	dir := []float32{0, 1}
	if horizontal {
		dir = []float32{1, 0}
	}
	return map[string]any{
		"Direction": dir,
		"Nu":        float32(p.BlurNu),
		"Radius":    float32(p.BlurRadius),
		"Norm":      float32(p.BlurWeight(0)),
	}
}

// GradeUniforms are grade.kage's uniforms for p on a w x h output, with
// the grain drawn for frame.
func GradeUniforms(p look.Params, w, h, frame int) map[string]any {
	flag := func(b bool) float32 {
		if b {
			return 1
		}
		return 0
	}
	return map[string]any{
		"Size":         []float32{float32(w), float32(h)},
		"Brightness":   float32(p.Brightness),
		"Contrast":     float32(p.Contrast),
		"Saturation":   float32(p.Saturation),
		"AdjustLuma":   flag(p.Contrast != 1 || p.Brightness != 0),
		"AdjustChroma": flag(p.Saturation != 1),
		"Vignette":     float32(p.Vignette),
		"Grain":        float32(p.Grain),
		// Wrapped so the hash's input stays small enough for float32.
		"Seed": float32(frame % 997),
	}
}
