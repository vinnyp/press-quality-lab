---
title: A live CLI subject started before the relay acknowledged its Open
date: 2026-12-08
category: integration-issues
module: live command source and relay
problem_type: runtime_error
component: service_layer
symptoms:
  - "Linux CI `cases` failed once on a walking-corpus row (case 384): the canary check came out `stimulus_status`, not measured"
  - The same row passed on macOS and on CI reruns
root_cause: concurrency
resolution_type: code_fix
severity: high
tags: [relay, live-grading, race, acknowledgement, open-frame, ci-only, timeout]
---

# A live CLI subject started before the relay acknowledged its Open

## Problem

`(*liveCommandSource).Invoke` in `cmd/pql/live_source.go` wrote the relay's `Open` frame and started the CLI subject straight away. The relay (`cmd/pql-relay`) reads frames in one loop while its HTTP server runs in parallel. So the subject's first request could reach the relay before `handler.Open` had installed the invocation's segment. The relay then refused the request as an unknown segment (QL29, status 400) and could not attribute it. Nothing voided the invocation, because the relay's list of running invocations did not hold it yet. The check was then judged on a run with no exchange. That is a wrong grade, not a flaky test.

## Symptoms

- One CI failure: the canary arm of case 384 graded `stimulus_status`, scored as not measured.
- It did not repeat on macOS or on reruns. Earlier `cases` failures had been read as flakes.

## What Didn't Work

- Treating the failure as a flaky test and rerunning. A rerun passes because the window is a few milliseconds wide. Meanwhile the defect was still live in real grades, where it could give a check a false failure as well as "not measured".

## Solution

Delay the relay's handling of `Open` by 12 ms or more and the failure happens on every run. That confirmed the cause. The MCP path already waited for the relay's acknowledgement (`openMCPReady`); the CLI path never had the wait.

The fix:

- Every `Open` goes through `openReady` (`cmd/pql/live_mcp.go`). It sets `frame.Acknowledge` and waits for the relay's `EngineResult` before the subject starts. The relay acknowledges every `Open` right after `handler.Open`.
- The wait has its own bound, `liveOpenBound`. Review found that sharing `liveRelayBound` made the `hang` fault row, which shortens that bound to 50 ms for a Close that never answers, depend on how fast the acknowledgement arrived.
- A timeout on the wait calls `RelayClient.EndOnTimeout`, which `Close` also uses. It classifies the timeout as a relay end and aborts the relay. Before this, it returned a bare deadline error, and the store reported `RelayFault:false, Complete:true`.

Tests (`TestLiveSourceRelayFaults` in `cmd/pql/live_fault_process_test.go`):

- `open_ready`: the fake relay waits 2 s, writes a marker, then acknowledges. The subject prints `observed` only if the marker exists. Taking the wait out of `Invoke` fails this row and no other.
- `noack`: the relay never acknowledges. The row expects a relay fault, an incomplete run, and a subject that never started.
- `end_after_ack`: the relay exits after acknowledging, while the subject runs. `Invoke`'s own error carries the relay fault.

## Why This Works

The acknowledgement is sent after the segment exists. So once the engine has it, every request the subject makes finds its segment. A pipe write only says the frame is queued, not that the reader has acted on it.

## Prevention

`CODING_STANDARDS.md`, "Live relay": tell a concurrent peer, wait for its acknowledgement on a dedicated bound, then start whatever talks to it, and classify an acknowledgement timeout as a peer fault. A failure that comes out "not measured" only on a loaded Linux runner is worth reproducing with an injected delay before it is called a flake.

Still not covered: no deterministic test checks the relay's own order, acknowledging only after `handler.Open`. Swapping the two is caught only if a delay is added between them.
