# nltl-animate

Animates still images to music: a track and one or more images become a square video in which the images move, switch and travel in time with the beat.

## Language

### Arrangement

**Layout**:
How the images are arranged in the frame and how they get there: one image, a tiled grid, a patchwork of rectangles, a perspective track, or a stack of layers. Says nothing about how the result looks.
_Avoid_: Style, mode, scene

**Single**:
The layout showing one image filling the frame. The default layout.

**Grid**:
The layout tiling the frame N×N, every tile moving in sync.

**Patchwork**:
The layout cutting the frame, again and again, into patches of different sizes and shapes, each showing its image cropped to fill it. The cuts stay put; the images switch inside them and move at each patch's own size.
_Avoid_: Collage, mosaic, random grid

**Patch**:
One rectangle of a patchwork. Unlike a grid's tiles, patches differ in size and shape.
_Avoid_: Tile, cell, panel

**Train**:
The layout in which copies of the images travel along a perspective track and pass the viewer on the left, like a train going by.

**Layers**:
The layout stacking every image on top of the others, each filling the frame and moving on its own, so they shift against each other.
_Avoid_: Overlay, stack, collage

### Treatment

**Motion**:
A named setting for everything that changes in time with the beat, over the whole frame or per image: breath, shake, pulse, shade, flip and reframe. Chosen independently of the grade; built-in or custom.
_Avoid_: Preset, wobble, animation

**Breath**:
The part of a motion where the frame slowly zooms in and out, once every so many beats. Its strength is how far it zooms, as a percentage of the frame.
_Avoid_: Zoom amplitude

**Shake**:
The part of a motion where the frame drifts and jitters around its center at a fixed rate. Its strength is how far it moves, as a percentage of the frame.
_Avoid_: Jitter, wobble

**Pulse**:
The part of a motion where the whole frame swells brighter and darker, once every so many beats. Its strength is the brightness change, as a percentage.
_Avoid_: Brightness amplitude, flash

**Shade**:
The part of a motion where each appearance of an image (a new image in a tile or patch, a new car on the train) is shown a little lighter or a little darker than the original, and stays that way while it is on screen. Its strength is the largest brightness change, as a percentage. Unlike the pulse, it does not swell with the beat and is not the same across the frame.
_Avoid_: Tint, flicker, color variation, exposure

**Flip**:
The part of a motion where each appearance of an image may be shown mirrored left to right, upside down, or both (turned half way round), and stays that way while it is on screen. Its strength is the chance, as a percentage, that an appearance is flipped. Never a quarter turn.
_Avoid_: Rotate, mirror mode, transform

**Reframe**:
The part of a motion where each appearance of an image shows a random part of it, closer up, filling the picture, and stays that way while it is on screen. Its strength is how much closer it can be, as a percentage: 100 is up to twice as close. Unlike the breath, it does not move.
_Avoid_: Crop, zoom, detail, punch-in

**Appearance**:
One showing of an image: a new image in a single, a tile or a patch at a switch, a car on the train, a layer for the whole clip. Shade, flip and reframe are picked per appearance.
_Avoid_: Instance, occurrence

**Still**:
The built-in motion with no breath, shake, pulse, shade, flip or reframe.

**Custom**:
A grade or motion defined by the user in a config file rather than built in. Otherwise the same kind of thing as a built-in one.
_Avoid_: Custom preset

**Grade**:
A named setting for the fixed color and texture treatment applied over a layout: contrast, saturation, softness, vignette, grain. Nothing in a grade follows the beat. Chosen independently of the motion; built-in or custom.
_Avoid_: Preset, look, style, filter

### Live

Terms for `nltl-live`, the live tool (proposed; see [docs/live.md](docs/live.md)).

**Set**:
What is prepared for one gig: an ordered list of scenes plus settings for the whole set, such as the tempo range and the crossfade length. One YAML file. nltl-live plays it; nltl-animate's `set` renders it to a video.
_Avoid_: Playlist, show, setlist

**Scene**:
One entry in a set: a layout with its images, a grade, a motion, the layout's settings and how many bars it plays. What one nltl-animate command describes, plus a length. A scene is not a layout: it *has* one.
_Avoid_: Cue, clip, look, preset

**Clock**:
The one source of time in the live tool, counting in beats. Everything that moves runs from it. Its beat position never jumps.
_Avoid_: Timer, transport

**Locked**:
The clock following the tempo and beat grid found in the audio.

**Coasting**:
The clock briefly keeping the last tempo after the beat is lost, so a short break changes nothing.

**Free**:
The clock with no confident beat: it drifts around a loose tempo, so breathing stays alive but is not in time. The pulse fades out and image switches become dissolves.
_Avoid_: Unlocked, ambient mode, morphing

**Text**:
The words of a set, often the DJ name. They're shown now and then over the whole set, as part of the picture (graded with it, moving with its breath), unless a scene turns them off.
_Avoid_: Title, caption, logo, overlay, watermark

**Hold**:
Staying on the current scene until released, instead of moving on when its bars are up.

**Blackout**:
Fading the whole output to the background and back, on demand.

**Intensity**:
A live control scaling every motion strength at once (100% = as designed). It never changes the grade.
