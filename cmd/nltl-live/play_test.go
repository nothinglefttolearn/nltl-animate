package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func playFiles(t *testing.T) (audio, image string) {
	t.Helper()
	dir := t.TempDir()
	audio, image = filepath.Join(dir, "mix.wav"), filepath.Join(dir, "cover.png")
	for _, p := range []string{audio, image} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return audio, image
}

func defaultPlay(audio, image string) playOptions {
	o := playOptions{audio: audio, image: image, bpmRange: "125-145", gradeName: "muted", motionName: "pound"}
	o.clock.FreeBPM, o.clock.Wander = 100, 0.25
	return o
}

func TestPlayResolve(t *testing.T) {
	audio, image := playFiles(t)
	o := defaultPlay(audio, image)
	o.offsetMS = 40
	if err := o.resolve(); err != nil {
		t.Fatal(err)
	}
	if o.scene.Grade.Name != "muted" || o.scene.Motion.Name != "pound" || o.scene.Motion.Pulse != 12 {
		t.Errorf("scene %+v", o.scene)
	}
	if o.scene.FreeMotion.Pulse != 0 || o.scene.FreeMotion.Breath != o.scene.Motion.Breath {
		t.Errorf("default free motion should be the motion without its pulse: %+v", o.scene.FreeMotion)
	}
	if o.beat.MinBPM != 125 || o.beat.MaxBPM != 145 || o.clock.Offset != 0.04 {
		t.Errorf("settings: %+v, %+v", o.beat, o.clock)
	}

	o = defaultPlay(audio, image)
	o.freeName = "drift"
	if err := o.resolve(); err != nil || o.scene.FreeMotion.Name != "drift" {
		t.Errorf("--free-motion drift: %+v, %v", o.scene.FreeMotion, err)
	}
}

func TestPlayResolveCustom(t *testing.T) {
	audio, image := playFiles(t)
	cfg := filepath.Join(t.TempDir(), "nltl.yaml")
	yaml := "grades:\n  - name: night\n    extends: dark\n    grain: 60\nmotions:\n  - name: slow\n    extends: gentle\n    breath: 3\n"
	if err := os.WriteFile(cfg, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	o := defaultPlay(audio, image)
	o.configPath, o.gradeName, o.motionName = cfg, "night", "slow"
	if err := o.resolve(); err != nil {
		t.Fatal(err)
	}
	if o.scene.Grade.Grain != 60 || o.scene.Motion.Breath != 3 {
		t.Errorf("custom look not used: %+v", o.scene)
	}
}

func TestPlayResolveErrors(t *testing.T) {
	audio, image := playFiles(t)
	for _, c := range []struct {
		change  func(*playOptions)
		wantErr string
	}{
		{func(o *playOptions) { o.audio = "" }, "--audio is required"},
		{func(o *playOptions) { o.audio = "nope.wav" }, "nope.wav"},
		{func(o *playOptions) { o.image = "nope.png" }, "nope.png"},
		{func(o *playOptions) { o.bpmRange = "100-220" }, "octave"},
		{func(o *playOptions) { o.offsetMS = 3000 }, "offset"},
		{func(o *playOptions) { o.gradeName = "sepia" }, `unknown grade "sepia"`},
		{func(o *playOptions) { o.motionName = "wobble" }, `unknown motion "wobble"`},
		{func(o *playOptions) { o.freeName = "wobble" }, `unknown motion "wobble"`},
		{func(o *playOptions) { o.configPath = "nope.yaml" }, "loading config"},
	} {
		o := defaultPlay(audio, image)
		c.change(&o)
		if err := o.resolve(); err == nil || !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("want %q, got %v", c.wantErr, err)
		}
	}
}
