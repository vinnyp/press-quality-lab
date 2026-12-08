---
title: A nanosecond timestamp in fixture output has a canonical form on macOS and usually none on Linux
date: 2026-12-07
category: test-failures
module: testdata/live-subject
problem_type: test_failure
component: testing_framework
symptoms:
  - "Linux CI fails one live case on its measured target size while the same case passes on a Mac"
  - "The failure appears only after the macOS evidence for the commit has passed"
root_cause: logic_error
resolution_type: test_fix
severity: high
tags: [live-subject, fixture, jcs, rfc-8785, clock-resolution, linux, macos, portability]
---

# A nanosecond timestamp in fixture output has a canonical form on macOS and usually none on Linux

## Problem

The synthetic live subject's `nondeterministic` form wrote `time.Now().UnixNano()` into each successful JSON document as `nonce`. Live case-539 passed on a Mac and failed on the Linux CI, because the size the engine measured for the compared output differed by platform. The failure surfaced only after the macOS evidence for that commit had passed.

## Symptoms

- One live case's measured size differs between the Mac and the Linux runner, with no change to the engine.
- The case fails on Linux on most runs, not all of them.

## What Didn't Work

- Treating a fixture that passes on a Mac as portable. The value looked like any other number; nothing in its source said it depended on the host.

## Solution

Round the nonce down to a whole microsecond, so every platform prints what a Mac prints (`testdata/live-subject/netform_nondeterministic.go`):

```go
v["nonce"] = time.Now().UnixNano() / 1000 * 1000
```

The form's source digest in `docs/specs/conformance-collection-1.2/subjects/live-forms.json` and the form's line in `testdata/live-subject/README.md` changed with it.

## Why This Works

QL39's comparison measures a compared output through `comparisonBody` in `internal/decide/live_comparison.go`. It encodes the value with `jcs.Canonical` and, when that fails, measures the raw bytes instead. `number` in `internal/jcs/jcs.go` refuses any number whose text does not survive a binary64 round trip ("number does not round-trip through binary64").

A current Unix time in nanoseconds is a 19-digit integer near 2^60. Doubles there are 256 apart, so a random such integer is exactly representable about once in 256 tries. About 99.6% of Linux values, from a nanosecond clock, therefore had no RFC 8785 form, and the comparison measured raw bytes. The Mac clock resolves only to microseconds, so its values end in `000`, each lands on a distinct double, and they round-trip. The two platforms took different branches of the fallback and measured different sizes.

Rounding to a microsecond keeps the value exact while it stays below 2^62 nanoseconds, where doubles are at most 1024 apart and two multiples of 1000 never share one.

The `volatile_output` form still writes raw nanoseconds. That is safe only because the cases that use it declare `/volatile` a volatile part (QL14), so the comparison removes it before measuring.

## Prevention

- Fixture or synthetic-subject output that a case compares holds no value whose bytes, or whose canonical form, depend on the host. A value that must change between runs is either declared volatile by the cases that read it, or written in a form every platform produces alike. `CODING_STANDARDS.md` (Tests) states the rule.
- A number in compared output stays within what binary64 holds exactly, or the engine's raw-byte fallback becomes the platform-dependent path.
- Get the Linux checks green before a macOS evidence run, as `docs/solutions/best-practices/linux-checks-before-macos-evidence-run.md` says. This failure repeated that one's cost: the macOS evidence ran first.

## Related Issues

- `docs/solutions/best-practices/linux-checks-before-macos-evidence-run.md`: another host-dependent test that passed on a Mac and failed on Linux.
