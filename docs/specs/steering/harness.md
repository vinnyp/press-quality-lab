# The harness

**What this file covers.** The agent interface, the live agent Claude Code and its harness profile, how isolation is proven before the prompt, the text sent, the gateway that fronts the subject's MCP server, the launch sequence, the relay's windows for a trial, and the scripted agent. How to read the rules is as `steering-rules.md` says.

## 4. The agent

- **LS14. The agent interface.** The agent under test sits behind one interface (SR35). It returns observations only, never an outcome:
  - **Launch** returns the session report (LS18), or a launch failure naming the step of LS24 that failed;
  - **Send** takes the text of LS19 and returns, when the trial ends: the calls in emission order (LS27), the end kind (LS29), any harness evidence for LS30's table, the served model of each assistant message, the sampling (`null` under Claude Code), the reported cost as a decimal or `null`, and the text the agent received;
  - **Stop** ends the agent's process group.

  Claude Code (LS15) and the scripted agent (LS26) both implement it. The engine decides outcomes (LS28) and errored rows (LS30) from these observations; the interface decides neither.

- **LS15. The live agent and its executable.** The one live agent of this version is `claude-code`, the token the stated plan names (conformance QL26).
  - **Resolution.** Before the plan, `pql` looks up `claude` on the `PATH` of its own environment, resolves every link, and requires a regular file executable by the engine's user that is a native executable: a file whose first two bytes are `#!` is a script and is not supported. A name not found, or a result that is not such a file, is `agent_unavailable` (LS37). The resolved absolute path is the one the plan states.
  - **Version.** Before the plan, `pql` runs that file with the single argument `--version`, under LS17's environment with no credential, whose `HOME` and `CLAUDE_CONFIG_DIR` are a fresh directory of mode 0700 that `pql` removes afterwards, with a 10-second bound and its output bounded at 4 KiB; the first line of standard output, trimmed, is the version the plan states. A run that fails, times out or prints nothing, or a first line over 256 characters, is `agent_unavailable`.
  - **Copy and digest.** After the approval and before the nonce is consumed, `pql` copies the file into the grade's staging directory with the subject's copies (conformance QL21), and digests the copy; a digest that differs from the plan's is `copy_changed`, exit 70, at conformance QL59's `copy_changed` row. Every trial runs the copy. Before each launch the copy is digested again; a change stops the run with the launch row `launch_agent` (LS30) and no trial. The probe showed a copy in another directory runs (`docs/spikes/2026-12-12-steering-probe.md`).
  - **Managed policy.** A machine with managed Claude Code policy is refused before the plan with `agent_policy_managed` (LS37). Managed policy is present when any of these exists, links followed:
    - on macOS, in `/Library/Application Support/ClaudeCode/`, the file `managed-settings.json` or `managed-mcp.json`, or a file in `managed-settings.d/` whose name ends with `.json` and does not start with `.`; or the MDM preference domain `com.anthropic.claudecode`, as `/Library/Managed Preferences/com.anthropic.claudecode.plist` or `/Library/Managed Preferences/<user>/com.anthropic.claudecode.plist` for the engine's user;
    - on Linux, in `/etc/claude-code/`, the file `managed-settings.json` or `managed-mcp.json`, or such a file in `managed-settings.d/`.

    This list was checked against Claude Code's documentation on 2026-12-13, for version `2.1.346`. Settings an organization's server delivers to a Team or Enterprise credential leave no file before the launch, and no report shows them; they are a stated limit (`readings.md` §18).
  - **Informative.** Phase 6 builds implement no live agent (conformance QL1); phase 7 adds this driver. Until then a released build refuses every live steering scope by conformance QL59 condition 4 (LS38).

- **LS16. The harness profile.** The harness profile is a closed set of values, fixed for this version, with no author override (SR18). Its canonical object, whose shape `json-shapes.md` §25 gives, is part of the framing digest (LS11). Every value below was set from the SR45 probe's measurements, which the readings record; a value no real-subject trial sized says so.

  | Key | Value | Why this value |
  |---|---|---|
  | `server_name` | `service` | the MCP server name in Claude Code's configuration; the agent sees tools as `mcp__service__<name>`. Neutral: it names no subject and no test |
  | `protocol` | `2025-11-25` | the one MCP revision the gateway serves (LS20) |
  | `turn_limit` | `12` (`--max-turns 12`) | the probe's trials that ended normally took 2 to 4 turns; 12 is three times the largest. Write flows were not measured; the margin is that factor of three |
  | `trial_timeout_seconds` | `1200` (a `scripted` build's `trial-timeout` seam replaces it for a test run, conformance QL58) | the longest probe trial took 11.2 s. All 24 forwarded calls just under the 30 s bound take 720 s, and 12 turns at about 20 s of model time take 240 s more; 1200 s covers both, so a trial within its bounds reaches a result or the turn limit before the timeout |
  | `dollar_limit` | `"0.5"` (`--max-budget-usd 0.5`) | the owner approved $0.50 a trial for the probe; its costliest trial, the first on a real subject with a cold prompt cache, cost $0.216. The first grade's subject lists 38 tools at 38,026 tool tokens, and its cold first request costs about $0.10 (the zero-cost probes of 2026-12-13, `readings.md` §18). A served list of more than about 150,000 tool tokens at Sonnet 5.5's prices, or about half that at Opus 5.5's, can spend the limit within a cold trial's first turns, which reads as not held (a stated limit) |
  | `per_tool_cap_read` | `8` | forwarded calls a trial may make to one live-safe tool whose remote effect is `none`. The probe's busiest trial read one tool three times |
  | `per_tool_cap_write` | `2` | forwarded calls a trial may make to one live-safe writer. No write ran in the probe; 2 allows a write and one retry while bounding what forty trials can do to the account to 80 runs a writer |
  | `all_tools_cap` | `24` | forwarded calls a trial may make in all; six times the probe's busiest trial |
  | `call_bound_seconds` | `30` | the per-call bound on a forwarded call (LS22). No probe call came near it. Write latency was not measured; 30 s is conformance QL32's single-wait bound |
  | `result_size_chars` | `65536` | `anthropic/maxResultSizeChars` on every served tool. The probe's largest result was about 13,200 characters |
  | `result_bytes` | `1048576` | the largest masked tool result the gateway forwards (LS21); conformance QL12's largest `result_bound` |
  | `frame_bytes` | `2097152` | the largest frame between the gateway's helper and the gateway |
  | `max_retries` | `2` (`CLAUDE_CODE_MAX_RETRIES=2`) | Claude Code's own retries of a failed model request. (Owner fork: the probe ran with Claude Code's default; see `readings.md`) |
  | `hello_seconds` | `30` | from Claude Code's start to the helper's hello (LS24) |
  | `connect_seconds` | `30` | from Claude Code's start to the gateway `connected` in `mcp_status`; the probe saw about 2 s |
  | `status_poll_ms` | `250` | the interval between `mcp_status` requests, as the probe polled |

  **Flags.** Claude Code runs with exactly these arguments, in this order: `-p`, `--input-format stream-json`, `--output-format stream-json`, `--verbose`, `--no-session-persistence`, `--strict-mcp-config`, `--mcp-config <file>`, `--tools ""`, `--allowedTools mcp__service__*`, `--setting-sources ""`, `--max-turns 12`, `--max-budget-usd 0.5`, `--model <model>`. No `--fallback-model` is passed, so there is no model fallback (SR9). No `--permission-mode` is passed: with `CLAUDE_CODE_SUBPROCESS_ENV_SCRUB` set (LS17), Claude Code `2.1.346` runs in its `default` permission mode whatever that flag says, as every capture trial's standard error records, and `--allowedTools` admits the served tools. The isolation proof requires that mode (LS18), and a served tool denied during a trial is the errored row `permission_mode` (LS30). The configuration file names one server, `service`, whose command is the gateway's helper, `pql __pql_gateway`, by absolute path, with the socket, the trial's token, the build id and the frame bound as arguments, and no `env`.

- **LS17. Claude Code's environment and working tree.** Each trial gets a fresh directory in the run's own directory (conformance QE20), which `pql` creates under the system's temporary directory and never under the operator's home, mode 0700, holding `home`, `config` and `work`, each mode 0700, and the `--mcp-config` file, mode 0600. `pql` removes the trial's directory when the trial ends, after the transcript is stored; a directory a killed run left is removed as conformance QE20 removes its run directories. Before the launch, `pql` checks that neither `work` nor any ancestor of it holds a `CLAUDE.md`, `AGENTS.md` or `.claude` entry; one that does is the launch row `launch_agent`. Claude Code runs in `work`. Its environment is built from nothing, each name once, from this closed list (SR10):

  | Name | Value |
  |---|---|
  | `HOME` | the trial's `home` |
  | `CLAUDE_CONFIG_DIR` | the trial's `config` |
  | `PATH` | `/usr/bin:/bin:/usr/sbin:/sbin` |
  | `CLAUDE_CODE_OAUTH_TOKEN` | the Claude credential's value (LS44) |
  | `CLAUDE_CODE_SUBPROCESS_ENV_SCRUB` | `1`: keeps the credential out of the processes Claude Code starts |
  | `CLAUDE_CODE_DISABLE_CLAUDE_MDS` | `1` |
  | `CLAUDE_CODE_DISABLE_AUTO_MEMORY` | `1` |
  | `ENABLE_TOOL_SEARCH` | `false`: every tool definition loads up front |
  | `MCP_PROTOCOL_NEGOTIATION` | `legacy`: the opening is `initialize`, then `notifications/initialized`, then `tools/list` |
  | `CLAUDE_CODE_MAX_RETRIES` | `2` (LS16) |
  | `DISABLE_AUTOUPDATER` | `1` |
  | `DISABLE_TELEMETRY` | `1` |
  | `DISABLE_ERROR_REPORTING` | `1` |
  | `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC` | `1` |

  `ANTHROPIC_API_KEY` and `ANTHROPIC_AUTH_TOKEN` are never set. Claude Code runs in its own session and process group, which the trial's process record (`process.json`, json-shapes §21a) names once it has started (LS32). The gateway's helper refuses to start, as the launch row `launch_helper`, when its environment holds any of `CLAUDE_CODE_OAUTH_TOKEN`, `ANTHROPIC_API_KEY` or `ANTHROPIC_AUTH_TOKEN`, or the Claude credential's declared variable name. On Linux the helper makes itself non-dumpable at entry. The trial's token is 32 lowercase hexadecimal digits from a cryptographic source, fresh for each trial; the gateway compares a hello's token with it in constant time, and the token is masked as a secret value in everything stored (LS23).

- **LS18. The session report and the isolation proof.** Isolation is proven for each trial from Claude Code's own report, before the prompt, never from its launch flags (SR11). `pql` reads the report through Claude Code's stream-json control protocol, which calls no model and leaves the conversation untouched (the probe's finding of 2026-12-12); it never sends a slash command.
  1. After the helper's hello (LS24), `pql` writes a `control_request` of subtype `initialize` and reads its `control_response`.
  2. It writes `mcp_status` requests every 250 ms until the server `service` reports `connected`, within 30 s of Claude Code's start; a status of `failed` ends the polling at once and fails the proof.
  3. It writes one `get_context_usage` request.

  **The wire.** Each request is one line on Claude Code's standard input, `{"type":"control_request","request_id":R,"request":{"subtype":S}}`, `S` the subtype, with no other member. Each request id `R` is `pql-` followed by 32 lowercase hexadecimal digits from a cryptographic source, fresh for each request. Its reply is the stream line `{"type":"control_response","response":{"subtype":"success","request_id":R,"response":B}}`; the paths below are paths into `B`. A reply whose `response.subtype` is not `success`, a reply that is not one JSON object, or no reply within the step's bound fails the proof. Other members of `B` are not compared; the whole reply is scanned for the Claude credential, as the proof below says.

  The proof passes only when every one of these holds, and nothing the launch produced before the prompt-sent mark (LS24 step 9) holds the Claude credential's value in a form of conformance QL23 other than the partial runs: no control reply or other stream line, nothing on Claude Code's standard error, and no exchange or refused request on the trial's segment; any other report is the launch row `launch_isolation`, with no prompt sent:

  | Reply | Path | Must be |
  |---|---|---|
  | `initialize` | `commands` | an array, every entry's `builtin` `true` |
  | `initialize` | `output_style` | `"default"` |
  | `initialize` | `current_permission_mode` | `"default"` (LS16) |
  | `initialize` | `models` | an array of objects; its entries' `resolvedModel` strings are the models step 8 of LS24 reads |
  | `mcp_status` | `mcpServers` | exactly one entry, whose `name` is `"service"`, whose `status` is `"connected"`, and whose `tools` entries' `name` strings are exactly the served list's names, each once |
  | `get_context_usage` | `toolSearch.enabled` | `false` |
  | `get_context_usage` | `mcpTools` | exactly one entry for each served name, whose `name` is `mcp__service__` followed by it and whose `serverName` is `"service"`, and no other entry |
  | `get_context_usage` | `tools` | absent, or an empty array |
  | `get_context_usage` | `categories` | every entry's `id` among `system_prompt`, `mcp_tools`, `messages`, `autocompact_buffer` and `free_space`; exactly one entry has `id` `mcp_tools`, and its `tokens` is at least 95% of the sum of the `mcpTools` entries' `tokens` |
  | `get_context_usage` | `agents`, `memoryFiles` | empty arrays |
  | `get_context_usage` | `mcpInstructions` | an empty array when the served list's `instructions` is `null`; otherwise an array whose every entry's `serverName` is `service` |

  - The `mcp_tools` category check shows that no tool definition is deferred: a deferred tool adds only its name, about a tenth of its count, while a loaded list's category and the sum agreed within 1% in every capture trial and in the zero-cost probes of the first grade's subject (`readings.md` §18). It proves the definitions are counted, not that each description reaches the model whole.
  - These field names are those of Claude Code `2.1.346 (Claude Code)`'s replies in the capture trials. A release that renames one fails every launch closed, with no trial and no spend, and only a later steering version can follow it (`readings.md` §18). The `initialize` reply's `agents` lists the version's built-in agents, which no tool can reach under `--tools ""`; it is not read.

  What no report can show (user and project instructions, hooks, memory) is proven by LS17's construction and was checked once by the probe's planted-instruction canary, except settings an organization's server delivers to a Team or Enterprise credential, which LS17 cannot exclude (LS15, `readings.md` §18). A served model that differs from the plan is not an isolation failure: LS31's `model_changed` governs it. A served list that differs from the plan is caught before Claude Code starts (LS24 step 3).

- **LS19. The text sent.** After the prompt-sent mark is stored (LS32), `pql` sends one user message whose text is the framing of `fixed-texts.md`, then two line feeds, then the prompt's `text`, byte for byte, and nothing else (R13, AE11, SR12). Nothing else is sent to the agent for the rest of the trial; tool results reach it only through the gateway. The framing names no tool, set or criterion, and no author can change it.

## 5. The gateway

- **LS20. The gateway's protocol.** The gateway speaks MCP revision 2025-11-25 only, as a server, over the helper's socket.
  - It answers `initialize` with that revision, the capability `{"tools": {"listChanged": false}}` alone, the server info `{"name": "service", "version": "1"}`, and the served list's `instructions` when not `null`.
  - It answers `ping`, `tools/list` (one page, the served list's tools) and `tools/call`, and accepts `notifications/initialized`. Every other request, `server/discover` included, gets the JSON-RPC error `-32601` with the message of `fixed-texts.md`; a malformed request gets `-32600`. Other notifications are ignored.
  - It accepts string and integer request ids, and answers with the id it was given.
  - It sends no request to the client, no sampling, no elicitation and no roots request.
  - Toward the subject's server it is a client: it refuses every server-to-client request the subject sends, completions and sampling included, with `-32601`, and passes nothing of it to the agent; it ignores `notifications/tools/list_changed` for the rest of the trial (SR16).

- **LS21. Forwarding, refusal and caps.** For each `tools/call` the gateway, in arrival order:
  - refuses the call when its name is not in the forwarded set (LS4), or when forwarding it would pass the per-tool cap for that tool (`per_tool_cap_read` for a tool whose remote effect is `none`, `per_tool_cap_write` for a writer) or the `all_tools_cap` (LS16). A refusal is the result `{"content": [{"type": "text", "text": R}], "isError": true}`, `R` the refusal text, sent without contacting the subject. The journal tells the two kinds apart: `undeclared` and `cap`. A refused call still counts as called (SKD4, SR15);
  - forwards every other call to the subject's server through `internal/mcp`, one call at a time, in arrival order (R92). A forwarded call counts toward its caps when it is sent;
  - passes back a forwarded result's `content` and `isError`, masked (LS23), and drops `structuredContent` and `_meta`. A result is over `result_bytes` when the UTF-8 bytes of the RFC 8785 canonical JSON of its masked `content` array number more than `result_bytes`; it gets the result-too-large text instead, as an error result. A malformed result gets the subject-faulted text;
  - passes back a JSON-RPC error response from the subject's server as the error result `{"content": [{"type": "text", "text": M}], "isError": true}`, `M` the error's `message` when it is a string, masked, and the subject-faulted text otherwise; the error's `code` and `data` are dropped. When this result is over `result_bytes`, measured as for a forwarded result, it gets the result-too-large text instead and the call's outcome is `too_large`; otherwise the outcome is `forwarded`. Either way the error is the counted row `subject_error` (LS30).

  A call to a name the served list does not hold is refused as `undeclared`. Such a journal entry is not a call (LS27), so the transcript has no call it matches, and the trial is errored `call_mismatch` (LS27, LS30); Claude Code sends only tools the gateway served, so the entry is evidence on the harness side. The journal holds every call with its arrival order, its connection id, the name, the arguments (masked), the outcome (`forwarded`, `undeclared`, `cap`, `past_bound`, `subject_gone`, `subject_faulted`, `too_large`) and, for a call sent to the subject, the relay window it ran in (LS25; `json-shapes.md` §22).

- **LS22. The per-call bound and the subject's server.** The subject's server starts fresh for each trial (SKD16), in a fresh home with an environment built from nothing, as conformance QL21 builds it for a server start.
  - **Past its bound.** A forwarded call that has no result 30 s after it was sent gets the past-bound text as an error result. The gateway then stops the subject's server's process group, and every later forwarded call of the trial gets the subject-gone text without being sent. A one-call-at-a-time server that has not answered cannot take the next call, and restarting it would carry its state into the rest of the trial.
  - **Server exit.** When the subject's server exits during a call, that call gets the subject-gone text, and every later forwarded call of the trial gets it too. The server is never restarted within a trial.
  - **A hang outside a call** is not observed; the server is stopped when the trial ends.
  - Each of these counts normally: the trial is not errored (SR21), and the trial record keeps the event (LS30, `subject_gone`, `subject_hang`).
  - **Stopping a process group**, here and everywhere in this specification, sends `SIGTERM` to the group and, 2 s later, `SIGKILL` to whatever member remains.

- **LS23. Masking and credentials.** `pql` gives the Claude credential only to Claude Code, never to the gateway, its helper, the subject's server, the relay or any record (SR34). The subject's server runs as the same user as Claude Code, so this keeps the credential out of what `pql` hands over, not out of what a same-user process can read (`readings.md` §18). The subject's credentials reach only the subject's server and the relay, never Claude Code's arguments, configuration or environment.
  - **Toward the agent.** The gateway masks every subject credential value, the response credentials of conformance QL11 included, in every form conformance QL23 searches, out of every message it passes to the agent: tool results, error results and served fields alike. It passes back a forwarded call's result only after the relay has reported every exchange on the trial's segment that began before the subject's result arrived, in the lifetime window or the call's tool-call window (LS25), so a credential the API issued before or during the call is known before the result is masked. The wait counts within the call's 30 s bound: when the bound passes first, the call gets the past-bound text and the result is never passed back.
  - **In the store.** Every stored artifact, the gateway journal and the transcript included, is masked and scanned under R59 before it is kept (LS32): masked for every subject credential value as above, for the trial's token (LS17), for every match of a known secret shape (conformance QL47) and of `sk-ant-` followed by 20 or more characters from `A` to `Z`, `a` to `z`, `0` to `9`, `_` and `-`, and for the Claude credential. The Claude credential declares no `form`, so it is masked and searched in every form of conformance QL23 except the partial runs.

## 6. One trial's launch

- **LS24. The launch sequence.** For each trial, in this order, each step waiting for its peer's acknowledgement within its own bound:

  | Step | Action | Bound | Failure |
  |---|---|---|---|
  | 1 | write the launch record (LS32) | none | a store it cannot write: exit 70 |
  | 2 | open the trial's relay segment and its lifetime window (LS25); wait for the relay's acknowledgement | 10 s | `launch_relay` |
  | 3 | start the subject's server, list its tools and read its `initialize` result, build the served list (LS12), compare its digest with the plan's frozen list | the server's declared `start_budget_seconds` (conformance QL13) | `launch_subject`; a different digest is the stop `condition_changed` (LS31) |
  | 4 | listen on the trial's socket, in a fresh directory of mode 0700 directly under `/tmp`, so the socket's path fits the platform's 104-byte limit | none | exit 70 |
  | 5 | digest the agent's copy, then start Claude Code (LS16, LS17) | none | `launch_agent` |
  | 6 | accept the helper's hello: the trial's token and `pql`'s build id | 30 s from step 5 | `launch_helper` |
  | 7 | serve `initialize` and `tools/list` | within step 8's bound | `launch_helper` |
  | 8 | prove isolation (LS18) | 30 s from step 5 | `launch_isolation`; a model `initialize` does not list is the stop `model_changed` (LS31) |
  | 9 | store the prompt-sent mark (LS32) | none | a store it cannot write: exit 70 |
  | 10 | send the text of LS19 | none | — |

  - Any failure before step 9 is a launch failure: no trial, no index, and the run stops (SR26, LS31 `launch_failed`). The launch record is completed as a launch failure naming the row of LS30.
  - A stop at step 3 or step 8 (`condition_changed`, `model_changed`) is not a launch failure: the launch record is completed as stopped, with no index, step 3's new served list is recorded as the frozen list, and the run stops with that stop kind (LS31).
  - Claude Code exiting before step 9, for any reason, its own start or authentication failure included, is `launch_agent`.
  - A hello with a wrong token or another build id is refused, and `pql` writes one line naming the refusal to standard error; the listener keeps accepting, and with no correct hello by the bound the step fails. A connection with another trial's token is refused the same way and does not touch this trial. No store file records a refused connection.
  - After step 6 the listener keeps accepting until the trial ends. A second connection with this trial's token, as when Claude Code restarts a helper that exited, is refused and makes the trial errored under `gateway_failure` (LS30) once the prompt has been sent, or fails the launch under `launch_helper` before it. The row records it; the gateway journal holds tool calls only (§22), so no journal entry is written and call pairing (LS27) never sees it.
  - Step 8's model check: the `resolvedModel` strings of the `initialize` reply's `models` (LS18) are the models Claude Code can serve; a plan model equal to none of them stops the run with `model_changed`, no trial. When the launch also has a launch row (the isolation proof fails, or an earlier step's row), the launch row applies and the model list is not read: a report that fails LS18 is not evidence.

- **LS25. Relay segments and windows.** Each trial has its own relay segment on the run's one relay (conformance QL29), opened at step 2 of LS24. On it, two window kinds attribute the subject's traffic:
  - **The lifetime window** opens with the segment, before the subject's server starts, and stays active until the trial ends. Every exchange on the segment outside a tool-call window belongs to it: the server's start, its listing, and any traffic between calls.
  - **A tool-call window** opens on the lifetime window when the gateway forwards a call and closes when that call's result, past-bound text or subject-gone text is decided. The relay attributes each request to the innermost active window. At most one tool-call window is open at a time (R92).
  - **Bound on the lifetime window.** Its traffic outside every tool-call window is capped at the subject's declared `calls_per_start.max` (conformance QL13, R54). Past the cap the relay forwards no further request outside a tool-call window: it answers each with HTTP status 409, the status conformance QL34 gives a request between calls, and hands `pql` the refused request, which `pql` scans and counts. The refusal is kept in no recording set (conformance QL64), and no file of the trial store holds its path, query or headers. The trial is kept: the refusal is a counted row (LS30, `relay_refused`). Conformance itself refuses no request past a server start's declared calls; its QL38 ends such an invocation at the time ceiling with `calls_exceeded`, so this refusal is steering's own.
  - **Bound on a tool-call window.** The calls (conformance Terms) of one tool-call window are capped at the forwarded tool's declared `calls.max`, and at zero calls when its `calls` is `null` (conformance QL13); a `foreign` exchange is refused and is not a call. The gateway names the cap when it opens the window. Past the cap the relay refuses each request as for the lifetime window, a counted `relay_refused`.

  | Close of | Ends | Differs from conformance by |
  |---|---|---|
  | a tool-call window | attribution of new requests to that call; a request that arrives later goes to the lifetime window. An exchange still in flight when the call's result arrives stays the call's and closes when its response does, as in conformance | conformance's tool-call rows (conformance QL34) refuse any request on a server's segment between calls with 409 and make later checks of that server not observed; here such a request is forwarded and belongs to the lifetime window, within its cap |
  | the lifetime window | the segment: the relay hands over every request it is still reading, truncated, and acknowledges after its last report for the segment | conformance's server-start row ends its invocation when the tool listing ends (conformance QL34); here the window spans the server's whole life in the trial |

  `pql` closes the lifetime window after the trial ends and the subject's server has been stopped, and reads every report up to the acknowledgement before it writes the trial's observation record. Steering exchanges are never recorded in a recording set (conformance QL64): `--record-to` is refused with the scope `steering`, and in a mixed scope records conformance exchanges only.

## 7. The scripted agent

- **LS26. The scripted agent.** Only a `scripted` build offers the scripted agent, through conformance's test entry: `--mode live --agent scripted --agent-script <file> --trial-store <dir>` (conformance QL58). A released build rejects those flags with exit 2 under QL59's condition 1; this specification reads R32's and AE35's "usage code" as that exit 2 (`readings.md`).
  - The scripted agent makes real calls through the real gateway, the real relay and the real subject server; only the model is replaced. It dials the trial's socket and speaks MCP as the helper's client would. It is never a live agent.
  - Its trials claim the tier `scripted` (conformance QL2), are stored only under the root `--trial-store` names (conformance QE17), and are never anchored (LS8). No Claude credential is read, bound, required or named (conformance QL11, QL27, QL59).
  - **The script** is a JSON file of at most 4 MiB, read under the judge contract's §3, whose shape `json-shapes.md` §26 gives: a model, a sampling value, and one entry per launch, taken in run order. Each entry states only observations the scripted agent makes: whether and how it reaches the gateway, the faults of its session report, its messages and calls (calls it rejects, leaves unsent or leaves out of its transcript are named by position), whether a message declines the task, its end, its cost and any harness evidence. A launch takes the next entry when the agent starts, at step 5 of LS24.
  - A script that cannot be read or does not parse, or that its schema rejects, is `agent_script_unreadable` before the plan (LS37). A run that needs more launches than the script holds fails its next launch with `launch_agent`.
  - The scripted agent reports exactly what its script says, and the engine decides the outcome and the errored row as for any agent. A script cannot make a trial held or errored except through observations.
