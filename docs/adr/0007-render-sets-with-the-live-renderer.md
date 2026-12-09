# Render Sets with nltl-live's CPU renderer

`nltl-animate set` renders a Set, nltl-live's list of scenes, to a video file. Each frame is what nltl-live would show at that moment: the director decides which scenes are on screen and how they mix, the scene players place the images, and `compose.Render` draws the frame. ffmpeg only encodes the frames it is given, with a `null` filter. The clock is either fixed (`--bpm`) or follows the recording through the same tracker and clock as `nltl-live play --audio`.

## Considered Options

- **Each scene as an nltl-animate clip, cut together.** Each scene would render with its own filtergraph, at its exact ffmpeg look, and the clips would be crossfaded in ffmpeg. Rejected. A scene's tempo isn't fixed when the beat is followed. The breath carries on across a scene change. The text comes round over the whole Set, and a crossfade mixes two scenes that are both still moving. Rebuilding the director in filtergraphs would be a second implementation of everything in `internal/live/director`, and it would drift from the live tool.
- **Recording nltl-live's window.** Rejected: it needs a Mac with a screen and runs in real time, and its timing depends on how the frames happened to land.
- **A `render` command in nltl-live.** Rejected: nltl-live is the tool that plays to a projector, and recording its output is one of its non-goals. nltl-animate is the tool that makes files.

## Consequences

- A Set video looks like nltl-live, not like nltl-animate's own clips. The two match closely, because `look` is calibrated against ffmpeg's filters, but they aren't byte for byte the same: nltl-animate's grid moves its tiles with zoompan, for example, and the Set draws them with the shared bilinear drawer.
- Grid and train had to exist in the scene and CPU drawing before nltl-live could play them. The Set takes them, nltl-live refuses them (`check`, `play`) and `still` draws them, until the GPU side is built.
- Every frame is drawn on the CPU, so a render is slower than the other layouts: about twice real time at 1080p on 10 cores, half of it the encoding. Frames are drawn in parallel batches, and `look.Blur` and `look.Grade` work row by row with Apply's exact arithmetic, to keep memory down.
- The video is 1920×1080 by default, not square, because a Set's `fit` and text are chosen for a 16:9 screen.
- A change to how nltl-live draws changes these videos too. That's the point: the file shows what the gig would.
