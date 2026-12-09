---
title: The relay's Close means something different in each invocation window
date: 2026-12-09
category: logic-errors
module: live relay
problem_type: logic_error
component: service_layer
symptoms:
  - "A first design gave Close one rule for every window: a body whose EOF came after Close is an exchange, a short body is an incomplete refusal"
  - "Review found server starts handled like tool windows, which dropped main's classification by the relay's own state"
  - "A build exempted tool and engine windows from the read-error refusal, a silent regression from main"
  - "In replay, a body finished after Close was cut as cut_by_engine; the first fix turned the before-Close cut into a bound and held Close up to the whole bound"
root_cause: logic_error
resolution_type: code_fix
severity: high
tags: [relay, live-grading, replay, ql34, close, invocation-window, cancellation, refusal]
---

# The relay's Close means something different in each invocation window

## Problem

Pull request #60 settled when a subject has finished sending a request (QL34; collection 1.2 errata E-3, finding FL-7). The first design treated the Close of an invocation window as one event with one rule, and assumed replay would follow live. Reviews found the single rule wrong for three of the four window kinds and for replay.

## Root cause

The four window kinds differ in two ways that the rule depends on: whether Close cancels the segment's context, and whether Close reserves a refusal for a read still open.

| Window | Close cancels the segment | Close reserves or cuts an open read | A short body after Close |
|---|---|---|---|
| CLI invocation | yes | reserves; EOF later releases it | incomplete refusal, or an exchange if EOF came |
| Server start (`Server` set, `Tool` false) | yes | reserves, from the relay's state at Close | incomplete refusal when the read was not clean before Close, even if the body later crosses the size bound |
| Tool call | no | neither | a read error is an incomplete refusal |
| Engine window | no | neither | a read error is an incomplete refusal |

`closeReads` in `internal/relay/subject.go` returns at once for tool and engine windows. The server-start check is `serverIncomplete` in `internal/relay/handler.go`.

Replay adds a fifth case. Match ran under the segment-cancelled context, so a body that finished after Close was cut before it could be matched.

## Solution

- **Server start:** keep reading, but classify by the relay's state recorded at Close (`closed && !cleanBeforeClose`), not by what the body later does.
- **Tool and engine windows:** Close neither reserves nor cuts. A read error there stays an incomplete refusal, as on main. `TestSubjectWindowReadError` fails if a tool or engine exemption comes back.
- **Replay:** Match's parent context depends on when the read finished. A read that finished after Close (`reading.closed`) runs Match under a context the segment does not cancel. A read that finished before Close keeps the segment-cancelled context, so a later Close still gives `cut_by_engine`. Two alternatives failed. Keeping the cancelled context always cut finished bodies. Using the uncancelled context always turned the before-Close cut into a bound and held Close up to the whole bound. `TestSubjectReplayBeforeClose` and `TestSubjectReplayAfterClose` pin both sides.

## Prevention

`CODING_STANDARDS.md`, under Live relay, requires any change to Close, cancellation or a finished read to be decided and tested per window kind and per mode. Before such a change, fill in the table above for the new behaviour, one row per window and one for replay. Write a test that fails under each row's own mutant.
