# JSON shapes

**What this file holds.** The JSON shape of every object this specification stores, states or reads: the files of the trial store, the `steering` members of the stated plan, the record and the report, the price row, the harness profile's canonical object, and the agent script. Each section binds as part of the rule it names, and the kit's schemas are written from it. Where a rule's prose and a table here disagree, that is a defect to fix, never an override.

**How to read a table.** Each table lists every member of its object. "Req." is "yes" when the member must be present; no member is optional unless the table says so. An object admits no member its table does not list. Types use the names of §20. Arrays keep the order their rule gives and may be empty unless a bound says otherwise.

## 19a. The subject file's `steering` object (LS1 to LS6)

Conformance's subject-file schema holds `steering` as an open object; this table and LS2 to LS6 close it. Types use the names of §20.

| Member | Type | Req. | Value |
|---|---|---|---|
| `steering_version` | `"1.0"` | yes | LS1 |
| `model` | model id | yes | LS2, LS5 |
| `credential` | object | yes | `{"env": string matching ^[A-Z_][A-Z0-9_]{0,63}$, "kind": "subscription"}`, no other member (LS2) |
| `estimate` | decimal | yes | at most `"100"` by decimal value (LS6) |
| `live_safe` | array | yes | 0 to 128 entries `{"tool": tool name, "destructive": boolean}`, no other member, each `tool` once (LS4, LS6) |
| `prompts` | array of subject prompts | yes | 1 to 16, each `name` once (LS3, LS6) |

A subject prompt:

| Member | Type | Req. | Value |
|---|---|---|---|
| `name` | prompt name | yes | |
| `text` | string | yes | 1 to 16,384 bytes of UTF-8, no U+0000 |
| `acceptable` | array of tool name | yes | 1 to 128, each once, sorted by code point |
| `forbidden` | array of tool name | yes | 0 to 128, each once, sorted by code point, no name of `acceptable` |
| `declared_count` | integer, 16 to 100 | no | 40 when absent |

No value anywhere in the object is a conformance placeholder (LS2). The canonical form of the whole object is at most 1 MiB (LS6). The kit's schema expresses every type, enum, pattern and count bound above, except the byte bound on `text`. These rules are the engine's, and reject the file as LS1 says: `estimate` at most `"100"` (a comparison of decimal values); the 16,384-byte bound on `text`; the sort order and disjointness of the two sets; each `live_safe[].tool` once and each `prompts[].name` once (uniqueness of one member across objects); the 1 MiB bound; and the checks against `live.mcp.tools`, `remote_effect` and `live.credentials` (LS2 to LS4).

In every table of this file, a rule that a schema of the kit's keyword subset cannot express (a comparison of decimal values, an order, uniqueness of one member across objects, a byte bound on a canonical form, or a check against another file) is the engine's. The kit's runner checks each such rule on the examples it validates, as the engine would.

## 20. Conventions

| Name | JSON form |
|---|---|
| decimal | a string matching the decimal pattern below: Conformance's decimal, the form of its `steering_cap` and costs. Every dollar amount, cap and price is a decimal, never a JSON number |
| digest | a string matching `^[0-9a-f]{64}$`: a SHA-256 in lowercase hexadecimal |
| count | an integer from 0 to 9007199254740991 |
| positive | an integer from 1 to 9007199254740991 |
| prompt name | a string matching `^[a-z][a-z0-9_-]{0,63}$` (LS3) |
| tool name | a string of 1 to 128 characters matching `^[A-Za-z0-9_./-]+$`, conformance's declared-tool name |
| model id | a string matching `^[a-z0-9.-]{1,64}$` (LS2) |
| served model | `<synthetic>`, `unrecognised`, or a string of 1 to 64 characters from `A` to `Z`, `a` to `z`, `0` to `9`, `.`, `_`, `-` and `:`: a model a message reported, stored as LS27 says |
| version | a string of 1 to 256 characters: a Claude Code version line (LS15) |
| time | a UTC time string matching `^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$` |
| agent | `"claude-code"` or `"scripted"` |
| launch row | one of `launch_interrupted`, `launch_relay`, `launch_subject`, `launch_agent`, `launch_helper`, `launch_isolation` (LS30) |
| errored row | one of `operator_interrupt`, `claude_credential_seen`, `relay_failure`, `request_bound`, `usage_limit`, `recovered`, `model_service`, `transcript_truncated`, `transcript_unclassified`, `permission_mode`, `call_mismatch`, `gateway_failure`, `record_bound` (LS30) |
| counted row | one of `subject_error`, `subject_gone`, `subject_hang`, `subject_faulted`, `upstream_failure`, `relay_refused`, `exchange_bound`, `subject_credential_seen`, `gateway_refusal`, `model_refusal`, `real_home_changed` (LS30) |
| end kind | one of `result`, `turn_limit`, `dollar_limit`, `timeout`, `harness_stop`, `interrupt`, `no_result` (LS29) |
| stop kind | one of `completed`, `cap_reached`, `condition_changed`, `prompt_tool_absent`, `prompt_vacuous`, `model_changed`, `launch_failed`, `run_error`, `errored_in_a_row`, `request_bound`, `interrupt` (LS31) |
| call fate | one of `forwarded`, `undeclared`, `cap`, `past_bound`, `subject_gone`, `subject_faulted`, `too_large`, `rejected`, `unsent`, `unjournaled`: the first seven are the journal's outcomes (LS21, LS22); `rejected` is a call Claude Code rejected before sending it, `unsent` one the trial's end left unsent (LS27), and `unjournaled` a transcript call the journal lacks, which occurs only in a trial whose `errored_row` is `call_mismatch` |

The decimal pattern, which a schema copies as written here:

```text
^(0|[1-9][0-9]*)(\.[0-9]*[1-9])?$
```

Every file of the trial store is one JSON value in canonical form (RFC 8785, UTF-8), except the transcript, which is JSON Lines.

**The 4,096 bound.** An observation record holds at most 4,096 entries in each of `calls`, `upstream`, `events` and `models`. A trial that would pass it in any of them is errored under `record_bound` (LS30): the record keeps the first 4,096 entries of each, in order, and, unless the trial has already ended, `pql` stops Claude Code at once, end kind `harness_stop` (LS30). An entry can pass the bound after the trial ended, as upstream reports read after the end (LS25) can; the end kind then stays the one the trial ended with.

## 21. The trial store's files (LS32)

**The path directory.** The directory named by the SHA-256 of the subject-file path holds `frozen.json`, `pools.json`, the earlier frozen lists and one directory per launch, named by the launch counter in decimal with no leading zero.

**`frozen.json`, the frozen list.**

| Member | Type | Req. | Value |
|---|---|---|---|
| `digest` | digest | yes | the served list's canonical digest (LS12) |
| `recorded` | time | yes | when it was recorded |
| `served` | object | yes | the served list of LS12: `{"instructions": string or null, "tools": [tool, ...]}`, no other member; `tools` holds 0 to 128 tools, sorted by `name`, each `name` once; each tool an object with `name` (tool name) and `_meta` (`{"anthropic/maxResultSizeChars": count}`), and with `description` (string), `inputSchema` (object) and `annotations` (object) only when the subject listed them, no other member. LS12 fails a listing that holds any of these with another type |

Recording a new frozen list first renames the current file to `frozen-<n>.json`, `n` the number of earlier lists plus one, so earlier lists keep their order.

**`pools.json`, the pool sequence counter.** `{"next": positive, "pools": [{"check_id": digest, "condition": digest, "sequence": positive}, ...]}`, no other member in either object; `pools` sorted by `sequence`, each pair of `check_id` and `condition` once, `next` one past the largest `sequence`, `1` when `pools` is empty. A pool's entry is written at step 9 of LS24, immediately before its first trial's prompt-sent mark, so a launch that fails or stops before step 9 takes no sequence number; each `sequence` occurs once. A trial that LS31's `model_changed` moves to its served model's pool (LS32) writes that pool's entry, when it has none, immediately before its observation record; the plan model's pool keeps the entry its mark wrote.

## 21a. The launch files (LS32)

A launch's directory holds `launch.json`, then `process.json`, then `sent.json`, then `transcript.jsonl`, then `observation.json`, each written as LS32 orders.

**`launch.json`, the launch record.** One shape for the whole life of a launch: it is written at step 1 of LS24 with `status` `launched`, and rewritten at most once, by temporary file and rename, to `launch_failed` or `stopped`. It is never rewritten after the prompt-sent mark: a trial's end lives in its observation record. Why one shape: recovery and the scorecard read one file to learn whether a launch failed, stopped or reached its mark, and the rename makes each version whole.

| Member | Type | Req. | Value |
|---|---|---|---|
| `launch` | positive | yes | the launch counter |
| `subject_file` | string | yes | the subject-file path, absolute, links resolved |
| `plan_digest` | digest | yes | the approved plan's digest |
| `prompt` | prompt name | yes | |
| `check_id` | digest | yes | LS8 |
| `condition` | digest | yes | LS11, from the plan's frozen list |
| `declared_count` | integer, 16 to 100 | yes | the prompt's declared count |
| `model` | model id | yes | the plan's model |
| `sampling` | object or null | yes | as the observation record's |
| `subject_digest` | digest | yes | as the observation record's |
| `index` | count | yes | the index the trial would take |
| `worst_case` | decimal | yes | the trial's worst case (LS42) |
| `agent` | agent | yes | |
| `claude_code` | object or null | yes | under `claude-code`, `{"path": string, "digest": digest}` of the copy, no other member, `path` absolute; `null` under `scripted` |
| `status` | `"launched"`, `"launch_failed"` or `"stopped"` | yes | |
| `row` | launch row or null | yes | the row when `status` is `launch_failed`, `launch_interrupted` when recovery wrote it (LS33); else `null` |
| `stop` | `"condition_changed"`, `"model_changed"` or null | yes | the stop when `status` is `stopped`; else `null` |
| `cost` | decimal or null | yes | for `launch_failed` or `stopped`, the cost Claude Code reported, or `null`; `null` while `launched` and under `launch_interrupted` |

The launch record holds every member recovery copies into an observation record (LS33).

**`process.json`, the process record.**

| Member | Type | Req. | Value |
|---|---|---|---|
| `pgid` | positive | yes | the agent's process group id, which is its leader's process id |
| `start` | string, 1 to 64 characters | yes | the leader's start time as the operating system reports it, compared only for equality (LS33) |

The scripted agent runs inside `pql`, so under it no process record is written.

**`sent.json`, the prompt-sent mark.** `{"launch": positive, "index": count, "sent": time}`, no other member; `sent` is when it was written. The trial takes `index` when this file exists, unless LS31's `model_changed` moves it to another pool (LS13, LS32), where it takes that pool's next index when its observation record is written.

## 22. The transcript and the observation record (LS32)

**`transcript.jsonl`.** One JSON object per line, in the order `pql` saw them:

| Member | Type | Req. | Value |
|---|---|---|---|
| `seq` | count | yes | from 0, no gap |
| `channel` | `"stdin"`, `"stdout"`, `"stderr"` or `"journal"` | yes | what `pql` wrote to the agent, what the agent wrote, its error stream, or a gateway journal entry |
| `value` | any JSON value | one of `value`, `raw` | the line parsed, masked (LS23); for `journal`, an entry of the table below. `journal` lines always carry `value` |
| `raw` | string | one of `value`, `raw` | a line that is not one JSON value, masked, as UTF-8 with each ill-formed byte replaced by U+FFFD; `stderr` lines are always `raw` |

Under the scripted agent the transcript holds, in this order: one `stdin` line whose `value` is `{"text": T}`, `T` the text of LS19; then, for each message the script emits, one `stdout` line whose `value` is that message as §26 gives it, without the calls it marks `omitted`, followed by the `journal` lines of that message's calls in arrival order. It holds no `stderr` line.

A journal entry:

| Member | Type | Req. | Value |
|---|---|---|---|
| `order` | count | yes | arrival order at the gateway, from 0 |
| `connection` | count | yes | the helper connection, from 0 |
| `name` | tool name | yes | the name as the call gave it; a `tools/call` whose `name` is not a tool name is malformed (LS20) and has no journal entry |
| `arguments` | any JSON value | yes | the call's arguments, masked |
| `outcome` | call fate other than `rejected`, `unsent` and `unjournaled` | yes | |
| `window` | positive or null | yes | the ordinal in the trial, from 1, of the relay tool-call window of a call sent to the subject: every call whose outcome is `forwarded`, `past_bound`, `subject_faulted` or `too_large`, and a `subject_gone` call during which the server exited (LS22). `null` for `undeclared` and `cap`, and for a `subject_gone` call that was never sent. So `subject_gone` alone does not decide whether `window` is `null` |

**The transcript reference.** The observation record names its transcript by `{"file": "transcript.jsonl", "sha256": digest, "bytes": count}`, no other member. **The deletion tombstone** is a file `transcript.deleted.json` beside it, `{"sha256": digest, "deleted": time}`, no other member: `sha256` repeats the reference's, or, for a recovered trial whose record names no transcript, is the digest of the partial `transcript.jsonl`'s bytes. Deleting a transcript writes the tombstone, then removes `transcript.jsonl`, and never touches the observation record (LS46).

**§22b. The deletion list.** `pql steering delete-transcripts --json` writes `{"dry_run": boolean, "transcripts": [{"launch": positive, "sha256": digest}, ...]}`, no other member in either object; `transcripts` holds each transcript deleted, or under `--dry-run` each it would delete, sorted by `launch`, `sha256` as the tombstone's.

**`observation.json`, the observation record.** The commit point. Recovery writes one for a trial with a mark and no record (LS33): it sets `recovered` to `true`, copies what the launch record and the mark hold, and sets to `null` each member the table marks "`null` when recovered", because nothing recovery can read says what the trial observed.

| Member | Type | Req. | Value |
|---|---|---|---|
| `launch` | positive | yes | |
| `prompt` | prompt name | yes | |
| `check_id` | digest | yes | |
| `condition` | digest | yes | the condition the trial ran under |
| `declared_count` | integer, 16 to 100 | yes | |
| `plan_model` | model id | yes | the plan's model, from the launch record; LS9's fallback |
| `index` | count | yes | |
| `agent` | agent | yes | |
| `recovered` | boolean | yes | `true` exactly when recovery wrote the record; then `end` is `interrupt` and `errored_row` is `recovered` |
| `started` | time | yes | the prompt-sent mark's `sent` |
| `ended` | time | yes | when the trial ended; when recovered, when recovery wrote the record |
| `tier` | `"live"` or `"scripted"` | yes | LS9 |
| `outcome` | `"held"` or `"not_held"` | yes | LS28 |
| `errored_row` | errored row or null | yes | LS30; the trial is errored exactly when it is not `null` |
| `end` | end kind | yes | LS29 |
| `calls` | array of call objects, or null | yes | in emission order (LS27), at most 4,096; `null` when recovered |
| `first_call` | count or null | yes | the position in `calls` of the first relevant call, `0` whenever `calls` is not empty; `null` when it is empty or `null` |
| `refusals` | object or null | yes | `{"undeclared": count, "cap": count}`, no other member: the trial's journal entries with outcome `undeclared` and `cap`, those for a name the served list does not hold included; `null` when recovered |
| `upstream` | array of upstream objects, or null | yes | the trial segment's exchanges of class `remote-failed` or `remote-refused`, and answered exchanges with a 4xx status, in the order the relay received them, at most 4,096; `null` when recovered |
| `events` | array of event objects, or null | yes | one per occurrence of a counted row of LS30 that attaches to the trial, at most 4,096, in this order: by `call`, `null` last; for one call, in LS30's table order, except that a call's `subject_hang` comes before its `subject_gone`; events of exchanges in the order the relay received the exchanges; `real_home_changed` attaches to no trial (LS30) and is never an event, and is held by the record's `steering` member (§23); `null` when recovered |
| `models` | array of served model, or null | yes | the `model` of each assistant message, in order, at most 4,096; `null` when recovered. LS9 reads it |
| `sampling` | object or null | yes | `null` under Claude Code; the script's value under the scripted agent; copied from the launch record |
| `claude_code_version` | version or null | yes | the version line the plan states (LS15), which every trial runs by the digested copy; `null` under the scripted agent and when recovered |
| `system_prompt` | digest or `"unknown"` | yes | `"unknown"` under the scripted agent, when recovered, and whenever Claude Code reports no system prompt, as the version `2.1.346 (Claude Code)` never does (SR13) |
| `pql_build` | string, 1 to 256 characters, or null | yes | `pql`'s `vcs.revision`, then `+dirty` when `vcs.modified` is true; `unknown` when its build information holds no non-empty `vcs.revision`, whatever `vcs.modified` says; `null` when recovered |
| `subject_digest` | digest | yes | the digest of the subject executable the trial ran (the MCP executable, or the binary when `live.mcp.executable` is `null`); copied from the launch record |
| `cost_reported` | decimal or null | yes | `null` when none was reported, when recovered, and when the end kind is `timeout` or `no_result`, which have no `result` event (LS29), whatever the script's `cost` |
| `cost_charged` | decimal | yes | `cost_reported` when the end kind is `result`, `turn_limit`, `dollar_limit` or `harness_stop` and a cost was reported; otherwise the launch record's `worst_case` (LS29, LS43) |
| `transcript` | transcript reference or null | yes | above; `null` when recovered. A partial `transcript.jsonl` recovery finds stays in place, named by no record |

A call object: `{"message": count, "name": tool name, "arguments_sha256": digest, "fate": call fate}`, no other member. `message` is the assistant message's ordinal in the trial, from 0. `arguments_sha256` is the digest of the canonical form of the call's arguments masked as LS27 pairs them, so for a paired call it equals the digest of its journal entry's stored arguments; the arguments themselves stay only in the transcript, which LS46 can delete. A `fate` of `unjournaled` occurs only when `errored_row` is `call_mismatch`.

An upstream object: `{"call": count or null, "class": "remote-failed" or "remote-refused" or "answered", "status": integer or null}`, no other member. `call` is the position in `calls` of the call whose tool-call window held the exchange, `null` for the lifetime window. `status` follows conformance QL33's classes: for `answered`, 400 to 499 other than 408 and 429 (conformance QL33 classes those `remote-failed` first), never `null`; for `remote-refused`, 401 or 403, never `null`; for `remote-failed`, 408, 429 or 500 to 599, and `null` exactly when no status arrived (a timeout, a refused or reset connection, a dial or TLS failure, or a cut before any status). No path, query or body is kept (conformance QL40's rule for naming an exchange).

An event object: `{"row": counted row, "call": count or null}`, no other member; its `row` is any counted row but `real_home_changed`. `call` is the position in `calls` of the call the event concerns, `null` when it concerns none:

| Row | `call` |
|---|---|
| `subject_error` | the call whose result or error response it is; `null` for an error response that answered no call |
| `subject_gone` | the call during which the server exited or that passed its bound; `null` when the server exited between calls. One event for the exit or the stop: a later call that gets the subject-gone text records none (LS22) |
| `subject_hang` | the call that passed its bound |
| `subject_faulted` | the call whose result was malformed or too large |
| `upstream_failure`, `relay_refused`, `exchange_bound` | the call whose tool-call window held the exchange or refusal; `null` for the lifetime window |
| `subject_credential_seen` | the call whose result held the value; for a value in an exchange, the window's call, `null` for the lifetime window |
| `gateway_refusal` | the refused call, never `null`: a journal entry for a name the served list does not hold is no call (LS27), records no event, and errors the trial `call_mismatch` (LS21) |
| `model_refusal` | always `null` |

## 23. The record's and the report's steering members (LS34, LS35)

**The record's `steering` member.**

| Member | Type | Req. | Value |
|---|---|---|---|
| `steering_version` | `"1.0"` | yes | |
| `agent` | agent | yes | |
| `frozen` | object | yes | `{"before": digest or null, "after": digest or null}`, no other member: the frozen list's digest when the run started and when it stopped |
| `prompts` | array of prompt objects | yes | 1 to 16, in file order (LS3) |
| `trials` | array of trial summaries | yes | the trials this run added, in run order: those recovery wrote first (LS33), then those this run launched |
| `launch_failures` | array | yes | `{"launch": positive or null, "prompt": prompt name or null, "row": launch row}`, no other member, in run order, recovery's first. `launch` and `prompt` are `null` exactly for a failure at the tool-list check (LS45), which is no launch; its `row` is `launch_subject` |
| `spent` | decimal | yes | |
| `cap` | decimal or null | yes | the plan's `cap` |
| `stop` | object | yes | `{"kind": stop kind, "prompt": prompt name or null, "tool": tool name or null}`, no other member: a stored record is written only by a run whose judge runs, which always has a stop (LS34). `prompt` and `tool` are set only for `prompt_tool_absent`, and `prompt` alone for `prompt_vacuous`. An object, because two kinds carry detail and the detail belongs with its kind. The kind agrees with the rest of the record: `launch_failed` only when the last entry of `launch_failures` has a row other than `launch_interrupted`; `run_error` only when the last trial's `errored_row` is a `run`-level row other than `operator_interrupt` and `request_bound`; `errored_in_a_row` only when the last two trials this run launched are errored; `frozen.after` differs from `frozen.before` exactly when the kind is `condition_changed`; when `frozen.before` is `null`, no trial was launched |
| `complete` | boolean | yes | LS31 |
| `real_home_changed` | boolean | yes | LS30; `false` in a run with no launch, where neither read happens |
| `disclosures` | array | yes | codes of LS36, each once, in the order `sampling_unknown`, `cost_estimate`, `data_to_model`, `writers_live`, `p0_until_renamed`, `claude_code_other`, `acceptable_not_forwarded`. `sampling_unknown`, `cost_estimate` and `data_to_model` are present exactly when `agent` is `claude-code`; the others under the conditions LS36 gives |

A prompt object: `{"name": prompt name, "check_id": digest, "condition": digest or null, "declared_count": integer 16 to 100, "pool": pool counts, "earlier": [earlier pool, ...]}`, no other member. `condition` is `null` only when no frozen list exists.

Pool counts:

| Member | Type | Req. | Value |
|---|---|---|---|
| `sequence` | positive or null | yes | LS13; `null` for a pool with no trial |
| `trials` | count | yes | every trial of the pool of the run's claimed tier (LS13) |
| `counted` | count | yes | judge T1 |
| `held` | count | yes | counted trials held |
| `errored` | object | yes | each errored row with at least one trial, mapped to a positive count; keys only from the errored rows |
| `ends` | object | yes | each end kind with at least one trial, mapped to a positive count; keys only from the end kinds |
| `cap_refused` | count | yes | calls refused at a cap: the sum of `refusals.cap` over the pool's trials |
| `builds` | array of digest | yes | the distinct `subject_digest` values, sorted |
| `versions` | array of version | yes | the distinct non-null `claude_code_version` values, sorted by code point |

An earlier pool: `{"condition": digest, "sequence": positive, "counts": pool counts, "judged": boolean}`, no other member, ordered by `sequence`; `judged` is `false` when LS10 left the pool out. An earlier pool that holds no trial of the run's claimed tier is not listed, since its counts would be empty (LS13).

A trial summary: `{"launch": positive, "prompt": prompt name, "index": count, "outcome": "held" or "not_held", "errored_row": errored row or null, "end": end kind, "cost_charged": decimal, "claude_code_version": version or null}`, no other member.

**The report's `steering` member.** `null`, or:

| Member | Type | Req. | Value |
|---|---|---|---|
| `stop` | stop kind or null | yes | the kind only: the report is a summary, and the record holds the detail. It names the stop kind whenever LS31 gives one, as the record's `stop.kind` does; `null` only in the plan-only run, in a run refused after the plan is stated, and in a run refused before it in which recovery wrote something (LS35) |
| `trials` | count | yes | trials this run added |
| `launch_failures` | count | yes | the length of the record's `launch_failures`, the tool-list check's failure and recovery's included |
| `errored` | count | yes | errored trials this run added |
| `spent` | decimal | yes | |
| `complete` | boolean | yes | |

## 24. The plan's steering block and the price row (LS39, LS41)

| Member | Type | Req. | Value |
|---|---|---|---|
| `steering_version` | `"1.0"` | yes | |
| `agent` | agent | yes | |
| `agent_script` | digest or null | yes | |
| `claude_code` | object or null | yes | `{"path": string, "digest": digest, "version": string of 1 to 256 characters}`, no other member; `path` absolute |
| `credential` | object or null | yes | `{"env": string matching ^[A-Z_][A-Z0-9_]{0,63}$, "kind": "subscription"}`, no other member |
| `model` | model id | yes | |
| `frozen` | digest or null | yes | |
| `forwarded` | array of tool name | yes | sorted, each once |
| `prompts` | array of plan prompts | yes | 1 to 16, file order |
| `writers` | array | yes | `{"tool": tool name, "destructive": boolean, "max_runs": count}`, no other member, sorted by `tool` |
| `trials` | object | yes | `{"scored_remaining": count, "replacement_max": count, "launches_max": count}`, no other member |
| `subject_calls_max` | count | yes | |
| `expected` | decimal | yes | |
| `worst_case` | decimal | yes | |
| `per_trial_worst_case` | decimal | yes | |
| `cap` | decimal or null | yes | typed as conformance types `steering_cap`: a decimal string, or `null` |
| `price` | price row | yes | |

A plan prompt: `{"name": prompt name, "check_id": digest, "condition": digest or null, "declared_count": integer 16 to 100, "scored": count, "errored": count, "scored_remaining": count, "replacement_max": count}`, no other member.

**A price row**, the canonical form of one row of LS41's table. Prices are dollars per million tokens.

| Member | Type | Req. | Value |
|---|---|---|---|
| `model` | model id | yes | |
| `input` | decimal | yes | base input |
| `cache_write_5m` | decimal | yes | |
| `cache_write_1h` | decimal | yes | |
| `cache_read` | decimal | yes | |
| `output` | decimal | yes | |
| `output_tokens` | positive | yes | the largest output |
| `context_tokens` | positive | yes | the context ceiling |

## 25. The harness profile's canonical object (LS11, LS16)

The object of the framing digest. Every member of LS16's table, under its key, with the value the table gives:

| Member | Type |
|---|---|
| `server_name`, `protocol` | string |
| `turn_limit`, `trial_timeout_seconds`, `per_tool_cap_read`, `per_tool_cap_write`, `all_tools_cap`, `call_bound_seconds`, `result_size_chars`, `result_bytes`, `frame_bytes`, `max_retries`, `hello_seconds`, `connect_seconds`, `status_poll_ms` | count |
| `dollar_limit` | decimal |
| `arguments` | array of string: LS16's flags in order, each flag and each value its own string (`"--max-turns"`, `"12"`; `--tools ""` gives `"--tools"`, `""`), with `{mcp_config}` in place of `<file>` and `{model}` in place of `<model>` |
| `environment` | object mapping each name of LS17's table to its value, with `{home}`, `{config}` and `{credential}` in place of `HOME`'s, `CLAUDE_CONFIG_DIR`'s and `CLAUDE_CODE_OAUTH_TOKEN`'s per-trial values |

No other member. Because it holds placeholders for per-trial values, two trials share one framing digest.

## 26. The agent script (LS26)

**The script.**

| Member | Type | Req. | Value |
|---|---|---|---|
| `script_version` | `"1.0"` | yes | |
| `model` | model id | yes | the model each message reports unless the message names another |
| `sampling` | object or null | yes | at most 256 bytes in canonical form |
| `launches` | array of launch entries | yes | 1 to 4,096, taken in run order |

**A launch entry.** Each member is an observation the scripted agent makes, never a row or an outcome: the engine decides those (LS14). The agent starts at step 5 of LS24, so a launch takes the next entry at step 5 and never before: a launch that ends at steps 1 to 4 (a relay or subject failure, a `condition_changed` stop) consumes no entry, and the next launch takes the same one.

| Member | Type | Req. | Value |
|---|---|---|---|
| `prompt` | prompt name | yes | the prompt the engine must be launching; another is `launch_agent` |
| `launch` | `"ok"`, `"exit"`, `"no_hello"` or `"reconnect"` | yes | `ok` dials once and serves the launch; `exit` ends before the prompt; `no_hello` never dials the socket; `reconnect` dials a second time with the trial's token before the prompt |
| `session` | `null`, `"extra_server"`, `"not_connected"`, `"tool_mismatch"`, `"tool_search"`, `"deferred_tools"` or `"extension"` | yes | `null` reports a session that passes LS18; each other value reports a session report that fails one bullet of LS18: a second server, the server never `connected`, a tool list other than the served names, tool search enabled, a deferred tool definition, or a plugin, skill, agent, memory file or instruction file; `null` whenever `launch` is not `ok` |
| `served_models` | array of model id | yes | the models `initialize` reports; must hold the plan's model for step 8 to pass |
| `messages` | array of message objects | yes | at most 64; empty when `launch` is not `ok` or `session` is not `null` |
| `end` | end kind among `result`, `turn_limit`, `dollar_limit`, `timeout`, `no_result`, or null | yes | the end the agent reports once the prompt is sent, at once, never waiting for `pql`'s clock. `null` exactly when `launch` is not `ok` or `session` is not `null`. An entry with `launch` `ok` and `session` `null` may still reach no prompt (a stop at step 8, `model_changed`); its `end` is then never read |
| `cost` | decimal or null | yes | the reported cost |
| `evidence` | `null`, `"model_service"`, `"usage_limit"`, `"transcript_truncated"`, `"transcript_unclassified"` or `"api_retry"` | yes | harness evidence the agent reports with its end (LS14), standing for the stream shapes of LS30; `null` whenever `end` is `null`. The trial has ended when it applies, so the trial keeps the script's `end`, except `transcript_unclassified`, whose end kind is `harness_stop` (LS29). A row that arises while a message is being served (a relay failure, a run row) stops the agent at once with `harness_stop` and no reported cost (LS29): the rest of that message's calls it would send are `unsent`, a position in `rejected` stays `rejected`, a position in `omitted` is no call, and no later message is emitted |

**A message object.**

| Member | Type | Req. | Value |
|---|---|---|---|
| `model` | model id or null | yes | the message's served model; `null` takes the script's `model` |
| `calls` | array of `{"name": tool name, "arguments": any JSON value}` | yes | at most 64, in emission order, no other member |
| `rejected` | array of count | yes | positions in `calls` of calls the agent rejects itself and never sends; sorted, each once |
| `unsent` | array of count | yes | positions in `calls` the trial's end leaves unsent; sorted, each once |
| `omitted` | array of count | yes | positions in `calls` the agent sends through the gateway but leaves out of the transcript it reports, which LS27 makes `call_mismatch`; sorted, each once |
| `refuses` | boolean | no | `true` when the message declines the task in its own words, the evidence of `model_refusal` (LS30); `false` when absent |

The three position lists identify calls by position, never by repeating a call object, so a call cannot be described two ways; no position may be in two lists or past the end of `calls`. Every call in none of the lists is sent through the gateway, one at a time, in emission order.

## 27. Cases

This text implies no case shape beyond the inputs conformance's case schema already carries (`input.agent`, `input.steering_cap`, the agent script file and the seams).
