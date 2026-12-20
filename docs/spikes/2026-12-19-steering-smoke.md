# Steering smoke runs: criteria and checklist, 2026-12-19

This note fixes, before any money is spent, what each smoke run of phase 7 must show and how each finding is classed. Phase 7's plan is `docs/plans/2026-12-16-2219-feat-live-claude-code-driver-plan.md`: DR8 to DR14 and DR22 define the runs, and U23 and U24 carry them out. The phase-close record reports each item below in one of the four classes defined next, and names its evidence: a launch or trial of smoke 1 or smoke 2, or the four starts of the compatibility check (`docs/spikes/2026-12-17-claude-code-compatibility.md`).

The results of both runs, classed by these criteria, are in `docs/spikes/2026-12-20-steering-smoke-results.md`.

The rules are the sealed steering collection specification 1.0 (`docs/specs/steering-collection-1.0/`) and conformance collection specification 1.3. Where this note and a specification differ, the specification governs. A contradiction of the sealed text stops the phase for the owner's ruling (DR14); this note does not settle it.

## How a finding is classed

- **Confirmed:** the stored evidence of at least one launch or trial shows the behaviour, and none shows the opposite.
- **Contradicted:** at least one launch or trial's stored evidence shows the opposite. Every contradiction is listed with the launch it came from.
- **Not observed:** the store can show the behaviour, but no launch or trial reached the situation. The record gives the count it looked at, so "not observed in 32 trials" is a figure, not a pass. An item nothing reached does not keep the phase open (DR13).
- **Not measurable:** nothing `pql` stores can show the behaviour either way. Such an item is named as not measurable before the runs, below, and is never reported as confirmed. A run cannot move an item out of this class. DR13 names the first three classes; this note adds the fourth so that an item no evidence can show is never reported as merely not reached.

**The population is every launch the run made,** not only trials: the trials and launch failures the run's stored record lists (LS34), including a trial that this run's recovery wrote, and every launch the run stopped at its pre-prompt checks, which the record does not list but whose cost counts toward `spent` (LS24). The script cross-checks the record against the store, by launch number as well as by time: a listed launch older than the run's start is a difference, and so is an unlisted launch made after the run started, or numbered above the run's own launches, unless it is a stopped launch. A launch that failed before its prompt (LS30's launch rows, such as `launch_isolation` or `launch_helper`) is not a trial and has no index. Its stored record holds only the row, not the cause, so it cannot be attributed to any item from the store: every launch failure goes to the owner under DR14 with the run's own diagnostic output.

**Evidence** means what `pql` stored: each launch record, process record, prompt-sent mark, masked transcript with its `journal` channel, and observation record, and for smoke 1 the smoke API's request log. The comparison script, `scripts/compare-steering-smoke.py`, checks the store against the transcript and the API log, independently of the engine's code. A figure the script cannot recompute from those files is not used. The script exits with the first of these that applies, in the order 2, 1, 4, 3, 0:

- `0`: no differences, and every launch the run's stored record lists was evaluated. The script never exits `0` without the record (`--record`);
- `1`: differences, each listed;
- `2`: an error, such as a missing or unreadable input, or a failure of the script itself;
- `4`: no differences, but the run holds something this note sends to the owner (DR14). Each is listed under `owner_review`: a trial that ended at the turn limit, the dollar limit or the timeout; a `call_mismatch`, `transcript_unclassified` or `gateway_failure` row, or a call or journal entry left unpaired; any launch failure; Claude Code overshooting its own cost, turn or time limit; an event shape the specification does not name; or, in smoke 1, no write forwarded (DR8);
- `3`: no differences and nothing for the owner, but something in this run could not be evaluated, such as a missing record, a run with no launch, a recovered trial, a launch stopped before its prompt, an errored row the store cannot derive, or a smoke API request the script cannot count (a call that pages through the API's results), or a launch number missing from the run. Each is listed under `incomplete`, and the headline shows both counts.

The script also lists **advisories**, which are not differences: behaviour of Claude Code or the model, such as a call to a tool name the gateway did not serve or a result over 65,536 characters. Each is reported in the record.

Only exit `0` is a clean result. Every item an exit `3` or `4` lists is accounted for in the record before the run counts as compared, and any `owner_review` item, whatever the exit, stops the phase for the owner's ruling.

## Items phase 6 left to the live agent (DR13)

### 1. How Claude Code treats each field the gateway serves

The gateway serves, under LS20, the `initialize` reply (revision `2025-11-25`, the capability `{"tools": {"listChanged": false}}`, the server info, and the served list's `instructions` when present) and one page of `tools/list` carrying each tool's name, description, input schema and `anthropic/maxResultSizeChars` of `65536`. Each field is classed separately.

- **Tool names and the listing.**
  - **Confirmed** when, for every trial, the script's own re-check of the stored isolation replies passes: the `mcp_status` and `get_context_usage` replies Claude Code gave before the prompt (LS18, LS32), held in the trial's transcript, list exactly the served tools, each once, from exactly one connected server named `service`. This does not rely on `pql`'s own check.
  - **Contradicted** by a trial whose stored replies do not list exactly the served tools (the script's `isolation_listing` difference).
  - A `launch_isolation` launch failure leaves the sub-item **not confirmed** for that launch: the store does not keep the failed proof. Like every launch failure, it is an `owner_review` item.
  - Calls to an `mcp__service__` name the gateway did not serve are counted (`unserved_name_calls`) and examined in the record. They are not by themselves a contradiction, since a model can invent a name that Claude Code then rejects.
  - The record states the number of trials re-checked and the number of `launch_isolation` failures.
- **Description and input schema.** **Not measurable.** The store holds what the gateway served and what the model called, not how Claude Code presented the description or schema to the model. A call whose arguments break the served schema is recorded, but it shows the model's choice, not Claude Code's handling.
- **Server `instructions`.** **Not measurable**, for the same reason. Smoke 1's subject serves none.
- **`anthropic/maxResultSizeChars`.** **Not observed** unless a forwarded result is over 65,536 characters. Neither smoke subject is expected to return one. The script measures results in Claude Code's stream, after Claude Code's own handling, so a result Claude Code shortened would read as not reached; the record gives the largest result seen.

### 2. Helper restart and stop signalling

The compatibility check found that Claude Code reported its server `connected` for five seconds after its helper was killed, and started no other helper. It sent no prompt, so it could not show what happens at the next tool call.

- **Whether Claude Code restarts a helper after it exits.** **Not measurable.** The store keeps no record of a helper ending, and a restart leaves no journal entry, so neither a restart nor its absence can be shown. Nothing in either run ends a helper on purpose. The record states, as context only, "no helper was ended by the run, and N launches hold no `gateway_failure`, `launch_helper` or `rejected` call".
- **A second helper connection.** **Not measurable.** A restart is refused, and leaves no journal entry. It shows up only as the errored row `gateway_failure` after the prompt, or the launch row `launch_helper` before it (`harness.md` LS24). Both rows have other causes (a failed request, a bad frame, a missing hello), and the store keeps only the row's name, so neither row can be traced to a second connection from the store. The script reports the histogram of errored and launch rows. The store keeps only the first applicable row of LS30's table, so a trial whose row comes earlier (such as `model_service`) can hide a `gateway_failure`. With no such row, the record states, as context only, "no `gateway_failure` or `launch_helper` row in N launches", where N counts launch failures and trials with no errored row or with a row at or after `gateway_failure` in the table, and gives the number left out. Any such row is an `owner_review` item and goes to the owner with the run's diagnostic output.
- **A helper that ends without a restart, with no call after it.** **Not measurable.** No stored record marks the moment a helper's connection ends.

### 3. Event shapes of `api_retry`, `model_service`, `usage_limit` and `transcript_unclassified`

The parser classes these from stream shapes captured with Claude Code 2.1.346 (LS29, LS30, and errata E-13, E-24 and E-25). A live trial confirms a shape only if the event appears.

- **Confirmed**, per event, when a trial's stored transcript holds the event and the observation record carries the matching row. The script counts each event kind separately: `api_retry` system events, `<synthetic>` assistant messages, rejected rate events, and result events LS29 cannot classify.
- **Contradicted** when a transcript holds an event of one of these kinds that the stored row does not match. An example is a retry event or a `<synthetic>` message in a trial left unerrored, or an unclassifiable result not marked `transcript_unclassified`.
- **Not observed**, per event, when no trial produced it. A healthy subscription and a short run make all four likely to be not observed. That result is recorded per event, with the trial count.
- The script also reports every `(type, subtype)` pair Claude Code wrote after the prompt. A pair outside the shapes the specification and the kit's captures name is listed under `owner_review`, so "not observed" means no such event appeared in any shape, not merely none in a shape the script looks for.

A `transcript_unclassified` row in either run stops the phase for the owner (DR14) until its stored evidence explains it.

### 4. Whether Claude Code forwards a call's arguments unchanged

LS27 pairs the transcript's calls with the gateway journal's entries by name and canonical arguments, both masked.

- **Confirmed** when every call with a non-error `tool_result` and every journal entry is paired, no trial carries the row `call_mismatch`, and for smoke 1 the requests in the smoke API's log match the paired journal entries. A call Claude Code rejected itself (`rejected` or `unsent` under LS27) has no journal entry by definition and does not count against this.
- **Contradicted** by any `call_mismatch` row, by an unpaired journal entry, or in smoke 1 by an API request that no journal entry accounts for, or one that differs from it.
- **Not observed** only if no trial made a forwarded call.

What this measures: agreement between Claude Code's own stream and what reached the gateway. The stream is Claude Code's report of the model's call, not the model's raw output, so the item cannot show a change Claude Code made before writing the stream. In smoke 2 both sides come from `pql`'s store, with no API log as an outside check.

### 5. LS16's limits on the chosen subject

Covered by "Measured limits" below, for smoke 2. That run's figures are published for the run as a whole only (DR11).

## Extra criteria

### 6. Calls that arrive before their line

The gateway can receive a `tools/call` before Claude Code writes the stream line that holds the matching `tool_use` block. The driver reads any waiting output before it forwards a call. The transcript numbers every line on every channel in arrival order (`seq`), so the order is stored.

- **Confirmed** when the script counts at least one paired call whose journal line comes before its stream line, and every such call is paired with no `call_mismatch`.
- **Contradicted** by an unpaired journal entry that arrived before any stream line holding a call of that name, or by a `call_mismatch` traced to such an entry.
- **Not observed** when the count is zero.

### 7. A helper that exits without a restart reads as `rejected`

If the helper is gone and Claude Code does not start another, Claude Code answers the agent's next call itself. LS27 then makes that call `rejected` (an error `tool_result` and no journal entry), and the trial keeps its end.

**Not measurable.** Claude Code also rejects calls for other reasons, and no stored record marks a helper's end (item 2), so a `rejected` call cannot be attributed to a lost helper. The script reports the count of `rejected` calls, as context only. If a trial carries `call_mismatch` with an `unjournaled` call, the record examines it under item 4.

### 8. The time from TERM to exit

The compatibility check measured 12 ms and 71 ms from TERM to exit, as an ordinary exit with code 143. It needed no KILL.

**Not measurable from the store.** The process record holds the process group and its start time only. It does not record when `pql` sent TERM, when Claude Code exited, or whether KILL was sent.

## Measured limits (DR12)

For each run, the record compares these with LS16. It covers every launched trial, errored ones included, and states for each figure how many trials it leaves out and why: recovered trials, trials with no `result` event, and calls with no result line.

| Measure | LS16 limit | Unit | Source |
|---|---|---|---|
| Turns per trial | `turn_limit` 12 | trials | the stream's `result` event |
| Wall time per trial | `trial_timeout_seconds` 1200 | trials | from the prompt-sent mark (`started`) to `ended`, 1 s resolution |
| Cost per trial | `dollar_limit` $0.50 | trials | the `result` event's reported cost; trials ending `timeout`, `no_result` or `interrupt` report none and are counted apart |
| Forwarded calls per tool, read | `per_tool_cap_read` 8 | tool-trial pairs | gateway journal |
| Forwarded calls per tool, write | `per_tool_cap_write` 2 | tool-trial pairs | gateway journal (smoke 1 only) |
| Forwarded calls in all | `all_tools_cap` 24 | trials | gateway journal |
| Call latency | `call_bound_seconds` 30 | calls | stream timestamps, from the `tool_use` line to its `tool_result` line; calls that reached the gateway before their line (item 6) are reported apart |
| Result size | `result_size_chars` 65536, `result_bytes` 1048576 | calls | masked results in the transcript |

- A limit no measured trial or call reached is reported as not contradicted in that many, in its unit, with the largest value seen.
- **Call latency is an upper bound.** It comes from Claude Code's stream, so it includes Claude Code's own time. An upper bound over 30 s is reported, but it is not a breach, because it may be Claude Code's time and not the call's. A negative interval is reported as a difference, since it would show the timestamps are not upper bounds. A call with no result line gets a lower bound instead (from its `tool_use` line to the trial's end), reported apart.
- Write latency comes from the smoke API on loopback, so the latency of a real write is reported as not observed.
- A trial that ends at the turn limit, the dollar limit or the timeout stops the phase for the owner's ruling (DR14), whatever its cause.
- If no trial of smoke 1 forwards a write, the write limits are reported as not observed, and the script lists `no_write_forwarded` for the owner, who rules on whether to run again (DR8).

## Checklist for each run

Before the setup run, and again before the smoke run:

1. **Build, with its controls.** The released `pql` and `pql-relay` are built from one commit on `main`, which the record names, and that commit's CI is green. CI runs the controls: `TestSmokeRehearsalReleased` runs a whole rehearsal through the released binaries with the fake Claude Code and the smoke API, and requires the comparison script to report it clean and complete (exit `0`). `check.sh` runs the script's own tests, which plant a known fault for each rule and require it to be reported.
2. **Credential.** The subject file's credential variable is set to the Claude subscription token in the shell that runs `pql`. The plan-only run behind the approval printed no line saying the variable is unset or empty, so the approval is bound to that credential (LS44).
3. **Claude Code.** The bundle kept by the compatibility check (Claude Code 2.1.351, executable digest `d316f179…d6a4`) comes first on `PATH`. The plan states that version and digest. A plan naming any other version stops the run until the owner decides.
4. **Subscription.** The owner confirms the subscription has room for the run's most launches, as the plan states them, and that no other session is using it heavily.
5. **Machine.** There is free disk space for the trial store and the run's one copy of the Claude Code bundle, about 315 MB, which `pql` stages after the approval (LS15). The machine has no managed Claude Code policy.
6. **Smoke 1 only.** The smoke API is running, still on the port the subject file names, and its log is growing only with this run's requests.
7. **Approval.**
   - Smoke 1: the plan matches DR8, with two prompts at 16 declared trials, the read and write tools live-safe, and cap 15.
   - Smoke 2: the owner has seen the prompt, the tools the agent can call with their declared effects, and `subject_calls_max` from the plan stated after the setup run (DR9).
   - Both runs use the scope `steering` alone and `claude-sonnet-5-5`, and stay within 63 trials in all, replacements included (DR10).

After each smoke run (the setup run, which launches nothing, is not compared):

- **Compare.** Run the comparison script on the trial store's namespace directory, with the run's stored record (`--record`, the JSON file `pql` keeps beside the trial store's `steering` directory, not the report on standard error; required for a clean result; its lists of trials and launch failures choose the launches compared, and its `steering.spent` is checked) and the run's start time (`--since`, which leaves earlier requests out of the API log). Take `--since` in UTC immediately before starting that smoke run's `pql` command, never from an earlier run, and compare the store in place, not a copy: a copy resets the file times the script reads for stopped and failed launches.
  - Smoke 1: `--smoke 1 --api-log <log> --write-tool create_item`.
  - Smoke 2: `--smoke 2 --no-api-log --no-write-tools`, since only read-only tools are live-safe.
  - Keep its output with the run's evidence outside the repository. Account for every `incomplete` and `owner_review` item; any `owner_review` item stops the phase for the owner (DR14).
- **Errored trials.** Check every errored trial against its stored evidence; one that cannot be explained stops the phase (DR14). Every launch failure is an `owner_review` item and goes to the owner with the run's diagnostic output.
- **Publishing.** For smoke 2, publish only whole-run figures (the script's `--public-summary`): counts, reported and charged cost, and the Claude Code version. Publish no subject name, tool names, tool count, prompt, arguments, results or local paths (DR11).
