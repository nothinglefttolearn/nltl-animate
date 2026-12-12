# One visual engine: drop ffmpeg parity

Status: **planned, not started.** This is the plan for making nltl-live's renderer the only thing that draws, in both tools, with ffmpeg used just to decode audio and encode video. When it's done, record the decision in an ADR (0008) and update AGENTS.md, the guide and [docs/live.md](live.md) as listed under [Docs to change](#docs-to-change).

- [Why](#why)
- [Where things stand](#where-things-stand)
- [The plan](#the-plan)
- [What changes for users](#what-changes-for-users)
- [Risks and open questions](#risks-and-open-questions)
- [Docs to change](#docs-to-change)

## Why

There are two visual engines today, and they're kept looking the same by hand:

- **nltl-animate** draws with ffmpeg filtergraphs: the motion's `MoveFilter` (scale, crop, zoompan), the grade's `Filter` (gblur, eq, vignette, noise) with the motion's `PulseExpr` as eq's brightness, and per-layout graphs (`layout.GridFilter`, `MosaicFilter`, `LayersFilter`).
- **nltl-live** draws with `compose.Render` on the CPU and with `screen.Game`'s shaders on the GPU. Its grade (`look.ApplyYUV`, `grade.kage`) copies ffmpeg's arithmetic: 8-bit BT.601 limited-range YUV, eq's rounding around 126.5, leaving a plane alone when its settings are neutral. `look/calibration_test.go` checks it against ffmpeg's output for every built-in grade. Its movement (`motion.PoseAt`, `PoseFromTurns`) is the Go twin of `MoveFilter`.

That parity made sense while nltl-animate was the main tool. Now it's the main cost of new visual ideas, because each one would need an ffmpeg version as well as a shader and a CPU twin. Ideas that have no reasonable ffmpeg form are waiting on this:

- **Random rectangles**: a grid of cells of different sizes, each covered by its image, so each is cropped and zoomed differently.
- **A boolean of two images**: shapes thresholded from two images, combined by union, intersection, difference or XOR.
- **Screen-print ink**: patchy, liquid-shaped ink coverage.
- **Disintegration**: the ink draining away over time, or printing in.

With one engine, a new effect is one shader plus its CPU twin, and both tools get it.

**Keep one repo.** Splitting nltl-live into its own repo would not remove the parity work. It would mean copying the packages both tools share (`grade`, `motion`, `layout`, `tempo`, `frames`, `ffmpeg`) or versioning them as a module across two repos, and grades and motions would stop meaning the same thing in both tools.

## Where things stand

[ADR 0007](adr/0007-render-sets-with-the-live-renderer.md) already does this for one command. `nltl-animate set` runs the director and scenes frame by frame from a clock (`render.Fixed` or `render.Following`), draws each frame with `compose.Render` in parallel batches (`render.Frames`), and hands ffmpeg the raw frames with a `null` filter. The plan is to route every nltl-animate layout through the same path.

Measured for `set`: about twice real time at 1080p (1920×1080) on 10 cores, half of it encoding. nltl-animate's clips are 1080×1080, about 56% of those pixels.

What nltl-live uses from the nltl-animate side, and so must stay: `layout.Sequence`, `MosaicSequence`, `MosaicDealer`, `TrainTrack` and `TrainOptions`, `MipChain`, `MipFor`, `TrimMips`, `DrawPlaced`, `LayerPhase`, and `MaxGrid`. It also uses `motion`'s `Turns`, `Pose`, `Variety` and `Appearance`, all of `grade`, `tempo`, `frames`, and `ffmpeg.StreamMono`. Some of its tests and stills also use `layout.Train`, `Layers` and `Mosaic`.

## The plan

### 1. Measure first

Time `nltl-animate set` against the ffmpeg path with the same look, on a scene that uses heavy softness and grain (the costly parts on the CPU), at 1080×1080. Both tools render offline, so the question is only whether the CPU path is fast enough to live with, especially for `--preview` and the interactive preview loop.

- If it's fast enough, carry on with the CPU path.
- If it isn't, the options are: make `look.Blur` cheaper (for example a downsampled or box-approximated blur, now that matching gblur exactly no longer matters), or render offline on the GPU. The GPU option is real work, because Ebitengine wants a window, so it needs its own decision.

### 2. Render a clip as a one-scene Set

Build a `set.Set` in Go from nltl-animate's flags (no file): one scene with the layout, images, grade, motion, hold, grid size, tiles, spread, train options and seed, no text, `End: Hold`. Render it with a `render.Fixed` clock at the clip's tempo (fixed, or detected with `--bpm auto`, as now) at `video.Size` square. `render.Frames` and `ffmpeg.Render` with a `null` filter do the rest.

Gaps to close, each a difference between how nltl-animate and nltl-live play a layout today:

- **Seamless loops with `--no-audio`.** nltl-animate plays exactly `renderOptions.loopFrames()` frames: one pass of a shuffled order (`layout.LoopSequence`, `MosaicLoopSequence`), whole image cycles of the train with its speed nudged to fit (`TrainOptions.LoopFrames`), or 3 s for a single image. The scene players need a loop mode that deals the same way.
- **Train speed.** nltl-animate moves the train by time (`PassesPerSecond`, or one copy every `Beats` beats when `BPM` is set), while nltl-live moves it by beats. A clip at a fixed tempo can be expressed in beats, but the loop nudge has to carry over.
- **Grid movement.** nltl-animate moves the whole grid with zoompan at tile size, and the live scene moves each tile as a clipped layer. Expect a visible difference (ADR 0007 already notes it for Sets).
- **One still image.** `single` with one image and no variety is a looped still (`-loop 1`), which is almost free in ffmpeg. Through the live path it's drawn every frame. Check its speed in step 1. If it matters, draw once and repeat the frame through the grade.
- **Output names and summaries.** Keep the file names (`cycle` included) and the printed summary, and the headless command the interactive mode prints.

### 3. Remove the filtergraphs

Once every layout renders through the live path, delete:

- `motion.MoveFilter` and `PulseExpr`, and `grade.Filter`
- `layout.Filter`, `GridFilter`, `MosaicFilter`, `LayersFilter`
- the frame sources nltl-live doesn't need (`Cycle`, the clip side of `Mosaic` and `Layers`, `Train.WriteFrames`), after checking each against the list above
- the `-loop 1` still-image input in `ffmpeg.Render`, so it takes a frame stream and a `null` filter only, plus audio
- the tests that compare filtergraph strings, and the per-layout parts of `test:integration` that check ffmpeg's filters (keep an integration test that encodes a short clip of each layout end to end)

### 4. Free the look

- Delete `look/calibration_test.go`, and rewrite the `look` package doc. It no longer has to be "defined by what nltl-animate's ffmpeg filters do".
- Decide whether to keep the YUV arithmetic or move to plain RGB (see open questions). Either way, keep `look.ApplyYUV` (or its replacement) and `grade.kage` in step, as now.
- `motion.PoseAt` stops being a twin of anything, so it can be simplified to `PoseFromTurns`.

### 5. Docs and examples

Write ADR 0008, update the docs below, and re-render the examples (`mise run docs:examples`).

After this, the four ideas above go into `scene`, `compose` and `screen` only. New terms (the rectangle layout, the ink effect, disintegration as a way a scene arrives or leaves, and the boolean) go in CONTEXT.md first.

## What changes for users

- **Clips look slightly different.** Rounding, blur shape and grid movement change a little. A new clip of an old command won't match the old file exactly. Say so in the release notes.
- **Grades and motions keep their dials and their meaning in words.** Custom grades and motions in `nltl.yaml` keep working. The same numbers may give a slightly different picture if the arithmetic changes.
- **Rendering may be slower** (step 1 says by how much).
- **New effects come to both tools at once,** and a clip shows exactly what nltl-live would.

## Risks and open questions

- **CPU render speed** is the main risk. See step 1.
- **YUV or RGB.** YUV limited range is there only to match ffmpeg. RGB is simpler and lets new effects (ink, boolean) work in the same space as the images. Linear-light RGB would give better blurs and blends but changes every grade's look more. Decide before writing the new effects, so they don't have to be ported twice.
- **Grain.** It's per-frame random in both tools now. Keep it seeded from `--seed`, as `set` does.
- **Interactive preview.** It renders `interactive.PreviewFile` through the same render path, so its speed follows step 1.
- **Shared drawing code.** `compose` uses `layout.DrawPlaced` and the mip helpers. Consider moving what both tools use into `internal/live` (or a neutral package) once the old clip path is gone, so `layout` stops meaning two things.

## Docs to change

- **AGENTS.md**, Architecture: "ffmpeg itself is the visual engine, not just an encoder" and the description of the two video input kinds and the filtergraphs become the live renderer drawing every frame. Remove the calibration note under nltl-live ("Matching ffmpeg").
- **docs/guide.md**: the `set` section's "matched to nltl-animate's ffmpeg grades", the `--verbose` note if ffmpeg's output means less, and anything describing how the motion and grade run.
- **docs/live.md**: the goal "Looks the same as nltl-animate" now holds by construction. Rewrite "Matching ffmpeg" under Rendering.
- **ADR 0003 and 0007**: link to ADR 0008 from both. 0007's "the two match closely, because look is calibrated against ffmpeg" no longer applies.
- **README**: only if a getting-started example changes.
