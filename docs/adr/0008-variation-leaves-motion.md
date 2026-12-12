# Variation: per-appearance treatment leaves motion

Scenes should get by with fewer source files, so each image has to come out looking different each time it appears. We made that its own named choice, a **variation**, picked per scene next to the grade and the motion, built-in or custom. Shade, flip and reframe move out of motion into it, and three new dials join them: **tilt** (a small turn either way, enlarged so no corner shows), **mono** (a chance of black and white) and **fold** (a chance that half of what is seen is mirrored onto the other half). Motion goes back to breath, shake and pulse. The rule is now: whatever moves while on screen is motion, whatever is fixed for one appearance is variation, and whatever is fixed for the whole clip is grade. This replaces the placement argued in ADR 0002 and ADR 0006. Those ADRs kept per-appearance dials in motion because they change on the beat. It is the switch that falls on the beat; the treatment itself is fixed.

The default variation is `plain` (every dial at 0). The built-ins are `plain`, `shifting`, `scattered`, `askew`, `mirrored`, `faded` and `plenty`. `shifting` and `scattered` used to be motions. Without their per-appearance dials they were the same as `steady`, so they are now only variations.

## Considered Options

- **More dials inside motion.** No new word, and it follows ADRs 0002 and 0006. Rejected: motion would keep mixing two things, movement on screen and how each image is changed, and a scene could not pair a calm motion with a strong variation by name.
- **Named effects inside a motion, one drawn per appearance.** Hand-made combinations instead of independent dials. Rejected along with keeping these dials in motion.
- **Keep shade in motion, next to the pulse.** Shade is as fixed per appearance as flip and reframe, so the split would be arbitrary.
- **Visible corners on a tilt** (a print dropped on a table). Breaks the frame being filled, leaves gaps in grids and patchworks, and puts the vignette and grain on the background.
- **Quarter turns, contrast, invert, tint, stretch and blur.** Quarter turns stay rejected for nltl-live's wide screens (ADR 0006). Tint was tried and dropped in ADR 0002. The rest were too close to the grade, too harsh, or looked like mistakes.
- **Plain random rolls (as before), or a rule that an image never looks like its previous appearance.** We chose dealing: chances come out in exact proportions, spread evenly, and shade, tilt and reframe spread across their range. Look-alike runs become rare without a rule tying the dials together.
- **Translating old motions that still carry shade, flip or reframe, silently or with a warning.** There is a single user, so a clean break with an error that says where the dials went costs one edit and leaves no second way to do it.

## Consequences

- Configs and Sets with `shade`, `flip` or `reframe` in a motion, or naming the motions `shifting` or `scattered`, fail to load with a message saying how to move them to a variation.
- Dealing replaces rolling, though each dial keeps its own stream as in ADR 0006, so turning one up still never changes what the others do. Clips made before this change do not render the same, even with the same seed.
- A fold applies to what is seen, after reframe and tilt, around the middle of the frame, tile, patch or car. The half is picked at random from four.
- Tilt enlarges the image to cover the corners (about 1.37x at 15° on a square), on top of any reframe, so strong tilts are softer. Its range is capped near 20° for that reason.
- nltl-live's intensity scales motion and variation together. Shade, reframe and tilt scale with it; flips, monos and folds stay until it reaches 0, where every appearance is plain.
- As before, a single image or grid with any variation becomes a frame stream instead of a looped still.
