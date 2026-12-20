# Steering smoke runs: criteria and checklist, 2026-12-19

This note fixes, before any money is spent, what each smoke run of phase 7 must show and how each finding is classed. Phase 7's plan is `docs/plans/2026-12-16-2219-feat-live-claude-code-driver-plan.md`: DR8 to DR14 and DR22 define the runs, and U23 and U24 carry them out. The phase-close record reports each item below as **confirmed**, **contradicted** or **not observed**, and names its evidence: a trial of smoke 1 or smoke 2, or the four starts of the compatibility check (`docs/spikes/2026-12-17-claude-code-compatibility.md`).

The rules are the sealed steering collection specification 1.0 (`docs/specs/steering-collection-1.0/`) and conformance collection specification 1.3. Where this note and a specification differ, the specification governs. A contradiction of the sealed text stops the phase for the owner's ruling (DR14); this note does not settle it.

## How a finding is classed

- **Confirmed:** the stored evidence of at least one trial shows the behaviour, and no trial shows the opposite.
- **Contradicted:** at least one trial's stored evidence shows the opposite. Every contradiction is listed with the trial it came from.
- **Not observed:** no trial reached the situation. The record says how many trials ran, so "not observed in 32 trials" is a figure, not a pass. An item nothing reached does not keep the phase open (DR13).

Evidence means what `pql` stored: the launch record, the process record, the masked transcript, the gateway journal, the observation record, and for smoke 1 the smoke API's request log. The comparison script (`scripts/compare-steering-smoke.py`) checks the store against the transcript and the API log independently of the engine's code. A figure the script cannot recompute from those files is not used.

## Items phase 6 left to the live agent (DR13)

### 1. How Claude Code treats each field the gateway serves

The gateway serves, under LS20, the `initialize` reply (revision `2025-11-25`, the capability `{"tools": {"listChanged": false}}`, the server info, and the served list's `instructions` when present) and one page of `tools/list` carrying each tool's name, description, input schema and `anthropic/maxResultSizeChars` of `65536`.

- **Confirmed** when every trial's isolation proof passed (LS18), Claude Code addressed the served tools as `mcp__service__<name>`, and no trial is errored for a reason that traces to a served field.
- **Contradicted** when a trial's stream or standard error shows Claude Code rejecting, renaming or ignoring a served field. Examples are a tool missing from its context report, a call to a name the gateway did not serve, or a result cut below `65536` characters.
- **Not observed** for a field no trial exercised. The result-size field counts as exercised only by a result over 65,536 characters; neither smoke subject is expected to return one, so that field is likely to be not observed.

### 2. Helper restart and stop signalling

The compatibility check found that Claude Code reported its server `connected` for five seconds after its helper was killed, and started no other helper. It sent no prompt, so it could not show what happens at the next tool call.

- **Confirmed** when, in every trial in which the helper's connection to the gateway ended before Claude Code exited, the gateway's own connection record shows the end, and the trial ended as LS29 and LS30 place it.
- **Contradicted** when a helper reconnected during a trial (LS24 refuses a second connection), or when a trial in which the helper had gone reached a stored end that LS29 and LS30 do not place.
- **Not observed** when no helper ended early. This is the expected result, since nothing in either run kills a helper.

The criterion "a helper that exits without a restart reads as `rejected`" is part of this item: see the extra criteria below.

### 3. Event shapes of `api_retry`, `model_service`, `usage_limit` and `transcript_unclassified`

The parser classes these from stream shapes captured with Claude Code 2.1.346 (LS29, LS30). A live trial confirms a shape only if the event appears.

- **Confirmed**, per event, when a trial's stored transcript holds the event and the observation record carries the matching row or evidence (`model_service`, `model_service:retry`, `usage_limit`, `transcript_unclassified`).
- **Contradicted** when a transcript holds an event of one of these kinds that the parser missed or misplaced. An example is a `<synthetic>` assistant message, a retry event or a rejected rate event that left the trial unerrored, or a result the parser could not class that it did not mark `transcript_unclassified`.
- **Not observed**, per event, when no trial produced it. A healthy subscription and a short run make all four likely to be not observed. That result is recorded per event, with the trial count.

A `transcript_unclassified` row in either run stops the phase for the owner (DR14) until its stored evidence explains it.

### 4. Whether Claude Code forwards a call's arguments unchanged

LS27 pairs the transcript's calls with the gateway journal's entries by name and canonical arguments, both masked.

- **Confirmed** when every forwarded call in every trial is paired, no trial carries the row `call_mismatch`, and for smoke 1 the arguments in the smoke API's log match the paired journal entry's arguments.
- **Contradicted** by any `call_mismatch` row, or by an API request whose arguments differ from the journal entry it belongs to.
- **Not observed** only if no trial made a forwarded call.

### 5. LS16's limits on the chosen subject

Covered by "Measured limits" below, for smoke 2. That run's figures are published for the run as a whole only (DR11).

## Extra criteria

### 6. Calls that arrive before their line

The gateway can receive a `tools/call` before Claude Code writes the stream line that holds the matching `tool_use` block. The driver reads any waiting output before it forwards a call.

- **Confirmed** when the record counts the calls whose journal arrival preceded their stream line, and every such call is paired with no `call_mismatch`. A count of zero leaves this item not observed rather than confirmed.
- **Contradicted** by a `call_mismatch`, or by an unpaired journal entry, that traces to an entry arriving before its line.

### 7. A helper that exits without a restart reads as `rejected`

If the helper is gone and Claude Code does not start another, Claude Code answers the agent's next call itself. LS27 then makes that call `rejected` (an error `tool_result` and no journal entry), and the trial keeps its end.

- **Confirmed** when such a trial stores the call as `rejected` and is not errored for it.
- **Contradicted** when such a call is stored as `unjournaled` (a `call_mismatch` row), or Claude Code started a second helper.
- **Not observed** when no helper ended early. This is the expected result.

### 8. The time from TERM to exit

The compatibility check measured 12 ms and 71 ms from TERM to exit, as an ordinary exit with code 143. It needed no KILL.

- **Confirmed** when every trial that `pql` stopped by signal exited after TERM without KILL. The record gives the largest time seen.
- **Contradicted** when any stop needed KILL, or left a process in Claude Code's group.
- **Not observed** when no trial was stopped by signal, because every trial ended on its own result.

## Measured limits (DR12)

For each run, over every launched trial including errored ones, the record compares these with LS16:

| Measure | LS16 limit | Source |
|---|---|---|
| Turns per trial | `turn_limit` 12 | the `result` event's turn count |
| Wall time per trial | `trial_timeout_seconds` 1200 | launch and end times in the stored records |
| Cost per trial | `dollar_limit` $0.50 | the `result` event's reported cost |
| Forwarded calls per tool, read | `per_tool_cap_read` 8 | gateway journal |
| Forwarded calls per tool, write | `per_tool_cap_write` 2 | gateway journal (smoke 1 only) |
| Forwarded calls in all | `all_tools_cap` 24 | gateway journal |
| Call latency | `call_bound_seconds` 30 | stream timestamps, from the `tool_use` line to its `tool_result` line |
| Result size | `result_size_chars` 65536 and `result_bytes` 1048576 | masked results in the transcript |

- A limit no trial reached is reported as not contradicted in that many trials, with the largest value seen.
- Call latency from stream timestamps includes Claude Code's own overhead, so it is an upper bound on the subject's time.
- Write latency comes from the smoke API on loopback, so the latency of a real write is reported as not observed.
- A trial that ends at the turn limit, the dollar limit or the timeout stops the phase for the owner's ruling (DR14), whatever its cause.
- If no trial of smoke 1 forwards a write, the write limits are reported as not observed, and the owner rules on whether to run again (DR8).

## Checklist for each run

Before the setup run, and again before the smoke run:

1. **Build.** The released `pql` and `pql-relay` are built from one commit on `main`, which the record names.
2. **Credential.** The subject file's credential variable is set to the Claude subscription token in the shell that runs `pql`. The plan-only run behind the approval printed no line saying the variable is unset or empty, so the approval is bound to that credential (LS44).
3. **Claude Code.** The bundle kept by the compatibility check (Claude Code 2.1.351, executable digest `d316f179…d6a4`) comes first on `PATH`. The plan states that version and digest. A plan naming any other version stops the run until the owner decides.
4. **Subscription.** The owner confirms the subscription has room for the run's most launches, as the plan states them, and that no other session is using it heavily.
5. **Machine.** There is free disk space for the trial store and the run's one copy of the Claude Code bundle, about 315 MB, which `pql` stages after the approval (LS15). The machine has no managed Claude Code policy.
6. **Smoke 1 only.** The smoke API is running, still on the port the subject file names, and its log is growing only with this run's requests.
7. **Approval.** For smoke 1, the plan matches DR8: two prompts at 16 declared trials, the read and write tools live-safe, cap 15. For smoke 2, the owner has seen the prompt, the tools the agent can call with their declared effects, and `subject_calls_max` from the plan stated after the setup run (DR9). Both runs use the scope `steering` alone and `claude-sonnet-5-5`, and stay within 63 trials in all, replacements included (DR10).

After each run:

- Run the comparison script on the trial store (and, for smoke 1, the API log) and keep its output with the run's evidence outside the repository.
- Check every errored trial against its stored evidence. One that cannot be explained stops the phase (DR14).
- For smoke 2, publish only whole-run figures: counts, reported cost and Claude Code version. Publish no subject name, tool names, tool count, prompt, arguments, results or local paths (DR11).
