# nltl-animate architecture

A map of the packages and the rules between them. The code has the details. For nltl-live, see [live.md](live.md).

## From flags to ffmpeg

`cmd/nltl-animate` (Cobra) resolves a layout, a grade and a motion by name: custom ones from `--config` YAML (`internal/config`) first, then the built-ins. It hands `internal/ffmpeg` a video input plus a filtergraph. ffmpeg is the visual engine, not just an encoder. In the command: `main.go` is the root and the listings, `layouts.go` the layout subcommands, `render.go` the options, validation and per-layout wiring.

## Grades, motions and variations

`internal/grade`, `internal/motion` and `internal/variation` are each a flat struct, a small built-in map, lookup by name, validation and a plain-words summary. In the config, custom entries `extends` a built-in or earlier custom one of the same kind.

- Over a layout, the motion's movement (breath and shake: scale/crop/zoompan, at tile size in a grid) runs first, then the grade, which carries the motion's pulse as its brightness so both share one pass.
- Grade dials are percentages, with 0 meaning untouched. Motion strengths are percentages of the frame, and rates are in beats. Without `--bpm` the tempo is detected from the audio. Only a silent loop falls back to an assumed tempo.
- The crop-in is derived from breath and shake, so image edges never show.
- Each package translates its own dials into ffmpeg values. Nothing outside them should know ffmpeg units.
- The variation is the exception: layouts apply it in Go while building frames, one appearance at a time ([ADR 0008](../adr/0008-variation-leaves-motion.md)). So a single image or grid with any variation becomes a frame stream instead of a looped still.
- `variation.Deck` deals the appearances (`At(i, period)`), random access by appearance number, so a layout can ask for any one. `Appearance.Pieces` is the geometry every drawing path shares: the image placed (view, flip, tilt as a turn about the picture's middle, enlarged to cover), and a fold as two pieces, each clipped to its half. `layout.drawAppearance` draws the pieces on the CPU; nltl-live turns them into `scene.Layer`s.

## Layouts and video inputs

Every layout takes one or more images. ffmpeg gets one of two inputs:

- **A looped still** (`-loop 1`): `single`, and `grid` with one image and the `plain` variation. `grid` is then a pure filtergraph (move at tile size, split, xstack, pulse and grade).
- **A raw RGBA frame stream on stdin**, drawn in Go by `internal/layout`. Single with several images and grid `--tiles same` cycle pre-cropped images. Grid `--tiles mixed` composes the grid with a sequence per tile and crops each tile back out to move it. Train projects billboards onto a perspective track. Layers moves each layer in Go (the Go twin of the motion's filter, which nltl-live shares), so only the pulse and grade run in ffmpeg. Patchwork is always a frame stream, even with one image. Frames are drawn in parallel and written in order.

### Patchwork

`internal/layout/patchwork.go`, shared with nltl-live.

- **The cuts** (`Patches`) are made in fractions of the frame from the seed, so every output size and shape gets the same patches, rounded alike. They stay put for the whole clip.
- **The images** are prepared once as sheets (`PatchworkSheet`): one frame-sized image per source image, holding it cover-cropped to every patch. A patch shows an image by drawing its own rectangle of that image's sheet, so memory stays at one frame per image. This is also why a Set refuses `fit` on a patchwork scene.
- **Switching:** all patches switch together, to the same image (`--patches same`) or each to its own (`mixed`), dealt as grid deals its tiles.
- **Motion and grade:** each patch moves at its own size, all in sync, and is cut off at its edges. Every patch is a new appearance at every switch. Only the pulse and grade run in ffmpeg.
- **nltl-live** draws the same cuts and sheets (see [live.md](live.md)). A change to the cuts or the sheets changes both tools.

## Loops

`--no-audio` makes a silent clip that loops seamlessly: one pass of a shuffled image order (single, grid, patchwork), whole image cycles of the train (the speed is nudged to fit), or 3 s for a single image. The motion is not matched up at the loop point.

## Tempo detection

`--bpm auto` decodes the audio to mono and estimates a whole-number tempo in `internal/tempo` (onset envelope, autocorrelation, beat-grid fit). The envelope is built in pieces, and parts of it are exported, because nltl-live's tracker streams audio through the same code.

## Output

- `internal/outdir` picks the output directory (`--output-dir`, then `NLTL_ANIMATE_OUTPUT_DIR`) and checks it before rendering.
- `internal/frames` decodes and cover-crops images.
- `internal/video` holds the frame rate, the output size and the preview length.
- Layout output is always square, 1080 on each side. Resizing for particular players is deliberately out of scope.
- Output file names keep `cycle` for single with several images.

## `set`

`set` renders a whole Set as nltl-live plays it, at 1920×1080 by default ([ADR 0007](../adr/0007-render-sets-with-the-live-renderer.md)). `internal/live/render` runs the director and scenes from a clock (fixed at `--bpm`, or following a recording as rehearsal does), draws frames with nltl-live's CPU renderer and hands them to ffmpeg unchanged. Anything that changes how nltl-live draws changes these videos too.

## Interactive form

With no arguments, `internal/interactive` (a `huh` form) asks for everything. Then a preview loop in `main.go` renders to a fixed preview file (overwritten without asking), opens it, and offers: the full render, the grade and motion again with the seed kept, a new seed, the whole form pre-filled, or quit. The form calls are package variables, so tests can drive the loop.
