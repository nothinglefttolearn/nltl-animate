# One beat clock, locked or free, that never jumps

Status: proposed (see [docs/live.md](../live.md)).

In nltl-animate the tempo is known before rendering, so the beat position is simply `frame / framesPerBeat`. Live, the tempo comes from audio-only beat tracking during a DJ set. It's unknown at the start, can be lost in breakdowns and ambient sections, can be wrong by half or double, and moves as the DJ rides the pitch. Anything that computes the motion straight from the tracker's latest guess would lurch every time the guess changed.

So everything that moves (breath, shake, pulse, image switches, scene timing) runs from **one clock**, measured in beats, that is always one of:

- **locked:** following the tracked tempo, and easing its phase onto the tracked beat grid;
- **coasting:** briefly keeping the last tempo when confidence drops (up to 4 bars), so short breaks change nothing;
- **free:** no confident beat. The clock drifts around a loose tempo (`free_bpm` ± `wander`) driven by smooth noise, so breathing stays alive but irregular. The pulse fades out, image switches become dissolves, and a scene may use its `free_motion`.

The clock's **beat position never jumps**: on any change only its target rate moves, and the actual rate glides there over a few seconds. Breath, shake and pulse each **integrate their own turn** (`turn += Δbeat / period`), so changing a period, whether through a scene change, a blend to the free motion or intensity, changes speed but not position. The clock starts free and locks only after 2 bars of confident tracking. There is no starting tempo to guess.

## Considered Options

- **Compute everything from the tracker directly** (beat = time × BPM/60 + phase). Rejected: every correction from the tracker would be a visible jump.
- **Coast forever when the beat is lost** (keep the last tempo until it returns). Rejected: in a long ambient section, a strict tempo that no longer matches anything looks mechanical, and the owner wanted breathing that visibly isn't in time there.
- **Stop or freeze the motion without a beat.** Rejected: the visuals must never look stuck.
- **A starting tempo** (`start_bpm`) until locked. Rejected for the same reason as coasting forever: free time is a better guess than a wrong strict tempo.
- **Closed-form oscillators** (`sin(2π·beat/period)`), as nltl-animate uses. Rejected live: changing `period` mid-cycle jumps.

## Consequences

- There is a short delay (2 bars) before the visuals lock after a beat returns. That's deliberate: a few stray kicks shouldn't lock the clock.
- The clock takes a tempo, phase and confidence from any source. Getting the tempo from the DJ gear later (Ableton Link, Pro DJ Link) is just another source.
- Bars are counted from when the clock locks, not from a detected downbeat. Phrase boundaries can be off until corrected with "beat 1 is now".
- Clock behavior is tested as scripted sequences of tracker snapshots, checking that the beat position is continuous and only ever increases.
