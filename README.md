# nltl-animate

Turn a track and a few still images into a square music video: the images breathe, pulse, switch and travel in time with the beat.

<table>
  <tr>
    <td><img src="docs/examples/single.gif" width="240" alt="One image zooming gently in and out and brightening on the beat"></td>
    <td><img src="docs/examples/grid.gif" width="240" alt="A 3×3 grid of tiles, each switching to a different image on every beat"></td>
    <td><img src="docs/examples/train.gif" width="240" alt="Copies of cut-out images coming out of the distance and passing on the left"></td>
  </tr>
  <tr>
    <td align="center"><code>single</code></td>
    <td align="center"><code>grid</code></td>
    <td align="center"><code>train</code></td>
  </tr>
</table>

Every clip combines four separate choices:

- a **layout**: how the images are arranged (`single`, `grid` or `train`, above, or `layers`: several images stacked, each moving on its own);
- a **grade**: how the picture looks (contrast, color, softness, vignette, grain);
- a **motion**: how it moves with the beat (breath, shake, pulse);
- a **variation**: how each image shown differs from the original (shade, flip, reframe, tilt, mono, fold), so a few images go a long way.

The output is a 1080×1080 MP4. A whole Set of scenes, as the live tool plays it, renders to a 16:9 video with `nltl-animate set mix.wav gig.yaml` (see [the guide](docs/guide.md#rendering-a-set-set)).

## Install

You need [ffmpeg](https://ffmpeg.org) (with ffprobe) on your PATH. Version 5.1 or newer is needed for the `grid` layout. Then:

```bash
go install github.com/nothinglefttolearn/nltl-animate/cmd/nltl-animate@latest
```

This needs [Go](https://go.dev) 1.27.4 or newer. To build from a clone instead, see [Development](#development).

## Getting started

### Default Settings

Pass an audio file and an image:

```bash
nltl-animate track.wav cover.jpg
```

You get a clip as long as the track, with the image gently breathing and pulsing. It is saved next to the audio file under a name like `nltl_animate_single_audio_20261117-215301.mp4`, so renders never overwrite each other. Use `-o` to save it somewhere else.

A full render takes a while, so add `--preview` to render the first 10 seconds at low quality first:

```bash
nltl-animate --preview track.wav cover.jpg
```

### Tempo Sync

The movement lands on the beat: without `--bpm`, the tool detects the track's tempo and prints the BPM it found. Pass the tempo yourself to skip detection or override it:

```bash
nltl-animate track.wav cover.jpg                 # detects the tempo
nltl-animate --bpm 138 track.wav cover.jpg
```

### Grades, Motions and Variations

The default is the `muted` grade (pulled-back color, grain, a vignette) with the `steady` motion (slow breathing in time) and the `plain` variation (every image as it is). Pick others by name:

```bash
nltl-animate --grade dark --motion restless --bpm 138 track.wav cover.jpg
nltl-animate --grade clean --motion still track.wav photo.jpg   # a photo that shouldn't move
nltl-animate --variation plenty --bpm 138 track.wav page.png    # one image, a different picture every beat
```

`nltl-animate grades`, `nltl-animate motions` and `nltl-animate variations` list every option and what it does.

<img src="docs/examples/grades.jpg" alt="The same image under the clean, muted, dark, mono, dream and tunnel grades">

### Multiple Images

With multiple images, the clip jumps to a different one on every beat:

```bash
nltl-animate --bpm 138 track.wav frames/*.png
nltl-animate --bpm 138 --hold-beats 4 track.wav frames/*.png     # every 4 beats instead
```

<img src="docs/examples/cycle.gif" width="240" alt="Several images switching on every beat">

### Layouts

```bash
nltl-animate grid --n 3 --tiles mixed --bpm 138 track.wav frames/*.png   # a different image per tile
nltl-animate train --bpm 138 track.wav logo.png                          # one copy passes per beat
nltl-animate layers --bpm 138 track.wav a.png b.png c.png                # stacked, moving against each other
```

The train and layers work best with PNGs with transparency, such as a logo or a cut-out.

### Silent Loops

`--no-audio` drops the track: every argument is an image, and the clip loops seamlessly when played on repeat. The examples on this page were made this way.

```bash
nltl-animate --no-audio cover.jpg                    # a 3 second loop
nltl-animate --no-audio --bpm 120 frames/*.png       # each image once, one per beat
```

### Interactive Mode

Run `nltl-animate` with no arguments, in a folder with your audio and images, and a form asks for everything. It can render a preview, open it, and let you adjust the grade, motion and variation before the full render. Afterwards it prints the equivalent command so you can run it again.

### Live Visuals

`nltl-live` plays the same looks live on a projector, following the music coming from a DJ mixer: Sets of scenes that change on phrases, with keys for the moment. See [the guide's live section](docs/guide.md#live-visuals-nltl-live).

```bash
nltl-live edit                            # make a Set with forms, in a folder of image folders
nltl-live play --audio mix.wav set.yaml   # rehearse against a recording
nltl-live play set.yaml --input 2i2       # live, from the audio interface, on the projector
```

## Learn more

- [The guide](docs/guide.md) covers each layout, every grade, motion and variation, custom ones in a config file, silent loops, tempo detection and output files.
- `nltl-animate --help` and `nltl-animate <layout> --help` list every flag.
- [CONTEXT.md](CONTEXT.md) defines the terms used throughout.

## Development

```bash
git clone https://github.com/nothinglefttolearn/nltl-animate
cd nltl-animate
mise install        # pinned Go and linters (or use your own Go 1.27.4+)
mise run build      # builds ./nltl-animate and ./nltl-live
mise run ci         # every check CI runs
```

See [AGENTS.md](AGENTS.md) for the architecture and the other tasks. The example images on this page are rendered by `mise run docs:examples` from the images in `docs/examples/images`.
