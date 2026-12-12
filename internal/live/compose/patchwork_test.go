package compose

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nothinglefttolearn/nltl-animate/internal/grade"
	"github.com/nothinglefttolearn/nltl-animate/internal/layout"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/clock"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/scene"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/set"
	"github.com/nothinglefttolearn/nltl-animate/internal/motion"
	"github.com/nothinglefttolearn/nltl-animate/internal/video"
)

// A patchwork scene drawn by Render looks like nltl-animate's patchwork at
// the same moment: the same cuts, images, appearances and movement (with
// no grade or pulse: those are compared elsewhere).
func TestPatchworkLooksLikeNltlAnimate(t *testing.T) {
	const w, h, bpm = 320, 180, 120
	srcs := []*image.RGBA{pattern(200, 120, 40), pattern(90, 150, 200), pattern(160, 160, 120)}
	nervous, _ := motion.Get("nervous")
	scattered, _ := motion.Get("scattered")
	m := motion.Motion{Name: "varied", Breath: 4, BreathBeats: 2, Shake: nervous.Shake, PulseBeats: 1,
		Shade: scattered.Shade, Flip: scattered.Flip, Reframe: scattered.Reframe}
	sc := set.Scene{Name: "patches", Layout: set.Patchwork, Images: []string{"a", "b", "c"}, Motion: m, FreeMotion: m,
		Grade: grade.Grade{}, Seed: 5, HoldBeats: 4, PatchN: 8, Uneven: 70, Patches: set.Mixed}

	patches := layout.Patches(sc.PatchN, sc.Uneven, float64(w)/h, sc.Seed)
	var sheets []*image.RGBA
	for _, img := range srcs {
		sheets = append(sheets, layout.PatchworkSheet(img, patches, w, h))
	}
	pw, err := layout.NewPatchwork(sheets, patches, layout.HoldFromBeats(sc.HoldBeats, bpm), sc.Seed, true)
	if err != nil {
		t.Fatal(err)
	}
	pw.Motion, pw.BPM, pw.Variety = m, bpm, m.Variety(sc.Seed)
	const frames = 200
	var buf bytes.Buffer
	if err := pw.WriteFrames(&buf, frames); err != nil {
		t.Fatal(err)
	}
	a := &assets.Assets{W: w, H: h, Images: [][]*image.RGBA{sheets}}

	p := scene.NewPlayer(sc)
	for _, frame := range []int{0, 17, 45, 90, 130, 199} {
		sec := float64(frame) / video.FPS
		if frame == 0 {
			p.Frame(clock.State{}, w, h)
		}
		f := p.Frame(clock.State{Beat: sec * bpm / 60}, w, h)
		got := Render(Draw{Background: color.RGBA{A: 255}, Scenes: []Scene{{Frame: f, Mix: 1}}}, a, nil)
		want := buf.Bytes()[frame*w*h*4 : (frame+1)*w*h*4]
		var sum float64
		for i := range got.Pix {
			sum += math.Abs(float64(got.Pix[i]) - float64(want[i]))
		}
		if mean := sum / float64(len(got.Pix)); mean > 1.5 {
			t.Errorf("frame %d: differs from nltl-animate's patchwork by %.2f levels on average", frame, mean)
		}
	}
}

// Patches meet with no gap, and none shows a neighbor's image: a mixed
// patchwork of two flat images leaves no background showing, and every
// patch is one image throughout.
func TestPatchworkLeavesNoGaps(t *testing.T) {
	const w, h = 320, 180
	nervous, _ := motion.Get("nervous")
	sc := set.Scene{Name: "patches", Layout: set.Patchwork, Images: []string{"a", "b"}, Motion: nervous, FreeMotion: nervous,
		Grade: grade.Grade{}, HoldBeats: 4, Seed: 3, PatchN: 12, Uneven: 100, Patches: set.Mixed}
	patches := layout.Patches(sc.PatchN, sc.Uneven, float64(w)/h, sc.Seed)
	red, green := color.RGBA{200, 0, 0, 255}, color.RGBA{0, 200, 0, 255}
	a := &assets.Assets{W: w, H: h, Images: [][]*image.RGBA{{
		layout.PatchworkSheet(flatSize(w, h, red), patches, w, h),
		layout.PatchworkSheet(flatSize(w, h, green), patches, w, h),
	}}}
	p := scene.NewPlayer(sc)
	p.Frame(clock.State{}, w, h)
	f := p.Frame(clock.State{Beat: 1.7}, w, h)
	out := Render(Draw{Background: color.RGBA{0, 0, 255, 255}, Scenes: []Scene{{Frame: f, Mix: 1}}}, a, nil)
	for i, patch := range patches {
		r := patch.Rect(w, h)
		first := out.RGBAAt(r.Min.X, r.Min.Y)
		if !near(first, 200, 0, 0) && !near(first, 0, 200, 0) {
			t.Fatalf("patch %d %v shows %v", i, r, first)
		}
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if c := out.RGBAAt(x, y); c != first {
					t.Fatalf("patch %d %v: (%d, %d) is %v, its corner %v", i, r, x, y, c, first)
				}
			}
		}
	}
}
