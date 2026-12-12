# AGENTS.md

nltl-animate turns a track and still images into a square video that moves with the beat, using ffmpeg as the visual engine. `nltl-live`, a second tool in this repo, plays the same looks live from an audio input on macOS.

## Tooling

Go. Go, golangci-lint and govulncheck are pinned in `mise.toml`, and every task goes through mise: run `mise install` first.

```bash
mise run build   # ./nltl-animate and ./nltl-live
mise run test    # go test -race; the race detector needs a C compiler (the task turns cgo on, it's off otherwise)
mise run lint    # golangci-lint, includes go vet; lint:darwin also checks nltl-live's macOS-only files
mise run fmt     # gofmt + goimports
mise run ci      # everything CI runs; run it before pushing
```

## Words

[CONTEXT.md](CONTEXT.md) is the glossary. Use its terms in prose and new names. There is no "style" (it is a **layout**) and no "preset" (it is a **grade** or a **motion**).

## Read when you need it

- [docs/agents/writing.md](docs/agents/writing.md): changing the README, the guide, `--help`, error messages or anything else a user reads.
- [docs/agents/build-and-test.md](docs/agents/build-and-test.md): all the mise tasks, keeping CI in step, integration tests, fake ffmpeg, what only a Mac can check.
- [docs/agents/architecture.md](docs/agents/architecture.md): how nltl-animate works, from flags to the ffmpeg filtergraph, layouts (including patchwork), loops, tempo detection, the interactive form and `set`.
- [docs/agents/live.md](docs/agents/live.md): how nltl-live's packages fit together. The design and plan are in [docs/live.md](docs/live.md).
- [docs/agents/domain.md](docs/agents/domain.md): using the glossary and the [ADRs](docs/adr/) when exploring or proposing changes.
- [docs/agents/issue-tracker.md](docs/agents/issue-tracker.md): GitHub Issues through `gh`, for skills that read or write issues.
