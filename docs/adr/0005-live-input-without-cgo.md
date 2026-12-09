# Live audio input through purego, not malgo

Status: accepted (M5a; see [docs/live.md](../live.md)).

nltl-live listens to the DJ mixer through an audio interface. The plan was [malgo](https://github.com/gen2brain/malgo) (Go bindings for miniaudio). It's well tested and handles devices and formats, but it is cgo. With cgo, `nltl-live` would have to be built on a Mac (`CGO_ENABLED=1`). This repo has no macOS runner (they queue too long), and cgo for darwin can't be cross-compiled from Linux, so CI could only check `nltl-live` with the input stubbed out. Everything else in the repo builds with `CGO_ENABLED=0`.

Ebitengine's own audio (oto) already talks to CoreAudio's AudioQueue without cgo, by loading the system frameworks at run time and calling them through [purego](https://github.com/ebitengine/purego). Capturing is the same API turned round (`AudioQueueNewInput`), and listing devices is CoreAudio's property API. So `internal/live/audioin` does that too: about 300 lines in `coreaudio_darwin.go`, behind a two-method `Backend` interface (`Devices`, `Open`).

Everything that isn't CoreAudio is plain Go and tested on Linux with a fake `Backend`:
- mixing to mono and resampling to the tracker's rate (`Resampler`);
- the watchdog that notices a lost device, fills the gap with silence and looks for it again (`Input`);
- pacing the frames by the audio's own clock (`Pacer`).

## Considered Options

- **malgo with cgo**, as planned. Rejected: it gives up cross-compiling, and with it CI's check of the macOS build, for a library whose features we mostly don't need (we capture one device, as float32, at its own rate).
- **Asking the AudioQueue for 11025 Hz mono directly**, letting CoreAudio resample. Rejected: how it downmixes and filters isn't ours to test. The device's own rate and channels are always accepted, and our resampler is tested.
- **ffmpeg's avfoundation input.** Rejected: one more process to supervise at a gig, its device naming is awkward, and the gig Mac then needs ffmpeg.

## Consequences

- `nltl-live` stays `CGO_ENABLED=0`. CI keeps linting and cross-compiling it for macOS from Linux.
- The CoreAudio binding is ours to maintain, and only a Mac can run it. A struct layout or constant wrong there fails at run time, not at compile time, so changes to it need a check on a Mac (`nltl-live devices`, then `play`).
- Live input needs no ffmpeg. Rehearsing with a recording still does.
- macOS asks whether the terminal may use the microphone the first time. If that's refused, the input delivers silence, not an error, so `audioin` logs a hint after 5 s of digital silence.
