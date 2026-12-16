# Conformance collection 1.3: the change list (draft for review)

**Status:** draft, revision 9, 2026-12-13. This is phase 6's U7 design note (`docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`: SR2, KTD6 and the mode, scope and build table under Output Structure). Once reviewed, it becomes the closed list of changes in `docs/specs/conformance-collection-1.3/`. 1.3 starts as a full copy of sealed 1.2, and these are the only changes it makes. Revisions 2 to 6 answer five rounds of standards review, and revisions 7 and 8 the different-model review of the 1.3 text (`docs/agent-reviews/`, phase 6 PR2 log). SR, SKD and KTD ids are the plan's; the 1.3 text cites steering 1.0 by its own clause ids, or by topic until they exist.

## Principle

- **P1. Precedence.** This sentence goes into 1.3's preamble as written: "In a run whose scope includes steering, steering collection specification 1.0 governs the steering trials, the prompt checks, their place in the required set, and the `steering` members of the stated plan, the record and the report. This specification governs everything else. Where the two disagree, that is a defect to fix, never an override." Steering 1.0 also governs the recovery QL65 runs under the lock, in every live run whatever its scope, and the refusals of C8's steering-agent row.
- **P2. Conformance class.** A collector conforms to 1.3 only together with steering 1.0. 1.3 names no steering rule that it does not delegate to steering 1.0.
- **P3. Scoping.** These clauses, and no others, gain a first sentence saying they are about conformance: QL5, QL20, QL22, QL28, QL33, QL34, QL35, QL36, QL37, QL38, QL39, QL40, QL41, QL42, QL43, QL47, QL54, QL55, QL56, and the terms "Invocation" and "Call". The family clauses (QL44, QL46, QL48, QL49, QL51 to QL53) are about conformance by definition. A clause scoped this way governs only the conformance part, except a bullet of it that names steering; QL5's `steering` member and QL28's steering stops are such bullets. QL20's validation of the `live` section is not scoped: it applies to every live subject file whatever the scope, and only its size-bound arithmetic is about conformance. QL22's real-home reads and `real_home_unreadable` apply when the scope includes conformance, and QL59's `copy_changed`/`real_home_unreadable` row's condition gains "when the scope includes conformance" for `real_home_unreadable`; in a mixed scope the after-read happens when the conformance part closes (QL64), and steering 1.0 states the real home for trials. QL30 to QL32 and the term "Exchange" cover every exchange the relay carries, trial segments included: forwarding, redirects and the relay's bounds work the same for a trial, and QL32's bound is the one C11's `worst_case` uses. Steering 1.0 states bypass, remote failures, time, causes, classes and refusal records (QL33's for conformance) for trials.
- **P4. The conformance part closes first.** This text is a new clause, QL64: "In a mixed scope the conformance part closes before the first trial's launch record. At that point the real-home after-read, the key-leak decision (over conformance invocations only) and the recording set's exchanges are fixed. No event of the steering part changes a conformance check's observation, the set's content, or whether it is complete, except that a run ending before the judge is called leaves the set without `COMPLETE`, as any interrupted grade does (QL55)." §11 records that limit: `outcomes.json` and `COMPLETE` are still written after the judge (QL55), and the judge runs after the trials. Steering 1.0 places the steering part's own real-home, relay and credential events in its errored table (SR21).

  QL64 also amends the relay's ending for a mixed scope:
  - **The checkpoint.** QL29 gains a step for a mixed scope. After the relay has acknowledged the close of the last conformance segment, `pql` sends `checkpoint`. The relay hands over, truncated, every request it is still reading that arrived before `checkpoint_done`, on any segment or none, then sends `checkpoint_done` and keeps running. The relay's pipe protocol gains the two messages (`internal/relaywire`), in plan U17.
  - QL29's key-leak check and QL34's voiding of conformance checks are decided from everything `pql` has read up to `checkpoint_done`, not from the final report. A request handed over truncated at the checkpoint makes the key-leak probe `scan_bound` (QL47), as at the end. A request that arrives after `checkpoint_done` belongs to the steering part, and so does a request handed over truncated at the grade's end.
  - After `checkpoint_done`, reaching the grade's request count (QL32) stops the steering part, as steering 1.0 states, and changes no conformance check. An exchange bound reached on a trial's segment is placed by steering 1.0's errored table (plan SR21). The set's size bound counts conformance exchanges only, because steering exchanges are never recorded (plan KTD12).
  - After `checkpoint_done`, a relay's end or a steering stop withholds `COMPLETE` only when the judge is not called (P4). QL36's and QL28's withholding applies before `checkpoint_done`.
  - §12's rows on the relay's end and on reaching the request count say "in a mixed scope, at the conformance part's close (QL64)".

## Changes

### Modes, scopes and builds

- **C1. QL1, the mode-by-scope table, made total.** A *live agent* is an agent the build implements for live trials, whatever is installed on the machine. A build that implements none refuses as this table says. Whether Claude Code is installed and usable is decided before the plan, by C8's steering-agent row. The scripted agent counts only through the test entry. A scripted build's seam `live-agent=none` (C29) makes the collector act as one with no live agent, so the refused cell has a case whatever the build implements. A §12 reading: R43's "any other scope is rejected as usage" covers an offline scope that includes steering.

  Note (informative): phase 6's builds implement no live agent, and phase 7 adds the Claude Code driver.

  | Mode | Scope | Outcome |
  |---|---|---|
  | `offline` | `conformance`, `conformance+destructive` | As in 1.2 |
  | `offline` | any scope that includes `steering` | Refused, `mode_usage`, exit 2, in every build; the report's `refusal` is `{"rule": "QL1", "cause": "mode_usage"}` |
  | `live` | `conformance`, `conformance+destructive` | As in 1.2 |
  | `live` | `steering`, `conformance+steering`, `conformance+destructive+steering` | Runs with the collector's live agent. A collector with no live agent refuses the scope, `mode_usage`, exit 2, before any plan is stated, the plan-only run included. In a scripted build with `--agent scripted --agent-script <file> --trial-store <dir>`, it runs with the scripted agent against the declared origin. |
  | `live` | any scope that includes `compare` | Refused, `mode_usage`, exit 2, before any plan is stated (plan SR42) |
  | `live` | any other scope, `destructive` alone or `destructive+steering` among them | Refused, `mode_usage`, exit 2, before any plan is stated, as in 1.2 |
  | `replay` | `conformance`, `conformance+destructive` | As in 1.2 |
  | `replay` | any other scope | Refused, `mode_usage`, exit 2 |

  Offline steering is refused because 1.2 places no prompt check offline (QS3). In-scope steering with no prompt check would be UNCOVERED, and no rule reads it. No 1.2 case requests offline steering.
- **C2. Case-484 is retired.** `case-484` (live, `["steering"]`, expected `mode_usage`) is retired, and its id is not reused, because R43's amendment accepts that scope. It is the only 1.2 case whose outcome changes. Every other 1.2 case keeps its judge input and outcome. `case-482` (live `compare`) and `case-483` (replay `steering`) keep theirs.
- **C3. QL2 and R44, tiers.** A §12 reading: R44's "live grade" does not include an R32 test run. QL2's first sentence becomes "Except under the scripted agent, a live or replay grade claims the tier `live` (R44)", and QL2 gains: "Under the scripted agent the run's `claimed_tier` is `scripted`, and its prompt checks claim `scripted` (QT2)." Every conformance target of the run carries `live`, as in 1.2.
- **C4. QL58, QT1 and QE16, flags.** Four flags are new: `--agent scripted`, `--agent-script <file>` and `--trial-store <dir>`, which belong to scripted builds, and `--steering-cap <dollars>`, which every build has. `--trial-store` names the root of the scripted run's trial store (plan KTD16). `--agent`'s only value is `scripted`. A released build parses all three scripted flags and refuses them in every mode, exit 2 (R32, AE35); QT1 and QE16's exit-2 row name them.

  QL58's table lists `--steering-cap` for the live grade and the live plan-only run, and, in a scripted build, `--agent`, `--agent-script` and `--trial-store` for the same two. Each of the four is therefore "a flag of another mode" in offline and replay, refused by QL59's first `mode_usage` condition with QL1, as 1.2 refuses any such flag; and a scope C1 refuses outright (every refused row of its table) is "a disallowed scope", refused by the same condition with QL1. C1's refusal of a live steering scope in a collector with no live agent is not "a disallowed scope": it is decided at row 4 below, after rows 1 to 3. A released build lists the three scripted flags for no mode; like `--seam` there (1.2's §12 reading of 2026-12-04), they are refused by row 1 below with QL58, never as a flag of another mode. So a released build given `--agent scripted` with a live steering scope is refused with QL58 by row 1.

  1.3's QL59 numbers these conditions 1 to 6, as below, so that a case can name one (C29).

  QL59's `mode_usage` cell then gains these conditions, after its 1.2 conditions and in this order. The first that holds is reported, with the rule named:

  | # | Condition | `refusal.rule` |
  |---|---|---|
  | 1 | in a released build, `--agent`, `--agent-script` or `--trial-store`, beside 1.2's `--seam` | QL58 |
  | 2 | in a scripted build: `--agent` with a value other than `scripted`; or `--agent scripted` without both `--agent-script` and `--trial-store`; or either of those without `--agent scripted`; or any of the three with a scope that does not include steering | QL58 |
  | 3 | `--trial-store` naming the live trial store's root or a path inside it. Each path is resolved through its longest existing ancestor, with links resolved, followed by its remaining components, normalized, as §12 resolves `--record-to` | QL58 |
  | 4 | live, with a scope that includes steering, no `--agent scripted`, and a collector with no live agent | QL1 |
  | 5 | `--steering-cap` with a scope that does not include steering, or with a value that does not match `^(0\|[1-9][0-9]*)(\.[0-9]*[1-9])?$` | QL58 |
  | 6 | `--record-to` with the scope `steering` | QL58 |

  - In a mixed scope `--record-to` records the conformance exchanges only (plan KTD12, P4).
  - The plan-only run and the approving grade name the same agent, script and cap, because the plan holds them (C10, C15).

### Subject file

- **C5. Subject-file version 1.2.**
  - QS1, QS3, QL9, QL19, QL20 and the subject-file schema accept `1.2` beside `1.0` and `1.1`.
  - A version 1.2 file has everything 1.1 has, under the same rules. It may also hold a root `steering` object, schema `{"type": "object"}` in 1.3. Steering 1.0's subject-file schema validates the object's contents.
  - `live` is required for 1.1 and 1.2.
  - A 1.0 or 1.1 file holding `steering` is rejected, as any unknown member is.
  - QS2 gains: "A version 1.2 file whose `steering` object steering 1.0's schema rejects is rejected in every mode, exit 2" (plan SR5).
  - The reserved `prompts` object QS3 requires stays required in a 1.2 file, read only for its version string. It is not where steering prompts are declared; `steering` is.
  - `pql create` keeps writing version 1.1.
  - No QE2, QL3 or QL6 preimage hashes `subject_file_version` or `steering`. So a 1.1 file moved to 1.2, with only steering content added, keeps every offline and live check id.
  - Files the `steering` object names reach the stated plan through its steering block (C10), never through `declared_files`.
- **C6. QS5 and QL9, placeholders.**
  - QS5's list of places a placeholder may stand also holds each `steering` value that steering 1.0 allows to be a placeholder.
  - QS5's last override fires on a placeholder anywhere in the file except inside `steering`. That holds offline and in live, and QL9's sentence is reworded to match.
  - A placeholder inside `steering` changes no conformance check. Steering 1.0 states what it does to prompt checks.
- **C7. QL15, families.** "In any family" means the conformance families. 1.3 says nothing else about steering trials. Steering 1.0 states how its live-safe marking relates to `remote_safe` and `once`.

### Refusals

- **C8. QL59, new rows and conditions.** Each cites a 1.3 clause, except the steering-agent row, which cites steering 1.0's; the report's `refusal.rule` pattern widens for that one row (U8):

  | Order | Step | Refusal cause | Exit | Standing |
  |---|---|---|---|---|
  | immediately after the `live_declarations_missing` row | in live with a scope that includes steering: a file of version 1.1, a file with no `steering` object, or `live.mcp` `"none"` or a placeholder (QL9) | `steering_declarations_missing` | 2 | `not_determined` |
  | immediately after the `steering_declarations_missing` row | in live with a scope that includes steering: a refusal steering 1.0 lists for the steps before the plan. Its list is closed: under either agent, a model its price table does not hold; with a live agent, managed Claude Code policy, or Claude Code not resolvable to an absolute executable; under the scripted agent, an agent script that cannot be read or does not parse | the cause steering 1.0 gives, from the closed list `agent_policy_managed`, `agent_unavailable`, `model_unpriced`, `agent_script_unreadable`; `refusal.rule` names steering 1.0's clause | 2 | `not_determined` |
  | the `key_missing` row, second condition | in live with a scope that includes steering and a live agent, not the plan-only run: the Claude credential's variable unset or empty (QL11 as amended, C9) | `key_missing` | 2 | `not_determined` |
  | after reading the host facts, before the pre-check (QE5); a replay run never reaches it, so its order against `recording_unreadable` does not arise | in live, any scope, the plan-only run included: another live run holds the lock on this subject file's path (QL65) | `subject_locked` | 70 | `none` |
  | the approval row, after `approval_missing` and before `approval_mismatch` | in a non-interactive live grade with steering: a rebuilt plan whose steering block has no cap (QL27) | `steering_cap_missing` | 2 | `none` |

  - **QL65 is a new clause.** Every live run, conformance or steering, the plan-only run included, holds the lock on its subject file's path, with links resolved, from the row above until it exits (plan KTD12). QL65 states the lock itself, for every scope:
    - the lock is a file in the engine's store, under `locks/` (mode 0700), named by the SHA-256 of that path, opened or created with mode 0600, without truncation, and with close-on-exec (`O_CLOEXEC`), so no process the run starts inherits it; the file is never removed;
    - a run holds the lock by an exclusive advisory lock on that file (`flock`, `LOCK_EX` with `LOCK_NB`), held by `pql`'s process alone until it exits. Only "would block" (`EWOULDBLOCK`) is `subject_locked`; any other failure to open or lock the file, a store on a filesystem that does not support the lock included, is a store the engine cannot write, exit 70 (QE16);
    - once it holds the advisory lock, the holder truncates the file and writes its pid and process start time, for the operator's diagnosis only; no rule reads them, and no run writes the file without holding the advisory lock;
    - the operating system releases the advisory lock when its holder exits, however it exits, so a holder that is gone holds nothing and its lock is taken by the next run (plan KTD12's takeover).
  - **Order inside the steering-agent row.** Its conditions are tried in the order steering 1.0 states, not in the order QL59's row lists them.
  - **Recovery.** Every live run, whatever its scope, runs steering 1.0's recovery under the lock, immediately after the `subject_locked` row takes it and before the pre-check (QE5), so an orphaned trial from an earlier steering run is stopped and charged before any new run (plan KTD13, P1). Recovery touches only trials of this subject file's path, in the trial store the run reads: the live trial store, or the root `--trial-store` names under the scripted agent. Holding the path's lock shows that no other run is launching them. A launch record holds the subject file's path with links resolved. §11 records the limit: an orphan of a subject file since moved or deleted is never recovered.
  - **Lock scope.** This is new for conformance-only live runs: 1.2 had no lock. A replay run takes no lock.
  - **Report schema.** The report's `refusal.cause` enum gains `steering_declarations_missing`, `subject_locked`, `steering_cap_missing` and the four steering-agent causes. `refusal.rule`'s pattern also admits steering 1.0's clause pattern, fixed when steering 1.0's prefix is chosen (U8).
  - QL59's closing list of the checks a refusal costs nothing to make gains the lock and the cap.
  - **What stays as it is.**
    - A too-small cap is not a refusal: steering 1.0 stops trials at it (plan SR33).
    - QL59's `mode_usage` row cites QL1 as amended, and the two §12 readings that rely on it stay true.
    - Claude Code's copy is checked at the `copy_changed` row, as steering 1.0 states.
- **C9. QL10, QL11 and QL24, the Claude credential.** The Claude credential is not a credential the grade supplies, for QL10's identity check, for QL24's git-tree exception, or for a synthetic recording. QL11 gains its second condition: in a steering run with a live agent, the Claude credential's variable unset or empty is `key_missing`. Under the scripted agent no Claude credential is read, bound, required or named: C8's second `key_missing` condition, C11's notice and C12's binding do not apply, and the steering block's credential fields are `null`.

### Stated plan and approval

- **C10. QL26, scope and the steering block.**
  - `scope` lists `conformance`, then `destructive`, then `steering`, in that fixed order whatever order the request names them. The schema's enum gains the three live scopes with steering.
  - The plan gains a `steering` member only when the scope includes steering. Steering 1.0's stated-plan schema defines it (SR13, SR30). It holds at least:
    - prompts;
    - scored trials remaining;
    - the replacement maximum;
    - the maximum subject API calls and writer runs;
    - expected and worst-case dollars;
    - Claude Code's absolute path, digest and version;
    - the agent: `scripted`, or `claude-code`, the one live agent steering 1.0 knows. Under the scripted agent, Claude Code's path, digest and version are `null`, and the block holds the SHA-256 of the `--agent-script` file's bytes; under a live agent that digest is `null`;
    - the model;
    - the Claude credential's variable name and kind, `null` under the scripted agent;
    - the cap, a decimal string or `null`.
  - The plan's digest covers the member's canonical bytes, as it covers every member. A grade naming another agent, another script or another cap rebuilds a plan that differs, and is refused `approval_mismatch`.
  - QL26's list of what two collectors build the same plan from gains `--agent`, `--agent-script`'s bytes, `--steering-cap`, the pools held in the trial store the run reads, after recovery, and steering 1.0's frozen tool list.
  - `plan_version` becomes `2`.
- **C11. QL26, members by scope.**
  - `invocations` keeps one entry for every declared entry. With the scope `steering`, each entry's `invocations`, `remote_write_runs`, `bad_key_calls`, `forwarded_retries`, `forced_budget_calls` and `max_calls` are `0` and its `max_cost` is `"0"`; `max_calls_per_invocation`, `calls_per_start` and `cost_per_call` stay as declared, as for any entry that plans no run in 1.2.
  - `server_starts` and `enumerations` count the conformance part only. With the scope `steering`, each count is `0`. Trial server starts are counted in the steering block.
  - `totals` counts conformance calls and cost in `cost_unit`.
  - `worst_case` is QL32's bound, unchanged. It already counts every request the relay sends, trials included (plan KTD12).
  - `discovery_no_upstream` appears only when the scope includes conformance. `stop_other_users` appears in every live plan.
  - A scope with steering and a live agent adds `steering_trials_spend` last in the notices' order: the agent's trials are charged to the Claude credential. Under the scripted agent it is absent. The schema's `notices` limit rises to 5.
  - `remote_writes` appears when the conformance part runs a writer, or when the subject file's `steering` object marks as live-safe a writer this scope can forward: a destructive writer only when the scope includes `destructive` (plan SR7).
- **C12. QL27, the credential binding.** When the scope includes steering and the agent is a live agent, the pending file's binding of credential values also covers the Claude credential's variable, under §11's rule for a variable unset at the plan-only run. An approval made with one Claude credential cannot run with another (`approval_mismatch`).
- **C13. QL27, cost.** "The run has no cap and no stop for cost" becomes: "The run's conformance calls have no cap and no stop for cost; its steering trials stop at the dollar cap an unattended approval sets" (R62 as amended).
- **C14. QL27, the approval value** keeps its four parts. The §12 readings that refuse "a value without four parts" are unchanged.
- **C15. QL27, the cap.**
  - `--steering-cap <dollars>` is optional on the plan-only run. Its grammar is C4's condition 5. The plan states it in the steering block, so the plan's digest covers it (plan SR13, SKD11).
  - Without the flag, the cap is `null`.
  - When the plan-only run was given a cap, the approving grade must be given the same value, because the plan holds it, as QL58 says of `--record-to`. A grade given another value rebuilds a plan that differs and is refused `approval_mismatch`. A non-interactive grade given none is refused `steering_cap_missing` (C8's order), whatever the plan-only run was given.
  - An interactive approval needs no cap (SR32, R39).
  - A non-interactive grade with steering whose rebuilt plan has a `null` cap is refused `steering_cap_missing` (C8). The grade decides that from its own flags, before it compares the digest or reads the pending file (C8's row order).
  - The record's `live.approval` gains `steering_cap`, a decimal string or `null`, present only when the scope includes steering.

### Running and ending

- **C16. QL7 and QL45, the scorecard sentence and the warning.** QL7's sentence reads in 1.2: `This grade ran without confinement. The subject and its computations ran with your privileges, in a fresh home set by environment only.`
  - With a scope that includes steering and a live agent, it gains a third sentence: `Claude Code also ran unconfined, with your Claude credential, once for each trial.`
  - Under the scripted agent, it gains nothing.
  - With the scope `steering`, `The subject and its computations ran` becomes `The subject ran`, because no computation runs.
  - Conformance scopes keep the 1.2 text.
  - QL45's warning before the grade gains, with a scope that includes steering and a live agent: `and Claude Code runs unconfined with your Claude credential, once for each trial`. Under the scripted agent, and in conformance scopes, it keeps the 1.2 text.
- **C17. QL21, environments.** The table covers the subject, the computations and `pql-relay`. Steering 1.0 states Claude Code's environment and the gateway helper's (SR10, SR34).
- **C18. QL33 and QL34, windows.** Exchanges on a trial's segment belong to that trial's windows, which steering 1.0 defines (plan KTD15). QL34's refusal, with 409, of traffic between calls applies to conformance server segments only.
- **C19. QE16 and QL28, exit codes.** A steering stop ends the run in one of two ways:
  - with exit 70 as "ended early", carrying only the consequences P4 allows;
  - with the judge's own code, when steering 1.0's stop table runs the judge.

  QE16's 70 row names steering stops. Every steering exit code is one QE16 already holds, with its meaning. The record's `cost_report.target` enum is unchanged: steering's exchanges and dollars are in the record's `steering` object.
- **C20. QL20, the size bound.** The 5,133-check arithmetic covers conformance. Steering 1.0 bounds its own part of the judge input so that the whole input stays under the judge's cap (SR28). QL20 says that the two parts share the cap.
- **C21. QE3, QE6, QE7 and QE8.**
  - QE3's required set also holds the prompt checks steering 1.0 places.
  - QE7's `kind` is `plain` for conformance checks, and as steering 1.0 gives it for prompt checks.
  - QE6's X6 to X9 row reads: "engine, for a request the engine built; steering 1.0 places trials".
  - QE7's opening sentence ("for each check the engine sets these fields, and every field not listed to `null`") and QE8's ("for each check in the required set the engine sends one piece of evidence") are about conformance checks. Steering 1.0 states a prompt check's fields, and that a prompt check sends no evidence but trials (judge 1.0's X2 and X8).
- **C22. QE17, the store.** The store also holds steering 1.0's trial store and the subject-file lock (QL65). QE17's "kept only in the engine's store" gains one exception: a scripted run keeps its trials under the root `--trial-store` names.

### Recording sets and baselines

- **C23. QL54 and QL55.**
  - A set made under 1.2 or 1.3 is usable. It is read as written, and its `facts.json` is never rewritten.
  - `outcomes.json` and a set's `complete` read conformance checks and invocations only (P3, P4).
  - The recording-set schema accepts `spec_version` `1.2` or `1.3`.
- **C24. QL3 and QL4, ids and the live lane.**
  - A live prompt check takes the id steering 1.0 defines. The plain preimage and plain ids are untouched.
  - The `live` lane may hold prompt entries.
  - `live_preimages` gains a second branch, chosen by `scheme`, for steering 1.0's prompt preimage. The plain branch is unchanged. Until steering 1.0 names its scheme, the branch admits any scheme but the plain one; at U8 it is pinned to steering 1.0's scheme.
  - Scripted runs are never anchored (SR37), so every lane entry stays `live`.

### Record, report, versions and release

- **C25. Record and report.** `record.schema.json` and `json-report.schema.json` each gain a root `steering` member, present only in a live run whose scope includes steering, validated by steering 1.0's schemas. An offline or replay run refused for a steering scope carries none, so `case-483` keeps its report (C2). QL5 gains a bullet: in a live run whose scope includes steering, the record's `steering` member, as steering 1.0 states; QL60 gains the report's. It is `null` in a run refused or ended before the plan is stated, as QL60 makes `live`; otherwise it is an object, and steering 1.0 states its content at each later refusal or stop point.
  - `live.summary`'s `families`, `causes`, `refusals`, `exchanges`, `behaviours` and `authored` stay conformance-only.
  - Its `refusals[].rule` enum is unchanged.
- **C26. Versions.**

  | Field | 1.3 writes | 1.3 reads |
  |---|---|---|
  | `record_version`, `record.spec_version` | `1.3` | — (QE1: no stored record is read) |
  | `baseline_version`, `baseline.spec_version` | `1.3` | `1.2` or `1.3`, the two fields equal, by `baseline.schema.json`; `1.0` and `1.1` by QR5, outside this schema, as in 1.2 |
  | `behaviour_version` | `1.0` | `1.0` |
  | `plan_version` | `2` | `2` |
  | `report_version` | `3` | — |
  | `recording_version` | `1` | `1` |
  | recording set `facts.spec_version` | `1.3` | `1.2`, `1.3` |
  | `subject_file_version` | `1.1` (`pql create`) | `1.0`, `1.1`, `1.2` |
  | named-list, promotion-log, suite-manifest and census-catalogue formats | `1` | `1` |

  QE1's "reads" sentence follows this table.
- **C27. QR2, QR5 and QR15, carry-forward.**
  - Promotions made under 1.2 carry forward, at 1.2's manifest digest `4c45fbdb…`.
  - Promotions made under 1.1 still carry forward, at `ccf749cf…`.
  - QR15 names both digests.
  - `named/corpus-list.jsonl` stays byte for byte, so no case's standing changes.
  - 1.3's own manifest digest is recorded at its seal.
  - QR12 applies to the tested paths, which these changes move: `docs/specs/conformance-collection-1.3/` replaces `docs/specs/conformance-collection-1.2/` in each.
- **C27a. Version carry-forward.** Every sentence that names 1.2 as the current version names 1.3, and states 1.3's reading where 1.2's differs:
  - QL58's report column and QL60's heading: report version `3`;
  - QR9: the manifest names `docs/specs/conformance-collection-1.3/`;
  - QR17 and release-gate's introduction: 1.3 reads 1.0 to 1.3 baselines (QE1, QR5) and carries forward 1.2's and 1.1's promotions (QR2); QR17's seal facts are written at 1.3's seal;
  - QE1's rationale for `record_version` and `baseline_version` `1.3`: the steering members and the prompt preimage;
  - QL61's last sentence: 1.2's and 1.1's promotions (QR2);
  - QT6's named baseline: version 1.2 or 1.3; QE10's sentence on QL20: 1.3's largest conformance required set, steering 1.0 bounding its own part (QL20);
  - every schema's `title`.
- **C27b. §12 rows that the amended clauses reach.**
  - QS5's override in a live or replay grade: every placeholder except `secret` and those inside `steering` (C6).
  - The order in QL59's approval row, and a malformed `--approve` value: `steering_cap_missing` is decided before the digest is compared (C8, C15).
  - How a replay twin is compared: a mixed-scope twin may also differ in `scope`, `steering`, `live.approval.steering_cap`, `claimed_tier` and the prompt checks (C29).
- **C28. QL61 and QL63.**
  - QL61 names collection 1.3: its launcher evidence is gathered before 1.3 is sealed (plan U21).
  - QL63's private half carries forward. It gains seeded mistakes for C1, C4, C8, C10 to C12, C15, C23 and P4 (plan U20).

### The corpus format

- **C29. `case.schema.json` and QT6.**
  - `input` gains:
    - `agent` (`scripted`), `agent_script` (a path) and `steering_cap` (a decimal string);
    - `trial_store` (a path);
    - a QL58 seam `subject-lock`, with two values: `held` starts the run with the lock held by a live, foreign holder; `stale` starts it with a lock file naming a pid and start time that no longer exist and no advisory lock held, which the run takes (QL65);
    - a QL58 seam `live-agent=none`, which makes the collector act as one with no live agent (C1).

    QL58's seam list and `case.schema.json`'s `seams` enum both name the two seams and their values.
  - `covers` gains, in QT6's covers table, exactly these tags:
    - `mode:offline:steering:refused`, `mode:replay:steering:refused`, `mode:replay:compare:refused`, `mode:live:compare:refused` and `mode:live:steering:refused` (no live agent, by the seam);
    - `mode:live:steering:runs`, `mode:live:conformance+steering:runs` and `mode:live:conformance+destructive+steering:runs`, each earned by a scripted case;
    - `refusal:<cause>` for each new cause, and `refusal:key_missing:steering` for C8's second `key_missing` condition;
    - `usage:<n>` for each of QL59's numbered conditions 1 to 6 (C4). `usage:1` needs a released build, and `usage:6` needs `--record-to`, which QT6's runner alone passes, and only to a live case with a replay twin; so CASES.md's "Not expressible as a case" lists both, each with its engine test.
  - QT6's plan-only case: "with exit code 6, the rule QL26" gains "unless a row of QL59's table above the plan-only row refuses the run, when the case expects that row's exit code, rule and report", so a plan-only run refused by `subject_locked` has a case.
  - CASES.md's "Not expressible as a case" gains: a live steering run with the live agent, and C8's live-agent causes; engine tests cover them.
  - QT6's fill-in rule also fills Claude Code's absolute path and digest in a plan's steering block, and a placeholder `{LIVE_STORE_ROOT}`, the live trial store's root, replaced in `input.trial_store` as its whole value or its leading part, so that a case can reach C4's condition 3. The sentence goes after QT6's `account-home` sentences. `input.agent_script` and `input.trial_store` resolve as QT6's other input paths do.
  - `input.agent` and `input.steering_cap` are strings in the case schema, so that a case can give an invalid value and reach C4's conditions 2 and 5.
  - QT6's replay twin of a mixed-scope live case uses the conformance part of the scope, and expects the live record without its `steering` member and prompt checks. A live case with the scope `steering` has no replay twin.
  - Under the scripted agent no Claude credential is needed, so QT6's runner sets none (C9).

## Cases

The migration script re-emits every 1.2 case, changing only these:
- the version fields of C26: `report_version` in each expected report, and `plan_version` in each `plan.json`, including the invalid stated-plan examples, so that each still breaks exactly one rule;
- the digests that follow from those fields;
- C2's retirement.

It does not re-stamp input baselines or recording sets, which 1.3 reads as 1.2, and it changes no stored plan digest. CASES.md lists these fields as the migrated set (KTD6).

New cases:
- each cell of C1;
- each row and condition of C8;
- the moved subject file of C5, and a 1.1 file holding `steering`;
- C6's placeholder inside `steering`, offline and live;
- C10 and C11's plan members, for `steering`, `conformance+steering` and `conformance`;
- each rule of C15;
- P4: a steering-part event that leaves the conformance part unchanged;
- a steering record and report that validate against 1.3's schemas, and a report with `steering` `null` from a refusal before the plan;
- each row of C4's `mode_usage` table;
- a grade whose agent, script or cap value differs from the plan-only run's (`approval_mismatch`);
- a non-interactive grade given no cap after a plan-only run given one (`steering_cap_missing`);
- each steering-agent cause of C8 that a scripted build can reach (`agent_script_unreadable`, `model_unpriced`), and the lock taken from a holder that is gone (`subject-lock=stale`).

## Changes to the phase 6 plan

The plan's mode, scope and build table and KTD16 change in two ways:
- the test entry runs in `--mode live` only, with `--trial-store` naming its store root;
- an offline scope with steering is refused in every build (C1).

U17 also adds the relay's `checkpoint` and `checkpoint_done` messages and their tests (QL64's checkpoint).

U16's "extend the QL27 approval form with the dollar cap" becomes C15's `--steering-cap`, given to the plan-only run and, with the same value, to the approving grade. The approval form keeps its four parts.

## Schema follow-ups from revision 4

These change `scripts/migrate-collection-1.3.py`'s schema edits:
- the report's root `steering` admits `null` (C25); the record's does not, because no record is written before the plan is stated;
- the report's `refusal.cause` gains the four steering-agent causes (C8);
- the baseline's `baseline_version` and `spec_version` take `1.2` or `1.3`, equal (C26);
- the plan's steering block, when steering 1.0's schema is drafted, holds the agent token and the script digest (C10);
- the case schema's `seams` enum gains `live-agent=none` and `subject-lock=stale`, and `covers` admits C29's tags;
- `input.agent` and `input.steering_cap` become plain strings (C29);
- every schema's `title` names collection 1.3 (C27a);
- at U8: `refusal.rule`'s pattern admits steering 1.0's clause prefix, for the steering-agent row only, and the preimage branch's scheme is pinned (C24).
