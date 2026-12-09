# AGENTS.md

Guidance for agents and contributors working in this repository.

- [CONTEXT.md](CONTEXT.md) is the glossary: layout, grade, motion and their parts. Use its terms.
- [docs/live.md](docs/live.md) is the design and plan for `nltl-live`, a second tool in this repo that plays scenes live from audio input. Being built in milestones; so far through M5a: `check`, `devices`, `still`, `track`, and `play` (live from an audio input, or `--audio` rehearsing against a recording, with live controls).
- [docs/adr/](docs/adr/) records decisions that would otherwise look surprising (e.g. [why presets were split into grade and motion](docs/adr/0001-split-presets-into-grade-and-motion.md)).

## Writing

- The README is a short getting-started page with a few examples; [docs/guide.md](docs/guide.md) is the full description of layouts, grades, motions, config, loops and output. Flag defaults live in `--help`, so don't copy flag tables into either. When behavior changes, update the guide (and the README only if a getting-started example changes). If it changes how clips look, re-render the examples with `mise run docs:examples` (it uses whatever images are in `docs/examples/images`).

- American English: "color", "center", "normalize", "canceled". It matches CSS and most programming languages.
- User-facing text (README, `--help`, error messages, descriptions of built-in grades and motions) describes what you see and hear, not ffmpeg parameter names.
- Use the terms in `CONTEXT.md` and never the ones it lists under _Avoid_. In particular, there is no "style" (it is a **layout**) and no "preset" (it is a **grade** or a **motion**).

## Commands

Tooling (Go, golangci-lint, govulncheck) is pinned in `mise.toml`; run `mise install` first.

```bash
mise run build        # build ./nltl-animate and ./nltl-live
mise run test         # go test -race with coverage (race detector needs a C compiler)
mise run lint         # golangci-lint (config in .golangci.yml; includes go vet)
mise run fmt          # gofmt + goimports
mise run ci           # everything CI runs: fmt:check, tidy:check, mod:verify, lint, test, vuln, build
mise run docs:examples  # re-render the GIFs in the README and docs/guide.md
./nltl-animate --grade muted --motion steady --bpm 138 --preview demo.wav cover.jpg
./nltl-live track --bpm-range 125-145 mix.wav   # how the beat tracker and clock follow a recording
```

CI (`.github/workflows/ci.yml`) runs the tasks of `mise run ci` as separate steps (keep the two lists in sync), plus `test:integration` and a cross-compile matrix.

## Architecture

`cmd/nltl-animate` (Cobra CLI) resolves a layout, a `grade.Grade` and a `motion.Motion` (each by name: custom ones from `--config` YAML via `internal/config` first, then the built-ins), then hands `internal/ffmpeg.Render` a video input plus a filtergraph. ffmpeg itself is the visual engine, not just an encoder. `main.go` has the root command and the `grades`/`motions` listings, `layouts.go` the layout subcommands and shared flags, and `render.go` the options, validation and per-layout wiring (`renderOptions.videoInput`).

The treatment over a layout is the motion's `MoveFilter` (scale/crop/zoompan: breath and shake, per frame, at tile size in a grid) followed by the grade's `Filter`, which takes the motion's `PulseExpr` as the `eq` brightness so the pulse shares the grade's pass. `layout.Filter` joins the two for a whole frame. Grade dials are percentages with 0 = untouched; motion strengths are percentages of the frame and rates are in beats (without `--bpm` the tempo is detected from the audio, `renderOptions.validate` turning on `AutoBPM`; only a silent loop falls back to `motion.AssumedBPM`). The zoompan crop-in is derived from breath + shake so image edges never show. Each package translates its dials into ffmpeg values; nothing outside them should know the ffmpeg units. The motion's shade is the exception to "over a layout": layouts apply it in Go while building frames, one brightness gain per appearance of an image from `motion.Shader` (see [ADR 0002](docs/adr/0002-shade-lives-in-motion.md)), so a shaded single image or grid becomes a frame stream (`Cycle`, `NewSameMosaic` with `MosaicFilter`) instead of a looped still.

Grades and motions are each a flat struct, a small hardcoded built-in map, `Get(name)`, a sorted `Names()`, `Validate()` and `Summary()` (dial values in plain words). In the config, `grades:` and `motions:` entries `extends` a built-in or earlier custom one of the same kind; an old `presets:` key is rejected with a migration message.

Every layout takes one or more images. `ffmpeg.Render` has two video input kinds:
- a still image looped with `-loop 1` (`single` and `grid` with one image and no shade); `grid` is a pure filtergraph (`layout.GridFilter`: move at tile size → split → xstack → pulse and grade);
- a raw RGBA frame stream on stdin from an `ffmpeg.FrameSource`, rendered in Go in `internal/layout`: `Cycle` (single with several images, or grid `--tiles same` at tile size under `GridFilter`) picks a pre-cropped image per frame; `Mosaic` (grid `--tiles mixed`) composes the whole grid with a separate sequence per tile, and `layout.MosaicFilter` crops each tile back out to give it the same movement; `Train` projects camera-facing billboards onto a perspective track (cars show the images in passes, each shuffled by the seed: `Train.imageFor`); `Layers` stacks images at frame size and moves each with the motion's breath and shake itself (`motion.PoseAt`, the Go twin of `MoveFilter`, with a per-layer phase; it is built on `TurnsAt` → `PoseFromTurns`, how far each cycle has gone round, which the planned live tool advances itself so changing a period never jumps the motion, along with `PulseFromTurn`), so only the pulse and grade run in ffmpeg (`LayersFilter`). Both render frames in parallel and write them in order (`writeParallel`). The motion and grade run over these frames too (for layers, just the pulse and grade).

`--no-audio` makes a silent clip of exactly `renderOptions.loopFrames()` frames (`ffmpeg.Options.NumFrames`, rendered with `-frames:v`) that loops seamlessly: one pass of a shuffled image order (`layout.LoopSequence`, `MosaicLoopSequence`), whole image cycles of the train (`TrainOptions.LoopFrames` nudges the speed to fit), or 3 s for a single image. The motion is not matched up at the loop point.

`--bpm auto` decodes the audio to mono PCM (`ffmpeg.DecodeMono`) and estimates a whole-number tempo in `internal/tempo` (onset envelope → autocorrelation → beat-grid fit). The envelope is in two steps so audio can arrive in pieces: `OnsetDetector` streams per-band spectral flux (`BandFlux`), and `Envelope` evens out a stretch of it, the whole track for `Detect`. `ClearBeat`, `PhaseScore` and `BestPhaseScore` are exported for the same reason.

`internal/outdir` picks the output directory (`--output-dir`, then `NLTL_ANIMATE_OUTPUT_DIR`) and checks it before rendering. `internal/frames` decodes and cover-crops images; `internal/video` holds the shared frame rate and preview length.

Zero-args invocation drops into `internal/interactive` (a `huh`-based TUI form) instead of requiring flags. `runInteractive` (in `main.go`) runs the preview loop: it renders to the fixed `interactive.PreviewFile` (`renderOptions.OutputFile`, overwritten without asking), opens it, then asks `interactive.AfterPreview` for what next: the full render (deleting the preview first), the grade-and-motion page alone (`RunLook`, seed kept), a new seed, the whole form pre-filled (`Defaults.Previous`), or quit (preview kept). The form calls are package variables (`askAll`, `askLook`, `askNext`, `openFile`) so tests can drive the loop.

Output is always square, `video.Size` (1080) on each side; resizing for particular players is deliberately out of scope. Output file names keep `cycle` for single with several images (`nltl_animate_cycle_…`).

`mise run test:integration` renders a short clip of each layout with the real ffmpeg (CI does this too); unit tests use fake `ffmpeg`/`ffprobe` shell scripts on PATH.

### nltl-live

`cmd/nltl-live` is the live tool, being built in milestones ([docs/live.md](docs/live.md)). So far: `internal/live/beat` follows the tempo of audio as it arrives (streaming `internal/tempo`: a `Snapshot` every 0.5 s of audio with the tempo, where the latest beat fell and whether it's confident; the Set's tempo range folds half and double time). `internal/live/clock` turns snapshots into one smooth beat position (`Advance`), locked to the tracker, coasting through short breaks, or free (drifting around `FreeBPM`) without a beat, never jumping (see [ADR 0004](docs/adr/0004-one-clock-locked-and-free.md)). Both work on one timeline, seconds since the audio started, so tests and `nltl-live track` (which streams a file through both via `ffmpeg.StreamMono`, advancing the clock 60 times a second of audio) are deterministic. The tracker's tests use synthetic mixes; the clock's use scripted snapshots. `internal/live/follow` is the loop both `track` and `play` run: hand it audio (`Feed`), and `At(t)` lets the tracker hear up to t and advances the clock there.

Drawing (M2): `internal/live/scene` turns a clock state into a frame. Its `Oscillators` advance each motion cycle by beats over its own period (`motion.Turns`), and it blends the motion toward its free motion by the clock's free weight; `Place` gives the image's corners. `internal/live/look` is the grade as shader numbers (`Params`, from `ForGrade`) plus `ApplyYUV`, the same arithmetic on the CPU, which the integration test calibrates against ffmpeg (see docs/live.md, "Matching ffmpeg"). `internal/live/screen` has the Kage shaders (`blur.kage`, `grade.kage`, ports of `ApplyYUV`) and their uniforms, on every platform, and the Ebitengine game (`game_darwin.go`), only on macOS, as is `cmd/nltl-live/play_darwin.go`. Ebitengine needs no cgo on macOS, so `GOOS=darwin go build ./cmd/nltl-live` works from Linux too: CI lints as macOS (`mise run lint:darwin`) and cross-compiles it, and running it (window, audio, sync) is checked by hand on a Mac, as macOS runners queue too long. When changing a shader, keep `ApplyYUV` (and the calibration) in step.

Sets (M3): `internal/live/set` loads a Set file (defaults, globs, nltl-values colors, every error at once). `internal/live/director` says what's on screen (`Now`): scenes by bars, changing on phrase boundaries in locked time, crossfades, loop/shuffle/hold, and the text's turns. `Now.Showing` is every scene on screen, bottom first, each fading in over the ones below (up to 3, when next or previous is pressed during a crossfade). Each scene start is a new `Instance` with its own `scene.Player`, kept by `compose.Players`, which turns `Now` into a `compose.Draw`. `compose.Render` draws a `Draw` on the CPU: the reference for `screen.Game`, which draws the same `Draw` in the same order with shaders (background, images with shade and opacity, blur, text, grade, then each scene over the last by its mix). Change both together. `internal/live/assets` decodes and fits every image before the music starts. `internal/live/text` finds nltl-values' sans font and renders the words with their glow into an image.

Controls and status (M4): `internal/live/control` names the actions and maps keys to them (characters as typed, so the keyboard layout decides, plus the arrows), the same in the terminal and the window; Q has to be pressed twice (`Quitter`). The clock's actions are methods on `clock.Clock` (`Double`, `Half`, `Tap`, `BeatOne`, `HalfBeat`); they change the grid it follows or how bars are counted, never the beat position, and the tracker ends them when it no longer needs them (see docs/live.md, "The clock"). Bars counted afresh bump `State.Epoch`, which the director never counts as a phrase. The director's (`Next`, `Previous`, `ToggleHold`, `ToggleBlackout`, `Intensity`, `ShowText`) take effect at its next `At`; intensity eases to its setting and reaches the scenes through `scene.Player.SetIntensity`, blackout through `compose.Draw.Blackout`. `internal/live/show` is `play` without the window and speakers: audio in, actions, a frame, a log line when something changes, and a `status.Snapshot`. `internal/live/status` is the Bubble Tea status (a pure `View` of a snapshot, and the `Model` that refreshes it, prints the log and sends the terminal's keys); `play_darwin.go` runs it beside Ebitengine, and drawing never waits for the terminal.

Live input (M5a): `internal/live/audioin` without cgo ([ADR 0005](docs/adr/0005-live-input-without-cgo.md)). `coreaudio_darwin.go` is the only file calling the system (CoreAudio's property API and an input AudioQueue, through purego); it is the `Backend` (`Devices`, `Open`). Everything else is plain Go and tested with a fake backend: `Resampler` (interface rate and channels → mono at `beat.SampleRate`), `Input` (`Find` picks a device by name; a watchdog `tick` notices 1 s without audio, fills silence from the last audio so time keeps up, and reopens the device by UID every 2 s), and `Pacer` (the frames' time, smooth but following the audio's clock). A wrong struct layout or constant in the binding only fails on a Mac, so check changes there (`nltl-live devices`, then `play`). In `cmd/nltl-live`, `play_darwin.go` takes its music from a `source`: a `recording` (speakers plus a second decoding for the tracker) or `live`. `devices_darwin.go` fills in `listInputs` and `listDisplays`.
