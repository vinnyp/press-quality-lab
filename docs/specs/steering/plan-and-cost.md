# Refusals, the stated plan and cost

**What this file covers.** The refusals steering adds before the plan, the steering block of conformance's stated plan, the price table, worst-case and expected dollars, the cap, the Claude credential's binding, and the live tool-list check. How to read the rules is as `steering-rules.md` says.

## 12. Before the plan

- **LS37. The steering-agent row.** conformance QL59 places a row, immediately after `steering_declarations_missing`, whose refusals this clause lists. In a live run whose scope includes steering, the plan-only run included, its conditions are tried in this order, and the first that holds refuses the run with exit 2, standing `not_determined`, and the report's `refusal` `{"rule": "LS37", "cause": c}`:
  1. under either agent, the subject file's `model` is not a model of LS41's price table: `model_unpriced`;
  2. under a live agent, managed Claude Code policy is present (LS15): `agent_policy_managed`;
  3. under a live agent, Claude Code cannot be resolved to an absolute executable, or its `--version` run fails (LS15): `agent_unavailable`;
  4. under the scripted agent, the `--agent-script` file cannot be read, does not parse under the judge contract's §3, or its schema rejects it (LS26): `agent_script_unreadable`.

  The list is closed. Why this order: the price table is read from this kit and needs nothing on the machine, so it goes first under either agent; a machine under managed policy is refused whatever Claude Code is installed, so policy comes before resolution. A cap too small for the trials is not a refusal (conformance QL27): LS43 stops the trials at it. Claude Code's copy is checked at conformance's `copy_changed` row (LS15).

- **LS38. A build with no live agent.** A build that implements no live agent refuses a live steering scope, the plan-only run included, with `mode_usage`, exit 2, before any plan is stated, unless the run names `--agent scripted` in a `scripted` build. Conformance places this refusal as QL59's `mode_usage` condition 4 and cites QL1; this clause adds nothing to it. Phase 6's released build is such a build, so it issues no nonce for a plan nothing can run.

## 13. The stated plan

- **LS39. The steering block.** In a plan whose scope includes steering, conformance QL26 `steering` member is this object, every key present, whose types `json-shapes.md` §24 gives:

  | Key | Value |
  |---|---|
  | `steering_version` | `"1.0"` |
  | `agent` | `"claude-code"` or `"scripted"` |
  | `agent_script` | under the scripted agent, the SHA-256 of the `--agent-script` file's bytes; otherwise `null` |
  | `claude_code` | under a live agent, `{"path": p, "digest": d, "version": v}` (LS15); otherwise `null` |
  | `credential` | under a live agent, `{"env": e, "kind": "subscription"}` from the subject file; otherwise `null` |
  | `model` | the subject file's model |
  | `frozen` | the frozen list's canonical digest for this subject-file path, or `null` when none is recorded |
  | `forwarded` | the forwarded set's names, sorted (LS4), taking the frozen list as the served list; empty when `frozen` is `null`, since that run stops at the tool-list check before any trial (LS45) |
  | `prompts` | one entry per prompt, in file order, as LS40 gives it |
  | `writers` | one entry per writer in the forwarded set, sorted by name: `{"tool": n, "destructive": d, "max_runs": r}` |
  | `trials` | the totals of LS40: `scored_remaining`, `replacement_max`, `launches_max` |
  | `subject_calls_max` | LS40's maximum subject API calls |
  | `expected` | expected dollars, a decimal (LS42) |
  | `worst_case` | worst-case dollars, a decimal (LS42) |
  | `per_trial_worst_case` | one trial's worst case, a decimal (LS42) |
  | `cap` | the `--steering-cap` value, a decimal, or `null` (conformance QL27) |
  | `price` | the price-table row of the model (LS41), so the plan's digest covers the prices it used |

  Two collectors build the same block, byte for byte, from the same inputs (conformance QL26). Under a live agent, the plan also carries conformance's notices `steering_trials_spend` and `steering_data_to_model`; the notice `remote_writes` is carried when `writers` is not empty (conformance QL26), and only then for steering.

- **LS40. Counts in the steering block.** All counts come from the trial store after recovery, under the conditions computed from the plan's frozen list (LS11), and count only trials of the run's claimed tier (LS13). With no frozen list, every prompt's pool is new and empty (SR30), and the run will stop at the tool-list check with `condition_changed` (LS45).
  - **For each prompt**, the entry is `{"name", "check_id", "condition", "declared_count", "scored", "errored", "scored_remaining", "replacement_max"}`, where `scored` and `errored` are the current pool's counted and errored trials (judge T1 to T3), `scored_remaining` is `declared_count − scored`, or `0` when the pool is full or certain to be P0, and `replacement_max` is `max(0, floor(declared_count / 4) + 1 − errored)`, or `0` when `scored_remaining` is `0`. `condition` is `null` when `frozen` is.
  - `scored_remaining` and `replacement_max` in `trials` are the sums over prompts; `launches_max` is their sum.
  - **Writer runs.** Each writer's `max_runs` is `launches_max` times its per-trial cap (LS16), `per_tool_cap_write` (SR30).
  - **Subject API calls.** `subject_calls_max` counts as conformance QL26 does: for each live-safe tool of the forwarded set whose `calls` is not `null`, `launches_max` times its per-trial cap times its declared `calls.max`, the sum held to at most `launches_max` times `all_tools_cap` times the largest declared `calls.max` among them; plus every server start, `launches_max + 1` (one per trial and one for the tool-list check, which runs even when `launches_max` is `0`, LS45), times the declared `calls_per_start.max` (R53, R54).
  - Under the scripted agent the same counts are stated over the root `--trial-store` names.

## 14. Dollars

- **LS41. The price table.** The price table belongs to this version's rules: a price change, or a model added, needs a new steering version (SKD7). A subject file cannot declare prices: a table the file declared could understate a price and weaken the cap. Prices are US dollars per million tokens at the public API's standard rates, which a subscription credential does not pay; the plan states the figure is an estimate (LS36, `cost_estimate`). Output tokens include thinking tokens.

  | Model | Base input | 5-minute cache write | 1-hour cache write | Cache read | Output | Largest output, tokens | Context ceiling, tokens |
  |---|---|---|---|---|---|---|---|
  | `claude-sonnet-5-6` | `2` | `2.5` | `4` | `0.1` | `10` | `128000` | `1000000` |
  | `claude-opus-5-6` | `4` | `5` | `8` | `0.2` | `20` | `128000` | `1000000` |
  | `claude-sonnet-5-5` | `2` | `2.5` | `4` | `0.1` | `10` | `128000` | `1000000` |
  | `claude-opus-5-5` | `4` | `5` | `8` | `0.2` | `20` | `128000` | `1000000` |
  | `claude-haiku-5-5` | `0.5` | `0.625` | `1` | `0.05` | `2.5` | `128000` | `1000000` |

  - A row's canonical form, which the plan's `price` holds, is `json-shapes.md` §24's price row.
  - Each row holds the highest price set its model has at any prompt length, so its worst case is never understated: Haiku 5.5's row holds its prices for prompts over 100,000 tokens, the higher of its two sets. No row's model has a higher price set at any prompt length. The provider's fast mode and US-only inference are priced above the standard rates and are outside this table; LS17's environment and flags leave neither reachable in a trial.
  - The table's values are read from the provider's public pricing and model pages, every value of every row, on the date steering 1.2 was sealed, which `docs/specs/steering-collection-1.2-seal.md` records. Version 1.3 changes none. The pages give the largest output as "128K tokens" and the context ceiling as "1M tokens"; the table reads them as 128,000 and 1,000,000 tokens.
  - (Informative.) The probe's model was `claude-sonnet-5-5`.

- **LS42. Worst-case and expected dollars.** Every figure is an exact decimal (conformance Terms), computed and written in shortest form.
  - **One maximal turn** of a model costs its context ceiling times the highest of its four input prices, plus its largest output times its output price, both divided by 1,000,000. For `claude-sonnet-5-5` that is `1000000 × 4 / 1000000 + 128000 × 10 / 1000000` = `5.28`.
  - **A trial's worst case** is the profile's dollar limit plus one maximal turn, because Claude Code checks its dollar limit only after a response's cost is known (SR31): `0.5 + 5.28` = `5.78` for `claude-sonnet-5-5`. The probe measured an overshoot of $0.0006307 past a $0.002 limit, within one turn.
  - **Worst-case dollars** are `launches_max` times a trial's worst case.
  - **A trial's expected cost** is the mean reported cost of the observation records stored for this subject-file path whose `plan_model` is the subject file's `model` and whose cost was reported (LS32), in every pool, errored or counted, of the run's claimed tier, rounded up to six decimal places; with no such record, the subject file's `estimate`.
  - **Expected dollars** are `scored_remaining` times a trial's expected cost. They assume no errored trial.
  - (Informative.) The worst case assumes every trial fills the model's context window in its last turn. It is far above the probe's own worst case of about $35 a prompt at 40 trials, because it is a bound, not an estimate.

- **LS43. The cap.** The cap is the plan's `cap`, given by `--steering-cap` (conformance QL27). It applies to steering trials only; conformance calls have none (R62 as amended).
  - Before each launch, `pql` adds the dollars already charged for this run's own launches, recovery's charges excluded (LS33, LS40), to the trial's worst case; when the sum is above the cap, the launch does not start and the run stops with `cap_reached` (LS31, SR33). A running trial is never stopped by the cap.
  - A trial with no reported cost is charged its worst case (SR33). A launch failure, and a launch stopped at step 8 (LS24), is charged its reported cost when Claude Code reported one, else nothing: no prompt was sent.
  - An interactive approval with no cap runs every launch the plan counts. A non-interactive grade needs a cap (conformance's `steering_cap_missing`).
  - A cap of `0` is allowed; it stops before the first launch, so the run still makes the tool-list check (LS45).

- **LS44. The Claude credential.** Under a live agent, `pql` reads the variable the subject file's `credential.env` names. Unset or empty in a grade is conformance's `key_missing` (QL59, its steering condition); the plan-only run does not require it. Its value is bound to the approval by conformance QL27 HMAC when the variable is set at the plan-only run, so an approval made with one Claude credential cannot then run with another; a plan-only run with the variable unset binds no value, and its approval runs with any Claude credential (conformance QL27). `pql` passes the value to Claude Code as `CLAUDE_CODE_OAUTH_TOKEN` (LS17), whatever the variable's name, and to no other process. The Claude credential is not a credential of conformance's `live.credentials`: it is never sent to the relay, never part of the identity check, a recording, or a synthetic-recording test (conformance QL10, QL24).

- **LS45. The live tool-list check.** After the relay has started and before the first launch, `pql` starts the subject's server once on a segment of its own, under the subject's declared start budget, builds the served list (LS12) and stops the server. This start is counted in `subject_calls_max` (LS40). It runs even when every pool is full, and even with a cap of `0`.
  - Its segment has one lifetime window, bounded as LS25 bounds a trial's: past the subject's declared `calls_per_start.max` the relay answers 409 and forwards nothing more. No trial exists, so the refusal is no counted row; it fails the check only when the server then fails to start or list, `launch_subject` as below.
  - A server that fails to start or list is `launch_subject`, and the run stops with `launch_failed`, no trial.
  - When the served list's digest differs from the plan's `frozen`, or `frozen` is `null`, `pql` records the served list as the new frozen list and stops the run with `condition_changed`, before any trial (SR30, SAE3, SAE7). The next plan is stated from it.
  - Otherwise, when either of a prompt's sets names a tool the frozen list lacks, the run stops with `prompt_tool_absent`, naming the first such prompt in file order and, of the tools its acceptable and forbidden sets together name that the list lacks, the first in code-point order (SR6).
  - Otherwise, when a prompt's acceptable set holds every name of the frozen list, so that no first call could miss it, the run stops with `prompt_vacuous`, naming the first such prompt in file order, before any trial.
  - Each later launch compares its own served list again at step 3 of LS24 (SAE16).
