# nltl-animate architecture

For nltl-live, see [live.md](live.md).

## From flags to ffmpeg

`cmd/nltl-animate` (Cobra CLI) resolves a layout, a `grade.Grade` and a `motion.Motion` (each by name: custom ones from `--config` YAML via `internal/config` first, then the built-ins), then hands `internal/ffmpeg.Render` a video input plus a filtergraph. ffmpeg itself is the visual engine, not just an encoder. `main.go` has the root command and the `grades`/`motions` listings, `layouts.go` the layout subcommands and shared flags, and `render.go` the options, validation and per-layout wiring (`renderOptions.videoInput`).

## Grades and motions

The treatment over a layout is the motion's `MoveFilter` (scale/crop/zoompan: breath and shake, per frame, at tile size in a grid) followed by the grade's `Filter`, which takes the motion's `PulseExpr` as the `eq` brightness so the pulse shares the grade's pass. `layout.Filter` joins the two for a whole frame.

Grade dials are percentages with 0 = untouched; motion strengths are percentages of the frame and rates are in beats (without `--bpm` the tempo is detected from the audio, `renderOptions.validate` turning on `AutoBPM`; only a silent loop falls back to `motion.AssumedBPM`). The zoompan crop-in is derived from breath + shake so image edges never show.

Each package translates its dials into ffmpeg values; nothing outside them should know the ffmpeg units.

The motion's shade, flip and reframe are the exception to "over a layout": layouts apply them in Go while building frames, one `motion.Appearance` (brightness gain, flips, view) per appearance of an image from `motion.Variety` (see [ADR 0002](../adr/0002-shade-lives-in-motion.md) and [ADR 0006](../adr/0006-flip-and-reframe.md)), so a varied single image or grid becomes a frame stream (`Cycle`, `NewSameMosaic` with `MosaicFilter`) instead of a looped still. `layout.vary` makes an appearance of a pre-cropped image (exact copies for flips, resampled for a reframe); `drawAppearance` draws one into a rectangle (train, layers).

Grades and motions are each a flat struct, a small hardcoded built-in map, `Get(name)`, a sorted `Names()`, `Validate()` and `Summary()` (dial values in plain words). In the config, `grades:` and `motions:` entries `extends` a built-in or earlier custom one of the same kind; an old `presets:` key is rejected with a migration message.

## Layouts and video inputs

Every layout takes one or more images. `ffmpeg.Render` has two video input kinds:

- a still image looped with `-loop 1` (`single` and `grid` with one image and no shade, flip or reframe); `grid` is a pure filtergraph (`layout.GridFilter`: move at tile size → split → xstack → pulse and grade);
- a raw RGBA frame stream on stdin from an `ffmpeg.FrameSource`, rendered in Go in `internal/layout`:
  - `Cycle` (single with several images, or grid `--tiles same` at tile size under `GridFilter`) picks a pre-cropped image per frame;
  - `Mosaic` (grid `--tiles mixed`) composes the whole grid with a separate sequence per tile, and `layout.MosaicFilter` crops each tile back out to give it the same movement;
  - `Train` projects camera-facing billboards onto a perspective track (cars show the images in passes, each shuffled by the seed: `Train.imageFor`);
  - `Layers` stacks images at frame size and moves each with the motion's breath and shake itself (`motion.PoseAt`, the Go twin of `MoveFilter`, with a per-layer phase; it is built on `TurnsAt` → `PoseFromTurns`, how far each cycle has gone round, which nltl-live advances itself so changing a period never jumps the motion, along with `PulseFromTurn`), so only the pulse and grade run in ffmpeg (`LayersFilter`).

  Both render frames in parallel and write them in order (`writeParallel`). The motion and grade run over these frames too (for layers, just the pulse and grade).

## Loops

`--no-audio` makes a silent clip of exactly `renderOptions.loopFrames()` frames (`ffmpeg.Options.NumFrames`, rendered with `-frames:v`) that loops seamlessly: one pass of a shuffled image order (`layout.LoopSequence`, `MosaicLoopSequence`), whole image cycles of the train (`TrainOptions.LoopFrames` nudges the speed to fit), or 3 s for a single image. The motion is not matched up at the loop point.

## Tempo detection

`--bpm auto` decodes the audio to mono PCM (`ffmpeg.DecodeMono`) and estimates a whole-number tempo in `internal/tempo` (onset envelope → autocorrelation → beat-grid fit). The envelope is in two steps so audio can arrive in pieces: `OnsetDetector` streams per-band spectral flux (`BandFlux`), and `Envelope` evens out a stretch of it, the whole track for `Detect`. `ClearBeat`, `PhaseScore` and `BestPhaseScore` are exported for the same reason (nltl-live's tracker).

## Output

`internal/outdir` picks the output directory (`--output-dir`, then `NLTL_ANIMATE_OUTPUT_DIR`) and checks it before rendering. `internal/frames` decodes and cover-crops images; `internal/video` holds the shared frame rate and preview length.

Layout output is always square, `video.Size` (1080) on each side; resizing for particular players is deliberately out of scope. Output file names keep `cycle` for single with several images (`nltl_animate_cycle_…`).

## `set`

`set` (`cmd/nltl-animate/set.go`, [ADR 0007](../adr/0007-render-sets-with-the-live-renderer.md)) is the exception to square output: it renders a whole Set as nltl-live plays it, at 1920×1080 by default. `internal/live/render` runs the director and scenes frame by frame from a clock (`Fixed` at `--bpm`, or `Following` a recording through the tracker, as rehearsal does), draws each frame with `compose.Render` in parallel batches, and hands ffmpeg the raw frames with a `null` filter. Anything that changes how nltl-live draws (compose, look, scene) changes these videos too.

## Interactive form

Zero-args invocation drops into `internal/interactive` (a `huh`-based TUI form) instead of requiring flags. `runInteractive` (in `main.go`) runs the preview loop: it renders to the fixed `interactive.PreviewFile` (`renderOptions.OutputFile`, overwritten without asking), opens it, then asks `interactive.AfterPreview` for what next: the full render (deleting the preview first), the grade-and-motion page alone (`RunLook`, seed kept), a new seed, the whole form pre-filled (`Defaults.Previous`), or quit (preview kept). The form calls are package variables (`askAll`, `askLook`, `askNext`, `openFile`) so tests can drive the loop.
