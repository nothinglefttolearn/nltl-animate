# nltl-live: design and plan

Status: **built through M5b**, in the milestones under [Plan](#plan): a Set plays live from an audio input on a chosen display, restarting itself after a crash, or rehearses against a recording, with every live control. What's left of M5b is trying it: the 2-hour soak and a home gig. How to use it is in [the guide](guide.md#live-visuals-nltl-live). This is the plan for a second tool in this repo, `nltl-live`. It plays the same layouts, grades and motions as nltl-animate in real time, following the music coming out of a DJ mixer, so a DJ set can have visuals while the music stays improvised.

Decisions with lasting consequences are in [ADR 0003](adr/0003-live-renders-on-the-gpu.md) (a GPU renderer instead of ffmpeg), [ADR 0004](adr/0004-one-clock-locked-and-free.md) (one clock with locked and free time) and [ADR 0005](adr/0005-live-input-without-cgo.md) (live input through purego, without cgo). New terms are in [CONTEXT.md](../CONTEXT.md) under _Live_.

- [Goals and non-goals](#goals-and-non-goals)
- [The setup at a gig](#the-setup-at-a-gig)
- [Concepts](#concepts)
- [The Set file](#the-set-file)
- [Commands](#commands)
- [Architecture](#architecture)
- [The beat tracker](#the-beat-tracker)
- [The clock](#the-clock)
- [Rendering](#rendering)
- [Scenes over time](#scenes-over-time)
- [Controls and status](#controls-and-status)
- [Reliability](#reliability)
- [Testing](#testing)
- [Plan](#plan)
- [Risks and open questions](#risks-and-open-questions)

## Goals and non-goals

Goals:

- **Looks the same as nltl-animate.** A grade, motion or variation means the same thing, with the same dials and numbers, in both tools. Custom grades, motions and variations from `nltl.yaml` work in both, so a look tuned offline plays live unchanged.
- **Runs itself.** The DJ's hands are on the decks. Once started, it follows the music and works through a prepared Set with no input. Every control is optional.
- **Breathes with the tempo.** Slow, tempo-locked breath, shake and pulse matter more than hitting each kick. When there is no beat, it keeps moving, just not in time.
- **Never stops showing something.** No black screen, frozen frame or macOS desktop on the projector, whatever happens to the audio, the tracker or the process.

Non-goals (for v1; some are later phases):

- Getting the tempo from the DJ gear (Ableton Link, MIDI clock, Pro DJ Link). Audio only.
- Visuals driven by energy (`react`) or by musical events (a scene changing when a drop lands).
- Playing the train and grid layouts (grid in v1.1, train in v2). A Set already takes them, and `still` draws them, but `check` and `play` refuse a Set that has one.
- Output to other video software (Syphon, NDI), recording the output, and more than one output. (`nltl-animate set` renders a Set to a video instead, drawing it the way `still` does: see [ADR 0007](adr/0007-render-sets-with-the-live-renderer.md).)
- Editing scenes during a gig. Sets are prepared ahead of time; hot reload only works when rehearsing.

## The setup at a gig

```
 DJ laptop / decks ──► mixer ──► PA
                         │ booth or record out (line)
                         ▼
             audio interface (USB)
                         │
                         ▼
     visuals Mac (Apple Silicon) ──HDMI──► projector (16:9, fullscreen)
       laptop screen: terminal status
       laptop keyboard (later a small USB MIDI controller): controls
```

The visuals Mac is a separate machine and shares nothing with the DJ laptop except the audio coming out of the mixer.

## Concepts

The existing terms (**layout**, **grade**, **motion** and their parts) keep their meaning. nltl-live adds:

- **Set**: what is prepared for a gig. It's one YAML file: an ordered list of scenes plus settings for the whole Set (tempo range, crossfade length, phrase length).
- **Scene**: one entry in a Set. It has a layout, its images, a grade, a motion, the layout's own settings, and how long it plays, in bars. A Scene is exactly what one nltl-animate command describes, plus a length.
- **Clock**: the one source of time for everything that moves. It counts in beats and is either **locked** (following the tracked tempo) or **free** (no confident beat; it drifts at a loose tempo of its own).
- **Text**: the Set's words, often the DJ name. They're shown now and then over the whole Set, as part of the picture. Each scene can turn them off.
- **Hold**, **blackout** and **intensity** are live controls (see [Controls](#controls-and-status)).

## The Set file

A sketch. The exact keys get settled while building it.

```yaml
# gig-2027-01.yaml
config: nltl.yaml          # custom grades, motions and variations: the same file nltl-animate reads
bpm_range: [125, 145]      # tracked tempos are folded into this range
phrase_bars: 16            # scenes change on phrase boundaries
crossfade_beats: 8         # default crossfade between scenes
free_bpm: 100              # the loose tempo free time drifts around
wander: 25                 # how far it drifts, ±%
offset_ms: 40              # show beats this much earlier, for audio and projector latency
background: "#000000"      # behind contained images and transparent layers
end: loop                  # after the last scene: loop | shuffle | hold
text:                      # leave out for no text
  words: NOTHING LEFT TO LEARN
  every_bars: 64           # shown every 64 bars (default)...
  bars: 4                  # ...for 4 bars (default)
  color: art.primary       # an nltl-values color token (default art.primary)

scenes:
  - name: opening
    layout: single
    images: [images/cover.jpg]
    grade: muted
    motion: gentle
    text: false               # no text over this scene (default: true)
    bars: 64

  - name: notebook
    layout: single
    images: [images/notebook/*.jpg]   # globs allowed, as on the command line
    hold_beats: 8                      # switch images every 8 beats
    grade: mono
    motion: steady
    variation: shifting                # how each image shown differs (default: plain)
    seed: 7
    bars: 32

  - name: cutouts
    layout: layers
    images: [cutouts/a.png, cutouts/b.png, cutouts/c.png]
    spread: 1
    grade: dream
    motion: slow-breath       # a custom motion from nltl.yaml
    free_motion: drift        # used in free time (default: the scene's motion with no pulse)
    fit: contain              # contain | cover (default)
    text_color: art.canvas    # this scene's text color, where art.primary doesn't read well
    crossfade_beats: 16
    bars: 64
```

Notes:

- Paths are relative to the Set file.
- Everything a Scene names (grades, motions, variations, layouts) resolves the way nltl-animate's flags do: custom ones from `config` first, then the built-ins.
- `fit` matters because the output is 16:9 while artwork is often square. `cover` crops the image to fill the frame. `contain` shows all of it, on `background`. The breath's crop-in still keeps the image's own edges out of view.
- Colors (`background`, the text's `color`, `text_color`) are nltl-values token names, resolved with its Go package (pinned in `go.mod`), following that repo's "no local copies" rule. A hex color like `#000000` is accepted too, for a color nltl-values doesn't have.
- Defaults as built:
  - `bpm_range` [125, 145], `phrase_bars` 16, `crossfade_beats` 8, `free_bpm` 100, `wander` 25, `offset_ms` 0, `background` black, `end` loop;
  - text: `every_bars` 64, `bars` 4, `color` art.primary;
  - per scene: `layout` single, `hold_beats` 4 (live: a switch every bar, where nltl-animate switches every beat), `spread` 1, `grade` muted, `motion` steady, `variation` plain, `seed` the scene's number, `fit` cover, `text` true. `bars` is required.
- **Grid, patchwork and train** take nltl-animate's settings, under its flags' names, and only on their own layout:
  - grid: `n` (tiles per side, 1–12, default 3) and `tiles` (`same`, the default, or `mixed`; one image is always the same). `hold_beats` and `fit` work as in single. Tiles take the output's shape, so in 16:9 they are 16:9 too, each image cropped (or contained) to fill its tile. Each tile moves with the motion at its own size and is cut off at its edges, as nltl-animate moves its tiles.
  - patchwork: `n` (how many patches, 2–32, default 7), `uneven` (0–100, default 50) and `patches` (`same`, the default, or `mixed`; one image is always the same). `hold_beats` works as in single. The scene's `seed` picks the cuts, which are made for the output's shape. Each patch shows its image cover-cropped to fill it, so `fit` is refused. Each patch moves with the motion at its own size, all in sync, and is cut off at its edges, as nltl-animate moves its patches. Unlike grid and train, nltl-live plays it.
  - train: `copies`, `spacing`, `beats` (one car passes every so many beats), `offset`, `fov`, `vanish` and `fog`, with nltl-animate's defaults. The cars keep their images' shapes, so `fit` is refused; the fog fades into `background`. The motion moves the whole train, as nltl-animate moves its frame.
  - nltl-live can't play them yet: `check` and `play` list every grid and train scene and stop. `still` draws them on the CPU, and `nltl-animate set` renders a whole Set with them.
- Unknown keys and out-of-range values are rejected when loading, as in `nltl.yaml`. Every problem is reported at once, each naming its scene.

## Commands

```
nltl-live check  <set.yaml>                       # validate a Set: files, names, dials, images, font. No window.
nltl-live play   <set.yaml> [--input NAME] [--display N]   # a gig: fullscreen, live audio, restarting after a crash
nltl-live play   --audio mix.wav <set.yaml>       # rehearsal: windowed, plays the file, live controls (built in M3–M4)
nltl-live still  <set.yaml> --scene NAME --beat N # one moment of a scene as a PNG, on the CPU, anywhere
nltl-live track  <audio>                          # the tracker's view of a recording, for tuning
nltl-live devices                                 # list audio inputs and displays
```

`still` renders with `internal/live/compose`, the CPU version of the GPU's drawing (see [Rendering](#rendering)), so a Set's looks can be checked without audio, a screen or a Mac. Hot reload while rehearsing is not built yet.

`check` runs at the start of `play` too, before anything opens. Live, `play` is the supervisor, and runs the player as `play ... --child` (hidden flags; `--child` by hand plays without restarting). After a crash it adds `--resume`, which starts at the scene saved in the state file (see [Reliability](#reliability)).

## Architecture

One module and one repo. `cmd/nltl-live` is a second binary beside `cmd/nltl-animate`.

```
cmd/nltl-live/            CLI (Cobra): check, play, still, track, devices; the supervisor
internal/live/
  set/                    Set file: load, resolve names (through internal/config), validate
  beat/                   streaming beat tracker: PCM in, tempo + grid phase + confidence out
  clock/                  the beat clock: locked / coasting / free
  follow/                 audio up to a moment → tracker → clock (track and play share it)
  scene/                  one scene at a moment: oscillators, layouts, images' quads, the look
  director/               moves through the Set: timing, phrases, crossfades, the text's turns
  compose/                a frame's scenes (Draw), the players behind them, and the CPU renderer
  assets/                 a Set's images decoded and fitted, the text rendered, before the music
  look/                   the grade as shader numbers, and the same arithmetic on the CPU
  text/                   finding the sans font, drawing the words with their glow
  control/                actions; keyboard and (later) MIDI mappings
  show/                   a Set as it plays: audio in, actions, frames out, the log and status
  status/                 Bubble Tea terminal status
  screen/      (darwin)   Ebitengine game: window, shaders, drawing scene output
  audioin/                live input: resampling, the lost-device watchdog, pacing;
               (darwin)   CoreAudio through purego (ADR 0005)
  state/                  the resume file
  supervise/              when the supervisor restarts the player, and when it gives up
  runlog/                 the log on disk: lines, crashes with the show's state, frame times
```

Shared with nltl-animate (already there):

- `internal/grade`, `internal/motion`: the dial structs, built-ins, `Get`, `Names`, `Validate`, `Summary`.
- `internal/config`: custom grades, motions and variations with `extends`.
- `internal/frames`: decoding and cover-cropping images.
- `internal/tempo`: the onset envelope and beat-grid scoring, after the refactor below.

### Refactors in the shared packages (step M0)

nltl-animate's behavior and output must not change. Its tests show that.

1. **Motion as a function of oscillator phase, not frames.** Today `PoseAt(frame, w, h, bpm, phase)` and `PulseExpr(bpm)` assume a fixed tempo and 30 fps. Add `motion.Turns` (how far each of the breath, shake X, shake Y and pulse cycles has gone round), `Periods` (each cycle's length in beats), `TurnsAt(beat, phase)`, `PoseFromTurns(turns, w, h)` and `PulseFromTurn(turn)`, and rebuild `PoseAt` on them. The live clock runs its own oscillators (see [The clock](#the-clock)) and calls the same functions, so the shapes, strengths and the `baseZoom` crop-in can't drift apart between the tools.
2. **A streaming onset envelope, in two steps.** The envelope itself can't stream sample by sample: its detrending looks 0.2 s ahead and scales by the mean of the stretch. So the expensive part streams. `OnsetDetector.Write` takes samples in blocks of any size and returns per-band spectral flux (`BandFlux`). `Envelope` then evens out a stretch of it. `tempo.Detect` passes the whole track, and the live tracker passes a recent window. `ClearBeat`, `PhaseScore`, `BestPhaseScore` and `EnvelopeRate` are exported for `internal/live/beat`.

The ffmpeg translation (`MoveFilter`, `PulseExpr`, `Grade.Filter`) stays where it is. It's only strings, and nothing in `internal/live` calls it. The rule "each package translates its dials into ffmpeg values; nothing outside them knows the ffmpeg units" gets a twin: only `internal/live/screen` knows shader units.

### Threads

- **Main thread:** Ebitengine (`ebiten.RunGame` has to run there). `Update` runs at 60 ticks/s and asks the director and clock for this moment. `Draw` renders.
- **Audio callback (CoreAudio's AudioQueue, through purego):** copies a buffer's samples and resamples them into the input's queue, under a short mutex, and returns.
- **Loading:** a goroutine decodes and fits the Set's images, a pool of workers wide, scene by scene from the one the show starts on. `Update` puts two images a frame on the GPU as scenes arrive. The show starts once its first scene is there, and the director only moves to scenes that are.
- **Tracker goroutine:** drains the ring and updates the onset envelope. Every 0.5 s it re-estimates the tempo and phase, then publishes a snapshot (atomic pointer).
- **Status goroutine:** Bubble Tea, redrawn ~10 times a second from snapshots.

Actions from the keyboard (terminal or window), and later MIDI, go into one channel drained in `Update`, where `internal/live/show` applies them to the clock and the director. The log lines it writes go to the status goroutine through a queue, so drawing never waits for the terminal.

### No cgo, and CI

- Nothing needs cgo. Ebitengine calls Metal and CoreAudio through purego, and so does the live input ([ADR 0005](adr/0005-live-input-without-cgo.md)). Only the files that touch the system are `//go:build darwin`: the Ebitengine game in `internal/live/screen`, the CoreAudio binding in `internal/live/audioin`, and the files wiring them into `cmd/nltl-live`. Everything else is plain Go, with tests in the normal `mise run test` (the input's resampling, watchdog and pacing included, against a fake device).
- No macOS runner: they queue too long. `mise run lint:darwin` lints and type-checks the macOS-only files, and the cross-compile matrix builds `./cmd/nltl-live` too. Running it (window, audio, sync, the CoreAudio binding) is checked by hand on a Mac.

## The beat tracker

`internal/live/beat`: a streaming Go port of `internal/tempo`.

1. **Input.** Mono at `tempo.SampleRate` (11025 Hz). Live input captures the interface's first two channels at its own rate (44.1 or 48 kHz), averages them to mono, low-passes below 5 kHz (a 63-tap windowed sinc, so hats don't fold down into the kick's range) and resamples to it (`audioin.Resampler`). `nltl-live track` has ffmpeg do the same to a file (`ffmpeg.StreamMono`).
2. **Onset envelope.** The same spectral flux as today (512-sample FFT, 128-sample hop, ~86 Hz envelope), streamed by `tempo.OnsetDetector`. Keep the last ~12 s of band flux, and compute `tempo.Envelope` over it for each estimate.
3. **Tempo, every 0.5 s.** Autocorrelation over the window, as in `coarseTempo`, but only tempos inside `bpm_range` are candidates, in 0.1 BPM steps, with no prior around 120. That's what folds half and double time into the range: a 70 BPM track is reported at 140. The range must be less than an octave (top < 2 × bottom), so no tempo has two candidates in it. Then refine within ±0.5 BPM by grid fit (`fineTempo`'s method). The fit tolerates a little timing error, so neighboring tempos tie; take the **middle** of the tied run (the first one reads 0.2–0.3 BPM low).
4. **Confidence.** `tempo.BeatContrast` over the window: on-grid onsets against a random grid phase. Steady beats score 5–10, noise and drones about 1.2, and the threshold is 2 (`tempo.MinBeatContrast`). The **last 4 s on their own** must also have a clear beat. Without that, a breakdown would only count once most of the beats before it had left the 12 s window, ~8 s late.
5. **Phase.** Where the beat falls: the time of the latest beat (`BeatAt`). Three rules place it, learned from real tracks:
   - **Timing.** The grid offset that best fits the last ~8 s of the full envelope (`tempo.BestPhase`, the middle of the run of tied phases).
   - **The kick decides beat or off-beat.** Off-beat hats and bass can outweigh the kick in the full envelope. Without this, a kick on the beat with an off-beat bass and open hat locked onto the off-beat the whole time. If the grid half a beat later has clearly more onset strength in the kick band alone (`tempo.KickEnvelope`, 20–160 Hz), it's the beat.
   - **The grid carries on.** A syncopated kick fits the off-beat grid about as well as the beat, so the best fit flipped half a beat whenever the pattern changed (seen on a real track: the clock ran 8% slow for seconds, several times a track). In a DJ set the beat never jumps half a beat while it keeps going, because incoming tracks are beatmatched. So while confident, the grid never jumps half a beat; it is only nudged, within ±0.06 beat, and not at all if the best nearby fit is at the edge of that window, so it can't crawl toward something further away. Any other jump must win 4 s of estimates in a row, in case a track was dropped in out of step. After 2 s without confidence (a breakdown), the grid is placed afresh.

   A grid placed afresh on a fully syncopated kick can land half a beat off and then stays there. That's steady, invisible in a slow breath, and fixed by ear with the `half_beat` action (see [Controls](#controls-and-status)). Beats come out about 8 ms early, since an attack shows in the onsets slightly before the middle of the frame it's timed at. `offset_ms` absorbs it with the other latencies.
6. **Smoothing.** Adopt a new tempo only once estimates agree (median of the last 4 within ±1 BPM). Only estimates with a clear beat in the whole window *and* the last 4 s count, so a breakdown can't nudge the tempo with the beats still in its window. Real tempo changes during a mix are slow (pitch faders), so lag is fine, but jitter is not. A snapshot is `Confident` when its estimate counts and agrees with the adopted tempo.

Output: `Snapshot{At, BPM, BeatAt, Raw, Contrast, Confident, Level}`. `Level` (RMS of the last half second) is there from day one and shown in the status. Nothing uses it until `react` exists, which may add a kick-band level too. Feeding the tracker the same audio in blocks of any size gives exactly the same snapshots.

**The downbeat isn't known.** Audio alone gives beats, not which beat is bar 1. Bars are counted from the moment the clock locks, and the "beat 1 is now" action corrects them. Since phrase alignment only decides *when* a scene changes and the crossfades are long, being off by a bar or two is tolerable. Detecting phrases from energy changes is a later improvement.

## The clock

`internal/live/clock` turns tracker snapshots into a smooth position in beats. See [ADR 0004](adr/0004-one-clock-locked-and-free.md) for why it works this way.

State: `beat` (float, only ever increasing), `rate` (beats per second), and a mode.

```
                 confident ≥ 2 bars                 not confident
        FREE ───────────────────────► LOCKED ──────────────────────► COASTING
          ▲                              ▲                              │
          │                              └──── confident again ─────────┤
          └──────────────── not confident for 4 bars ───────────────────┘
```

- **Locked:** the rate aims for `BPM/60`, plus a correction that pulls the clock's phase toward the tracker's grid. A quarter of the error is made up per beat, with the correction capped at ±8%, so even half a beat off is caught within a few bars. The error is taken the short way round (±½ beat). Near half a beat that would flip between catching up and holding back, swinging the speed by 16% in a frame, so once a direction is chosen the clock keeps it until it's close. The error is measured at the start of each step, where the beat and the time agree (measuring the grid at the new time against the old beat settles one frame ahead). `offset_ms` shifts the target grid earlier to make up for the audio interface's and the projector's latency.
- **Coasting:** keeps the last rate and makes no phase corrections. A 1–2 bar break doesn't change the feel.
- **Free:** the target rate is `free_bpm/60 × (1 + wander × n(t))`, where `n` is smooth noise in [-1, 1] changing over ~10–20 s. Breaths stretch and quicken.
- **Handovers glide.** On any mode change only the target rate moves. The actual rate follows with a 1 s time constant (about 95% of the way in 3 s), so **the beat position never jumps**. Free → locked also eases the phase onto the grid, as in locked. The only sudden speed change is the phase correction switching on or off, at most 8%.
- **Free weight** `f` ∈ [0, 1] fades between 0 (locked) and 1 (free) over ~2 s. Scenes use it to blend from `motion` to `free_motion` and to fade the pulse out.
- **At start:** free, until the tracker has been confident for 2 bars. There is no starting tempo to guess.
- **Getting in time before locking.** During those 2 bars, free time already moves toward the tracker's tempo and grid (with the same capped correction as locked), so the clock is in time when it locks. Without this, a real track locked 207 ms off at the free tempo and took 6 bars to catch up, running 7% fast. If the beat was a false alarm, free time drifts back, which looks like any other drift.

**Oscillators.** Breath, shake and pulse each integrate their own turn: `turn += Δbeat / period_beats`. Changing a period (a scene change, a blend to `free_motion`, intensity) then only changes how fast the turn advances, never where it is, so nothing jumps. Without this, `sin(2π·beat/breath_beats)` would lurch whenever `breath_beats` changed. The turns go into `motion.PoseFromTurns` and `motion.PulseFromTurn`, as in nltl-animate. Each layer in layers adds its `LayerPhase` to the turns.

Manual actions act on the clock too. None of them moves the beat position: they change the grid the clock follows, which it eases onto as it does any phase error, or how bars are counted.

- **×2 and ÷2** double or halve the tracked tempo (in free time, the free tempo) until the tracker's tempo moves more than 3% from where it was when pressed, which means a new track. Each undoes the other, and the factor stays within ÷2 to ×2. Halved, the clock keeps to every other one of the tracker's beats, counting them as they go by, since the tracker's latest beat alternates between the half tempo's beats and off-beats.
- **Tap** sets the tempo and the beat from 4 or more taps (a straight line through the last 8 of a run; a pause over 2 s starts a new run). It locks the clock straight away, because tapping is deliberate. The taps stand in for the tracker until it is confident of a tempo within 3% of the tapped one (it is more precise, so it takes over, keeping the beat where the taps put it if its grid is on their off-beat) or of a tempo 3% away from where it was when tapped (a new track). So tapping fixes a tracker that's sure of the wrong tempo, and fills in where there's no beat to track.
- **"Beat 1 is now"** counts bars afresh from the nearest beat. In free time there are no beats to snap to, so bars count from that exact moment, and when the clock next locks it keeps that count, snapped to the nearest beat, instead of counting from the lock. Counting bars afresh is never a phrase boundary, so it can't change the scene or bring the text by itself.
- **Half beat** moves the grid half a beat, or back. It lasts until the tracker places its grid afresh (its beat moves more than 0.2 beat between estimates), which may put it right by itself.

## Rendering

`internal/live/screen`: Ebitengine, Kage shaders, on Metal.

- **Output size:** the display's native resolution (normally 1920×1080 at 60 Hz), fullscreen on the chosen display (`ebiten.SetMonitor`). Rehearsal is windowed at 1280×720.
- **Pipeline per frame:**
  1. **Layout pass:** draw each visible image as a textured quad into an offscreen buffer the size of the output. Each quad's transform comes from its pose (zoom, x, y, as in `Layers.RenderFrame`) and its appearance (a reframe makes it larger, a flip mirrors it, a tilt turns it about the picture's middle, and a fold draws it twice, each half clipped, the second mirrored), and is multiplied by its shade gain; a mono layer goes through a black-and-white color matrix. `fit` applies before the pose. A patchwork's patch draws only its part of the image (a sub-image of its sheet, so the GPU never samples a neighboring patch) into a sub-image of the buffer, which cuts it off at the patch's edges.
  2. **Grade pass:** the blur, in two passes (across, then down). Like nltl-animate's `gblur` with `steps=1`, it's a two-sided exponential kernel (weight ∝ ν^distance), not a Gaussian, with the same variance. Its sigma is defined at 1080 px and scaled by the output height, so a grade looks the same at every size. Grades with no softness skip it.
  3. **Text pass** (only while the text shows): draw the text into the same buffer, after the blur, so it stays sharp under soft grades like `dream`. It still goes through the next pass, so it gets the scene's contrast, saturation, pulse, vignette and grain, and reads as part of the picture.
  4. **Grade pass:** then one shader with the pulse brightness, contrast, saturation, vignette and grain. Grain gets a new seed every frame.
  5. **Crossfade:** during a scene change, both scenes render to their own buffers and a final pass mixes them. During blackout it fades to `background`.
  6. **Intensity** scales the motion strengths before poses are computed. It does not touch the grade.
- **Matching ffmpeg.** `internal/live/look` is the grade as numbers (`Params`) plus `ApplyYUV`, the same arithmetic on the CPU. The shaders (`internal/live/screen/*.kage`) port it line by line. It works in 8-bit BT.601 limited-range YUV, as ffmpeg's filters do, with these formulas from ffmpeg's source, confirmed by measuring:
  - `eq` centers contrast and saturation on 127 and rounds down, so a changed plane ends up half a level lower;
  - `vignette` scales luma by cos(angle·d)⁴, with d measured to the half diagonal, and pulls chroma toward 127;
  - `noise` adds uniform integers in [−g/2, g/2) to every plane.

  One quirk is deliberately not copied. ffmpeg's `eq` quantizes brightness to 1% steps, and its SIMD code is a few levels off in a value-dependent way (+0.12 gives +27 levels, +0.20 gives +50). In a clip the pulse moves every frame, so that's noise; the live tool uses the intended 255 levels per unit. Side effect of the centering on 127: `mono` has a faint green cast (G about 4 levels above R and B) in both tools.
- **Budget:** 16.7 ms per frame. Layers with a few full-frame quads, two blur passes and one grade pass are a small load for an M-series GPU. Twice that during a crossfade is still fine.
- **Text look:** centered, sized so its longest line spans about half the frame's width (but no more than a quarter of its height), in nltl-values `sans`. The words show exactly as written, and line breaks in `words` are kept. A soft dark glow sits behind the letters (a blurred copy at ~40% opacity) so it reads over light and busy images. There's no box or panel behind it. It follows the scene's breath, with half the shake, so it's alive but readable. The text and glow are drawn into a texture once, when the words, size or color change. Each frame then just draws one quad.
- **Font:** the `sans` token is a list of font names (Helvetica Neue first), not files. nltl-live takes the first name in the list found in `/System/Library/Fonts`, `/Library/Fonts` or `~/Library/Fonts`, and loads it with Ebitengine's `text/v2` (`.ttc` collections included). `check` fails if none is installed.
- **Images** are decoded and fitted to the output size at startup (`internal/frames`). Each is ~8 MB at 1080p, so a Set of 100 images is ~800 MB of RAM. Textures for the current and next scene are on the GPU, and others are uploaded during the scene before they're needed.

## Scenes over time

`internal/live/director` decides what is on screen.

- **Length:** a scene plays at least `bars` bars by the clock, then ends on the next phrase boundary (a multiple of `phrase_bars`, counted from the bar origin). In free time there are no phrases, so it ends after `bars` bars of the free clock.
- **Change:** the next scene crossfades in over the incoming scene's `crossfade_beats` (else the Set's). The crossfade starts at the boundary.
- **Image switching** in single and grid works as in nltl-animate (every `hold_beats` beats, shuffled by `seed`, with each appearance getting its own variation). It cuts in locked time and dissolves over about 1 beat in free time.
- **End of the list:** `loop`, `shuffle` (a new order each time round, never repeating the last scene first) or `hold` (stay on the last scene).
- **Text:** shows every `every_bars` bars, counted over the whole Set from the bar origin, so in locked time it lands on phrase boundaries. In free time it keeps the same rhythm on the free clock. It fades in and out over 1 beat within its `bars`. If it's due during a crossfade, it shows as soon as the crossfade ends (so at most the crossfade's beats late). That's needed because scene changes are phrase-aligned too: 32-bar scenes in 16-bar phrases change at bar 64, exactly when the text is due, every time, and skipping would mean never showing it. If the scene it would show on has `text: false`, or it's due during a blackout, it skips that turn, so it never turns up bars late. A scene change while it shows takes the text out with the outgoing scene. The `text` action shows it right away, even on a `text: false` scene, since pressing the key is a deliberate choice.
- **Hold** stops the countdown. The current scene loops until hold is released, and then ends at the next phrase boundary (in free time, at once if its bars are up).
- **Next and previous** start the crossfade at once, over the incoming scene's `crossfade_beats`, and the new scene plays its `bars` from there. Pressed during a crossfade, the new scene fades in over both, so nothing on screen jumps; up to 3 scenes show at once, and pressing faster than that drops the bottom one. Next from the last scene goes round to the first, whatever `end` says, and previous from the first goes to the last. In a Set of one scene they do nothing.
- **Blackout** fades the picture to `background` over 2 beats, and back. Toggled half way, it turns round from where it is. Scenes keep playing and changing under it.

## Controls and status

Controls are named actions, and keyboard and MIDI mappings both trigger the same ones.

| Action | Key | What it does |
|---|---|---|
| `next` / `previous` | → / ← | Start the crossfade to the next or previous scene now |
| `hold` | H | Toggle hold |
| `blackout` | B | Toggle a 2-beat fade to `background` and back |
| `tempo_double` / `tempo_half` | ] / [ | Fix a half or double tempo |
| `tap` | T | Tap tempo |
| `beat_one` | 1 | "Beat 1 is now" |
| `half_beat` | 2 | Move the beat grid half a beat, for a syncopated track where the tracker settled on the off-beat |
| `text` | N | Show the text now, for its usual `bars` |
| `intensity_up` / `intensity_down` | = (or +) / - | Intensity 0–150% in steps of 10 (100 = as designed). It eases to the new setting over a quarter of a beat |
| `quit` | Q twice within 2 s | Quit (after one press the status shows "press Q again"). Ctrl+C in the terminal quits at once; Escape does nothing |

The keys work whether the terminal or the visuals window has focus. They are matched as typed (letters in either case), so on any keyboard layout ] is wherever that layout has it. MIDI (v1.1) adds a `midi:` mapping in the Set or a separate file: note or CC → action, with a CC able to set intensity directly.

**The terminal status** (Bubble Tea, in the terminal that started `play`):

```
 nltl-live · gig-2027-01.yaml                                      21:47:03
 ──────────────────────────────────────────────────────────────────────────
 SCENE  3/9  cutouts          layers · dream · slow-breath
        next: notebook         in 13 bars (phrase at bar 64)        HOLD off
 CLOCK  LOCKED   132.0 BPM  confidence  6.1 ██████░░░░  bar 51.3
 AUDIO  mix.wav at 12:34       level ▅▆▆▆▆▆▅
 LOOK   intensity 100%         blackout off      text at bar 128
 ──────────────────────────────────────────────────────────────────────────
 ←/→ scene  H hold  B blackout  N text  -/= intensity  Q Q quit
 [/] tempo ÷2/×2  T tap  1 beat one  2 half beat
```

The clock line turns amber when coasting and shows "FREE · drifting around 100" in free time. It adds ×2 or ÷2, "tapped" and "½ beat" while those are in effect. HOLD and BLACKOUT turn amber when on. The level meter runs from −48 dB to full scale. Each mode change, scene start and action is also logged above the status, with the time into the audio. Live, the AUDIO line names the input. While the input is lost it turns red and says so, and so does the clock line. An energy meter waits for `react` (v2).

## Reliability

- **Before going live:** `check` runs first. Every image is decoded, every name resolves, and every dial is in range. Any error stops the launch before the window opens.
- **No beat or no audio:** the clock coasts and then goes free, and the visuals keep moving. An input that delivers nothing for 1 s counts as lost (unplugged, say). Silence fills in from its last audio, so the tracker hears the gap and the clock coasts and goes free rather than stopping, and the device is looked for (by its UID) every 2 s. When it's back, its audio follows on from the silence. The log says when it's lost and found, and the status shows it in red.
- **Time from the audio.** Live, the frames' time follows the audio arriving rather than the wall clock (`audioin.Pacer`): it runs smoothly at wall-clock speed, bent by up to 5% toward the audio. An interface's clock runs a little fast or slow against the Mac's, and over 2 hours that would be almost a beat between the picture and the tracker's grid.
- **Microphone permission.** macOS asks the first time whether the terminal may use the microphone (the audio interface counts). Refused, the input delivers silence, not an error, so after 5 s of digital silence the log says where to allow it.
- **Loading:** the first scene shows once its own images are ready, a second or so, and the others load while it plays, so a restart is quick. Moving to a scene not loaded yet waits: by itself the director tries again at the next phrase, and a key press to it is dropped with a line in the log. Each image's CPU copy is freed once it's on the GPU.
- **Sleep:** `play` runs `caffeinate -dis -w <pid>` alongside itself (the supervisor and the player each do), so the Mac and the display stay awake for as long as it runs.
- **Display:** live, `play` goes fullscreen on `--display` (numbered as `devices` lists them), by default the last one, which with a projector attached is the projector. The cursor is hidden.
- **Crashes:** `play` in gig mode is a small supervisor (`internal/live/supervise`). It starts the actual player as a child process, on the same terminal. When the player exits other than by quitting, it waits half a second and starts it again with `--resume`, putting the terminal back first (a crashed Bubble Tea leaves it raw). It doesn't restart:
  - a player that quit (Q twice, exit 0) or was stopped by a signal (the supervisor passes its own interrupt, terminate and hang-up on);
  - a first run that exits 1, a mistake in what it was given (a Set that doesn't check, an input that isn't there), which the player has already explained. Errors once the show has started exit 3, and are restarted;
  - after 5 crashes within a minute: something is broken for good. It says so, and where the log is.
- **Resume:** live, the player saves `state.json` in `~/Library/Application Support/nltl-live/` whenever the scene, hold, blackout or intensity changes, and every 10 s for the tempo. It is written whole or not at all, off the drawing thread. It holds the Set's path, the scene, the controls, the last tempo with a beat, and the input's UID and name. On `--resume`, if it's for the same Set, the player starts at that scene with the controls as they were: blackout already dark, no crossfade. Free time drifts around the last tempo until the beat is found again, and the input is opened by its UID. An input that isn't there is no error on resume: it starts lost and is looked for.
- **Between restarts** the projector shows the macOS desktop of that display: half a second, plus the player's start and its first scene's images. The gig checklist sets that display's wallpaper to black and turns off the Dock and menu bar on it.
- **Logs:** every run appends to `~/Library/Logs/nltl-live/nltl-live-<date>.log` (`internal/live/runlog`): the terminal's log lines, the supervisor's restarts, the player's stderr (so the trace of any panic, on any goroutine), and once a minute the frames' timing and the memory in use. A panic in `Update` or `Draw` is also logged with the status at the time (scene, clock, controls) before the program exits, so a crash at a gig can be reproduced at home.

The gig checklist is in [the guide](guide.md#gig-checklist).

## Testing

As in the rest of the repo: unit tests on the pure parts, fakes at the edges, and a small set of real-media tests.

- **Tracker fixtures:** a handful of recorded DJ mixes (in 125–145, with breakdowns, ambient intros, long blends and one tempo change), each with a hand-checked beat log: a list of beat times. Tests assert that the tracked BPM is within ±0.5, that the phase error stays under 40 ms while locked, how many seconds it takes to lock, and that it reports no confidence in breakdowns. The fixtures are large, so they live outside git (fetched by a mise task, like the integration test's ffmpeg), and a short synthetic click track covers the basics in `mise run test`.
- **Clock:** golden tests that feed a scripted sequence of snapshots (confident 130 → silence → confident 134 → ×2 action) and check that `beat` is continuous and only ever increases, that rate changes stay within the glide limits, and that the mode changes happen at the right bars.
- **Oscillators:** changing a period mid-cycle produces no jump in pose or pulse.
- **Director:** scene changes on phrase boundaries, hold, next and previous during a crossfade, loop and shuffle, resuming, and waiting for scenes still loading. Text timing: every `every_bars` over scene changes, skipped turns (`text: false`, crossfade, blackout), never late, and the `text` action.
- **Set:** loading, `extends` resolution through the shared config, color token names, and every error message.
- **Font:** finding the first installed font from a stack, using a temporary font directory with a fixture font, and the error when none is found.
- **Look calibration (`test:integration`, on Linux in CI):** a test image (gray ramp, hue sweep, color patches, black and white) goes through ffmpeg's filters exactly as `grade.Filter` writes them, and through `look.ApplyYUV`. They're compared in YUV, so color conversion, which the video player does in a real clip, stays out of it. Every built-in grade is within 0.3–0.5 levels on average, with no 8×8 block more than 1.2 levels off. The pulse is within 1 level, and the grain's spread within 5%. The Kage shaders port `ApplyYUV`. A test checks that the uniforms the Go side sets are exactly the ones they declare, and both were compiled to Metal with Ebitengine's own compiler while building M2. What's left is seeing them on a Mac.
- **Supervisor:** when it restarts, resumes, stops and gives up, with a scripted player (`supervise.Loop` takes the run as a function). Running it for real (a `kill -SEGV` of the player) is checked by hand on a Mac.
- **Soak:** a 2-hour run on the gig Mac, live or rehearsing, then read the log. Once a minute it has the frames' count, the worst frame and how many took over 33 ms, and the memory in use. At the end, a summary of the whole run. It passes with no slow frame after the first 10 s (warm-up) and memory that levels off rather than growing.
- **The shared refactors (M0):** every existing nltl-animate test passes unchanged, and the integration renders don't change.

## Plan

Each milestone ends with something runnable and is its own PR.

| # | Milestone | Done when |
|---|---|---|
| M0 | **Groundwork** in the shared packages: `Turns`/`PoseFromTurns`/`PulseFromTurn`, a streaming `OnsetDetector` with `Envelope` over a window, exported grid scoring. No behavior change. ([#10](https://github.com/nothinglefttolearn/nltl-animate/pull/10)) | nltl-animate tests and integration renders unchanged |
| M1 | **Tracker and clock, without a window:** `internal/live/beat`, `internal/live/clock`, `nltl-live track mix.wav` printing a timeline (time, mode, BPM, confidence, bar) | Fixture tests pass; the timeline of a real mix looks right |
| M2 | **First pixels:** Ebitengine window, single layout, grade shader, breath/shake/pulse from the clock, `--audio` file playback, one hard-coded scene (`nltl-live play --audio mix.wav cover.jpg` with `--grade`, `--motion`, `--free-motion` and `--config`, until M3's Sets), and macOS checks in CI without a Mac runner (lint as macOS, cross-compile), running it checked by hand on a Mac | The breath visibly follows a rehearsal mix; the look calibration test is close for the built-in grades |
| M3 | **Sets:** the Set file, `check`, director (bars, phrases, crossfades, end of list), single with switching, layers, shade, `free_motion`, `fit`, text, and `still` (CPU stills of any scene) | A rehearsal of a real Set runs end to end |
| M4 | **Controls and status:** actions, keyboard in both windows, Bubble Tea status, intensity, ×2/÷2, tap, beat one, half beat, hold, blackout, next/previous | Every action works in rehearsal |
| M5a | **Live:** live input without cgo (`--input`, ADR 0005), `devices`, fullscreen on a chosen display, reconnecting the input, the frames paced by the audio, caffeinate | A Set plays from the interface on the projector; unplugging and replugging the interface recovers |
| M5b | **Gig-ready:** supervisor and resume, logs, preloading (the first scene first, the rest while playing), the guide's live section | 2-hour soak passes; one home "gig" through a mixer and the projector |
| — | **Patchwork** in both tools: nltl-animate's `patchwork` subcommand, the Set, the scene, the CPU drawing and the GPU (each patch drawn from its part of the image's sheet and cut off at its edges) | A patchwork scene plays live, checked by hand on a Mac |
| v1.1 | Grid layout (same and mixed tiles) on the GPU: the Set, the scene and the CPU drawing are done (each layer's clip, which the GPU now draws for patchwork; grid's tile-size images still need it), MIDI mapping | |
| v2 | Train on the GPU (the Set, the scene and the CPU drawing are done, with the cars' sizes for distant ones), `react` (energy scaling the motion), Syphon output, phrase detection from energy | |

M1 is the riskiest part and needs no graphics, so it comes first: if audio-only tracking turns out to be unreliable in a real room, that's worth knowing before building anything else.

## Risks and open questions

- **Tracking in a real room.** Booth outputs vary in level and EQ, and long blends of two tracks at slightly different tempos confuse any tracker. Mitigations: the tempo range, the confidence threshold, coasting, and the manual actions. If it's still not good enough, getting the tempo from the DJ gear (Ableton Link, Pro DJ Link) is the planned next step. The clock already takes a tempo, a phase and a confidence from anywhere.
- **The downbeat.** Bars are counted from the lock, so phrase boundaries may be off by a few beats from the real phrases until corrected with `beat_one`.
- **Latency.** The interface, the analysis window and the projector each add delay. `offset_ms` covers it, but has to be measured once per setup (tap along in rehearsal against a known click).
- **Matching the look exactly.** Some ffmpeg filters (notably `noise` and `vignette`) may only be approximated. If the difference shows, the live version is the one to adjust.
- **Square artwork on a 16:9 screen.** `cover` crops a lot of a square image. It may be worth a Set-level default other than `cover`, once it's seen on a real screen.
- **Name and README.** The repo is now "nltl-animate and nltl-live" in all but name. The README has a short section, with the details in the guide.
