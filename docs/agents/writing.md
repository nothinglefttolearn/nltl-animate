# Writing

## Where things are documented

- The README is a short getting-started page with a few examples.
- [docs/guide.md](../guide.md) describes layouts, grades, motions, config, loops and output in full, and nltl-live in its live section.
- Flag defaults live in `--help`. Don't copy flag tables into the README or the guide.
- [docs/adr/](../adr/) records decisions that would otherwise look surprising.

When behavior changes, update the guide. Update the README only if a getting-started example changes. If the change affects how clips look, re-render the examples with `mise run docs:examples` (it uses whatever images are in `docs/examples/images`).

## Style

- American English: "color", "center", "normalize", "canceled". It matches CSS and most programming languages.
- User-facing text (README, `--help`, error messages, descriptions of built-in grades, motions and variations) describes what you see and hear, not ffmpeg parameter names.

## Terms

Use the terms in [CONTEXT.md](../../CONTEXT.md), and never the ones it lists under _Avoid_, in prose: docs, `--help`, error messages, issues, commit messages, and names you introduce. Existing code identifiers that happen to use an avoided word stay as they are (for example `director.Instance`, the `internal/live/look` and `internal/live/show` packages, `cycle` in output file names, and the old `presets:` config key, which is rejected with a migration message).
