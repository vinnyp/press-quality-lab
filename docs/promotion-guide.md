Offline grades no longer depend on a named macOS release, so nothing below changes an offline grade.

# Naming a macOS release

`pql` grades on any macOS release where its confinement works on your machine. A grade on a release that is not on the named list says so: its standing is **flagged**, and it rests on that machine's self-test alone. A release becomes **named** when someone submits a passing run of the published confinement suite on it and a maintainer merges the pull request.

This guide is for anyone who wants a release named. You do not need to be a maintainer. The rules are QR9 to QR14 of collection specification 1.1, `docs/specs/conformance-collection-1.1/release-gate.md`.

## Before you start

- **A Mac on the release you want named**, arm64, with automatic updates off for the length of the run.
- **Not as root, and not inside a sandbox.** Run from an ordinary terminal session. A shell inside another app's sandbox, or an agent's tool sandbox, cannot start `sandbox-exec`.
- **A volume that records read times.** The suite's read calibration fails on a volume mounted with `noatime`.
- **The pinned Go toolchain**, the version in `.go-version` at the repository root, first on `PATH`. The suite refuses to start with another.
- **`uv`, with the suite's Python requirements in its cache.** Run `uv run --with-requirements scripts/suite-requirements.txt python -c 'import jsonschema'` once while online; the suite itself runs offline.
- **A clean checkout of `main`.** No uncommitted, untracked or ignored files under the tested paths or under `named/`, and no `go.work`, `go.work.sum` or `vendor/` at the module root. The suite checks this and writes no evidence when it fails.
- **Time.** About 2 hours 20 minutes on a recent Apple-silicon Mac, measured from a full suite run on 27.2, and longer on a slower one. Most tests run 25 times; the two slowest repeat their work 25 times inside and run once.

## Run the suite

From the repository's top level, build the runner in the environment the suite itself uses, then run it into a directory that does not exist yet:

```sh
env -i PATH="$PATH" HOME="$HOME" TMPDIR="${TMPDIR:-/tmp}" \
  GOTOOLCHAIN=local GOENV=off GOWORK=off GOPROXY=off \
  GOFLAGS='-mod=readonly -buildvcs=true' CGO_ENABLED=0 \
  go build -o "${TMPDIR:-/tmp}/pql-suite" ./cmd/pql-suite
"${TMPDIR:-/tmp}/pql-suite" run --scale 1 --out "${TMPDIR:-/tmp}/pql-evidence"
```

The runner checks its own build, so a `pql-suite` built another way makes every result not evaluated.

When every test passes, the output directory holds two files:

- `promotion-log.json`, the evidence log. It records your release's version, build and architecture, the commit you tested, every test's result, and how each binary was built, and holds no user name, path or program output.
- `promotion-entry.jsonl`, the one line to append to `named/list.jsonl`. Its `evidence_sha256` is the SHA-256 of `promotion-log.json`.

When a test fails, the runner writes the log but no entry, and exits nonzero.

If a run fails because the machine was busy, run it again with `--scale 2` or `--scale 4`. The manifest lists the scales the suite accepts. A raised scale stretches only the budgets the manifest marks `scaled`, never a bound a test measures.

## If the suite fails

Your release stays flagged. Open an issue with the release's version and build in the title and the runner's output attached. A failure on a release is useful to know: it may mean the release changed something the confinement relies on.

## Open the pull request

The pull request changes exactly two things against `main`:

1. one new line appended to the end of `named/list.jsonl`: the contents of `promotion-entry.jsonl`;
2. one new file, `named/logs/<evidence_sha256>.json`: `promotion-log.json`, renamed to the `evidence_sha256` the entry holds.

Change nothing else, not even a trailing newline elsewhere. The required `promotion` check runs from `main`'s own definition and refuses a pull request that changes any other path, edits an earlier line or log, or whose log does not match its entry.

## If `main` moves

The check compares your run's tested paths with `main`. A change to documentation only does not affect your run. A change to the engine, its tests, the module or toolchain files, or the suite's files means your run no longer counts. Run the suite again at the new `main`, and replace both files.

When another promotion merges first, your appended line is no longer at the end of the list. Update your branch, take `main`'s list, and append your entry again. The check runs again on the updated branch.

## What a maintainer confirms

Before merging, a maintainer confirms that:

- the `promotion` check passed on the pull request's latest commit;
- the pull request changes only `named/list.jsonl`, by one appended line, and adds one file under `named/logs/` for a promotion, or none for a withdrawal.

Unless a recorded demonstration has shown that no check a pull request defines can satisfy the required `promotion` check on the repository's host, the maintainer also runs `main`'s own validator before merging. From the top level of a checkout of the pull request's base, with the head fetched:

```sh
python3 -I -B scripts/check-promotion.py --base <base commit> --head <head commit>
```

The maintainer records both commit ids and the result in the pull request, and merges only when it exits 0.

## Withdrawing a promotion

A promotion that turns out wrong is withdrawn, never edited or removed. A withdrawal is one appended line naming the promotion's evidence digest, a short reason and the date, with no log. A maintainer merges a withdrawal for a defect in the log, or for a suite failure reproduced on that release. The reason is published as written, so it names no person.

A withdrawal changes the standing of later grades. A record or baseline already stored as named keeps its standing, and the scorecard notes that its promotion was withdrawn.

## When graders see it

A merged promotion or withdrawal reaches graders when they rebuild `pql` from `main` (see the README's install section).
