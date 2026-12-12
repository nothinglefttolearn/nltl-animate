package setedit

import (
	"math"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/nothinglefttolearn/nltl-animate/internal/ffmpeg"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/assets"
	"github.com/nothinglefttolearn/nltl-animate/internal/live/render"
	"github.com/nothinglefttolearn/nltl-animate/internal/video"
)

// What a preview is: a few bars of one scene, small, silent.
const (
	PreviewBars   = 4
	PreviewWidth  = 960
	PreviewHeight = 540
)

// PreviewFile is where previews go. Each one replaces the last.
func PreviewFile() string { return filepath.Join(os.TempDir(), "nltl-live-edit-preview.mp4") }

// renderVideo hands frames to ffmpeg; tests replace it.
var renderVideo = ffmpeg.Render

// Preview renders sc, as scene number i (from 0; the next one for a new
// scene), to the file out: PreviewBars bars at the middle of the Set's
// tempo range, as nltl-live draws it, from its first beat with no fade in
// and no text. sc's grade and motion may be ones not saved yet: they're
// read from the editor as it stands, so preview from a Clone to try one.
func (e *Editor) Preview(sc Scene, i int, out string) error {
	one := e.Clone()
	if one.setDoc == nil {
		one.Init(DefaultSettings())
	}
	root := one.root()
	m := mapping()
	before := one.NewScene()
	before.Name, before.Layout, before.Grade, before.Motion, before.Bars = "", "", "", "", 0
	if !sc.Pinned {
		sc.Seed, sc.Pinned = placeSeed(i), true // the seed its place gives it
	}
	one.writeScene(m, before, sc)
	mapSet(root, "scenes", &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{m}}, setOrder)
	mapDel(root, "text")

	s, err := one.parse(one.setDoc)
	if err != nil {
		return err
	}
	s.Scenes[0].CrossfadeBeats = 0
	a, err := assets.Load(s, PreviewWidth, PreviewHeight, nil, nil)
	if err != nil {
		return err
	}
	bpm := e.MidBPM()
	frames := int(math.Round(PreviewBars * 4 * 60 / bpm * video.FPS))
	return renderVideo(ffmpeg.Options{
		Frames:     render.New(s, a, render.Fixed{BPM: bpm}, 1),
		OutputPath: out,
		Filter:     "null",
		NumFrames:  frames,
		Preview:    true,
	})
}
