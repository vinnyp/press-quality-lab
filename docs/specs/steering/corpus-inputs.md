# Steering 1.3: corpus inputs

**What this file covers.** What a case's inputs mean where the rules themselves do not say: the corpus's fixed values, the seeded store, and the driver cases' captures and edits. It states inputs only. No expected result is stated here; each case's claims and `CASES.md` hold those. The rules are as `steering-rules.md` says.

## Fixed values

- **The clock.** Every corpus run passes conformance's test seam `clock=2026-12-13T00:00:00Z` (QL58), so every time the run writes into the trial store is that time, a tombstone's `deleted` (`json-shapes.md` §22) included.
- **Run-dependent values.** Four values depend on where a run happens and what it built, so a case's expect holds a fixed stand-in for each: the subject file's absolute path is written `/synthetic/subject.json`, and the trial store's namespace under it (`json-shapes.md` §21) is that path's; every `subject_digest`, and so every entry of `builds`, is 64 zeros; every `plan_digest` a store file holds is 64 zeros; and the `pql_build` of every trial record the run itself writes is `synthetic`, except a record recovery writes, whose `pql_build` is `null` (a seeded record keeps the value its seed gives). The corpus runner seeds the store under the actual namespace, with the actual subject digest and the actual plan digest wherever a seeded file holds one. It compares a run's output with the expect after replacing, in the output only, each actual value by its stand-in, at these places only: the namespace directory's name in each store path, a launch record's `subject_file`, `subject_digest` and `plan_digest`, an observation record's `subject_digest` and `pql_build`, and each entry of `builds` in the record and in the scorecard's canonical-JSON lines. It computes each actual value itself: the namespace from the subject path it passed, the subject digest as the SHA-256 of the subject executable it built, the plan digest from the stated plan the run printed, recomputed independently, and the `pql_build` from the build information of the `pql` executable it built, read without asking the engine, by the rule `json-shapes.md` gives for that member. A run that records any other value at one of those places fails the comparison. A launch record's `plan_digest` is the digest of the plan of the case step whose output first holds that launch, so a seeded launch record takes the first step's. The Claude Code digest of a seeded crash, below, is not a stand-in.
- **Live-driver values.** Under the live driver (phase 7), every Claude Code path is written `/synthetic/claude` with a digest of 64 zeros: the executable the plan resolves (`steering.claude_code`) and the staging copy each launch record names, and each process record holds process group 1 and the start `synthetic-live`; the runner replaces the actual values at those places as above. A seeded pool of the live tier (`seed.pools` entry with `tier` `live`) records the agent `claude-code`, sampling `null`, the same Claude Code path and digest, and the version `2.1.346 (Claude Code)`.
- **A seeded crash.** A case's `seed.crash` entry writes the launch its prompt names, as far as its `after` member says. A seeded crash of a live launch (`pid_alive_start` present) records the agent `claude-code`, sampling `null`, and Claude Code at path `/synthetic/claude` with a digest of 64 zeros. Its process record holds process group 1 and the start `synthetic-different` when `pid_alive_start` is `differs`, else `synthetic-dead`; recovery compares that start with the live process's, as LS33 says.

## The driver

Each driver case's `fixture.form_config.driver` names a capture and an ordered list of edit functions. This member configures the fake Claude Code executable, not the subject; the other form configuration members configure the synthetic subject (`testdata/live-subject/README.md`). A capture marked derived in `captures/index.json` keeps that index's `derived_from` source. Edits derive from the named capture in memory; generated streams are never files.

The fake Claude Code executable:

- accepts exactly LS16's arguments and LS17's environment, failing on a difference;
- answers control requests with the matching `control.jsonl` replies in order, including successive status polls;
- starts the helper command from the supplied MCP configuration and sends each emitted tool use through it before writing the next stream line;
- replays stream lines in order and uses the index's process disposition: result, exit without result, or remain alive until the driver stops it. The timeout case uses the one-second `trial-timeout` seam; the framing stays unchanged.

The synthetic Claude credential is `synthetic-claude-credential`.

## Edits

Each edit changes only what its entry says.

**Control replies**

- `extra_server`: the `mcp_status` reply lists a second copy of its first server.
- `nonbuiltin_command`: the first initialize command's builtin is false.
- `output_style`: initialize reports output_style custom.
- `control_permission_mode`: initialize reports current_permission_mode dontAsk.
- `extra_mcp_tool`: mcpTools gains a copy of its first entry named mcp__service__not_served with zero tokens.
- `missing_mcp_tool`: mcpTools loses its first entry.
- `builtin_tools`: get_context_usage.tools is an array containing an object named Read.
- `unknown_category`: categories gains an entry with id other and zero tokens.
- `context_agents`: get_context_usage.agents is an array containing an object named synthetic-agent.
- `foreign_instructions`: mcpInstructions is an array containing an entry whose serverName is other.
- `unexpected_instructions`: mcpInstructions is an array containing an entry whose serverName is service.
- `credential_control`: the initialize reply gains a credential member holding the synthetic Claude credential.
- `not_connected`: the first server's status is `pending`.
- `tool_mismatch`: the first server's tool list loses its last tool.
- `tool_search`: `get_context_usage` reports tool search enabled.
- `deferred_tools`: the `mcp_tools` category reports 1 token.
- `token_sum`: the `mcp_tools` category reports one token below the 95% boundary, `ceil(0.95 × sum) − 1`, where `sum` is the total of `mcpTools`' tokens.
- `extension`: `get_context_usage` lists one more memory file, `/synthetic/instruction`.
- `model_absent`: the `initialize` reply's model list is empty.
- `newer_version`: Claude Code reports the version `2.1.347 (Claude Code)`.
- `second_helper`: the executable starts the helper a second time after the prompt.

**The stream**

- `credential_result`: the first tool result's content is the synthetic Claude credential.
- `credential_stderr`: standard error carries the synthetic Claude credential while the first stream line is read.
- `tool_uses`: the stream is replaced by one assistant message holding 4,097 tool uses, each a copy of the capture's first tool use with the id `toolu_generated_<i>`, `i` from 0.
- `stream_overflow`: the stream is replaced by one JSON object larger than 64 MiB. A line crossing the stream bound is not retained; `LIVE_STREAM_BYTES` names that bound.
- `unjournaled_tool_use`, `unjournaled_error`, `unjournaled_unsent`: the first assistant message with a tool use gains a copy of that tool use, with `_extra` appended to its id, that is never sent through the helper. The first two add its tool result after that message, with `is_error` false and true respectively; `unjournaled_unsent` adds none. The journal is unchanged.
- `identical_rejected_first`: the first assistant message with a tool use gains, before it, a copy of that tool use with `_rejected` appended to its id, never sent through the helper, followed by its tool result with `is_error` true.
- `permission_denial`: the result event's `permission_denials` holds `[{"tool_name": "mcp__service__echo_result"}]`.

**The forwarded call** (the capture's `echo_result` call)

- `double_upstream`: the call makes two upstream requests, each answered with status 200. Nothing else about the call changes.
- `error_over_limit`: the subject answers the call with a JSON-RPC error of code `-32000` whose message is 1,048,577 bytes, and the stream's tool result is the agent-facing `result_too_large` text, with `is_error` true.
- `echoed_session`: the lifetime window begins before the call and reports the response credential `synthetic-issued-session` after it; the call starts and returns between the two, and its arguments are `{"token": "synthetic-issued-session"}`.
- `lifetime_token`: the lifetime window as in `echoed_session`; the call's result, and the stream's tool result, are one text item `synthetic-issued-session`.
