# Flip and reframe: two more per-appearance motion dials

> Superseded in part by [ADR 0008](0008-variation-leaves-motion.md): these dials now belong to a variation, not a motion, and are dealt rather than rolled (each dial still on its own stream).

Flip and reframe make each appearance of an image different, so a handful of images, notebook pages say, gives far more variety on screen. **Flip** is the chance that an appearance is mirrored, upside down, or both. **Reframe** shows a random part of the image, up to `1 + reframe/100` times closer, filling the picture. Both are motion dials next to shade, for the reasons in ADR 0002: they change exactly when the layout shows a new image, which is on the beat, and they are per image, not over the whole frame. Each layout applies them where it applies the shade, from one `motion.Variety` that gives each appearance its shade, flip and view together.

## Considered Options

- **Quarter turns as well (all 8 symmetries of a square).** nltl-animate's frame and grid tiles are square, so a quarter turn would fill them exactly. Rejected: nltl-live fills a screen that is usually wider than it is tall, and an image turned on its side would no longer fill it. Each scene would then look different in the two tools, which are meant to match. Mirroring and the half turn keep any shape.
- **Reframe as a slow move (a Ken Burns pan) instead of a fixed view.** More movement, but that's the breath and shake's job, and it would need margin math so edges never show. A fixed view per appearance is a cut, like the switch it rides on.
- **One random stream for all three.** Simpler, but turning up the flip would change every shade a clip had picked before. Each dial draws from its own stream, so a motion's shades are the same with or without a flip or reframe, and old clips render as they did.
- **Rendered variants on disk (made by the image-generation tool).** More files, a fixed set, and no knowledge of the seed or the loop.

## Consequences

- A single image or grid with a flip or reframe becomes a frame stream, like a shaded one (`renderOptions.Varied`).
- A reframe resamples images that were fitted to the frame (or tile) first, so the closest views are softer. The range stops at 200 (3x) for that reason.
- In nltl-live a reframe is just a larger quad: the motion's quad always covers the output, so the rest of the image is off-screen. A flip is a mirrored quad, in `compose.drawQuad` and `screen.Game.placed` alike. The train cuts each car's view at its own edges instead (`drawAppearance` clips to the car's rectangle).
- The intensity scales the reframe (and the shade) of every appearance; a flip stays until the intensity reaches 0.
- Like the shades, flips and reframes follow `--seed` and repeat at a `--no-audio` loop point.
