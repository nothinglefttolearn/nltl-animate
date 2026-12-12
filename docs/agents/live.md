# nltl-live architecture

`cmd/nltl-live` is the live tool, built in milestones. The design, plan and current status are in [docs/live.md](../live.md); the user-facing docs are the guide's live section ([docs/guide.md](../guide.md)). Commands: `check`, `devices`, `still`, `track`, and `play` (live from an audio input under a supervisor, or `--audio` rehearsing against a recording).

## Rules when changing it

- `compose.Render` (CPU) is the reference for `screen.Game` (GPU): both draw the same `compose.Draw` in the same order. Change both together.
- When changing a shader, keep `look.ApplyYUV` (and its calibration against ffmpeg) in step.
- Anything that changes how nltl-live draws (compose, look, scene) also changes the videos `nltl-animate set` renders.
- Only `audioin/coreaudio_darwin.go` calls the system. Keep everything else plain Go and testable on Linux. See [build-and-test.md](build-and-test.md#what-only-a-mac-can-check).
- Exit codes matter to the supervisor: 1 is a mistake in what the player was given (not restarted on the first run), 3 an error once playing (`playingError` in `main.go`), a panic 2.

## Beat and clock (M1)

`internal/live/beat` follows the tempo of audio as it arrives (streaming `internal/tempo`: a `Snapshot` every 0.5 s of audio with the tempo, where the latest beat fell and whether it's confident; the Set's tempo range folds half and double time). `internal/live/clock` turns snapshots into one smooth beat position (`Advance`), locked to the tracker, coasting through short breaks, or free (drifting around `FreeBPM`) without a beat, never jumping (see [ADR 0004](../adr/0004-one-clock-locked-and-free.md)). Both work on one timeline, seconds since the audio started, so tests and `nltl-live track` (which streams a file through both via `ffmpeg.StreamMono`, advancing the clock 60 times a second of audio) are deterministic. `internal/live/follow` is the loop both `track` and `play` run: hand it audio (`Feed`), and `At(t)` lets the tracker hear up to t and advances the clock there.

## Drawing (M2)

`internal/live/scene` turns a clock state into a frame. Its `Oscillators` advance each motion cycle by beats over its own period (`motion.Turns`), and it blends the motion toward its free motion by the clock's free weight; `Place` gives the image's corners and `Quad.Show` an appearance of it (a reframe is a larger quad, a flip a mirrored one). `internal/live/look` is the grade as shader numbers (`Params`, from `ForGrade`) plus `ApplyYUV`, the same arithmetic on the CPU, which the integration test calibrates against ffmpeg (see docs/live.md, "Matching ffmpeg"). `internal/live/screen` has the Kage shaders (`blur.kage`, `grade.kage`, ports of `ApplyYUV`) and their uniforms, on every platform, and the Ebitengine game (`game_darwin.go`), only on macOS, as is `cmd/nltl-live/play_darwin.go`.

## Sets (M3)

`internal/live/set` loads a Set file (defaults, globs, nltl-values colors, every error at once). It takes every layout, but nltl-live plays only single and layers so far (`set.Live`): `check` and `play` refuse grid and train (`notLive`), while the scene and CPU drawing already do them. A grid scene's tiles are each a layer cut off at its cell (`scene.Layer.Clip`), moving at tile size, switching as `layout.Sequence` or `layout.MosaicDealer` deals; a train's cars come from `layout.TrainTrack` (the train's geometry without its images, which `layout.Train` also uses), moved by beats, and drawn from mip levels (`assets.Mips`).

`internal/live/director` says what's on screen (`Now`): scenes by bars, changing on phrase boundaries in locked time, crossfades, loop/shuffle/hold, and the text's turns. `Now.Showing` is every scene on screen, bottom first, each fading in over the ones below (up to 3, when next or previous is pressed during a crossfade). Each scene start is a new `Instance` with its own `scene.Player`, kept by `compose.Players`, which turns `Now` into a `compose.Draw`. `compose.Render` draws a `Draw` on the CPU: the reference for `screen.Game`, which draws the same `Draw` in the same order with shaders (background, images with shade, flip and opacity, blur, text, grade, then each scene over the last by its mix). `internal/live/assets` decodes and fits every image before the music starts. `internal/live/text` finds nltl-values' sans font and renders the words with their glow into an image.

## Controls and status (M4)

`internal/live/control` names the actions and maps keys to them (characters as typed, so the keyboard layout decides, plus the arrows), the same in the terminal and the window; Q has to be pressed twice (`Quitter`). The clock's actions are methods on `clock.Clock` (`Double`, `Half`, `Tap`, `BeatOne`, `HalfBeat`); they change the grid it follows or how bars are counted, never the beat position, and the tracker ends them when it no longer needs them (see docs/live.md, "The clock"). Bars counted afresh bump `State.Epoch`, which the director never counts as a phrase. The director's actions (`Next`, `Previous`, `ToggleHold`, `ToggleBlackout`, `Intensity`, `ShowText`) take effect at its next `At`; intensity eases to its setting and reaches the scenes through `scene.Player.SetIntensity`, blackout through `compose.Draw.Blackout`.

`internal/live/show` is `play` without the window and speakers: audio in, actions, a frame, a log line when something changes, and a `status.Snapshot`. `internal/live/status` is the Bubble Tea status (a pure `View` of a snapshot, and the `Model` that refreshes it, prints the log and sends the terminal's keys); `play_darwin.go` runs it beside Ebitengine, and drawing never waits for the terminal.

## Live input (M5a)

`internal/live/audioin` works without cgo ([ADR 0005](../adr/0005-live-input-without-cgo.md)). `coreaudio_darwin.go` is the only file calling the system (CoreAudio's property API and an input AudioQueue, through purego); it is the `Backend` (`Devices`, `Open`). Everything else is plain Go: `Resampler` (interface rate and channels → mono at `beat.SampleRate`), `Input` (`Find` picks a device by name; a watchdog `tick` notices 1 s without audio, fills silence from the last audio so time keeps up, and reopens the device by UID every 2 s), and `Pacer` (the frames' time, smooth but following the audio's clock). In `cmd/nltl-live`, `play_darwin.go` takes its music from a `source`: a `recording` (speakers plus a second decoding for the tracker) or `live`. `devices_darwin.go` fills in `listInputs` and `listDisplays`.

## Gig-readiness (M5b)

Live, `play` is a supervisor (`supervisor_darwin.go`, with the policy in `internal/live/supervise`) running `play ... --child`, and `--resume` after a crash. The player saves `internal/live/state` whenever the scene or a control changes, and resumes from it through `show.Resume` (→ `director.Resume`) and `audioin.Resume` (an input that isn't there starts lost). `internal/live/runlog` is the log on disk (`~/Library/Logs/nltl-live`): the terminal's lines, the child's stderr via the supervisor, crashes with the status (`guarded` in `play_darwin.go` wraps `Update`/`Draw`), and `Frames`, the per-minute frame timing and memory for the soak. Preloading: `assets.Each` hands over scenes from the starting one, `screen.Game` uploads two images a frame and reports `Loaded(scene)`, and `director.Ready` keeps the director off scenes not loaded yet.
