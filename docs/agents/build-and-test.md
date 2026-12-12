# Build and test

Tooling is pinned in `mise.toml`; run `mise install` first. `CGO_ENABLED=0` is the default there; `mise run test` turns it on because the race detector needs it (and a C compiler).

```bash
mise run build             # build ./nltl-animate and ./nltl-live
mise run test              # go test -race -shuffle=on with coverage
mise run test:integration  # real ffmpeg on PATH: render every layout, follow a recording, calibrate nltl-live's look
mise run lint              # golangci-lint (config in .golangci.yml; includes go vet)
mise run lint:darwin       # the same as macOS, which also checks nltl-live's macOS-only files
mise run fmt               # gofmt + goimports
mise run bench             # benchmarks
mise run docs:examples     # re-render the GIFs in the README and docs/guide.md (needs ffmpeg)
mise run ci                # everything CI runs: fmt:check, tidy:check, mod:verify, lint, lint:darwin, test, vuln, build
```

Trying the tools by hand:

```bash
./nltl-animate --grade muted --motion steady --bpm 138 --preview demo.wav cover.jpg
./nltl-live track --bpm-range 125-145 mix.wav   # how the beat tracker and clock follow a recording
```

## CI

`.github/workflows/ci.yml` runs the tasks of `mise run ci` as separate steps. Keep the two lists in sync. CI also runs `test:integration` and a cross-compile matrix, on pull requests only. A push to main runs just the `ci` job, which keeps the caches warm for PRs.

When a PR or push changes only `.md` files, every job still runs (main's ruleset requires their checks) but skips its steps. Gate any new step or job the same way (`if: needs.changes.outputs.code == 'true'`). Don't use `paths-ignore` or a job-level `if`: required checks would stay pending.

## Tests

- Unit tests use fake `ffmpeg`/`ffprobe` shell scripts on PATH. Integration tests (`-tags integration`) use the real ffmpeg.
- The beat tracker's tests use synthetic mixes; the clock's use scripted snapshots.
- `internal/live/audioin` is tested with a fake backend. Supervision policy (`internal/live/supervise`) is tested with a scripted player.

## What only a Mac can check

nltl-live's window, audio and sync run only on macOS. Ebitengine needs no cgo there, so `GOOS=darwin go build ./cmd/nltl-live` works from Linux: CI lints as macOS and cross-compiles, and running it is checked by hand on a Mac (macOS runners queue too long). A wrong struct layout or constant in the CoreAudio binding (`audioin/coreaudio_darwin.go`) only fails on a Mac, so check changes there with `nltl-live devices`, then `play`.
