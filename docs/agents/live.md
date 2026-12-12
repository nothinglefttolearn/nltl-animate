# nltl-live architecture

A map of the packages and the rules between them. Design, plan and status are in [docs/live.md](../live.md). The user-facing docs are the guide's live section ([docs/guide.md](../guide.md)).

## Rules when changing it

- `compose.Render` (CPU) is the reference for `screen.Game` (GPU shaders). Both draw the same `compose.Draw` in the same order. Change both together.
- When changing a shader, keep `look.ApplyYUV` and its calibration against ffmpeg in step.
- Anything that changes how nltl-live draws (compose, look, scene) also changes the videos `nltl-animate set` renders.
- The clock's beat position never jumps. Controls change the grid it follows or how bars are counted, never the position ([ADR 0004](../adr/0004-one-clock-locked-and-free.md)).
- Everything runs on one timeline, seconds since the audio started, so tests and `nltl-live track` are deterministic.
- Only `audioin/coreaudio_darwin.go` calls the system ([ADR 0005](../adr/0005-live-input-without-cgo.md)). Everything else is plain Go, tested on Linux. See [build-and-test.md](build-and-test.md#what-only-a-mac-can-check).
- The supervisor relies on exit codes: 1 is a mistake in what the player was given (not restarted on the first run), 3 an error once playing, 2 a panic.
- Drawing never waits for the terminal.
- `edit` never re-marshals Go structs over a Set or config file: it changes the node tree, so a new key in the Set format needs adding to `setedit` (its field, order and default) as well as to `set`.
- A patchwork patch is drawn from its rectangle of the image's sheet (`layout.PatchworkSheet`), on the GPU as a sub-image so it never samples a neighboring patch, and cut off at the patch's edges in whole pixels so patches meet with no gap or overlap. `compose` and `screen` round them the same way.

## Packages

| Package | Does |
| --- | --- |
| `beat` | Follows the tempo as audio arrives (streaming `internal/tempo`), folding half and double time into the Set's range. |
| `clock` | Turns the tracker's snapshots into one smooth beat position: locked, coasting through short breaks, or free. Also holds the clock's controls. |
| `follow` | The loop `track` and `play` share: feed it audio, ask for time t. |
| `scene` | Turns a clock state into what one scene draws: each motion cycle advanced by beats, blended toward the free motion when the beat is lost. |
| `look` | The grade as shader numbers, plus the same arithmetic on the CPU. |
| `screen` | Kage shaders (every platform) and the Ebitengine game (macOS only). |
| `set` | Loads a Set file and reports every error at once. Takes every layout. `play` handles single, layers and patchwork (`set.Live`); `check` and `play` refuse grid and train for now. |
| `director` | Decides what's on screen: scenes by bars, changes on phrase boundaries, crossfades, hold, blackout, intensity, text. Waits for a scene's images to load. |
| `compose` | Turns the director's state into a `Draw` and renders it on the CPU. |
| `assets` | Decodes and fits images before the music starts, the starting scene first. |
| `text` | Renders the Set's words with their glow. |
| `control` | Names the actions and maps keys to them, the same in the terminal and the window. |
| `show` | `play` without the window and speakers: audio in, actions, frames, log lines, status. |
| `status` | The Bubble Tea status view. |
| `audioin` | Live input without cgo: CoreAudio binding, resampling, a watchdog that reconnects the device, frame pacing. |
| `supervise`, `state` | Restart policy and the saved state that `play --resume` continues from after a crash. |
| `runlog` | The log on disk (`~/Library/Logs/nltl-live`), including crashes and per-minute frame timing. |
| `render` | Renders a Set to video frame by frame, for `nltl-animate set`. |
| `setedit` | What `edit` changes: the Set file and its config as YAML node trees (comments and key order kept, only non-defaults written, unchanged lines restored byte for byte), checked through `set.Parse` before saving, plus image folders as globs and scene previews through `render`. |

In `cmd/nltl-live`, `edit.go` is the editor's flow, talking to a `prompter` (the huh forms in `edit_form.go`; tests script their own), and `play_darwin.go` takes its music from either a recording (`--audio`) or a live input, and `supervisor_darwin.go` runs the player as a child process.
