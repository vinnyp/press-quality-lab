---
title: A value appended after os.Environ() loses to the inherited copy in a child started with os.StartProcess
date: 2026-12-01
category: best-practices
module: internal/formtest/suitebuild
problem_type: best_practice
component: testing_framework
severity: medium
applies_when:
  - Code builds a child's environment as append(os.Environ(), "KEY=value") to override a setting
  - The child is started with os.StartProcess or syscall.ForkExec rather than os/exec
  - A test pins GOOS, GOARCH, CGO_ENABLED or GOFLAGS for a go build or go list it runs
  - Code reads an environment slice to check a setting before passing it to a child
tags: [environment, os-environ, startprocess, forkexec, goos, goarch, goflags, cross-compile, test-harness]
---

# A value appended after os.Environ() loses to the inherited copy in a child started with os.StartProcess

## Context

`TestSuiteScaleReleaseBoundary` (`internal/formtest/suitebuild/build_test.go`) lists the source files of the darwin/arm64 release and checks that none reads the suite scale. To follow the rule in `CODING_STANDARDS.md` (Tests) that such a listing sets `GOOS`, `GOARCH` and `CGO_ENABLED` to fixed values, the first follow-up commit pinned it with `append(os.Environ(), "GOOS=darwin", "GOARCH=arm64", "CGO_ENABLED=0")`. A review found that the pins did not hold. `List` reaches `runProgram` in `internal/formtest/suitebuild/build.go`, which starts `go` with `os.StartProcess` and passes the slice through as given.

The belief that a later entry wins is true for `os/exec`, not here:

- `os/exec` removes duplicate keys and keeps the last copy (`dedupEnvCase` in the standard library's `os/exec/exec.go`).
- `os.StartProcess` and `syscall.ForkExec` pass every copy to the child.
- A Go child keeps the first copy and blanks the later ones (`copyenv` in the standard library's `syscall/env_unix.go`).

Measured with go1.27.4: a child started with `os.StartProcess` and an environment holding `GOOS=linux GOARCH=amd64` followed by `GOOS=darwin GOARCH=arm64` ran `go env GOOS GOARCH` and printed `linux amd64`. In the test itself, an arm64 test binary run with `GOOS=linux GOARCH=amd64` in its environment, and the pins appended, listed `census_other.go` in place of `census_darwin.go` (built only for `darwin && arm64`), so it scanned the host's file set.

The same review found a second inherited input: `gate.sh` runs its tagged test steps with `GOFLAGS="-mod=readonly -tags=<tags>"`, so under `-tags=scripted` the listing held `cmd/pql/grade_scripted.go` in place of the released `grade_released.go`. And the scan had no positive control, so a listing that skipped every repository package would have passed.

## Guidance

Build a child's environment so each key appears once. To replace an inherited value, drop every inherited entry with that key, then add the new one. In a test where the code under test reads the process's own environment, `t.Setenv` replaces the key in place and needs no filtering.

The fix in `build_test.go` uses a helper:

```go
func pinnedEnv(pins ...string) []string {
	keys := make(map[string]bool, len(pins))
	for _, pin := range pins {
		key, _, _ := strings.Cut(pin, "=")
		keys[key] = true
	}
	var env []string
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if !keys[key] {
			env = append(env, entry)
		}
	}
	return append(env, pins...)
}
```

The listing also passes `-tags=` so tags inherited through `GOFLAGS` cannot change the file set, and it fails unless the scan read `census_darwin.go` and `allowance_disabled.go` in `internal/confine` and `grade_released.go` in `cmd/pql`. Each of those files is in the release's file set and drops out under one of the inherited settings: a non-arm64 or non-darwin target, `-tags=necessity_test`, or `-tags=scripted`.

`internal/importguard/importguard_test.go` (`scrubbedEnv`) and `cmd/pql/hidden_test.go` (`builderEnvironment`) already drop keys before appending, so the pattern was in the repository before this fix; nothing pointed a new call site at it.

## Why This Matters

The failure is silent. The child runs with the caller's value and nothing reports that the pin was ignored. A test then checks something other than what it names, and passes. Under `gate.sh` and the Linux CI nobody exported `GOOS` or `GOARCH`, so the defect would have stayed latent until a machine that does, such as a cross-compiling build image or an amd64 shell on Apple silicon.

A check that reads the slice can disagree with the child as well. `runGo` in `build.go` checks a suite run's `GOFLAGS` by looping over the environment and keeping the last `GOFLAGS=` entry, while the `go` child uses the first. The check applies only when `PQL_SUITE_PROVENANCE_DIR` is set, as `pql-suite` sets it. An environment built as `append(os.Environ(), "GOFLAGS=-mod=readonly -buildvcs=true")`, as `TestCompileTestAndEvents` in `build_test.go` builds one, would pass that check in a suite run while `go` runs with the inherited flags; under `gate.sh` the check is inactive for that test, and `go` still runs with the gate's inherited `GOFLAGS`. That mismatch is still in the tree.

## When to Apply

- Any `append(os.Environ(), ...)` whose result reaches `os.StartProcess`, `syscall.ForkExec`, or the repository's `runGo`/`runProgram`, where the appended key may already be set. Under `gate.sh` that includes `GOFLAGS`, `GOPROXY` and `GOTOOLCHAIN`, and `CGO_ENABLED` from the tagged test steps on; on macOS it includes `TMPDIR`.
- Appending a key that cannot already be set, such as a test-only `PQL_*_HELPER` flag, is safe, but dropping first costs nothing and survives a later rename.
- Code that inspects an environment slice to validate a setting: read the first copy, or reject duplicates.

## Examples

Before, the pins lose to an inherited `GOOS` or `GOARCH`:

```go
list := List(t, root, append(os.Environ(), "GOOS=darwin", "GOARCH=arm64", "CGO_ENABLED=0"), "-deps", "-json", "./cmd/pql")
```

After:

```go
list := List(t, root, pinnedEnv("GOOS=darwin", "GOARCH=arm64", "CGO_ENABLED=0"), "-tags=", "-deps", "-json", "./cmd/pql")
```

Mutations that each failed the fixed test on their own:

- The filter knocked out, under an inherited linux/amd64 environment: `release scan missing census_darwin.go in package internal/confine`.
- `-tags=` removed, under `-tags=scripted`: `release scan missing grade_released.go in package cmd/pql`.
- `-tags=` removed, under `-tags=necessity_test`: `release scan missing allowance_disabled.go in package internal/confine`.
- `PQL_SUITE_SCALE` planted in `census_darwin.go`: `release source reads suite scale: census_darwin.go`.

Removing duplicates once in `runProgram`, keeping the last copy as `os/exec` does, would make every call site through it behave as its author expects. That change is not made here.
