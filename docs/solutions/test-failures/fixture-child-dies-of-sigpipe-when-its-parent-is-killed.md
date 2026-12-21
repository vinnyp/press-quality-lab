---
title: A fixture child killed by SIGPIPE looks like the code under test ending its process group
date: 2026-12-20
category: test-failures
module: cmd/pql/testdata/steering-recovery
problem_type: test_failure
component: testing_framework
symptoms:
  - "Linux CI fails the reused-workspace subtests of TestSteeringKilledTrialRecovery now and then, with `sweep group ended=true` or `reused process stopped`"
  - "The same subtests pass on a re-run and on a Mac"
root_cause: test_isolation
resolution_type: test_fix
severity: medium
tags: [steering, recovery, fixture, sigpipe, process-group, zombie, linux, macos, flaky]
---

# A fixture child killed by SIGPIPE looks like the code under test ending its process group

## Problem

`TestSteeringKilledTrialRecovery` starts the fixture in `cmd/pql/testdata/steering-recovery`, which starts a child in its own session with its stdout piped to the fixture's engine part. The test then kills the engine part with SIGKILL and checks what recovery does. In the `reused` identity case recovery must not signal the child's group, because the recorded start time differs from the child's real one. On Linux CI that case failed at random with the group already ended.

## Symptoms

- `sweep group ended=true` and `reused process stopped` from the `*_reused_workspace` subtests.
- Not reproducible on demand, and not tied to one phase.

## What Didn't Work

- The first call was "an intermittent failure already on main", with recovery or process-group identity as the suspect. Production recovery was never involved: the reused record's start differs, so recovery never signals that group, and the test's own diagnostic line says so.

## Solution

The child wrote `ready` and then a result line at once. The engine part read the result line only in the `after_result` and `after_observation` phases. In the other phases the test could kill the engine part before the child's second write, so that write hit a closed pipe, Go's default SIGPIPE handling for fd 1 killed the child, and its group ended. The engine part now reads the result line in every phase, right after `ready`, so the child's writes have finished before the engine can be killed (PR 87).

## Why This Works

A write to a closed pipe on fd 1 or 2 kills a Go program with SIGPIPE, with no error to the caller. Once every write completes while the reader is still alive, the child can no longer be ended that way, and the group's end can only come from the code under test.

## Why Linux and macOS fail differently

`groupLiveAfterLeader` in `internal/throwaway/groups.go` treats a zombie leader as ended. A dead leader lingers as a zombie on Linux until its parent reaps it, so `GroupEnded` already says true while `ProcessStart` still reads the zombie's start time. The test therefore got past its start-time check and failed at the `GroupEnded` check that follows it ("reused process stopped"). A Mac reaps the zombie at once, so `ProcessStart` fails first and the same defect would surface as "reused process changed". The same failure reads differently by platform, and a line number from one is not the line on the other.

## Prevention

- The rule for fixtures is in `CODING_STANDARDS.md` under Tests: finish every child write before the test can kill the reader, and read all child output in every phase.
- When a test shows a process or group ended that the code under test should not have signalled, look at how the fixture's child could have died by itself (SIGPIPE, a closed pipe, a read that ended) before suspecting the code under test.
