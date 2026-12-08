# nltl-live renders on the GPU, sharing dials rather than ffmpeg

Status: proposed (see [docs/live.md](../live.md)).

nltl-animate uses ffmpeg as its visual engine: grades are filter chains (`gblur`, `eq`, `vignette`, `noise`), and breath and shake are `zoompan` expressions in frame numbers at a tempo fixed for the whole render. A live tool has to change tempo, scene and intensity from one moment to the next. It must show every frame within 16.7 ms on a fullscreen display, and keep going through anything. An ffmpeg filtergraph is fixed once it starts, and it doesn't draw to a window.

So `nltl-live` draws with **Ebitengine and Kage shaders** (Metal on Apple Silicon), in Go, as a second binary in this repo. What the two tools share is the **dials**, not the rendering: the grade and motion structs, the built-ins, validation, the `nltl.yaml` config with `extends`, the motion's shapes and crop-in (`motion.PoseFromTurns`, `PulseFromTurn`, `Shader.Gain`), image decoding, and the tempo detector's building blocks. Each tool translates the same dials into its own units: ffmpeg filter strings in nltl-animate, shader uniforms in `internal/live/screen`.

## Considered Options

- **ffmpeg live**, one filtergraph per scene, piped to a player. Rejected: it can't change the tempo or blend scenes without restarting, the latency is high, and it has no window under our control.
- **A browser (WebGL/WebGPU, Web Audio).** Fastest to start. Rejected: none of the Go code carries over, and a browser tab is fragile at a gig (throttling, permission prompts, updates).
- **TouchDesigner or a similar visual-patching tool.** Built for this and proven on stage. Rejected: it's a different way of working from code-first, config-in-git and tested, the dials would be duplicated by hand, and the free license caps the resolution.
- **Rust (wgpu), C++ (openFrameworks).** Rejected: more performance than needed, and nothing in common with this code.
- **A separate `nltl-live` repo** that imports the shared packages from here. Rejected for now: every dial change would need two PRs and a tag. It can be split out later if the live tool grows its own life.

## Consequences

- The motion's time becomes "how far each cycle has turned" instead of a frame number at a fixed BPM. nltl-animate gets this through a refactor with no visible change.
- Two implementations of each grade dial can drift apart. A calibration test compares a still from each tool for every built-in grade. When they disagree, the live one is adjusted.
- The live tool needs cgo for audio capture (malgo). Only the darwin-tagged packages use it, so the rest of the repo stays `CGO_ENABLED=0` and cross-compiles as before, and a macOS CI job builds and tests `nltl-live`.
- Ebitengine has one window per process, so the operator's view is a terminal status display, not a second window.
