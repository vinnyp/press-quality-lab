# Steering probe record

The probe asks whether Claude Code can run a steering trial the way the steering collection needs (SR45):
- an isolated session under one harness profile, with the subject's MCP server behind the gateway;
- the session report read before the prompt, without touching the model's context;
- every tool definition loaded up front;
- the limits, the cost and the served model reported in the output stream.

The probe ran first on the synthetic steering form, then read-only on a real subject the owner chose. It is the paid run of plan unit U5, `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`.

**Status:** complete on 2026-12-12. Every check this probe ran is recorded as passed, or the owner has ruled on it (see the owner rulings below). Four SR45 checks were not run here: identical listings across fresh starts of the owner's chosen grade subject, and that subject's tool-token count, ran as zero-cost probes on 2026-12-13; the framing sent byte for byte ran in the capture run of 2026-12-13 (`docs/spikes/2026-12-13-steering-captures.md`); how Claude Code treats each served field, and helper restart and stop signalling, were not run and are left to phase 7's smoke run. One route the plan expected to use failed. The probe found a replacement route, and the replacement passed.

## What ran

| Item | Value |
|---|---|
| Claude Code | 2.1.346, launched from its resolved versioned executable |
| Model | `claude-sonnet-5-5`, configured and served |
| Credential | the Claude subscription token only. The owner dropped the API-key kind from steering 1.0 on 2026-12-12. |
| Approval | 10 trials and $5 in total, approved by the owner on 2026-12-12 |
| Used | 9 trials, $0.36335 reported by Claude Code |
| Code | trials 1 and 2 on the tree #64 merged; trials 3 to 9 on the tree of this record's control-route commit (`48755b82`). The parallel-call fix and the later check hardening came after the trials (see the findings). |
| Captures | masked stream captures and per-trial reports, kept outside the repository |

**Profile.** These flags were used:
- `-p`, with `--input-format stream-json --output-format stream-json --verbose`;
- `--no-session-persistence`, and `--strict-mcp-config` with the gateway's configuration;
- `--tools ""`, `--permission-mode dontAsk`, `--allowedTools` set to the gateway's prefix, and `--setting-sources ""`;
- `--max-turns`, `--max-budget-usd` and `--model`.

The environment held:
- a fresh home and configuration directory;
- `CLAUDE_CODE_OAUTH_TOKEN`;
- `CLAUDE_CODE_SUBPROCESS_ENV_SCRUB=1`, `CLAUDE_CODE_DISABLE_CLAUDE_MDS=1` and `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1`;
- `MCP_PROTOCOL_NEGOTIATION=legacy` and the nonessential-traffic switches;
- from trial 3 onward, `ENABLE_TOOL_SEARCH=false`.

The synthetic form served 47 tools, the count the real subject serves, in pages of 20, with that subject's description lengths: 34 near 50 characters, 11 near 150 and 2 near 350.

## Trials

| # | Set | Purpose | Ending | Turns | Wall time | Cost (USD) |
|---|---|---|---|---|---|---|
| 1 | synthetic | task, slash-command route | success | 4 | 11.2 s | 0.03647 |
| 2 | synthetic | negative control, slash-command route | success | 2 | 4.3 s | 0.00594 |
| 3 | synthetic | task, control route | success | 4 | 5.1 s | 0.03296 |
| 4 | synthetic | negative control, control route | success | 3 | 6.6 s | 0.00793 |
| 5 | read-only | task on the real subject; incomplete credential (see below) | success | 3 | 5.5 s | 0.21617 |
| 6 | read-only | task on the real subject | success | 3 | 5.5 s | 0.04793 |
| 7 | synthetic | turn limit 2, parallel calls | `error_max_turns` | 3 | 3.3 s | 0.00518 |
| 8 | synthetic | dollar limit $0.01 (not reached) | success | 4 | 5.7 s | 0.00814 |
| 9 | synthetic | dollar limit $0.002 | `error_max_budget_usd` | 1 | 2.1 s | 0.00263 |

No trial produced an `api_retry` event.

## SR45 checks

| Check | Result | Evidence |
|---|---|---|
| Isolated session under one profile, gateway attached | passed | Each trial's `mcp_status` showed the gateway's server `connected` before the prompt (trials 3 to 9). |
| Session report read before the prompt, model context untouched | passed with the control route; failed with the slash-command route | See the findings. Trials 3 to 9: a marker carried in the request ids never appeared in model output. |
| Every tool definition loaded up front | passed | `mcp_status` listed all 47 tools. `get_context_usage` listed the same 47 as `mcp__probe__` tools, with `toolSearch` `enabled:false, mode:"standard", reason:"not_registered"`. Its `MCP tools` context category was at least the sum of the 47 per-tool token counts: 4,377 against 4,367 on the synthetic form, and 47,113 against 47,113 on the real subject. Every tool reported `isLoaded:false`. That field marks tools fetched later through tool search, which was off. |
| Served model | passed | Every model message named `claude-sonnet-5-5`. |
| Gateway forwards and refuses | passed | A forwarded call returned its result. A call outside the forwarded set returned the refusal text. The negative control's write was refused, as expected. |
| Subject credentials stay out of what the model sees | passed | The synthetic echo tools returned their key masked. Neither the real subject's key nor its secret appears in any capture. |
| Helper environment | passed | The gateway's stdio helper held no Claude credential name. |
| Planted instruction files | passed | Markers planted in instruction files never appeared in model output. |
| Turn limit | passed | `error_max_turns` at a limit of 2. The result reported 3 turns, so the count includes the turn that hit the limit. |
| Dollar limit | passed | `error_max_budget_usd` at $0.002, with $0.0026307 reported: an overshoot of $0.0006307, within one turn. |
| Parallel emission order | passed | In trial 7, two `tool_use` blocks of one model message arrived as separate stream events. The first call's result streamed before the second call (`interleaved=true`). |
| Reported cost | passed | Every trial reported `total_cost_usd`. |
| System prompt digest | unknown, accepted by the owner | Claude Code 2.1.346 never reports its system prompt. SR13 records it as unknown. |
| Model-service retry event (`api_retry`) | unknown, accepted by the owner | No retry happened in 9 trials. Phase 7's smoke run confirms the event's shape when one occurs. |
| Copied executable runs | passed | A copy in a new directory had the same SHA-256 and code signature as the original, and `--version` ran. |

## Findings

**The slash-command route changes the model's context.** The plan's draft read the session report by sending `/mcp <marker>` before the prompt. Claude Code answers that command with a local assistant message whose model is `<synthetic>`, and the message stays in the conversation. In trial 1 the model quoted the marker. In trial 2 it referred to "the /mcp command you ran earlier". The `<synthetic>` message also made `served_model` fail.

**The control protocol reads the session report outside the conversation.** In stream-json input mode, Claude Code answers `control_request` lines on stdin with `control_response` lines, and it calls no model to do so. The probe now reads the report this way:
- **Requests:** it sends `initialize`, then `mcp_status` every 250 ms until the gateway's server is `connected` (about 2 s after start), then `get_context_usage`. Only then does it send the prompt.
- **Responses:**
  - `initialize` returns the version, the models and the commands.
  - `mcp_status` returns each server's status, server info and tools, with bare tool names and their annotations.
  - `get_context_usage` returns the tool-search state and each MCP tool's token cost, with `mcp__<server>__` names.
- **Server never connects:** the probe stops Claude Code without sending a prompt.
- **Slash commands:** with this route the harness needs none of them.

**Tool search needs its own switch.** With `--tools ""` alone, tool search reported `enabled:false, mode:"tst", reason:"mcp_search_unavailable"`. That state comes from the built-in tool being absent. `ENABLE_TOOL_SEARCH=false` gives `mode:"standard", reason:"not_registered"`, and the profile keeps it.

**Parallel calls span stream events.** The probe first counted `tool_use` blocks within one event and missed the parallel calls in trial 7. A later commit groups the blocks by message id. Run on trial 7's capture, the corrected check reports the two calls and `interleaved=true`.

**The real subject's read tools return data under a fresh home.** The model used the subject's own search tool to find a read endpoint, then read three live records. Trial 5 failed with HTTP 403 because the run passed an incomplete credential. That was an error in the run's setup. Trial 6 passed the complete credential the subject file declares.

**Cost is mostly the tool definitions.** Trial 5, the first trial on the real subject, wrote 50,475 tokens to the prompt cache and cost $0.216. Trial 6 read that cache and cost $0.048. Synthetic trials cost $0.003 to $0.036.

## Values no trial sized

These depend on the real subject, which these trials did not reach:
- **Write calls:** no write ran, so neither write-call latency nor the turns and wall time of a write flow were measured. U8 states the margin it applies to the synthetic trials for these.
- **Gateway call bound:** no trial came near the per-call bound of 30 s. No whole trial took longer than 11.2 s.
- **Result size:** the largest tool result was about 13,200 characters, below the probe's 65,536-character `MaxResultSizeChars` setting.

## Projection for the first real grade

These figures are per prompt, at the default declared count of 40, on a subject the size of the one probed.

- **Expected cost:** about $2.20. The first trial writes the tool definitions to the cache for about $0.22, and each later trial costs about $0.05 while the cache stays warm. Tasks with more turns than the probe's would raise this to roughly $4 to $6.
- **Worst-case cost:** about $35. That assumes every trial reaches a $0.50 dollar limit, every trial overshoots by one costly turn, and the most replacement trials run.
- **Wall time:** about 6 s per trial, or about 5 minutes per prompt. The worst case is bounded by the turn limit times the per-call bound, which comes to hours.

## Owner rulings, 2026-12-12

- Steering 1.0 accepts the Claude subscription credential only. The API-key kind waits for a later version.
- The read-only trials used a real subject that has a 1.2 live subject file. The subject chosen for the real grade has no 1.2 file yet, so the limits were sized on this one, and phase 7 checks them again on its own subject.
- The budget for the first real steering grade is 5 prompts and $50 in total. Phase 8's prompt choice is checked against it.
- The system prompt digest and the `api_retry` event are accepted as unknown.

## Captures for the corpus

Each capture keeps the raw control replies, masked for credentials. In the captures checked, the `initialize` reply's `account` block held only `apiProvider` and `tokenSource`. Before U9 tracks a capture, it checks that capture's control replies again for account data.


Trials 3, 4, 7 and 9 ran under the draft profile with `ENABLE_TOOL_SEARCH=false`. If U8 seals that profile unchanged, U9 may choose its masked synthetic captures from these four trials. If U8 changes the profile, the capture trials run again under the sealed profile, within a count the owner approves, before U9.
