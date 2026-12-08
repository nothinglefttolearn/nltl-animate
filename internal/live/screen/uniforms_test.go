package screen

import (
	"math"
	"regexp"
	"slices"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/look"
)

// declared is every uniform a Kage source declares (package-level vars).
func declared(src []byte) []string {
	var names []string
	for _, m := range regexp.MustCompile(`(?m)^var (\w+) `).FindAllSubmatch(src, -1) {
		names = append(names, string(m[1]))
	}
	slices.Sort(names)
	return names
}

func keys(m map[string]any) []string {
	var k []string
	for name := range m {
		k = append(k, name)
	}
	slices.Sort(k)
	return k
}

// Every uniform the Go side sets is declared in the shader and vice versa:
// Ebitengine ignores a misspelled one silently.
func TestUniformsMatchTheShaders(t *testing.T) {
	g, _ := grade.Get("dream")
	p := look.ForGrade(g, 1080)
	if got, want := keys(BlurUniforms(p, true)), declared(BlurSource); !slices.Equal(got, want) {
		t.Errorf("blur uniforms %v, shader declares %v", got, want)
	}
	if got, want := keys(GradeUniforms(p, 1920, 1080, 0)), declared(GradeSource); !slices.Equal(got, want) {
		t.Errorf("grade uniforms %v, shader declares %v", got, want)
	}
}

func TestBlurUniforms(t *testing.T) {
	g, _ := grade.Get("dream")
	p := look.ForGrade(g, 1080)
	u := BlurUniforms(p, false)
	if d := u["Direction"].([]float32); d[0] != 0 || d[1] != 1 {
		t.Errorf("vertical direction %v", d)
	}
	// The shader's weights, center times Nu^k, sum to 1.
	norm, nu := float64(u["Norm"].(float32)), float64(u["Nu"].(float32))
	sum := norm
	for k := 1; k <= int(u["Radius"].(float32)); k++ {
		sum += 2 * norm * math.Pow(nu, float64(k))
	}
	if math.Abs(sum-1) > 1e-5 {
		t.Errorf("weights sum to %g", sum)
	}
	if Blurs(look.ForGrade(grade.Grade{Name: "x"}, 1080)) {
		t.Error("no softness should skip the blur")
	}
	if !Blurs(p) {
		t.Error("dream blurs")
	}
}

func TestGradeUniforms(t *testing.T) {
	still := GradeUniforms(look.Params{Contrast: 1, Saturation: 1}, 1920, 1080, 5)
	if still["AdjustLuma"] != float32(0) || still["AdjustChroma"] != float32(0) {
		t.Error("a neutral look should leave both planes alone, as ffmpeg does")
	}
	pulsing := GradeUniforms(look.Params{Contrast: 1, Saturation: 1, Brightness: 0.05}, 1920, 1080, 5)
	if pulsing["AdjustLuma"] != float32(1) || pulsing["AdjustChroma"] != float32(0) {
		t.Error("a pulse alone adjusts luma")
	}
	if s := GradeUniforms(look.Params{}, 1, 1, 1000)["Seed"].(float32); s >= 997 {
		t.Errorf("seed %g not wrapped", s)
	}
}
