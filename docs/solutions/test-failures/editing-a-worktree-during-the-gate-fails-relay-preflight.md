---
title: Editing a worktree while the gate runs fails relay preflight with a module mismatch
date: 2026-12-05
category: test-failures
module: unconfined relay preflight
problem_type: test_failure
component: testing_framework
symptoms:
  - "`./gate.sh` fails with `relay_unusable: relay module mismatch` although nothing in the relay changed"
  - The failure is in `TestRelayPreflightRows` and does not repeat on a rerun with an untouched tree
root_cause: test_isolation
resolution_type: workflow_improvement
severity: low
tags: [gate, relay, buildinfo, vcs-modified, worktree, false-failure]
---

# Editing a worktree while the gate runs fails relay preflight with a module mismatch

## Problem

`./gate.sh` failed with `relay_unusable: relay module mismatch`, which reads like a real defect in the relay or its preflight. It was a false failure caused by a file edit made in the same worktree while the gate was running.

## Symptoms

- The gate reports `relay_unusable: relay module mismatch`, from `TestRelayPreflightRows` in `internal/unconfined/relay_client_test.go`.
- The same tree passes when the gate is rerun with no edits made during the run.

## What Didn't Work

- Treating it as a relay or preflight defect. `sameRelayBuild` in `internal/unconfined/relay_check.go` is behaving as designed: it refuses two binaries whose build information differs.

## Solution

Do not edit any file in a worktree while `./gate.sh` runs there. Queue the edits until the gate ends, or make them in another worktree. Then rerun the gate.

## Why This Works

The test builds the engine and `pql-relay` at different moments and compares their build information. `sameRelayBuild` compares `Main.Version`, and `vcs.modified` among the settings. The module version gains `+dirty` once the working tree has uncommitted changes. An edit between the two builds leaves one binary stamped clean and the other dirty, so the comparison fails. Nothing is wrong with the relay.

## Prevention

- Treat `relay module mismatch` during a gate run as a signal to check for an edit made mid-run before debugging the relay.
- Keep the gate's worktree untouched while it runs, including edits by a concurrent agent session.

## Related Issues

- `docs/solutions/test-failures/darwin-group-kill-eperm-while-group-ends.md`: another gate failure with a cause outside the code under test.
