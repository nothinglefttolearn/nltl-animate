# nltl-animate guide

The full description of what nltl-animate can do. For a quick start, see the [README](../README.md). For every flag and its default, run `nltl-animate --help` or `nltl-animate <layout> --help`.

- [Commands](#commands)
- [Layouts](#layouts): [switching images](#switching-between-images-single-grid-and-patchwork), [single](#single), [grid](#grid), [patchwork](#patchwork), [train](#train), [layers](#layers)
- [Grades](#grades)
- [Motions](#motions)
- [Variations](#variations): [shade](#shade), [flip and reframe](#flip-and-reframe), [tilt](#tilt), [mono and fold](#mono-and-fold)
- [Custom grades, motions and variations](#custom-grades-motions-and-variations)
- [Tempo](#tempo)
- [Silent loops](#silent-loops---no-audio)
- [Interactive mode](#interactive-mode)
- [Output files](#output-files)
- [Rendering a Set](#rendering-a-set-set)
- [Live visuals (nltl-live)](#live-visuals-nltl-live): [Sets](#sets), [rehearsing](#rehearsing), [playing live](#playing-live), [keys and status](#keys-and-status), [when things go wrong](#when-things-go-wrong), [gig checklist](#gig-checklist)

## Commands

```
nltl-animate       <audio> <image> [image...] [flags]   # single (default layout)
nltl-animate grid  <audio> <image> [image...] [flags]
nltl-animate patchwork <audio> <image> [image...] [flags]
nltl-animate train <audio> <image> [image...] [flags]
nltl-animate layers <audio> <image> [image...] [flags]
nltl-animate --no-audio <image> [image...] [flags]      # silent loop, any layout
nltl-animate set <audio> <set.yaml> [flags]             # a Set of scenes, as nltl-live plays it
nltl-animate                                            # interactive: asks for everything
nltl-animate grades                                     # list grades and their dial values
nltl-animate motions                                    # list motions and their dial values
nltl-animate variations                                 # list variations and their dial values
```

`--grade`, `--motion`, `--variation`, `--bpm`, `--preview` and `--seed` work with every layout. `set` takes its grades, motions and variations from the Set file instead (see [Rendering a Set](#rendering-a-set-set)).

## Layouts

Every layout takes one or more images, and every layout gets the grade and the motion. Single, grid and patchwork switch between several images over time; train puts a different image in each car; layers shows them all at once, stacked.

### Switching between images (single, grid and patchwork)

With several images, the clip jumps to a random image (never the same one twice in a row) every beat. Change the rate with `--hold` (frames) or `--hold-beats` (beats):

```bash
nltl-animate --bpm 140 demo.wav frames/*.png                       # new image every beat
nltl-animate --hold 1 demo.wav frames/*.png                         # every frame: jittery animation
nltl-animate --bpm 140 --hold-beats 0.25 demo.wav frames/*.png      # every 16th note
```

The sequence is random but reproducible: each render prints its `--seed`, and passing the same seed gives the same clip. Images are cover-cropped to the output (or tile, or patch) size; each one uses about `width × height × 4` bytes of memory (about 4.7 MB at 1080×1080).

### single

The image filling the frame. The default layout: just pass `audio image [image...]`.

<img src="examples/single.gif" width="240" alt="One image zooming gently in and out and brightening on the beat">

### grid

The image tiled N×N (`--n`, default 3), every tile moving in sync: each tile gets the motion's breath and shake, while the pulse, vignette and grain are applied once over the whole frame.

```bash
nltl-animate grid --n 4 demo.wav cover.jpg
```

With several images, `--tiles` picks how they are spread over the tiles:

- `--tiles same` (default): every tile shows the same image and they all switch together. The grid repeats one sequence N×N times.
- `--tiles mixed`: each tile shows a different image and follows its own random sequence. All tiles switch at the same moments, every tile moves to a new image at each switch, and no two tiles show the same image at once as long as there are at least as many images as tiles (otherwise the images are spread as evenly as possible).

```bash
nltl-animate grid --n 3 --bpm 138 demo.wav frames/*.png                  # same image everywhere
nltl-animate grid --n 3 --tiles mixed --bpm 138 demo.wav frames/*.png    # a different image per tile
```

<img src="examples/grid.gif" width="240" alt="A 3×3 grid of tiles, each switching to a different image on every beat">

### patchwork

The frame cut into patches: rectangles of different sizes and shapes that fit together with no gaps, like a comic page. The frame is cut in two, then the pieces are cut again, until there are `--n` patches (default 7, from 2 to 32). Each patch shows its image cropped to fill it, so a tall thin patch shows a strip from the middle of the image and a large one nearly all of it. With one image, the same picture appears in every patch, each time at a different scale.

`--uneven` (0 to 100, default 50) sets how different the patches are: `0` makes them as even as the count allows, `100` gives a few large patches and several small ones. However uneven, no patch is ever a thin sliver. The cuts stay put for the whole clip; `--seed` picks them, along with the image order.

The motion's breath and shake move every patch inside its own edges, at its own size, all in sync, so a large patch moves further than a small one. The pulse and grade are applied once over the whole frame, and with a shade, flip or reframe every patch gets its own at every switch.

With several images, `--patches` spreads them as `--tiles` does in a grid:

- `--patches same` (default): every patch shows the same image and they all switch together.
- `--patches mixed`: each patch shows a different image and follows its own random sequence, all switching at the same moments.

```bash
nltl-animate patchwork --bpm 138 demo.wav cover.jpg                              # one image, 7 patches
nltl-animate patchwork --n 12 --uneven 90 --bpm 138 demo.wav cover.jpg
nltl-animate patchwork --patches mixed --bpm 138 demo.wav frames/*.png           # a different image per patch
```

<img src="examples/patchwork.gif" width="240" alt="The frame cut into rectangles of different sizes, each showing the same image cropped to fit, some lighter, darker or mirrored, changing on every beat">

### train

A fake 3D scene: copies of the image come out of the distance and pass on your left, like standing beside a track watching a train go by. Use a PNG with transparency (a logo, a cut-out) so the copies behind show through. Distant copies fade into the background color.

Pass several images and the cars go through them in a random order: each image once, then again in a new order, never the same image on two cars in a row. Images made in batches (where look-alikes sit next to each other in the folder) come out mixed. `--seed` fixes the order. Each image keeps its own shape; their inner edges line up along the track.

```bash
nltl-animate train --bpm 138 demo.wav logo.png                 # one copy passes per beat
nltl-animate train --bpm 138 --beats 0.5 --vanish 0.7 --bg '#101820' demo.wav logo.png
nltl-animate train --bpm 138 demo.wav a.png b.png c.png        # e.g. b, a, c, a, c, b, ... down the line
```

<img src="examples/train.gif" width="240" alt="Copies of cut-out images coming out of the distance and passing on the left">

The scene is shaped by:

- how many copies are on the track (`--copies`) and how far apart they are (`--spacing`, in copy heights);
- how fast they pass: beats per copy (`--beats`), or copies per second (`--speed`) without a tempo (`--bpm disable`, or a silent loop without `--bpm`);
- where the track vanishes across the frame (`--vanish`; `0.6`–`0.75` fills more of it), how far it runs from you (`--offset`, in widths of the widest image) and how strong the perspective is (`--fov`);
- how much distant copies fade (`--fog`) into the background color (`--bg`).

The example above uses `--vanish 0.75 --offset 1`, which spreads the copies out so each one is visible. `nltl-animate train --help` lists the defaults.

### layers

The images stacked on top of each other, each filling the frame like single: the first image at the bottom, the last on top. Use PNGs with transparency (cut-outs, or notebook pages lifted with nltl-image-gen's `nltl-scan --square`) so the layers below show through; `--bg` shows where none of them cover the frame.

Every layer gets the motion's breath and shake on its own: the same tempo and strength, but started at a different point, so the layers drift and breathe against each other while all keeping the beat. `--spread` sets how far apart they are: `1` (the default) spreads them evenly through the cycle, so with three layers each is a third of a breath behind the last; `0` moves them all together, like a single picture. The motion sets how far they move, so a stronger one (`nervous` for drift, `drift` or `restless` for breath) pulls them further apart. The pulse and grade are applied once over the stacked frame, and with a shade, flip or reframe every layer gets its own.

```bash
nltl-animate layers --bpm 120 demo.wav a.png b.png c.png                     # three layers, evenly spread
nltl-animate layers --motion nervous --bg '#243447' demo.wav a.png b.png c.png
nltl-animate layers --spread 0.3 demo.wav back.jpg middle.png front.png        # closer together
```

Three images that complement each other is the usual, but any number works. Images keep the order you give them; `--seed` only deals their variations.

## Grades

A grade is the fixed color and texture of the picture. Nothing in it follows the beat. Every dial is a percentage, and **0 leaves the image untouched**.

<img src="examples/grades.jpg" alt="The same image under the clean, muted, dark, mono, dream and tunnel grades">

| Dial | Range | Meaning |
|------|-------|---------|
| `contrast` | -100 to 100 | % change: `+15` is punchier, `-20` flatter |
| `saturation` | -100 to 100 | % change: `-100` is black and white |
| `softness` | 0 to 100 | blur: 0 is sharp, 100 heavily smeared |
| `vignette` | 0 to 100 | how dark the corners get: 0 is none |
| `grain` | 0 to 100 | film grain: 0 is clean, 100 very heavy |

| Grade | contrast | saturation | softness | vignette | grain | |
|-------|---------:|-----------:|---------:|---------:|------:|---|
| `clean` | +5 | 0 | 3 | 20 | 8 | Full color, light vignette, a trace of grain |
| `muted` | +15 | -30 | 6 | 33 | 25 | Pulled-back color, visible grain, medium vignette (default) |
| `dark` | +30 | -60 | 8 | 50 | 40 | Little color, hard contrast, heavy grain and vignette |
| `vivid` | +20 | +45 | 0 | 15 | 5 | Boosted color, crisp and clean |
| `faded` | -30 | -20 | 5 | 10 | 15 | Flat, washed-out color, like an old print |
| `dream` | -10 | +10 | 40 | 40 | 10 | Hazy and smeared, soft dark corners |
| `mono` | +25 | -100 | 4 | 45 | 30 | Black and white, punchy, with grain |
| `grit` | +20 | -20 | 0 | 30 | 80 | Sharp, with very heavy grain |
| `tunnel` | +10 | -10 | 5 | 90 | 20 | A spotlight: everything near the edges falls to black |

The animated examples in these docs use `vivid`: film grain changes on every frame, which makes GIFs very large.

## Motions

A motion is everything that moves on screen in time with the beat. Strengths are percentages of the frame; rates are in beats. The beats run at the track's tempo: `--bpm`, or detected from the audio without it (see [Tempo](#tempo)).

| Dial | Range | Meaning |
|------|-------|---------|
| `breath` | 0 to 50 | how far the frame zooms in and out, % |
| `breath_beats` | > 0 | beats per breath |
| `shake` | 0 to 10 | how far the frame drifts and jitters, % (at a fixed rate, every 2 beats) |
| `pulse` | 0 to 100 | how much the brightness swells, % |
| `pulse_beats` | > 0 | beats per pulse |

| Motion | breath | breath_beats | shake | pulse | pulse_beats | |
|--------|-------:|-------------:|------:|------:|------------:|---|
| `still` | 0 | — | 0 | 0 | — | No movement at all (suggested for photographs) |
| `gentle` | 0.5 | 16 | 0.1 | 1 | 8 | Slow, barely-there drift |
| `steady` | 1 | 8 | 0.2 | 2 | 4 | Noticeable breathing that keeps time (default) |
| `restless` | 1.5 | 4 | 0.3 | 4 | 2 | Fast, deep breathing and a strong pulse |
| `drift` | 4 | 32 | 0 | 0 | — | A deep, very slow zoom and nothing else |
| `nervous` | 0.5 | 8 | 1.5 | 1 | 4 | A strong shake over light breathing |
| `pound` | 1 | 2 | 0.2 | 12 | 1 | A hard pulse on every beat |

The frame is always zoomed in just enough that the breath and shake never show the image's edges.

At 138 BPM with `breath_beats: 8`, the breath completes one cycle every ~3.5 seconds: one slow inhale per 8 beats.

`shifting` and `scattered` used to be motions. They are variations now: `--motion shifting` stops with an error saying to use `--motion steady --variation shifting`.

## Variations

A variation is how every image shown differs from the original, so a few images go a lot further: even a single image looks different at every switch. It is chosen with `--variation`, separately from the grade and the motion, and the default, `plain`, shows every image as it is.

Every image shown gets its own, and keeps it while it is on screen: each switch in single, each tile at each switch in grid (even with `--tiles same` or a single image), each patch at each switch in patchwork, each car of the train for its whole trip, and each layer of layers for the whole clip. A single image with a variation switches like several images do, every beat with `--bpm` or as set by `--hold`/`--hold-beats`.

| Dial | Range | Meaning |
|------|-------|---------|
| `shade` | 0 to 50 | how much lighter or darker each image shown can be, % |
| `flip` | 0 to 100 | the chance that each image shown is mirrored, upside down or both, % |
| `reframe` | 0 to 200 | how much closer each image shown can be, %: a part of it fills the picture (100 is up to 2x) |
| `tilt` | 0 to 20 | how far each image shown can be turned, clockwise or anticlockwise, in degrees |
| `mono` | 0 to 100 | the chance that each image shown is in black and white, % |
| `fold` | 0 to 100 | the chance that half of each image shown is mirrored onto the other half, % |

| Variation | shade | flip | reframe | tilt | mono | fold | |
|-----------|------:|-----:|--------:|-----:|-----:|-----:|---|
| `plain` | 0 | 0 | 0 | 0 | 0 | 0 | Every image as it is (default) |
| `shifting` | 15 | 0 | 0 | 0 | 0 | 0 | Every image a little lighter or darker |
| `scattered` | 0 | 50 | 60 | 0 | 0 | 0 | Images often flipped and seen closer up |
| `askew` | 0 | 0 | 30 | 8 | 0 | 0 | Images turned a little and seen a little closer |
| `mirrored` | 0 | 30 | 0 | 0 | 0 | 40 | Symmetrical pictures, often flipped |
| `faded` | 10 | 0 | 0 | 0 | 30 | 0 | Some images in black and white, all a little lighter or darker |
| `plenty` | 10 | 40 | 60 | 6 | 20 | 20 | A bit of everything, for one or two images |

The parts are dealt rather than rolled. A chance comes out exactly: `flip: 30` flips 3 images in every 10, spread out rather than bunched up (in a silent loop, exactly 30% over the loop). The shade, tilt and reframe each walk their whole range, so an image is never shown almost the same as the one before. Each dial is dealt on its own, so turning one up never changes what the others do. Everything follows `--seed`.

### Shade

With a shade, every image shown is a little lighter or darker than the original. The image's colors don't change, only its brightness. At `shade: 15`, each image is somewhere between 15% darker and 15% lighter.

```bash
nltl-animate grid --n 3 --variation shifting --bpm 120 demo.wav cover.png
```

<img src="examples/shade.gif" width="240" alt="A 3×3 grid of the same image, each tile a little lighter or darker, changing on every beat">

### Flip and reframe

- **Flip**: the chance that an image shown is mirrored left to right, turned upside down, or both (half way round), each equally likely. At `flip: 100` every image is one of the three; at `flip: 50`, half of them. Text and faces read backwards when mirrored, which can be part of the look.
- **Reframe**: each image shown is a random part of it, closer up, filling the picture: anywhere from the whole image to `1 + reframe/100` times closer. At `reframe: 100`, up to twice as close. The images are fitted to the frame first, so the closest views are softer.

There are no quarter turns: nltl-live fills screens that aren't square, where a picture turned on its side wouldn't fill the frame.

```bash
nltl-animate grid --n 3 --variation scattered --bpm 120 demo.wav cover.png
```

<img src="examples/scattered.gif" width="240" alt="A 3×3 grid of the same image, each tile showing a different part of it, some mirrored or upside down, changing on every beat">

### Tilt

Each image shown is turned a little, clockwise or anticlockwise, anywhere up to `tilt` degrees, and enlarged just enough that its corners never show. The enlargement makes strong tilts softer (about 1.5x at 20° on a 16:9 screen, more with a reframe on top), which is why the range stops at 20°.

```bash
nltl-animate --variation askew --bpm 120 demo.wav cover.png
```

### Mono and fold

- **Mono**: the chance that an image shown is in black and white. The grade still applies over it, so in a colorful grade the black-and-white images stand out.
- **Fold**: the chance that one half of what is seen is mirrored onto the other half, making a symmetrical picture: left onto right, right onto left, top onto bottom or bottom onto top, each equally likely. The fold is made after any reframe and tilt, around the middle of the picture (the frame, a tile, a patch or a car), so a tilted, folded image comes out as a chevron.

```bash
nltl-animate grid --n 3 --variation mirrored --bpm 120 demo.wav cover.png
```

## Custom grades, motions and variations

Run `nltl-animate grades`, `nltl-animate motions` and `nltl-animate variations` (add `--config nltl.yaml` to include yours) to see every dial value.

Copy [`nltl.yaml.example`](../nltl.yaml.example) to `nltl.yaml` and edit the values. Each entry starts from another of the same kind (`extends`, default `muted` for grades, `steady` for motions and `plain` for variations) and only overrides the dials you list:

```yaml
grades:
  - name: my-grade
    description: My custom look
    extends: dark        # built-in, or a custom grade defined earlier in the file
    contrast: 40
    grain: 30

motions:
  - name: slow-breath
    extends: gentle
    breath: 2
    breath_beats: 16

variations:
  - name: notebook
    extends: plenty
    tilt: 10
    fold: 0
```

```bash
nltl-animate --config nltl.yaml --grade my-grade --motion slow-breath --variation notebook --bpm 138 demo.wav cover.jpg
```

The config is checked when it's loaded. Unknown keys (typos), values out of range, duplicate names, and entries without a `name` are all reported together. A grade can only extend a grade, a motion only a motion, and a variation only a variation. A motion that still sets `shade`, `flip` or `reframe` (from before they moved to variations) is refused with a message saying to move them into a variation.

`--grade`, `--motion` and `--variation` look in the config first, then the built-ins, so a custom one can replace a built-in of the same name.

## Tempo

Without `--bpm` (or with `--bpm auto`), the tempo is detected from the audio (the first 5 minutes) and printed in the summary and in the "run this again" command, so you can pin it once you know it. The tool never assumes a tempo for a track. In the interactive form, leave the BPM field blank (or type `auto`).

To ignore the beat altogether, pass `--bpm disable` (in the form, type `disable`). Nothing is detected or synced: the motion runs at 120 BPM, images switch every half second (or as set by `--hold`), and the train passes `--speed` copies per second, as in a silent loop without `--bpm`.

```bash
nltl-animate train demo.wav logo.png
```

Detection is built in (no extra tools beyond ffmpeg) and gives a whole-number BPM, which suits tracks made at a fixed tempo. It is most reliable on music with a steady kick. Like any tempo detector, it can land on half or double the tempo you'd count (e.g. 87 for drum & bass at 174). The visuals still hit the beat then, just at half or twice the rate. Pass `--bpm 174` to override. Tracks with no clear beat give an error rather than a guess.

## Silent loops (`--no-audio`)

With `--no-audio` there is no audio file: every argument is an image, and the output is a silent clip that loops seamlessly when played on repeat. It works with every layout, saved next to the first image.

- **Several images (single, grid, patchwork):** the clip is one pass through the images. They are shuffled once (by `--seed`) and each is shown once, for `--hold`/`--hold-beats`, so playing it on repeat shows the same sequence over and over, with the loop point falling exactly on an image switch. With `--tiles mixed` (or `--patches mixed`) there is one step per image, and every tile (or patch) also changes image at the loop point.
- **One image (single, grid, patchwork):** 3 seconds, long enough for the motion's breath and shake to read as movement. With a variation, it is rounded up to whole switches.
- **layers:** 3 seconds, like one image.
- **train:** as long as it takes one car per image to pass (at least 3 seconds with one image), so the loop is one pass of the shuffled order. The speed is nudged slightly so that is a whole number of frames, and the last frame leads straight back into the first.

Variations repeat with the loop, so no tile or car changes at the loop point. The motion's breath, shake and pulse are not matched up at the loop point; they are jumpy anyway. With no audio there is nothing to detect a tempo from: `--bpm <number>` sets the tempo of the motion and switching, and without it the motion runs at 120 BPM and images switch every half second. `--bpm auto` needs audio. `--preview` stops at 10 seconds, which cuts long loops short.

```bash
nltl-animate --no-audio cover.jpg                                    # 3s loop
nltl-animate --no-audio --bpm 140 frames/*.png                       # one pass, an image per beat
nltl-animate grid --no-audio --n 3 --tiles mixed --hold 10 frames/*.png
```

## Interactive mode

Run `nltl-animate` with no arguments in a folder with your audio and images, and a form asks for everything: layout, audio (or a silent loop), images, grid or patchwork settings, grade, motion, variation and BPM. Flags you pass (such as `--grade` or `--config`) fill in the starting values, and custom grades, motions and variations from `--config` are listed alongside the built-ins. As you move through the grade, motion and variation lists, the dial values of the highlighted one are shown below the list.

The last page asks for the output directory, pre-filled from `--output-dir` or `$NLTL_ANIMATE_OUTPUT_DIR` (blank saves next to the input; a directory that doesn't exist is caught right there), and whether to preview first.

With a preview, a short low-quality render is saved as `nltl_animate_preview.mp4` in the output directory and opens in your default player. Then you choose:

- **Render the full clip**: the preview is deleted and the full clip renders with the same settings.
- **Change grade, motion or variation**: just that page again, then a new preview.
- **Same settings, new seed**: a new image order and new variations (offered only when the clip has several images or a variation).
- **Change something else**: the whole form again, with your current choices filled in.
- **Quit**: the preview is kept.

Each preview replaces the last one, including one left over from an earlier run, without asking. After each render the equivalent command is printed, so you can run it again without the form.

## Output files

The output is a 1080×1080 square video (except for `set`, below). Fitting it to a particular player or aspect ratio (letterboxing, pillarboxing, cropping) is left to a separate step.

Output files are saved in `--output-dir` (`-o`), or else in `$NLTL_ANIMATE_OUTPUT_DIR` if it is set, or else alongside the audio file (or the first image with `--no-audio`). The directory must already exist; a leading `~` is expanded even when the shell left it quoted, and a missing or read-only directory is reported (with where the path came from) before anything renders. Each name gives the layout, whether the clip has audio, and the time of the render, so repeated renders never replace each other:

```
nltl_animate_single_audio_20261117-215301.mp4
nltl_animate_cycle_audio_preview_20261117-215301.mp4        # single with several images, --preview
nltl_animate_grid3_mixed_loop_noaudio_20261117-215301.mp4   # grid --tiles mixed --no-audio
nltl_animate_patchwork7_audio_20261117-215301.mp4           # patchwork with 7 patches
```

If the file already exists (two renders in the same second), you are asked before it is replaced. Without a terminal to ask on, the render stops instead, unless you pass `--overwrite`. Add `--verbose` (`-v`) to see ffmpeg's output while rendering.

## Rendering a Set (`set`)

A [Set](#sets) is nltl-live's list of scenes for a gig. `nltl-animate set` renders one to a video, the way nltl-live would play it to the same recording if nobody touched a key. Scenes play for their bars and change on phrase boundaries with a crossfade, and the Set's text comes round now and then. Every layout works, grid and train included, though nltl-live can't play those two yet.

```bash
nltl-animate set mix.wav gig.yaml                       # the beat followed from the recording
nltl-animate set --bpm 128 mix.wav gig.yaml             # a fixed tempo instead
nltl-animate set --no-audio --bpm 128 gig.yaml          # silent: every scene once
nltl-animate set --length 90s --size 1280x720 mix.wav gig.yaml
```

- **Tempo.** Without `--bpm`, the beat is followed as nltl-live follows it. The scenes move freely until the tracker is sure of the beat, usually within the first few bars, then lock to it, and go free again through breakdowns. `--bpm` locks to a fixed tempo from the first frame, with bar one on the first beat.
- **Length.** The video lasts as long as the audio. `--length` shortens it. With `--no-audio`, it lasts one pass through the scenes (until the first comes round again, or until the last has played its bars in a Set that holds on it), or `--length`.
- **Size.** 1920×1080 by default, because Sets are made for a 16:9 screen. `--size` takes any even size. Grid tiles take the video's shape, and a patchwork is cut to fit it.
- **Look.** The frames are drawn the way nltl-live draws them: its CPU renderer, matched to nltl-animate's ffmpeg grades. ffmpeg only encodes the result. The Set's `offset_ms` is ignored, because picture and sound play together in a file. `--seed` picks the grain.
- **Text.** The words need nltl-values' sans font. Fonts are looked for where macOS keeps them. Elsewhere the text is left out with a warning.
- **Speed.** Drawing every frame on the CPU is slower than the other layouts. Expect a 1080p render to take a few times the length of the audio, depending on the machine. `--preview` renders the first 10 seconds at low quality first.

Output files are named `nltl_animate_set_<set>_audio_<time>.mp4` (or `_noaudio`, plus `_preview`), next to the audio, or the Set file with `--no-audio`.

## Live visuals (nltl-live)

`nltl-live` is nltl-animate's second program: the same layouts, grades, motions and variations, drawn live and fullscreen on a projector, in time with the music coming from a DJ mixer. It runs on Apple Silicon Macs. [docs/live.md](live.md) has its design.

```
nltl-live edit    [set.yaml]                        # make or change a Set with forms
nltl-live check   set.yaml                          # everything in a Set: files, names, dials, images, font
nltl-live still   set.yaml --scene NAME --beat N    # one moment of a scene, as a PNG
nltl-live track   mix.wav                           # how the beat tracker follows a recording
nltl-live devices                                   # audio inputs and displays
nltl-live play    --audio mix.wav set.yaml          # rehearse: a window, following a recording
nltl-live play    set.yaml [--input NAME] [--display N]   # live
```

### Sets

A Set is a YAML file listing scenes, each a layout with its images, a grade, a motion and a variation (named as in nltl-animate, custom ones from the same `nltl.yaml`; `variation` can be left out for `plain`), shown for a number of bars. Scenes change on phrase boundaries (every 16 bars by default) with a crossfade, and a short text (the act's name, say) comes round every so often. [docs/examples/live/gig.yaml](examples/live/gig.yaml) is a commented example using every option. [The Set file](live.md#the-set-file) lists them all with their defaults.

A scene can be any of nltl-animate's layouts, with its settings under the flags' names (`n` and `tiles` for grid; `n`, `uneven` and `patches` for patchwork; `copies`, `spacing`, `beats`, `offset`, `fov`, `vanish` and `fog` for train). nltl-live doesn't play grid and train yet: `check` and `play` name those scenes and stop, but `still` shows them and [`nltl-animate set`](#rendering-a-set-set) renders them.

Until the beat is found, and whenever it's lost (a breakdown, an ambient intro), the scenes keep moving in *free time*: a loose tempo that drifts around `free_bpm`. Once the tracker is confident, they lock to the beat. Breath, pulse and image switching land on it, and scene changes on phrases.

### Making a Set (`edit`)

`nltl-live edit` makes and changes a Set with forms, so you needn't write the YAML by hand. Make a folder for the gig with a folder of images in it for each kind of picture, then run it there:

```
my-gig/
  faces/      a.png b.png c.jpg ...
  notebook/   1.png 2.png ...
  poster.png
```

```bash
cd my-gig
nltl-live edit              # set.yaml here; or nltl-live edit other.yaml
```

The first time, it asks for the tempo range, the text (often the DJ name) and what happens after the last scene. Then it shows the list of scenes:

- **Add scene**: pick its images, then its layout (single, layers or patchwork, the ones nltl-live plays), name, grade, motion, variation and bars. Then come the layout's own settings and, if you want them, the rest (free motion, fit, seed, text, crossfade). A folder gives the scene every image in it, including any you add later. A scene can take images from several folders, or from images next to the Set.
- **A scene**: change, copy (the copy goes right after it), move up or down, preview or remove it.
- **Grades, motions & variations**: make, change or remove custom ones. A new one starts from a grade, motion or variation you pick, with its dials, and keeps only what you change. You can also make one from the grade, motion or variation list in the scene form ("New grade…").
- **Set settings**: every setting of the whole Set.
- **Save**, and **Quit** (it asks first if there are unsaved changes).

**Preview** renders a few silent bars of the scene (4 bars at the middle of the tempo range, 960×540), drawn just as `play` draws them, and opens them in your video player. It needs ffmpeg. A grade, motion or variation you're working on can be previewed before you keep it.

Nothing is written until you save, and a Set that `check` would refuse isn't saved: you're told why. It writes only what differs from the defaults, and keeps your comments and the order of keys in files you've edited by hand. Custom grades, motions and variations go in the config file the Set names. When there's none, the first custom grade or motion creates `nltl.yaml` next to the Set. When that file is outside the gig's folder (shared with other Sets), `edit` says so before you change something there.

Scenes without a `seed` of their own get their place in the Set as their seed. So when a scene moves (by a move, a copy or a removal), `edit` writes down the seed it had, to keep its image order and patchwork cuts.

### Rehearsing

```bash
nltl-live check gig.yaml
nltl-live play --audio mix.wav gig.yaml          # in a window; --fullscreen [--display N] to try the projector
```

`play --audio` plays the recording through the speakers and follows it, exactly as it would follow the mixer live. It stops at the end of the recording.

### Playing live

```bash
nltl-live devices                                # which input and display are which
nltl-live play gig.yaml --input 2i2              # the interface whose name contains "2i2"
```

`play` without `--audio` listens to an audio input: `--input`, matched by its name or part of it, else the system's default input. It fills a display: `--display`, numbered as `devices` lists them, else the last one, which is the projector when one is attached. The cursor is hidden, and the Mac and the display stay awake for as long as it plays.

The first scene shows as soon as its images are ready, and the rest load while it plays. A scene still loading is waited for: by itself the show moves on at the next phrase once it's ready, and a key press to it is ignored with a note in the log. The first time, macOS asks whether the terminal may use the microphone (an audio interface counts). Allow it.

### Keys and status

Keys work in the terminal and in the projector's window alike:

| Key | Action |
|---|---|
| → / ← | next or previous scene now |
| H | hold this scene (again to let it go on) |
| B | blackout, and back |
| N | show the text now |
| = / - | intensity up or down: every motion and variation strength at once (flips, monos and folds stay until it reaches 0) |
| ] / [ | double or halve the tempo, when the tracker is off by an octave |
| T | tap along: 4 taps or more set the tempo |
| 1 | the beat now is beat one |
| 2 | move the beat half a beat (it's on the off-beat) |
| Q | twice within 2 s: quit |

The terminal shows the scene, what's next and when, the clock (LOCKED with the tempo, COASTING in amber, FREE), the bar and phrase, the input's level, and the live controls. Below it is a log of everything that happened.

### When things go wrong

- **No beat** (a breakdown): the clock coasts for a while, then goes free, and the scenes keep moving. It locks again when the beat comes back.
- **The input is lost** (unplugged): the status turns red and the picture keeps moving. The input is looked for every 2 s, and it carries on when it's back.
- **A crash**: the player starts again by itself where it was (same scene, hold, blackout and intensity), usually within a couple of seconds. Meanwhile the projector shows the display's desktop, which is why the checklist makes it black. If it crashes 5 times in a minute, it stops trying and says so.
- **Logs**: every run is logged to `~/Library/Logs/nltl-live/nltl-live-<date>.log`: the log you see in the terminal, crashes with the show's state at the time, and once a minute how smoothly frames came and how much memory is in use. Send it along with a crash report.

### Gig checklist

1. The projector's display: black wallpaper, mirroring off, the menu bar and Dock not on it. Save the display arrangement.
2. Do Not Disturb on.
3. `nltl-live devices`: the interface and the projector are where you expect.
4. `nltl-live check set.yaml`.
5. Start `play` well before the set, with the mixer sending something.
6. During soundcheck, watch the clock lock and the level. Set the interface's gain so the level sits in the middle.

