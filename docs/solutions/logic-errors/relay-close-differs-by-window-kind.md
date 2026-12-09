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
  - "In replay, a body that finished after Close was cut before Match could decide it; the first fix turned the before-Close cut into a bound and held Close up to the whole bound"
root_cause: logic_error
resolution_type: code_fix
severity: high
tags: [relay, live-grading, replay, ql34, close, invocation-window, cancellation, refusal]
---

# The relay's Close means something different in each invocation window

## Problem

Pull request #60 settled when a subject has finished sending a request. That is QL34 in collection 1.2, with the owner's ruling recorded as errata E-3 and the finding as FL-7. The first design treated the Close of an invocation window as one event with one rule, and assumed replay would follow live. Reviews found the single rule wrong for three of the four window kinds and for replay.

## Root cause

The window kinds differ in three ways that the rule depends on:

- whether Close cancels the segment;
- whether Close reserves a refusal for a read still open;
- whether the subject's process ends with the window, so that a later EOF proves the body was finished.

CLI invocations and server starts agree on the first two and differ only on the third. That third difference is why server starts cannot follow CLI invocations.

| Window | Close cancels the segment | Close reserves a refusal for an open read | Process ends with the window | A request still open at Close |
|---|---|---|---|---|
| CLI invocation | yes | yes; a read that ends without error releases it | yes | a read error is an incomplete refusal. Crossing the size bound is a 413 bound exchange. Otherwise a foreign credential gets 403 and an injected stimulus gets its status; a request that would be forwarded is closed as QL34 closes one (`cut_by_engine`). |
| Server start (`Server` set, `Tool` and `Engine` false) | yes | yes, from the relay's state at Close | no | incomplete refusal unless the read had reached EOF before Close, even if the body later crosses the size bound |
| Tool call | no | no | no | a read error is an incomplete refusal |
| Engine window | no | no | n/a (the engine sends the request) | a read error is an incomplete refusal |

`closeReads` in `internal/relay/subject.go` returns at once for tool and engine windows. The server-start check is `serverIncomplete` in `internal/relay/handler.go`. Close cuts no subject read in any window. Apart from QL32's bounds, only Stop, which cancels the grade, cuts an open read.

Replay differs as well. Match ran under the segment-cancelled context, so a body that finished after Close was cut before Match could decide it. As a result, `unmatched`, a foreign credential and an injected recording were never decided.

## Solution

- **Server start:** keep reading, but classify by the relay's state recorded at Close (`closed && !cleanBeforeClose`), not by what the body later does.
- **Tool and engine windows:** Close does not reserve. A read error there stays an incomplete refusal, as on main. `TestSubjectWindowReadError` fails if a tool or engine exemption comes back.
- **Replay:** Match's parent context depends on whether the read was still open in the handler at Close (`reading.closed`).
  - Open at Close: Match runs under a context the segment does not cancel. E-3 then decides the request as live does. `unmatched` gets 503. A foreign credential gets 403. An injected recording keeps its class. Any other request is closed as QL34 closes an open exchange (`cut_by_engine`), and the recorded answer is not forwarded.
  - Finished before Close: Match keeps the segment-cancelled context, so a later Close still gives `cut_by_engine`.

  Two alternatives failed. Keeping the cancelled context always meant Match never decided a body that finished after Close. Using the uncancelled context always turned the before-Close cut into a bound and held Close up to the whole bound. `TestSubjectReplayBeforeClose` and `TestSubjectReplayAfterClose` pin both sides.

## Prevention

`CODING_STANDARDS.md`, under Live relay, requires any change to Close, cancellation or a finished read to be decided and tested for each window kind, plus replay. Before such a change:

1. Fill in the table above for the new behaviour: one row per window kind, plus one for replay.
2. Check each row against QL34 and E-3.
3. Write a test that fails under that row's own mutant.
