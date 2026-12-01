# Suite build provenance probes

These probes ask what the Go toolchain records about a build and which parts of the caller's environment can change one. The published confinement suite in collection specification 1.1 relies on both answers: only the tested paths at the tested commit may decide what it builds, and its log records the build provenance of every binary that ran.

**Status:** done on 2026-11-29. Go 1.27.4 on macOS 27.2 (26B123), arm64; uv 0.13.7. Every build ran in a throwaway directory that was removed afterwards.

## What the toolchain records

`go version -m` reads a binary's build information.

| Tree state | `go build` | `go test -c` with `-buildvcs=auto` | `go test -c` with `-buildvcs=true` |
|---|---|---|---|
| clean and committed | `vcs`, `vcs.revision`, `vcs.time`, `vcs.modified=false` | no version-control settings | `vcs.*` present, `vcs.modified=false` |
| a tracked file edited | `vcs.modified=true` | none | `vcs.modified=true` |
| an untracked file added | `vcs.modified=true` | none | `vcs.modified=true` |

- A test binary carries a commit only when built with `-buildvcs=true`. The suite therefore builds every test binary with it.
- Every binary records the Go version, `-buildmode`, `-compiler`, `CGO_ENABLED`, `GOARCH`, `GOOS` and `GOARM64`. It records `-tags`, `-trimpath` and `-gcflags` when they are set.
- `-ldflags` is recorded, except when `-trimpath` is set. The suite sets no linker flags, so it does not depend on reading them back.

## What the caller's environment can change

The runner's settings were placed after the caller's, so the runner wins on any variable both set.

- **Overridden or inert when the runner sets them:** `GOFLAGS`, `GOWORK`, `GOENV`, `GOTOOLCHAIN`, `CGO_ENABLED`, `CC`, `GOPROXY`, and `GOCACHE` or `GOMODCACHE` pointing at a fresh directory.
- **Change the binary when the runner leaves them unset:** `GOEXPERIMENT`, `GOARCH`, `GOARM64`, `GOOS` and `GOFIPS140`. A removed `GODEBUG` setting made the build fail.
- **The user's Go configuration file** changes a build whenever `GOENV` is not `off`, through any variable the runner does not set itself.
- **A `go.work`** at the module root or in a parent directory changes a build unless `GOWORK=off`. With `GOWORK=off` it is ignored, even when invalid.
- Only one toolchain is installed on this machine, so a `GOROOT` that names another toolchain could not be tried. The toolchain is therefore a trusted input, checked only by the version it reports.

So the suite cannot be controlled by setting a few variables on top of the caller's environment. It has to start from an empty environment.

## Builds made by the tests themselves

Roughly 20 places in the test code run the `go` command. Among them are the `pql` builds in `cmd/pql` and `internal/corpusrunner`, the subject forms in `internal/formtest` and `internal/collectionkit`, and the small programs in the darwin evidence tests. Almost all of them pass `os.Environ()` through, adding only `CGO_ENABLED`, `GOFLAGS=-mod=readonly` or both. Only `internal/importguard` sets `GOWORK=off`, `GOPROXY=off` and `GOTOOLCHAIN=local`. None sets `GOENV=off`.

Because these builds inherit the environment of the test process, a test process started in the suite's own environment passes that environment to every nested build. A nested `go build` stamps version-control settings by default, so its binary records the commit as well.

## `uv` and the schema validator

The real-verifier evidence test runs `uv run --with jsonschema==4.23.0 python -I -B ../../scripts/validate-engine-baselines.py`.

- With a warm cache, `uv run --offline` works from an empty environment holding only `PATH`, with or without `HOME`.
- It fails offline with an empty cache, and it fails with the network unreachable when `--offline` is not given.
- It needs its cache, the index the cache was filled from, and a Python interpreter.

## `setup-go`

The pinned `actions/setup-go` (v7.1.0, d8cbb8045d7f43706b9177cceb36c1f91a6644d5) accepts `go-version-file: .go-version`. For that file it uses the whole contents, trimmed. The file must hold a bare version such as `1.27.4`. The action also sets `GOTOOLCHAIN=local`.

## The mechanism 1.1 adopts

Each part answers one or more of the review log's rows 63 to 79 for the collection 1.1 release gate (`docs/agent-reviews/2026-11-29-collection-1-1-release-gate-peer-reviews.md`).

- **One pin (rows 72, 74, 76).** `.go-version` at the module root holds `1.27.4`. `gate.sh` reads its pinned version from that file, and both workflows pass it to `setup-go` as `go-version-file`. A gate test fails when any of them names a toolchain another way. The suite refuses to run when `go env GOVERSION` is not `go` followed by the file's contents.
- **The build environment (rows 75, 79).** The runner starts every build and every test process from an empty environment. It passes through `PATH`, `HOME` and `TMPDIR`, and sets `GOTOOLCHAIN=local`, `GOENV=off`, `GOWORK=off`, `GOPROXY=off`, `GOFLAGS=-mod=readonly -buildvcs=true` and `CGO_ENABLED=0`. Every other `GO` variable is absent, so `GOEXPERIMENT`, `GOARCH`, `GOOS`, `GOARM64` and `GOFIPS140` take their defaults. Nested builds inherit this environment.
- **Trusted inputs (row 79).** The installed toolchain that reports the pinned version, the Go build and module caches, and `uv` with its cache, Python and the pinned `jsonschema` are trusted. 1.1 states that the provenance check does not detect their alteration, the same limit as a consistently faked log.
- **The root files (rows 65, 70, 77).** The runner refuses to run when a `go.work`, `go.work.sum` or `vendor/` exists at the module root, and every result is then not evaluated. `GOWORK=off` would neutralise a `go.work` anyway; the refusal is the fail-closed outcome the requirements chose.
- **Per-binary provenance (row 75, and the reviews' nested-build findings).** The log records, for the runner and for every binary a manifest test runs, the Go version, `CGO_ENABLED`, `GOARCH`, `GOOS`, `GOARM64`, `-tags`, `GOEXPERIMENT` when present, `vcs.revision` and `vcs.modified`. The runner reads it with `debug/buildinfo` from the test binaries it builds. Nested builds report theirs through one shared test helper, which writes each built binary's build information to a directory the runner names. A binary whose provenance shows another Go version, another revision, a modified tree, cgo on, an experiment, or a tag set the suite does not use makes every result not evaluated.
- **The working tree (rows 65, 70).** Before building, the runner compares every tested path, untracked and ignored files included, with the tested commit, and also `named/`, since the suite runs before an entry is appended. Any difference makes every result not evaluated.
- **The binary's own commit (rows 63, 69).** A grade records the commit from `pql`'s own build information when `vcs.modified` is false, and unknown otherwise. The scripted host supplies the commit as a raw fact, so sealed cases hold fixed values.
- **The pre-seal run (rows 68, 71, 73).** The owner runs the full suite at collection 1.1's pull request head. The head's own validator then runs over a temporary repository whose base is that head and whose head appends the entry and its log, with every refusal applied. The log is attached to the pull request, and the entry is not appended. The first 27.2 promotion runs its own suite at a commit on `main`.
- **Budgets (row 64).** 1.1 lists every time budget the suite and the engine use, each marked scaled or fixed, and tests the table at the largest accepted scale.
- **The required check (row 66).** It stays unverified until the demonstration pull request after 1.1 merges.
- **Test duty (rows 67, 78).** Each check above has a Linux test that fails when that check alone is broken.
