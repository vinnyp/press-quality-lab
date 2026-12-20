# Steering collection specification 1.0: errata and notes

The files in `steering-collection-1.0/` are sealed and are not edited. LS0 (`steering-rules.md`) lets an erratum make only an editorial correction, one that changes no verdict, stop, exit code, stored byte or stated plan; any other change is a new version in a new folder, ratified by the owner. This is the dated note for corrections and notes on version 1.0. The seal note is `steering-collection-1.0-seal.md`.

Nothing here changes a rule of 1.0, a public case, or what the engine records or exits with for any case of the corpus. Where an entry and a binding rule appear to differ, the rule is right.

The specification was sealed on 2026-12-16.

## 2026-12-16

### E-1. The private half's expected records, corrected

The seal note gives the private half's digest at the seal as `24b907f13eb5358b4e6a6f42d88d1c2dc0b38a16e459eee3c1b1cb1c2c4c29bf`, over 198 files. After the corrections below it is `e5591464e4ad2185259a1d89b14ecf7e29a8daa6e22af7c94980dbfd679fb737`, over 194 files, by the same recipe: the SHA-256 of the `shasum -a 256` lines of every file under its `cases/` and `catalogue/`, sorted by path. The private half now holds 47 cases (41 in steering format and 6 conformance 1.3 derivation-only cases) and its catalogue of 73 seeded mistakes.

**How they were found.** The re-check recorded in the seal note runs the kit's runner checks over each private case and validates the conformance 1.3 cases against 1.3's case schema. It never runs the engine on a case, so it cannot see an expected record that the engine, following 1.0's text, does not produce. Scoring the private half against the merged build (plan U22) ran every private case through the engine, and the engine disagreed with two groups of expected records. In the first group the engine follows the text and the expected records do not; in the second, no engine could match the expected outcome:

1. **LS35, 5 conformance 1.3 cases.** Each case requests a live scope that names steering, and its run is refused or ends before the plan is stated. LS35 puts `steering` in the report of every such run, `null` here, and 1.3's QL60 report carries it. The expected reports left the member out. It was added.
2. **1 conformance 1.3 case.** The case expected an outcome that 1.3's case format cannot express, so no engine could match it. It was removed. Its catalogue entry now names no case; a public engine test still catches the mistake it seeds.

No catalogue entry changes which mistake it seeds, and no remaining case changes its purpose.

The owner approved these corrections on 2026-12-16.

### E-2. An earlier pool's `judged` in a run whose judge does not run

LS36's steering lines list "each earlier pool of a prompt in the file that the run does not judge" with ` not judged`. Read alone, the phrase could cover every earlier pool of a run whose judge does not run: the plan-only run, a run refused after the plan is stated and an `interrupt` stop. The binding text fixes the other reading, and the kit's oracle agrees. LS36 labels as not judged "each one LS10 left out", and `json-shapes.md` §23, which binds as part of LS34, makes an earlier pool's `judged` `false` "when LS10 left the pool out". The oracle computes LS10's kept set in every run with a frozen list, these included. An earlier pool that fits under LS10's bound is `judged: true` and gets no ` not judged` line, whether or not the judge runs. A stop with no frozen list arises only in a first run (LS31), which runs no trial and stores no pool (SR30 in `readings.md`, LS40, LS45), so it lists no earlier pool.

Before pull request #75, the engine computed LS10's kept set only just before the judge, so every earlier pool in a run whose judge does not run was listed as not judged. No public case has such a pool; a private plan-only case does. Pull request #75 computes the kept set in every run with a frozen list, as the oracle does.

Earlier the same day the owner had ruled, on a question that quoted only LS36, that a plan-only run judges no earlier pool. Once LS36's other clause, §23 and the oracle were put to the owner, the owner withdrew that ruling on 2026-12-16 and ruled that `judged` follows LS10 in every run, as the oracle computes. The private case's expected result is again the one the oracle gives, and the kit's own checks find no difference between them.

**A store no run makes.** A store that holds pools but no frozen list cannot come from a run (LS31, LS40); engine tests build one by hand. On such a store the oracle builds no prompt checks, so besides the earlier-pool lines it lists every stored pool in §21's form as not judged. LS7 puts one prompt check for each prompt of the file in every live steering run's required set, and the engine follows LS7, listing only pools of prompts no longer in the file. No case reaches this input, so the difference changes no case. It is recorded here and was reported to the owner with the pull request that adds this entry, not settled in the engine.

## 2026-12-17

The entries below record the owner's readings of 2026-12-17 for five inputs that the sealed text does not decide on its own. Phase 7's second pull request found them while building the trial loop. Each entry names the input, the readings and the one the engine follows.

### E-3. A relay fault on a trial's segment outside a tool call

A request on the trial's relay segment can fail inside the relay itself: the relay could not build the upstream request, or could not hand over the exchange's report. The relay keeps running, so `relay_failure` (the relay ends, or sends a message `pql` cannot read) does not apply. The subject sees an answer the API never gave. Inside a tool-call window such a fault fails the gateway's call and is `gateway_failure`; in the lifetime window (LS25), outside every call, LS30 names no row. The readings were `gateway_failure`, no row, or a run-level fault after conformance 1.3 QL36. The owner chose `gateway_failure`: the gateway's subject was not served as the API would serve it. Like any trial row after the prompt, it stops the trial at once when `pql` learns of the fault (LS30, "Stop at once").

### E-4. The stop kind when `request_bound` and an earlier run-level row hold together

LS31's order puts `request_bound` before `run_error`. LS30's row order puts `claude_credential_seen` and `relay_failure` before `request_bound`, and the kit's oracle derives the stop from the trial's errored row alone (`errored_row` and `trial_stop` in `oracle.py`), so a trial holding `relay_failure` and `request_bound` stops the run as `run_error`. The owner chose the oracle's reading: LS31's order applies to the stop kinds of the trial's errored row. The engine follows the oracle.

### E-5. An operator interrupt after a trial has its end

LS30 gives `operator_interrupt` for "an operator interrupt reaching `pql` during the trial". An interrupt can arrive after the agent has reported its end, while `pql` is still stopping Claude Code and the subject's server. The readings were that teardown is part of the trial, so the trial is errored, or that it is not. The owner chose the second: a trial whose end is fixed keeps that end and is stored, and the run stops with the stop kind `interrupt` (LS31). An interrupt before the end is `operator_interrupt` as before.

### E-6. A helper that disconnects before the trial's end

The gateway's helper can close its connection cleanly during a trial and not connect again. Claude Code then has no tools for the rest of the trial. LS24 makes a second connection `gateway_failure`, and LS30's `gateway_failure` covers a gateway that fails to serve a request; neither names a connection that simply ends. The readings were no row, so the trial is scored on what the agent did without its tools, or `gateway_failure`. The owner chose `gateway_failure`: the agent lost its tools for a reason on the harness side. A connection the agent closes after reporting its end is teardown and adds no row.

### E-7. A tool call before the prompt-sent mark

LS24 step 7 serves `initialize` and `tools/list` during a launch. LS21 forwards "every other call" without naming a phase, and LS30's `launch_helper` lists other evidence (no correct hello, a refused environment, a second connection). The owner chose LS24's reading: a `tools/call` that arrives before the prompt-sent mark is not sent to the subject, and the launch fails at step 7 as `launch_helper`. No prompt is sent.

### E-8. A helper that closes as Claude Code exits

Claude Code can exit on its own with no final result while its gateway helper, its child, closes its connection at the same moment. E-6 makes a helper lost before the trial's end `gateway_failure`; LS30 makes an exit with no result the end kind `no_result`, row `transcript_truncated`. The owner chose Claude Code's own exit: when the helper's connection ends before the trial's end, `pql` waits up to 5 seconds for Claude Code's own end. If Claude Code reports an end or exits in that time, that end and its rows decide the trial. Only a helper lost while Claude Code is still running after the wait is `gateway_failure` under E-6.

### E-9. A helper that disconnects during the launch

A helper can send a correct hello and then close its connection before the prompt-sent mark. Claude Code would then receive the prompt with no tools. The owner chose E-6's reasoning: the launch fails at LS24 step 6 or 7 as `launch_helper`, and no prompt is sent. When Claude Code's own launch fails with a row of its own, that row is recorded and the helper's close adds nothing: `pql` cannot tell a helper that closed first from one the driver closed while cleaning up its failed launch (owner, 2026-12-17).

### E-10. A relay fault during the launch

E-3 decides a relay fault on the trial's segment after the prompt. Before it, LS30 has three launch rows that could apply. The owner chose the row of the LS24 step in progress when the fault arrives: `launch_relay` during step 2, `launch_subject` during step 3, and `launch_helper` from step 4 until the prompt-sent mark. The grade's request bound is not a relay fault in this sense: reached before the mark, it stays `launch_helper` at every step.

## The live driver (phase 7)

The entries below record the owner's readings for the live Claude Code driver, the work of phase 7. Each names the input, the readings and the one the engine or its test runner follows. None changes a rule of 1.0 or an expected result of a public case.

### E-11. Copying Claude Code when it is an app bundle (2026-12-16)

LS15 says `pql` copies the resolved file, digests the copy and runs every trial from it. The rule was written from a probe of Claude Code 2.1.346, a single file. From 2.1.347 on, Claude Code on macOS is a signed app bundle. Checked on macOS 27.2 on 2026-12-16 with `--version` alone: 2.1.347, 2.1.349 and 2.1.351 each run in place and from a copy of the whole bundle, and a copy of the executable alone is killed by the system's signature check. The readings were to copy the executable alone, which fails every launch on a current install; to run the installed file in place, which contradicts "every trial runs the copy"; or to copy the whole bundle. The owner chose the third: when the resolved executable sits inside an app bundle, `pql` copies the whole bundle into the staging directory and runs the copied executable. The plan states the installed executable's path and digest and each launch record the copy's, as LS15 and LS39 say; the digest is always the executable's.

### E-12. The helper's declared credential variable (2026-12-16)

LS17 makes the gateway's helper refuse to start when its environment holds the Claude credential's declared variable, but LS16's list of the helper's arguments does not say how the helper learns that name. The engine passes it as one more argument, `--credential-env` followed by the name. The helper receives the name, never the value.

### E-13. A cost inside a result `pql` cannot classify (2026-12-16)

LS29 read alone would charge the cost a `result` event reports. Case 111 expects a `result` event that `pql` cannot classify (`transcript_unclassified`) to count its cost as not reported. The engine follows the case: a cost inside such an event is not reported.

### E-14. The transcript's `stdin` channel (2026-12-16)

json-shapes §22 read alone would store under `stdin` everything `pql` writes to Claude Code, its control requests included. The cases expect one `stdin` line holding the prompt's text and none of the control requests. The engine follows the cases.

### E-15. Departures the corpus runner makes from the corpus as sealed (2026-12-16)

These change how the test runner feeds or compares a case, never what the engine records:

- Cases 238, 239, 241, 243 and 244 need behaviour the sealed synthetic subject does not have: a second upstream call, an oversized error, or a session credential its API issues. The runner supplies it from test code. Cases 238 and 244 expect a credential to be masked that their subject files do not declare; the runner declares the response part that issues it in its temporary copy of the subject file, and the call's result in case 244 holds no credential.
- 41 cases expect a stored transcript holding the capture's fixed control request ids, while LS18 makes each id fresh and random. The runner first checks that every stored id has LS18's form, is used once and matches its request, then puts the capture's id in its place in the output only, and recomputes the transcript's digest and byte count. The same replacement applies to a tombstone's digest, computed from the transcript the step before left.
- Case 115 expects 4,096 calls to be handled after LS30 says `pql` stops Claude Code at once. The engine follows LS30. The runner compares everything in the case's expected result except the call log, the record's cap-refusal count and its scorecard line, and the store digest; an engine test covers the 4,096 bound with calls still in flight at the stop.
- Case 148 expects a build with no live agent. The runner gives it conformance 1.3's `live-agent=none` seam, which exists for that state.

### E-16. The synthetic subject's tool count in the phase-7 cases (2026-12-18)

Each of the 64 phase-7 cases sets `form_config.tool_count` to 48, while its `listing.json` and the capture it replays hold 47 tools, the last `synthetic_000046`. The oracle cuts the listing down to `tool_count` and never extends it, so it computes every expected value from 47 tools; a subject serving 48 would make every case stop with `condition_changed`. The owner chose the listing: in its temporary copy of each phase-7 case, the corpus runner sets the subject's tool count to the number of tools the case's listing holds, in the fixture and in any step edit that sets `form_config`.

### E-17. What the 64 MiB stream bound counts (2026-12-18)

LS32 counts "the stream's bytes" toward the 64 MiB bound without saying where the count starts, and LS18 calls a control reply a stream line, so the launch's control replies could count. The oracle counts only the stream after the prompt-sent mark (LS24 step 9): it keeps the control replies apart and starts its count at zero with the first line after the prompt. The owner chose the oracle's reading: the bound counts the stream from the prompt-sent mark on, each line with its line ending, and the control replies count toward neither the bound nor the transcript's stream bytes.

### E-18. An `assistant` or `user` event `pql` cannot read (2026-12-18)

LS30 gives `transcript_truncated` for a stream line that is not one JSON object, and says nothing of an `assistant` or `user` event that is one but whose `message` or `message.content` has another shape. The owner's rulings follow the oracle where it reads such an event as one with tool results, and otherwise fail closed:

- An `assistant` event whose `message` is not an object, or whose `message.content` is absent, null or not an array, errors the trial as `transcript_truncated` and `pql` stops Claude Code, so no call is classified from a message `pql` could not read.
- A `user` event with no `message`, or whose `message.content` is absent or null, yields no tool results and the trial goes on, as the oracle's pass over `user` events reads it. Any other `user` event whose `message` is not an object or whose `message.content` is not an array errors the trial as above.
- The oracle fails on most of these shapes but reads a few as an event with no blocks: a `user` event whose `message.content` is a number, a boolean, an empty string or an empty object, and an `assistant` event whose `message.content` is an empty string or an empty object. `pql` fails these closed too, a deliberate departure the owner chose for shapes Claude Code does not send.

### E-19. A stdout line the store cannot hold as a value (2026-12-18)

json-shapes §22 stores a stdout line as `value` or `raw`. A line can be one JSON object to the stream parser, which reads it as the oracle does, yet hold something the store's canonical form cannot carry: a duplicate key, a lone surrogate, a number outside binary64, or nesting deeper than 9,999 levels, since the stored transcript line wraps the value in one more level and a reader of the store stops at 10,000. The owner accepted the split: the parser still reads such a line as an object, and the transcript keeps it as `raw`, its masked text.

### E-20. The engine's bound on a reported cost (2026-12-18)

LS29 and the oracle accept any non-negative number as a `result` event's cost. `pql` reads the cost as an exact decimal and bounds the work: a cost whose normalized form needs more than 4,096 digits, or which is non-zero and has an exponent of more than 6 significant digits, is a cost `pql` cannot classify (E-13), so the trial records `transcript_unclassified`. The owner kept both bounds. A cost Claude Code reports never comes near either.

### E-21. How much of a subject's reply the gateway reads (2026-12-19)

LS21 passes back a forwarded call's result, and a JSON-RPC error response, `result_bytes` being the bound on what the agent is given. It does not say how long a line the gateway reads from the subject's server before it can tell which of the two it has, and conformance's QL48 bounds a JSON-RPC message at 1 MiB. Case 243's subject answers with an error response whose message is 1,048,577 bytes, a line that QL48's bound would cut before the gateway could see it is an error response. The owner ruled that steering never applies QL48 to the subject's replies: the gateway reads a subject's reply to a forwarded call up to 16 MiB (16,777,216 bytes) of JSON-RPC message. A longer line is cut. Whether it was an error response cannot be read, so the call's outcome is `too_large`, it gets the result-too-large text, and it counts `subject_faulted`. Within that bound an error response over `result_bytes` is `too_large` and counts `subject_error` (`harness.md` LS21, `readings.md` item 59). Conformance's QL48 bound of 1 MiB is unchanged.

### E-22. How much of Claude Code's standard error `pql` reads and keeps (2026-12-19)

LS17 and LS23 require every stored file to be masked and scanned for credentials, and LS30's `claude_credential_seen` row covers a Claude credential found in Claude Code's output. No clause bounds the total size of Claude Code's standard error. The owner ruled that it has no total byte bound. `pql` scans all of it for the Claude credential as it arrives, so a credential is found wherever in the stream it appears, including across two reads. It keeps at most 1 MiB (1,048,576 bytes) of it, the first bytes, and a separate tail of the last 4 KiB (4,096 bytes), with the scan's overlap, for diagnostics. The trial's time limit (LS16, `trial_timeout_seconds`) bounds the total, since a trial that runs on is stopped at it.

### E-23. A planned Claude Code executable that is gone at run time (2026-12-19)

The plan names the installed Claude Code executable by path and digest (LS21's plan section), and the run copies it after approval. The sealed text gives a copy whose bytes differ the refusal `copy_changed`, but says nothing of an executable that was removed or moved between the approval and the run. The owner ruled that this is a changed copy: `pql` refuses with `copy_changed` (exit 70, QL21), writes the steering lines as for any other refusal, and consumes no approval, as it does for a subject file that is gone. A copy that fails for any other reason while the executable still exists, such as a permission or disk fault, is an engine fault (QE16) with no steering lines.

### E-24. A result event whose cost is `null` (2026-12-19)

LS29 says a `result` event's `total_cost_usd` is "absent or a number not below zero", so read alone a cost of JSON `null` is another type, and the event would be the errored row `transcript_unclassified`. The kit's oracle (`oracle.py`, `capture_cost`) reads `null` as absent. The owner ruled that the oracle's reading stands: a `null` cost is a cost not reported, so the trial is charged its worst case (SR33) and the event is classified by its other fields. `pql` reads it this way, and so does the smoke comparison script, `scripts/compare-steering-smoke.py`. No capture holds a `null` cost.

### E-25. A result event LS29 cannot classify, with subtype `success` and `is_error` true (2026-12-19)

LS30's `model_service` row covers "a `result` event with `is_error` true whose subtype is `success`", and its order rule gives a trial with evidence for several rows the first in the table, which is `model_service` before `transcript_unclassified`. Read alone, a `result` event with that subtype and `is_error` true and another field LS29 cannot read, such as a malformed cost, would take `model_service`. The kit's oracle (`oracle.py`, the `result` branch of its stream reading) gives such an event `transcript_unclassified` only. The owner ruled that the oracle's reading stands: `model_service` applies to a `result` event LS29 can classify, and an event LS29 cannot classify adds only `transcript_unclassified`, with the end kind `harness_stop` and no reported cost (E-13). Other events in the same trial still place their own rows: a `<synthetic>` assistant message or an `api_retry` event still adds `model_service`. `pql` and the smoke comparison script read it this way.
