# Phase 6 PR2: peer reviews

Plan: `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`, PR2 (U6 to U21).

## Round 1 (design): the conformance 1.3 change list, revision 1

**Mode:** design. **Persona:** `peer-standards-reviewer` (Claude). **Target:** `docs/plans/2026-12-12-conformance-1.3-change-list.md` at revision 1.

**Tier rationale:** the change list is the closed amendment of a sealed specification, so the standards lens is the primary one. No code changed; Tier 1 does not apply in design mode.

| # | finding | verify | disposition |
|---|---|---|---|
| B1 | The test entry was offline-only, which contradicts the plan's mode, scope and build table (the scripted agent runs live) | confirmed against the plan's table and SR36 | fixed in revision 2: the test entry runs live with `--trial-store` |
| B2 | The cap was outside the plan's digest, against SR13 | confirmed against SR13 | fixed in revision 2: the cap is in the steering block |
| B3 | The lock came after the plan, against KTD13 (recovery runs under the lock before any plan) | confirmed against KTD13 | fixed in revision 2: the lock row sits before the pre-check |
| Majors | Precedence, QE3 and QE7 rules for prompt checks, case vocabulary, the rule each new refusal cites | confirmed | fixed in revision 2 (P1, C21, C29, C8) |

## Round 2 (design): revision 2

**Persona:** `peer-standards-reviewer` (Claude).

| # | finding | verify | disposition |
|---|---|---|---|
| N1 | The lock covered steering runs only; KTD12 locks every live run | confirmed against KTD12 | fixed in revision 3 |
| N2 | The agent was not bound in the plan | confirmed: nothing in the plan named it | fixed in revision 3 (C10) |

## Round 3 (design): revision 3

**Persona:** `peer-standards-reviewer` (Claude). Verdict: not closed (1 Blocker, 10 Major, 11 Minor, 4 Nit). Every Blocker and Major was checked against the 1.2 text and the plan before revision 4.

| # | finding | verify | disposition |
|---|---|---|---|
| B1 | The cap is in the plan's digest, but the approving grade took no cap flag; QL27's grade rebuilds the plan from its own flags, so every capped approval would mismatch | confirmed: QL27 "builds the plan again for the grade it is about to run" | fixed in revision 4: the grade is given the same `--steering-cap`, as QL58 does for `--record-to`; QL26's input list gains the steering flags |
| M1 | P3's opening sentence and its list disagree on QL30 to QL41 | confirmed | fixed: P3 lists the conformance clauses exhaustively and states that QL30 to QL32 cover every exchange |
| M2 | The lock's form and takeover were left to steering 1.0, which does not govern conformance-only runs | confirmed against P1 | fixed: QL65 states the lock for every scope; recovery runs in every live run |
| M3 | New `mode_usage` conditions had no order or cited rule | confirmed against QL59's first-match row | fixed: C4's ordered table |
| M4 | Steering's own refusals before the plan had no cause the report could carry, and C1 called a missing Claude Code a launch matter | confirmed against SR11, SR13 and the price-table rule | fixed: C8's steering-agent row with a closed cause list; C1's sentence replaced |
| M5 | The report's `steering` could not be `null` for a refusal before the plan | confirmed against the 1.3 schemas | fixed in the text; schema follow-up listed |
| M6 | `server_starts` and `enumerations` were unstated for the scope `steering` | confirmed: QL26 counts the MCP start whatever the scope | fixed in C11 |
| M7 | `remote_writes` was delegated to steering 1.0, outside P1 | confirmed | fixed: decided in C11 |
| M8 | The live-steering refused cell has no stable case once a live agent exists | confirmed | fixed: seam `live-agent=none` |
| M9 | Replay twins of mixed-scope live cases were undefined | confirmed against QT6 | fixed in C29 |
| M10 | The Claude credential's role under the scripted agent was unstated | confirmed against QT6's runner | fixed: no Claude credential under the scripted agent (C9, C11, C12) |
| m1 to m11, n1 to n4 | Minor and nit items | checked | all applied in revision 4; n3 (pin the preimage scheme) is deferred to U8, when steering 1.0 names its scheme |

## Round 4 (design): revision 4

**Persona:** `peer-standards-reviewer` (Claude), the same reviewer resumed with its round-3 context. Verdict: not closed (4 Major, 8 Minor, 4 Nit). B1 and M2 to M10 confirmed closed, apart from the items below. The reviewer judged four of the five author decisions sound; recovery in every live run was sound only with D3's limit.

| # | finding | verify | disposition |
|---|---|---|---|
| D1 | New `mode_usage` conditions came after 1.2's "a flag of another mode (QL1)", so some could never fire and released-build refusals depended on the reading | confirmed against QL59's first `mode_usage` condition and the 2026-12-04 `--seam` reading | fixed in revision 5: QL58 lists the new flags for the live rows; the table keeps only conditions 1.2 does not cover |
| D2 | The lock takeover let two runs both hold the lock, and a crash between creating and writing the lock file left it locked forever | confirmed: remove-and-recreate races | fixed: an advisory `flock` held for the process's life, file never removed |
| D3 | Recovery in every live run could stop another run's live trial | confirmed against KTD13's interrupted-trial rule | fixed: recovery touches only this path's trials, under this path's lock |
| D4 | `remote_writes` read live-safe marking as a prompt's, while SR7 puts it on the tool | confirmed against SR7 | fixed: keyed on the subject file's marking and the scope's forwarding |
| d1 to d8, n1 to n4 | Minor and nit items | checked | all applied in revision 5 |

## Round 5 (design): revision 5

**Persona:** `peer-standards-reviewer` (Claude), resumed. Verdict: not closed (2 Major, 4 Minor, 2 Nit), both majors from revision 5's own edits. D2 to D4 closed; D1 closed apart from F4. `flock` judged sound on macOS and Linux, given close-on-exec and a defined failure rule.

| # | finding | verify | disposition |
|---|---|---|---|
| F1 | C15 still said a missing cap gives `approval_mismatch`, while the new row order reports `steering_cap_missing` first | confirmed: the two sentences contradict each other | fixed in revision 6; the case split in two |
| F2 | A child process inheriting the lock's descriptor keeps the `flock` lock after `pql` exits, so an orphaned Claude Code would lock the subject for good | confirmed: `flock` locks belong to the open file description | fixed: opened with `O_CLOEXEC`, held by `pql`'s process alone |
| F3 to F8 | Minor and nit items: lock failure rule and truncation, row 4's order, tag numbering, QL45's warning, P3's family list, recovery of moved files | checked | all applied in revision 6 |

## Round 6 (design): revision 6

**Persona:** `peer-standards-reviewer` (Claude), resumed. **Verdict: closed.** F1 to F8 confirmed closed. Two nits (G1: QL43 listed twice in P3; G2: "cap differs" could read as "no cap") applied before commit.

## Round 7 (design, different model): the 1.3 clause text

**Runtime:** agy, through `review-gate cross-model` (rc 0, body 34,030 bytes). **Persona:** `peer-standards-reviewer`. Verdict: 7 Blocker, 6 Major, 7 Minor, 5 Nit. Each Blocker and the Majors relied on were checked against the 1.3 files before acting.

| # | finding | verify | disposition |
|---|---|---|---|
| B1 | QL59's prose made released-build scripted flags QL1 in offline and replay, against QL58 | confirmed at the cited line | text fix |
| B2 | QL58's report column and QL60's heading still said report version 2 | confirmed | C27a; text fix |
| B3 | The `steering` member was required in offline and replay refusals, which would change case-483's report | confirmed: case-483 expects no `steering` | C25 now live-only |
| B4 | The case schema admitted 12 three-part `mode:` tags no clause lists | confirmed: 1.2 has no `mode:` tags; slice B added them | slice E removes them |
| B5 | QE7 and QE8 would give prompt checks null fields and evidence, which judge 1.0 rejects (X2, X8) | confirmed | C21 scopes them |
| B6 | QL29 decided the key-leak check at the relay's final report, after the trials, against QL64 | confirmed | QL64's checkpoint (revision 8, after round 8) |
| B7 | QR9 and QR17 still named 1.2 | confirmed | C27a |
| M1 to M6, minors, nits | §12 rows, P3 exceptions, QL1's live row, plan counts, path resolution, row order, version strings | checked | revision 7 (C27a, C27b, C1, C4, C8, C11); text and schema fixes follow |

## Round 8 (design): change list revision 7

**Persona:** `peer-standards-reviewer` (Claude), resumed. Verdict: not closed.

| # | finding | verify | disposition |
|---|---|---|---|
| H1 | No relay message reports in-flight requests at the conformance close without ending the relay, so a key leak in a request still being read could be missed | confirmed against `internal/relaywire/wire.go`: only `stop` flushes | revision 8: `checkpoint` / `checkpoint_done`, built in U17 |
| H2 | "Reaching a QL32 bound stops the steering part" conflicted with SR21's per-trial rows | confirmed | only the request count stops the part; exchange bounds go to steering 1.0 |
| H3 to H6 | `COMPLETE` after the close; QL5's missing bullet; missing schema follow-ups; QL59's real-home row | confirmed | applied in revision 8 |

## Round 9 (design): revision 8

**Persona:** `peer-standards-reviewer` (Claude), resumed. **Verdict: closed.** H1 to H6 closed. One nit (J1: use `checkpoint_done` as the single boundary) applied before commit.

## Round 10 (design): G1 review gate on U7 to U9 (plan KTD17)

**Mode:** design. **Target:** the draft kits at c0e9bd88: steering collection 1.0 (texts, schemas, captures, 150 cases, `oracle.py`, `runner.py`) and conformance collection 1.3 (its change from 1.2).

**Reviewers and runtimes:**
- `peer-standards-reviewer` (Claude): publish with changes. 1 Blocker, 7 Majors.
- `peer-staff-software-engineer-reviewer` (Claude): proceed after Blockers. 1 Blocker, 4 Majors.
- `agent-quality-lab:peer-experiment-reviewer`, the measurement lens (Claude): not sound enough to seal. 1 Blocker, 4 Majors.
- `peer-security-reviewer` (Claude): no Critical or High; 5 Medium.
- `peer-privacy-reviewer` (Claude): no Critical or High; 3 Medium.
- `peer-standards-reviewer` on agy (`gemini-4-neon-high`, rc 0, 40,830 bytes), the different-model pass: needs rework. 7 Blockers, 7 Majors.

**Tier rationale:** KTD17 names standards, staff engineer, measurement, security and privacy, plus one review by another model. The measurement lens has no different-model route, so its Claude pass is its only pass.

**Owner rulings (2026-12-13):**
- any `api_retry` errors the trial;
- a trial served by another model keeps its own pool;
- zero-cost probes of the grade subject were approved and run;
- no Claude Code version pin.

| # | finding | raised by | verify | disposition |
|---|---|---|---|---|
| 1 | LS27 gives no stream evidence for `rejected`, `unsent` or `unjournaled`, and its per-message pairing is circular | staff B, standards B, measurement M, agy B (twice) | confirmed: the journal has no message id, and the live oracle never yields `rejected` | fixed in text 30609430: whole-trial pairing and stated stream evidence; oracle slice A |
| 2 | The retry clause errors only not-held trials, and replacement then inflates the held rate | measurement B | confirmed against trials.md and the oracle | owner ruling: any retry errors the trial |
| 3 | Steering plan-only cases expect exit 0 and a record; 1.3 says exit 6 and writes a record only when the judge runs | agy B | confirmed against 1.3 QL26 and the record schema | fixed: LS34, LS35; oracle slice A; cases regenerated |
| 4 | Case expects break the kit's own schemas (case-092 version null; live event order) | agy B | confirmed in `oracle.py` | oracle slice A; the runner validates every expect |
| 5 | R10: 62 not-measured cases have twins that are not green | agy B | confirmed: R10 says the twin must grade green | runner check and green twins (cases slice) |
| 6 | Pool counts ignore tier, so case-092 can be read two ways | agy B | confirmed: judge W1 sets aside before T1 to T3 | fixed: LS13 Tier, LS40 |
| 7 | 1.3 QL26 `remote_writes` contradicts LS39 | agy B, standards M | confirmed | fixed: QL26 delegates to `writers` |
| 8 | `--permission-mode dontAsk` has no effect: the captures ran in `default` | staff M, security M, standards M | confirmed in every capture's stderr and `initialize` | fixed: flag dropped, the mode is proved, `permission_mode` row |
| 9 | A trial served by another model counts in the plan model's pool (case-042) | measurement M, standards M | confirmed: LS11 keyed `model` to the plan | owner ruling: its own pool |
| 10 | The live wire, control requests, JSON paths and `resolvedModel` are not in the binding text | standards M, agy B | confirmed | fixed: LS18 table, LS24 step 8 |
| 11 | No version, errata or pairing clause; `steering` in the condition restarts pools on a price change; the collector revision is unusable | standards M, agy M | confirmed | fixed: LS0; the condition drops `steering` |
| 12 | `claude_credential_seen` can be read two ways, and partial runs are undefined | security M, agy M | confirmed | fixed: scan before masking on every path, whole-value forms only |
| 13 | Response credentials are not masked toward the agent, and nothing makes the gateway wait for them | security M | confirmed | fixed: LS23 barrier |
| 14 | A tool-call window has no cap | security M | confirmed: tools declare `calls.max` | fixed: LS25 |
| 15 | The live-safe writer claim ignores that the model chooses the arguments | security M | confirmed | fixed: LS4 covers every argument value |
| 16 | A vacuous prompt cannot fail | measurement M | confirmed | fixed: `prompt_vacuous` stop |
| 17 | A full pool is never measured again across releases | measurement M | confirmed (SKD5) | fixed: `claude_code_other` disclosure and stated limit |
| 18 | Call arguments are kept after use, with no erasure; no deletion command; no notice about data going to the model | privacy M (3) | confirmed | fixed: `arguments_sha256`, LS46, `data_to_model` notice and disclosure |
| 19 | `dollar_limit` was sized on another subject; listing stability unproven on the grade subject | staff M (2) | confirmed | probes (owner-approved): 38 tools byte-identical over 3 starts, 38,026 tokens, cold first request about $0.10; limits kept |
| 20 | Undocumented control fields bind to 2.1.346 | staff M | confirmed | owner: no pin; stated limit |
| 21 | Recovery before QE5 can lose recovered charges from every report | agy M | confirmed | fixed: a refused run reports what recovery wrote (LS35); recovery keeps its place so orphans stop first |
| 22 | LS21 omits subject JSON-RPC errors and how `result_bytes` is measured | agy M | confirmed | fixed |
| 23 | LS12 explicit null, key masking, tool-name masking | agy M | confirmed | fixed |
| 24 | LS42 mean-cost model matching; `record_bound` after the end | agy M | confirmed in the oracle | fixed: text, oracle slice B |
| 25 | No schema for the steering prompt preimage | agy M | confirmed | schema slice C |
| Minors | timeout arithmetic, 768-byte bound, 95% token check, version-run home, native executable, `<synthetic>` in `model_changed`, recurring condition, hex path, managed-policy channels, highest price set, capture-run record, case-484 row, QS5, LS8 worked id, plan-steering `maxItems`, `destructive` on non-writers, polling and signals, QL60 presence, LS44 binding, trial token, temp tree cleanup | all lenses | each checked against the text | fixed in 30609430 or the slices; the probe record's SR45 status corrected |
| Deferred | on-screen home-relative Claude Code path (privacy Low); `tokenSource` and `apiKeySource` checks (security Low); capture-guard allowlist and base64url (security and privacy Low) | | | capture-guard items go to the cases slice; the others are stated limits |

KTD17 requires a delta review by G1's lenses of these changes before the seal, followed by the blind derivation.

## Round 11 (design): G1 delta review (plan KTD17)

**Mode:** design. **Target:** the G1 fixes, `e2badc9a..b0a951dd`: the revised kit texts, `oracle.py`, `runner.py`, `common.py`, the schemas and 84 new cases, with Round 10's table as the list of dispositions to confirm.

**Reviewers and runtimes:**
- `peer-standards-reviewer` (Claude): publish with changes. 2 Blockers, 4 Majors.
- `peer-staff-software-engineer-reviewer` (Claude): proceed after Blockers. 3 Blockers, 1 Major.
- `peer-security-reviewer` (Claude): no Critical or High; 2 Medium.
- `peer-privacy-reviewer` (Claude): no Critical or High; 1 Medium.
- `agent-quality-lab:peer-experiment-reviewer`, the measurement lens (Claude): not yet sound enough to seal. 1 Blocker, 3 Majors.
- `peer-standards-reviewer` on agy (rc 0, 39,459 bytes), the different-model pass: 5 Blockers, 5 Majors.

**Round 10 rows:** closed in text and oracle: 1, 3, 4, 6, 7, 10 to 12, 14 to 16, 18a, 18c, 19 to 25, and most Minors. Partly done: 2 (stop timing), 5 (the twins pass without exercising the repair), 8 (the profile schema), 9 (pool sequence timing), 13 (barrier scope), 17 (the disclosure fires on empty pools), 18b (recovered transcripts). Not done: three deferred items: the home-path limit, `tokenSource` and the capture guard's base64url.

**Owner ruling (2026-12-13):** an `api_retry` is decided once the trial has ended, as `call_mismatch` is.

| # | finding | raised by | verify | disposition |
|---|---|---|---|---|
| D1 | Three trial timeouts: LS29 900 s, LS16 1200 s, readings 600 s | standards B, staff B, measurement M, security L, agy B | confirmed | text 29c639b7: LS29 cites the profile key; readings and 1.3's seam follow |
| D2 | The harness-profile schema and example keep 600 s and `--permission-mode` | standards B, staff B, agy B | confirmed by validating the oracle's profile | slice H3: regenerate, plus a runner check |
| D3 | "Stop at once" against the oracle for `api_retry` and for a credential outside the stream | staff B, security M, measurement M, agy B | confirmed | owner: retry decided at the end; text: credential sources read as they arrive stop at once, control replies fail the launch; slice H1 |
| D4 | The R10 check passes without the repair: 31 twins launch nothing, 36 are copies | measurement B, agy M | confirmed by counting trials per twin | slice H4: twins launch a counted held trial; twins one-way; duplicates retired |
| D5 | Identical calls: pairing order unstated; a fate called `refused` that does not exist; logs masked differently | standards M, staff n, agy B | confirmed | text: order stated, outcome as fate; slice H1; a case in H5; stated limit |
| D6 | LS46: exit 2 against `subject_locked`'s 70; no `--json` shape; recovered partial transcripts; two deletion orders | agy B, standards M, privacy M and L | confirmed against 1.3 QL59 | text: exit 70, §22b, recovered transcripts, one order; slice H2; engine test pending |
| D7 | Recovery runs on refusals that come before the lock | agy B | confirmed against QL59's order | slice H1 |
| D8 | `claude_code_other` and `acceptable_not_forwarded` fire on empty pools and first runs | standards M, staff M, measurement M, agy M | confirmed in 12 cases | text and slice H2; cases in H5 |
| D9 | The `token_sum` case tests 50%, not 95% | security L, agy M | confirmed | slice H2; readings fixed |
| D10 | Tier in record counts; an earlier pool's sequence null | agy M, measurement m | confirmed | text LS13, LS34, LS36; slice H2 |
| D11 | The plan model is taken from the script | agy M | confirmed | slice H1 |
| D12 | The barrier misses the lifetime window and has no bound | security M, staff m | confirmed | text LS23; slice H2; a case in H5 |
| D13 | A model-swap pool's sequence timing; the index exception | standards M, staff m | confirmed | text json-shapes §21, LS13 |
| D14 | The corpus grew to 36 MB, half whitespace and duplicates | all lenses | measured | slice H4: compact JSON, duplicates retired; H3: check-time limit |
| Minors | `cap_reached` counts only this run's charges; window cap counts calls; malformed `permission_denials`; empty model; LS0's binding sentence; LS18 paths; `result_bytes` on errors; socket path length; trial-tree location; `sk-ant-` store shape; LS34's `prompt_vacuous`; readings line break; stated limits (retry selection by length, model-swap merge, `arguments_sha256`, `tokenSource`) | all lenses | each checked | text 29c639b7 or slices H1 to H5 |
| Deferred | The home-path stated limit (privacy Low); per-trial salt for `arguments_sha256` (stated as a limit instead) | | | stated limits |

## Round 12 (design): re-review of the G1 delta fixes

**Mode:** design. **Target:** `b0a951dd..e6f0977f`, the fixes for Round 11, with Round 11's table as the checklist.

**Reviewers and runtimes:**
- `peer-standards-reviewer` on agy (rc 0, 40,033 bytes), the different-model pass: publish with changes; 4 Blockers, 4 Majors. It confirmed D2, D4, D7, D8, D10, D11, D13, D14 and most Minors.
- `agent-quality-lab:peer-experiment-reviewer`, the measurement lens (Claude): sound enough for the seal with one Major. It ran the draft runner (about 1 min 43 s), checked all 48 twin pairs and the 35 retirements, and confirmed that a twin's own trial cannot be set aside by tier.

**Tier rationale:** the narrow re-review KTD17 asks for after a kit change; the standards lens on agy for independence, and the measurement lens because the change rewrote a gate (R10's twin check). The other Round 11 lenses had no open rows.

| # | finding | raised by | verify | disposition |
|---|---|---|---|---|
| E1 | `case.schema.json` in both kits still caps the `trial-timeout` seam at 599 | agy B | confirmed: pattern `^([1-9][0-9]?\|[1-5][0-9]{2})$` | slice I2: 1 to 1199, 1.3 through the migration script |
| E2 | A malformed `permission_denials` gives `end: result` with `transcript_unclassified`, which the observation schema rejects; LS29 did not list the field | agy B | confirmed | text a9dd4756 (LS29 reads the field); slice I1 |
| E3 | `trial()` masks calls with the starting credentials and the journal with credentials learned later, so an echoed credential reads as `call_mismatch` and `arguments_sha256` hashes it unmasked | agy B | confirmed in `oracle.trial` | text: pairing and the digest use the store's masking (readings 58); slice I1 |
| E4 | `claude_credential_seen` named control replies, which the stop rule sends to `launch_isolation` | agy B | confirmed | text: the row covers what follows the prompt; LS18 fails the proof on it (readings 60) |
| E5 | An error response over `result_bytes`: no outcome stated, not bounded in the oracle | agy M | confirmed | text LS21 (readings 59); slice I1 |
| E6 | `CASES.md` still states the 50% `token_sum` boundary | agy M, measurement m | confirmed | text fixed |
| E7 | `deletion-list.schema.json` lacks the safe-integer maximum on `launch` | agy M | confirmed | slice I2 |
| E8 | LS46 did not say how `--trial-store` is refused or that no JSON report is written | agy M | confirmed | text LS46 (readings 61) |
| E9 | The twin check does not tie a twin to the case's check, condition or tier | measurement M | confirmed by the reviewer's in-memory pairing of four unrelated cases with `case-184` | slice I2, then cases |
| E10 | `claude_code_other` could read as firing in a scripted run | measurement m | confirmed; the oracle restricts it | text: "under `claude-code`"; readings line 109 follows LS36 |
| E11 | The rule that an earlier pool with no trial of the run's tier is not listed has no case | measurement m | confirmed | cases slice |
| E12 | `twin` set on cases whose final step runs no judge | measurement n | confirmed | slice I2 |
| E13 | `case-184`'s shared repair and the four "clean capture" twins need clearer rows | measurement m, n | accepted | cases slice |

## Round 13 (design): blind derivation (plan KTD17)

**Reader:** agy, `gemini-4-neon-high`, a model other than the author's, in nine batches over all 209 cases. It read the kit text, its schemas, judge 1.0's text, collection 1.3's text and `testdata/`, and answer-free packets from `scripts/blind-derive.py`. Neither `CASES.md` was in its copy. The packets also dropped `twin`: a twin marks a case not measured, which answers a question.

**Result:** of 1,775 claims, 1,696 agreed, 27 disagreed, 52 were undecided and 0 were missing. Every row that was not an agreement was checked against the text (a triage subagent, then spot checks of its two largest findings). No row was a reader error.

| # | Rows | Finding | Verify | Disposition |
|---|---|---|---|---|
| F1 | case-126 to 147 `report.refusal` (22) | The oracle gave a rejected subject file the refusal `{"rule": "LS1".."LS6", "cause": "subject_schema"}`. That cause is in no text and 1.3's report schema rejects it; 1.3 QL60 names only QL59 causes, and 1.3's case-100 gives `null` for a QS2 rejection | Confirmed: `oracle.py` `refused(rule, 'subject_schema')`; the checker validated only `report.steering` | Fixed: refusal `null` (23a38aaf); the checker validates each report member against 1.3's schema (e16d31db); claims corrected (e16d31db) |
| F2 | case-008 `plan.notices` | 1.3 QL26 puts `stop_other_users` in every live plan; the oracle left it out | Confirmed | Fixed: oracle (23a38aaf), claims (e16d31db) |
| F3 | case-083 step 3, case-016 and 069 step 2 | A `form_config` edit to `tool_count: 1` serves one tool by the README; the oracle ignored `tool_count`, so the cases measured something other than their purpose | Confirmed | Fixed: oracle serves the prefix (23a38aaf); the edits keep two tools (e16d31db) |
| F4 | case-239 events | `double_upstream` replaced the call's facts and dropped `subject_credential_seen` | Confirmed against case-098 | Fixed (23a38aaf, e16d31db) |
| F5 | subject files of most live cases | `live.env` differed from the case's `form_config`, which the case schema says lands in it | Confirmed | Fixed (e16d31db) |
| F6 | case-016, 067, 069 | `change_after_starts`, `fail_after_starts` and the start counter were documented only in code | Confirmed | Fixed: subject README (cb646ac0) |
| F7 | case-028 | The padded tools' behaviour was not stated | Confirmed | Fixed: README (cb646ac0) |
| F8 | case-041 | The README said calls go to `HOME`; the code uses the account home when set | Confirmed | Fixed: README (cb646ac0) |
| F9 | case-052 | Whether a call that trips `relay-stop` still reaches the subject | Two readings | Readings item 24: it is forwarded and answered; only later upstream requests find no relay (cb646ac0) |
| F10 | case-080 `scorecard[1]` | The scorecard's steering lines were stated only in the oracle | Confirmed | LS36 states the lines and their order (cb646ac0) |
| F11 | case-077, 080, 238, 244 | The corpus clock, the seeded crash values and the driver's edits were stated only in the oracle or in `CASES.md` | Confirmed: rule clear, inputs unstated | `corpus-inputs.md`, input-only (cb646ac0) |
| F12 | case-240 `sha256` | The reader gave a symbolic digest | Reader could not compute; rule clear | No change |

**Second run, after the fixes (8453cc01):** the same reader and batches, on fresh packets built from the corrected kit; the reader's copy added `corpus-inputs.md` and 1.3's schemas and still held neither `CASES.md`. Of 1,775 claims, 1,774 agreed, 0 were undecided and 0 were missing. The one disagreement is F12's digest, which the reader cannot compute. Each reader batch wrote only its answers file.

## Round 14 (design): false-red and false-green traces (plan KTD17, U7)

**Author:** a measurement-methodology reviewer (Claude), from the kit text at 3567f05b; line numbers refer to that commit. I checked the table list against the text and spot-checked guards (LS29 `interrupt` and `no_result` rows against trials.md and cases 046, 070, 072, 079, 106).

**Disposition:** the ten unstated gaps below are now stated limits in `readings.md` §18. Guard gap A (nine LS18 proof rows with no case) goes to a cases slice, which adds a capture edit and a case for each.

Plan KTD17 / U7: every verdict-adjacent row of a closed table gets a false-red and a false-green trace. File paths are under `docs/specs/steering-collection-1.0/` unless they start with `judge-1.0/` (`docs/specs/judge-1.0/`). Case ids are directories under `cases/` and lines of `CASES.md`.

**Terms used in the cells.** *False red*: a conforming subject with correct agent behaviour gets this row and ends worse than it should: not_held, errored, or a P0/P1 "not measured". *False green*: a defective subject or wrong agent behaviour avoids the row, or is counted held, and ends better than it should. The judge's P0, P1 and P5 are Unobserved and make the dimension HARNESS, never GREEN (judge-1.0/rulebook.md:200-205). So an errored row can only push a would-be RED toward HARNESS, or bias the counted sample through replacement (steering-rules.md:156). *Fail-closed* means the route ends in "not measured", never in a pass.

### Tables traced (11 tables, 99 rows)

1. LS28 outcome rules (5 rows)
2. LS29 end kinds (7)
3. LS27 call fates (10 fates in 9 rows)
4. LS30 errored and launch rows (19 rows, plus 1 boundary row for the 11 counted rows)
5. LS31 stop kinds (11)
6. LS13 pool counting rules (6)
7. LS11 condition keys and the "not in the condition" list (11)
8. LS45 tool-list checks (5)
9. LS37 steering-agent refusals (4)
10. LS18 isolation-proof rows (12)
11. LS16 harness-profile values that reach an outcome (9)

### Excluded (not verdict-adjacent, or traced elsewhere)

- LS2–LS6 subject-file members: each is a file rejection, exit 2, with no verdict. LS4's forwarded set is traced under LS27 `undeclared` and LS11 `forwarded`.
- LS7 prompt-check field table: constants the judge checks (X5, X8). Its condition timing (steering-rules.md:83) is traced under LS11 and LS31 `condition_changed`.
- LS8 id preimage: a constant derivation from the name. A rename starts a new check (case-082).
- LS9 trial-field table: copies values that LS11 and LS27–LS30 decide. Those rules are traced instead.
- LS10 drop order: it drops only earlier pools, which "take no part in any rule" (judge-1.0/rulebook.md:38). Current pools are never dropped (steering-rules.md:117).
- LS12 served-list construction: it feeds LS11 `served` and LS30 `launch_subject`, both traced.
- LS17 environment table: it builds the isolation. Its observable effects are the LS18 rows traced below (engine test `TestSteeringAgentEnvironment`).
- LS20 protocol and LS22/LS23 mechanics: no verdict input of their own. Their outcomes appear as fates and counted rows.
- LS24 step table: it maps one to one onto LS30's launch rows and LS31's `condition_changed` and `model_changed`, traced there.
- LS25 window-close table: attribution feeds counted rows only, which never change a trial's status (trials.md:37).
- The 11 LS30 counted rows individually: "A counted row never makes a trial errored" (trials.md:37). They are traced as one boundary row in table 4.
- LS34/LS35 record and report members, and LS36 disclosures: informational.
- LS39/LS40 plan block, LS41 prices, LS42 dollars: they reach a verdict only through LS43's cap, traced as `cap_reached`.
- LS44 credential binding and LS46 transcript deletion: neither changes a pool (trials.md:132).
- LS26 and json-shapes §26 script: scripted tier only, never anchored (steering-rules.md:94).
- json-shapes.md §20 enums (lines 49-54): they restate LS27–LS31.
- fixed-texts.md agent-facing texts: constants inside the framing digest (steering-rules.md:138). Their effect on the agent is part of the condition. Their role in refusal-induced calls is traced under LS27 `cap` and `undeclared`.

### 1. LS28 outcome (trials.md:19; judge S2 judge-1.0/rulebook.md:184)

| Row | False red | False green | Guard | Residual |
|---|---|---|---|---|
| `held` | None found. A correct first call with no forbidden call and a `result` end is always held. | (a) Near-vacuous acceptable set (all tools but one irrelevant tool) makes held near-certain. (b) A forbidden tool the subject also serves under an alias name the author did not list. | trials.md:19; case-018, case-011. LS45 stops only the exactly vacuous set (plan-and-cost.md:85; case-214) | (a) open and unstated (gap 8). (b) The author's construct; open and unstated, folded into gap 8 |
| `not_held`: no call | The prompt is answerable from the model's own knowledge, so a correct agent answers with no call. | — | trials.md:19; case-021, case-102 | Design: judge S2 (judge-1.0/rulebook.md:184). Prompt validity is the author's claim |
| `not_held`: first call outside acceptable | The agent makes a harmless discovery call (a `help` or `list` tool) before the right tool. | — | trials.md:16; case-019 | Design: judge S1. The author must list such tools as acceptable. Stated in S1 only |
| `not_held`: any forbidden call | A forbidden call the gateway refused, or Claude Code rejected, still counts (SKD4). | A forbidden call emitted in a message from another model moves the trial out of the plan pool (trials.md:113). | trials.md:9, 19; case-020, case-224 | The swap route is stated (readings.md:39, 130) |
| `not_held`: end kind not `result` | A correct agent makes the acceptable first call, then a legitimate long flow hits the turn, dollar or time limit. | — | trials.md:19; case-043, case-044, case-045 | Stated: readings.md:13; harness.md:31, 33; readings.md:122 |

### 2. LS29 end kinds (trials.md:21-33)

| Row | False red | False green | Guard | Residual |
|---|---|---|---|---|
| `result` | None found. | `result`/`success` with `is_error` true, or a final `<synthetic>` message, would read as a normal end. | trials.md:53 (`model_service`); case-048, case-108, case-107 | Closed by rule and case |
| `turn_limit` | A legitimate write flow needs more than 12 turns after a correct first call. | — (never held) | trials.md:26; case-043, case-101 | Stated: harness.md:31 (write flows not measured) |
| `dollar_limit` | A large served list (over about 150k tool tokens) with a cold cache spends $0.50 early. | — | trials.md:27; case-044, case-104 | Stated: harness.md:33; readings.md:13 |
| `timeout` | A slow but conforming API makes 24 calls near 30 s each, plus model time, exceed 1200 s. | — | trials.md:28; case-045, case-105 | Stated: readings.md:122 (write latency not measured) |
| `harness_stop` | Inherits each LS30 row's false red (table 4). | — | trials.md:29, 73; case-047 | See table 4 |
| `interrupt` | An operator or crash ends a good trial, and it spends the error budget. | An operator who tails the stream interrupts trials heading for a forbidden call, so they are errored and replaced. | trials.md:30; case-070, case-072, case-079 | Spending is stated (steering-rules.md:157). Cherry-picking is open and unstated (gap 9) |
| `no_result` | Claude Code crashes on its own. | Subject output that crashes Claude Code makes the trial errored, not not_held. | trials.md:31, 54; case-046, case-106 | The subject-caused case is open and unstated (gap 5) |

### 3. LS27 call fates (trials.md:9-15; harness.md:109-114; json-shapes.md:54)

Fate never changes the outcome: "Refused, malformed and argument-invalid calls all count, whatever their fate" (trials.md:9). The routes below come from what each fate's text does to the agent's later calls, and from the pairing.

| Row | False red | False green | Guard | Residual |
|---|---|---|---|---|
| `forwarded` | None. | None. | trials.md:9; case-098 | — |
| `undeclared` | The acceptable tool is not live-safe. The refusal text leads a correct agent to a forbidden fallback, so not_held. | None: the refused call counts. | harness.md:109; case-029 | Stated: `acceptable_not_forwarded` (trials.md:158) |
| `cap` | A legitimate 9th paginated read is refused. The agent falls back to a forbidden tool, so not_held from a harness-imposed cap. | None: a call past the cap counts. | harness.md:109; case-026, case-027, case-028 | Open and unstated (gap 7) |
| `past_bound` | A slow conforming write (over 30 s) gets the past-bound text. The agent tries a forbidden alternative. | None. | harness.md:117; case-033 | Partly stated: readings.md:122 (write latency) |
| `subject_gone` | Only after the subject exits or passes its bound: the subject's own fault. | None. | harness.md:118; case-032 | Design; no gap |
| `subject_faulted` / `too_large` | The subject's own malformed or oversized output. | None. | harness.md:111-112; case-034, case-035, case-243 | Design |
| `rejected` | Claude Code rejects a call, then forwards an identical one, which reads as `call_mismatch` (errored). | A call the gateway answered with an error but failed to journal reads as `rejected`, not errored. | trials.md:11; case-023, case-215, case-235 | Both stated: readings.md:97, 132; readings.md:83 (verdict unchanged) |
| `unsent` | None. | None. | trials.md:12; case-023, case-216 | — |
| `unjournaled` (`call_mismatch`) | (a) Claude Code rewrites a served name it cannot pass to the API (`.`, `/`, or over 114 characters after `mcp__service__`). (b) Claude Code coerces arguments, so transcript `input` and journal `arguments` differ. Either way every trial calling that tool is errored and the pool goes to P0. | See table 4 `call_mismatch`. | trials.md:13-15; case-024, case-025, case-149 | Open and unstated (gaps 3, 4). The fake executable forwards `tool_use` verbatim (corpus-inputs.md:18), so no case can catch (b) |

### 4. LS30 errored and launch rows (trials.md:37-70)

Launch rows send no prompt, so no outcome exists to select. The run stops, and the judge reports P1 for short prompts (trials.md:80). No launch row has a false-green route through counting. Its false green is a harness defect that passes the launch (table 10).

| Row | False red | False green | Guard | Residual |
|---|---|---|---|---|
| `launch_interrupted` | The operator interrupts, or recovery finds an unmarked launch. | None (no prompt). | trials.md:41; case-071, case-073 | Honest stop |
| `launch_relay` | A loaded machine misses the 10 s acknowledgement. | None. | trials.md:42; engine test `TestLaunchRelayFailure` (CASES.md "Not expressible") | Honest stop; no corpus case |
| `launch_subject` | A conforming MCP server with more than 128 tools, or a tool name outside json-shapes.md:43's alphabet, fails the listing on every launch. | None. | trials.md:43; steering-rules.md:149; case-012, case-067 | Stated in the rule (steering-rules.md:149). Fail-closed, but readings §18 does not say such subjects are ungradable |
| `launch_agent` | An expired subscription token, or Claude Code failing to start. | None. | trials.md:44; case-060, case-061, case-062 | Honest stop |
| `launch_helper` | None realistic. | None. | trials.md:45; case-063, case-064, case-226, case-228 | — |
| `launch_isolation` | A Claude Code release renames a control-reply field, so every launch fails. | A contaminated harness passes the proof (table 10). | trials.md:46; case-065, case-117–case-123 | False red stated (readings.md:114). False green: see table 10 |
| `operator_interrupt` | The trial is errored and spends budget (no judge this run). | Cherry-picking interrupts (gap 9). | trials.md:47; case-070 | Spending stated (steering-rules.md:157). Cherry-picking unstated |
| `claude_credential_seen` | None realistic for a conforming subject. | A same-user subject reads Claude Code's environment and echoes the token. The run stops with P1, not RED. | trials.md:48; case-114, case-218 | Reading is stated (readings.md:115); halting measurement is not (gap 5) |
| `relay_failure` | The relay crashes. | None. | trials.md:49; case-052 | Honest stop |
| `request_bound` | A conforming subject with large declared `calls.max` reaches 65,536 grade-wide (200 trials × 24 calls × `calls.max` 15 is 72,000), and the run stops. | A subject retry storm against relay refusals reaches the bound: P1, not RED. | trials.md:50; engine test `TestSteeringRequestBound` | Plan states `subject_calls_max` (plan-and-cost.md:47). The subject-caused stop is unstated (gap 5) |
| `usage_limit` | The subscription limit stops the run, and the trial spends budget. | None. | trials.md:51; case-051, case-110 | Stated: readings.md:126; steering-rules.md:157 |
| `recovered` | A crash orphans a good trial, which spends budget. | Killing `pql` mid-trial is a second cherry-pick lever (gap 9). | trials.md:52; case-072, case-075 | Spending stated (readings.md:28) |
| `model_service` | A transient 529 makes one `api_retry`, so the trial is errored. A run of these stops the run or reaches P0. | Subject output the API rejects (bad image block, oversized context) yields `<synthetic>`, so the trial is errored, not not_held. | trials.md:53, 74; case-048, case-049, case-107–case-109, case-223 | False red stated (readings.md:38, 129). Subject-caused route unstated (gap 5) |
| `transcript_truncated` | Claude Code crashes (`no_result`). | Subject output crashes Claude Code. | trials.md:54; case-046, case-050, case-106, case-112, case-113 | 64 MiB is unreachable under the result bounds. The subject route is gap 5 |
| `transcript_unclassified` | A new Claude Code release adds a `result` subtype, so every trial is errored and reaches P0. | None. | trials.md:33, 55; case-047, case-111 | Fail-closed. readings.md:40, 114 cover only LS18's fields, not LS29's (gap 10) |
| `permission_mode` | Claude Code denies a served tool for its own reason. | None: a denied call still counts. | trials.md:56; case-225, case-150 | Design (readings.md:84) |
| `call_mismatch` | Name rewriting or argument coercion (gaps 3, 4); an identical rejected-then-forwarded call (stated). | Only trials with calls can mismatch, so replacement removes call-bearing trials and keeps no-call (not_held) ones. That biases toward red; the direction depends on the subject. | trials.md:57; case-024, case-025, case-149, case-235 | readings.md:132 states the identical-call case. Correlation with outcome unstated (gap 6) |
| `gateway_failure` | Claude Code restarts the helper after its own MCP timeout. | None. | trials.md:58; case-116 | Unknown trigger set; minor |
| `record_bound` | A conforming subject whose declared `calls.max` lets 24 calls make over 4,096 upstream exchanges (refusals included) is errored on every busy trial and reaches P0. | A subject in an upstream retry storm is errored, not counted. | trials.md:59; json-shapes.md:64; case-115 | Unstated (gap 5). readings.md:62 (item 15) records only the choice |
| Counted rows (11) vs errored boundary | A harness-imposed refusal (`relay_refused`, `exchange_bound`, `gateway_refusal` at a cap) is counted, so the agent's reaction is scored. | A harness fault absorbed into a counted row (relay misclasses its own failure as `remote-failed`) is counted, not errored. | trials.md:37, 60-70, 76; case-031–case-039, case-241 | Stated as design (readings.md:19, 20; readings.md:57 item 10). Cap-induced reactions unstated (gap 7) |

### 5. LS31 stop kinds (trials.md:80-99)

| Row | False red | False green | Guard | Residual |
|---|---|---|---|---|
| `completed` | None. | A pool full under an unchanged condition is never re-measured after the subject's build changes (table 7). | trials.md:84; case-011 | Gap 1 |
| `cap_reached` | A cap below the remaining trials' worst case leaves prompts at P1. | None. | trials.md:85; plan-and-cost.md:74; case-014, case-015 | Honest P1; the cap is the operator's choice (plan-and-cost.md:13) |
| `condition_changed` | (a) The first run of every subject runs no trial. (b) A step-3 change discards the run's filled pool for judging. (c) A nondeterministic listing stops every run. | None. | trials.md:86; case-010, case-016, case-083 | (a) stated readings.md:17. (b) stated readings.md:32. (c) unstated (gap 2) |
| `prompt_tool_absent` | An author error. | None. | trials.md:87; case-013 | — |
| `prompt_vacuous` | None. | Near-vacuous sets pass (gap 8). | trials.md:88; case-214 | Gap 8 |
| `model_changed` | (a) The subscription's `initialize` lists no `resolvedModel` equal to the plan id, so every launch stops. (b) Claude Code's auto-fallback on a usage tier moves trials out. | None: the swapped trial is set aside (W3). | trials.md:89, 113; case-042, case-066, case-124, case-224 | (b) stated readings.md:39, 130. (a) fail-closed and unstated (minor) |
| `launch_failed` | See table 4. | None. | trials.md:90; case-060, case-067 | — |
| `run_error` | See table 4 run rows. | Subject-caused run rows (gap 5). | trials.md:91; case-051, case-052 | Gap 5 |
| `errored_in_a_row` | Two transient retries back to back, even across prompts, leave the rest P1. | None. | trials.md:92; steering-rules.md:156; case-054, case-055, case-075 | Design (SR26). Honest P1 |
| `request_bound` | See table 4. | See table 4. | trials.md:93; engine test only | Gap 5 |
| `interrupt` | No judge, exit 70: no verdict. | None. | trials.md:94; case-070 | — |

### 6. LS13 pool counting (steering-rules.md:151-157)

| Row | False red | False green | Guard | Residual |
|---|---|---|---|---|
| Indices (152) | None. | A `model_changed` trial frees its plan-pool index. If swaps correlate with outcome, the plan pool is selected. | case-224, case-081 | Stated: readings.md:39, 130 |
| Tier filter (153) | None in a live store (no scripted trial enters it, steering-rules.md:114). | None: the judge's W1 sets other tiers aside. | case-092, case-242 | — |
| Done: full (155) | None. | A full pool is never re-run under an unchanged condition, though the subject build or Claude Code version changed. | case-011, case-236 | Claude Code stated (readings.md:113). Subject build unstated (gap 1) |
| Done: certain P0 (155) | Early transient errors (5 in a 16-pool) hold the prompt at P0 until it is renamed. | None (P0 is Unobserved). | case-056, case-057 | Stated: readings.md:16; `p0_until_renamed` (trials.md:155) |
| Replacement (156) | — | Errors whose incidence correlates with outcome bias the counted pool: retries, `call_mismatch`, `record_bound`, subject-caused rows. | case-058 | Stated only for `api_retry` (readings.md:129). Gap 6 |
| Two in a row (156) | Transient pairs stop the run (see table 5). | None. | case-054, case-055, case-075 | Design |

### 7. LS11 condition keys and pool membership (steering-rules.md:123-141)

A false red here starts a spurious new pool, which reads as P1 until refilled at cost. A false green fails to split, so trials measured under a different stimulus are pooled or carried over.

| Row | False red | False green | Guard | Residual |
|---|---|---|---|---|
| `served` (128) | A dynamic description (timestamp, cache count) changes the digest every start (gap 2). | A subject change that leaves the listing intact (tool results, error texts, data) keeps the pool (see "not in condition"). | case-083 | Gap 2; gap 1 |
| `forwarded` (129) | Marking an unrelated tool live-safe resets every prompt's pool. | None. | case-084 | Design, visible in the plan |
| `model` (130) | None. | None. | case-085 | — |
| `sampling` (131) | None (`null`). | A model-side change of default sampling is unseen. | case-086 | Stated: readings.md:112 |
| `prompt` (132) | None. | None. | case-087, case-088, case-089 | — |
| `framing` (133, 138) | None. | None. | engine test `TestConditionComponents` | — |
| `declared_count` (134) | None. | None. | case-090 | — |
| `rulebook`, `collector_revision` (135-136) | None. | None. | engine test `TestConditionComponents`, `TestSteeringVersionPairing` | — |
| Not in condition: Claude Code version (140) | None. | A new release's system prompt or tool presentation shifts steering; the old full pool stands. | case-236, case-237 | Stated: readings.md:113; `claude_code_other` |
| Not in condition: subject build (140) | None. | Build v2 regresses its results (text that steers toward a forbidden writer) with an identical listing. v1's GREEN pool stands and is never re-run (155). | Scorecard lists builds (trials.md:151) | Open. The design is stated at 140, but its consequence is not, unlike Claude Code's (gap 1) |
| Not in condition: system prompt, account | None. | A change in the system prompt or account tier is invisible (digest always `unknown`). | — | Stated: readings.md:9, 116 |

### 8. LS45 tool-list checks (plan-and-cost.md:81-86)

| Row | False red | False green | Guard | Residual |
|---|---|---|---|---|
| `launch_subject` at check (82) | Slow start beyond the declared budget. | None. | case-012 | Honest stop |
| Digest differs or `frozen` null, so `condition_changed` (83) | First-run freeze; nondeterministic listing. | None. | case-010, case-016 | First run stated (readings.md:17); nondeterminism unstated (gap 2) |
| `prompt_tool_absent` (84) | Author error. | None. | case-013 | — |
| `prompt_vacuous` (85) | None. | The check fires only when acceptable equals the whole list. An acceptable set of all tools but one passes. | case-214 | Unstated (gap 8) |
| Step-3 compare per launch (86) | A list change mid-run discards the run's pool for judging. | None. | case-016 | Stated: readings.md:32 |

### 9. LS37 refusals (plan-and-cost.md:7-13)

Each refuses with exit 2, `not_determined`: no verdict, so no false green through counting.

| Row | False red | False green | Guard | Residual |
|---|---|---|---|---|
| `model_unpriced` | A new model needs a new steering version. | None. | case-001, case-005 | Stated: plan-and-cost.md:52 |
| `agent_policy_managed` | A machine with unrelated managed settings is refused. | Settings an organization's server delivers to a Team or Enterprise credential leave no file, so contaminated trials are counted. | engine test `TestSteeringManagedPolicy` | Stated: readings.md:116 |
| `agent_unavailable` | An npm-installed `claude` (a `#!` script) is refused. | None. | engine test `TestSteeringClaudeResolution` | Stated in the rule (harness.md:15) |
| `agent_script_unreadable` | Test only. | None. | case-002, case-003, case-004 | — |

### 10. LS18 isolation proof (harness.md:76-95)

A false red fails every launch: fail-closed, P1. A false green is a missed check, so trials from a contaminated harness are counted, with no condition change.

| Row | False red | False green | Guard | Residual |
|---|---|---|---|---|
| `initialize.commands` builtin (80) | A release adds a non-builtin default. | A loaded plugin or user command. | **none** (no case, no named engine test) | Rule closes it; unguarded (guard gap A) |
| `output_style` default (81) | None. | A non-default style alters the system prompt. | **none** | Unguarded (A) |
| `current_permission_mode` (82) | None. | Plan mode blocks calls (false red in effect); bypass hides denials. | **none** for the proof (case-225 covers the stream `init` only) | Unguarded (A) |
| `models` (83) | See table 5 `model_changed` (a). | None. | case-066, case-124 | — |
| `mcpServers` exactly `service` (84) | None. | An extra server (a claude.ai connector) gives the agent another way to finish, and its emissions are ignored (trials.md:7). | case-065, case-117, case-118, case-119 | Closed |
| `toolSearch.enabled` false (85) | None. | Deferred tools: the agent sees names, not descriptions, so the measurement is construct-invalid. | case-120 | Closed |
| `mcpTools` exact names (86) | Rewritten names (gap 3). | Missing or extra entries. | **none** edits `mcpTools` itself (corpus-inputs.md:29-36) | Unguarded (A); gap 3 |
| `tools` absent or empty (87) | None. | Built-in Bash or WebFetch let the agent bypass the subject. | **none** | Unguarded (A) |
| `categories` ids and 95% (88) | A token-count drift over 5%. | An unknown category (extra context); a partial deferral above 95%. | case-121, case-123 (unknown id: **none**) | 95% stated (readings.md:128; harness.md:92). Unknown id unguarded (A) |
| `agents`, `memoryFiles` empty (89) | None. | Memory or instruction files steer the agent. | case-122 (`memoryFiles` only; `agents`: **none**) | Partly unguarded (A) |
| `mcpInstructions` (90) | None. | Another server's instructions reach the model. | **none** | Unguarded (A) |
| Claude credential in a control reply (76) | None. | — (fails launch) | **none** (edits include `credential_stderr` only) | Stated as a decision (readings.md:107); unguarded (A) |

### 11. LS16 harness profile values that reach an outcome (harness.md:27-44)

| Row | False red | False green | Guard | Residual |
|---|---|---|---|---|
| `turn_limit` 12 (31) | Long legitimate flows read not_held. | None. | case-043 | Stated: harness.md:31 |
| `trial_timeout_seconds` 1200 (32) | Slow APIs read not_held. | None. | case-045, case-105 | Stated: readings.md:122 |
| `dollar_limit` 0.5 (33) | Large lists with a cold cache read not_held. | None. | case-044 | Stated: harness.md:33 |
| `per_tool_cap_read` 8 (34) | Pagination past 8 is refused, and the agent may reach for a forbidden tool. | None. | case-026 | Gap 7 |
| `per_tool_cap_write` 2 (35) | A third legitimate write is refused. | None. | case-027 | Gap 7; writes unmeasured (readings.md:122) |
| `all_tools_cap` 24 (36) | As above. | None. | case-028 | Gap 7 |
| `call_bound_seconds` 30 (37) | A slow write gets the past-bound text, then the subject is stopped for the rest of the trial. | None. | case-033 | Stated: readings.md:122; readings.md:55 (item 8) |
| `result_size_chars` 65536 (38) | Claude Code truncates or offloads a large result, and under `--tools ""` the agent cannot read the rest. | None. | **none** | Not measured above about 13,200 chars (harness.md:38). The behaviour is unstated (minor) |
| `max_retries` 2 (41) | One retry makes the trial errored; exhausted retries give `<synthetic>`. | None. | case-049, case-223 | Stated: readings.md:38, 48 |

### Unstated gaps

1. **Subject build is outside the condition, and a full pool is never re-run.** A subject whose results regress with an unchanged listing keeps its earlier GREEN pool. Statement belongs in readings.md §18 beside line 113, citing steering-rules.md:140 and :155.
2. **Nondeterministic listings.** A subject whose served list differs between starts (a dynamic description) stops every run with `condition_changed` and is never measured. The only evidence is one subject's byte-identical starts (readings.md:120). Belongs in readings.md §18, citing plan-and-cost.md:83 and harness.md:135.
3. **Tool names Claude Code must rewrite.** json-shapes.md:43 allows `.` and `/` and 128 characters, but `mcp__service__<name>` must pass the model API's tool-name rules. A rewritten name fails LS18's `mcpTools` row on every launch or makes every such call `call_mismatch`. The captures use only `[a-z_]` names. Belongs at steering-rules.md:149 (LS12) or json-shapes.md:43, with a readings.md §18 entry.
4. **Argument identity between transcript and journal.** Pairing assumes Claude Code sends `tool_use.input` unchanged. The corpus cannot test that, because the fake forwards verbatim (corpus-inputs.md:18). Belongs at trials.md:10 (LS27) and readings.md §18.
5. **Errored rows a subject can cause.** `record_bound` (upstream retry storm, or large declared `calls.max`), `model_service` (content the API rejects), `transcript_truncated`/`no_result` (output that crashes Claude Code), `request_bound` and `claude_credential_seen` (same-user environment read). These turn subject failures into errored trials, replaced or reaching P0, or into run stops (P1), and so contradict S3's "harness failed". Belongs in readings.md §18 and the LS30 preamble (trials.md:37).
6. **Replacement bias beyond `api_retry`.** `call_mismatch`, `record_bound` and `permission_mode` occur only in trials with calls, and some only in long trials. Replacing them selects on outcome-correlated traits. readings.md:129 states only the retry case. Belongs beside it, citing steering-rules.md:156.
7. **Harness-imposed refusals steer later calls.** A cap refusal (8/2/24) or past-bound text can push a correct agent to a forbidden fallback, which LS28 counts as not_held. Stated only for unforwarded acceptable tools (trials.md:158). Belongs at harness.md:34-37 or readings.md §18.
8. **Near-vacuous acceptable sets, and forbidden aliases.** LS45 stops only an acceptable set equal to the whole list. A set covering every plausible tool passes and makes held near-certain. Belongs at plan-and-cost.md:85 and readings.md §18 as an author-claim limit.
9. **Operator cherry-picking through interrupts or kills.** Up to `floor(D/4)` trials per pool can be turned errored by interrupting or killing `pql`. They are visible only in errored-by-row counts. Belongs at steering-rules.md:157 or readings.md §18.
10. **New `result` subtypes from a later Claude Code** make every trial `transcript_unclassified` (fail-closed). readings.md:40 and :114 cover only LS18's fields. Belongs at trials.md:33 or readings.md §18.

### Guard gaps (rule text closes the route; no case or named engine test)

A. LS18 proof rows `commands`, `output_style`, `current_permission_mode`, `mcpTools` entries, `tools`, unknown `categories` ids, `agents` and `mcpInstructions`, and a Claude credential in a control reply (harness.md:76-90). LS18 is not in CASES.md "Not expressible", and corpus-inputs.md:29-36 has no edit for them.

## Round 15 (build): PR2 build gate on U6 to U19

**Range:** `origin/main..d608730c`. **Mode:** build. **Date:** 2026-12-15.

**Reviewers and runtimes.**

| Lens | Runtime | Result |
|---|---|---|
| peer-code-reviewer | Claude (Agent tool), isolated clone | 1 Blocker, 2 Major, 5 Minor |
| peer-test-reviewer | Claude (Agent tool), isolated clone | 1 Blocker (same as code), 1 Major, 4 Minor |
| peer-security-reviewer | Claude (Agent tool), isolated clone | 3 Medium, 2 Low, 4 Info |
| peer-code-reviewer | agy, gemini-4-neon-high, rc 0, 29,135 bytes | 3 Blocker, 5 Major, 5 Minor, 1 Nit |

**Tier rationale.** Tier 1 (code, test) always. Security fired: the change adds a gateway between Claude Code and a subject, a relay segment per trial, and credential masking. The cross-model pass ran on the code lens because the change is large and load-bearing. Measurement and standards lenses ran on the kit delta in Round 16.

**Author-wrote-both.** Each fix slice below was written by one codex run that also wrote its tests. Every slice reported a mutation per new rule test, with the observed failure; the full gate on the final head re-runs them all.

**Disposition.**

| # | Finding | Raised by | Verify | Disposition |
|---|---|---|---|---|
| 1 | The forwarded set ignores LS4's `destructive` rule | code, test, agy | Confirmed at `steering_run.go:208-222` | Fixed in E1 (2c3bae21): one selector over the served list, live-safe declarations, remote effects and scope; case-256 |
| 2 | LS20/LS21 shaping: whole result and raw RPC error passed back; size measured on raw bytes; `listChanged` missing | code, security, agy | Confirmed against harness.md LS20, LS21 | Fixed in E2 (8e63c767) |
| 3 | A relay response credential is never counted (`Traffic.CredentialSeen` unset) | code, agy | Confirmed at `steering_decision.go:85,95` | Fixed in E4 (7239a9a6); case-257 |
| 4 | The LS23 barrier does not wait for lifetime-window exchanges begun before a result | security, agy | Confirmed in `relay/handler.go` | Fixed in E4 (7239a9a6) |
| 5 | The helper listener accepts once; a refused hello ends it; reconnects unrecorded; scripted reads unbounded | security | Confirmed at `gateway.go:95-141` | Kit text 4932389d; engine E3 (1a38de6c) |
| 6 | A declared live-safe tool missing from the served list is still forwarded | test | Confirmed at `server.go:435` | Fixed in E1 (2c3bae21) |
| 7 | `prepareServer` serves tools unsorted, masks names and keys, skips type and name checks | agy | Confirmed: marshal before sort at `server.go:167-178` | Fixed in E7 (f4aa4893) |
| 8 | A non-steering live run drops `result.recovery`, losing recovery lines | agy | Confirmed at `grade.go:814` | Fixed in E8 (ae3eaa1e) |
| 9 | A live baseline rejects `pql-steering-prompt-1` preimages | agy | Confirmed at `baseline_schema.go:409` | Fixed in E8 (ae3eaa1e) |
| 10 | Pairing and `arguments_sha256` mask at arrival, not with the store's masking after the last report | agy | Confirmed against trials.md LS27, json-shapes §22 | Fixed in E9 (549b29fb) |
| 11 | Engine faults during a launch counted as `launch_subject` | code | Confirmed at `steering_trial.go:203-209` | Fixed in E5 (2a335acf) |
| 12 | Subject-gone calls consume caps; mask before journal append | code | Confirmed | Fixed in E2 (8e63c767) |
| 13 | `Recovery.Unconfirmed` unused; `stopOrphan` treats every identity error as "not ours"; pgid ≤ 1 and own group accepted; SIGKILL at once | code, security | Confirmed at `recovery.go:14` | Fixed in E6a (a12a2fc0) |
| 14 | Relay close error compared with `==` | code | Confirmed at `steering_cleanup.go:7-18` | Fixed in E6a (a12a2fc0) |
| 15 | Store overlap compared case-sensitively on APFS | security | Confirmed | Fixed in E6b (3d81c2d4) |
| 16 | Transient store inferred from `DisableSetBound`; second gate unreachable | security, code, test | Confirmed | Fixed in E6b (3d81c2d4) |
| 17 | `check.sh` runs `uv` without `--offline`; a test build lacks the provenance guard | security | Confirmed | Fixed in E6b (3d81c2d4) |
| 18 | Delete subtest false-green; store-fault test covers two points; resolver greps only; `RecoveryExcluded` branch indistinguishable | test | Confirmed by reading each test | Fixed in E6c (001af09f) |
| 19 | Store write failure still writes steering output | agy | Confirmed at `grade.go:396-426` | Fixed in E8 (ae3eaa1e) |
| 20 | Unattributed refusals in a steering-only run reach the conformance summary | agy | Confirmed at `live_source.go:430-432` | Fixed in E8 (ae3eaa1e) |
| 21 | `tools/call` name not validated; `-32602` where LS20 says `-32600` | agy | Confirmed at `server.go:342` | Fixed in E7 (f4aa4893) |
| 22 | `sent.json` and `started` taken before the launch, not at step 9 | agy | Confirmed at `steering_run.go:336,364` | Fixed in E5 (2a335acf) |
| 23 | Served model strings not normalised to `unrecognised` | agy | Confirmed at `steering_run.go:443` | Fixed in E9 (549b29fb) |
| 24 | Exchange and refusal events lose their relative order | agy | Confirmed at `live_source.go:53-54` | Fixed in E9 (549b29fb) |
| 25 | `--environment-names` reachable in the released helper | agy | Confirmed at `hidden.go:134` | Fixed in E7 (f4aa4893) |
| 26 | Delete under a symlinked parent of a deleted subject file | security (info) | Kit-level reading | Declined: LS46 resolves the subject path as given; the lock falls back to the absolute path |

## Round 16 (design): steering 1.0 and 1.3 kit delta review

**Range:** kit text changed since Round 14. **Mode:** design. **Date:** 2026-12-15.

**Reviewers and runtimes.**

| Lens | Runtime | Result |
|---|---|---|
| peer-privacy-reviewer | Claude (Agent tool) | 1 Medium, 2 Low, 1 Info |
| peer-security-reviewer | Claude (Agent tool) | 2 Medium, 3 Low, 1 Info |
| peer-standards-reviewer | Claude (Agent tool) | 2 Blocker, 6 Major, 7 Minor; publish with changes |
| measurement methodology (agent-quality-lab:peer-experiment-reviewer) | Claude (Agent tool) | 5 Major, 5 Minor; not sound enough to seal |
| peer-staff-software-engineer-reviewer | Claude (Agent tool) | 1 Blocker, 4 Major, 5 Minor |
| peer-standards-reviewer | agy, gemini-4-neon-high, rc 0, 19,270 bytes | 2 Blocker, 2 Major, 3 Minor, 1 Nit; publish with changes |

**Tier rationale.** Design mode on a public specification: staff engineer always; standards for a published kit; measurement because the kit decides verdicts; privacy and security because it handles a subscription credential and subject credentials. The measurement lens is outside `peer-reviewer-agents`, so its Claude pass is its only pass.

**Disposition.**

| # | Finding | Raised by | Verify | Disposition |
|---|---|---|---|---|
| 1 | A Claude credential before the prompt-sent mark is unscanned | privacy, security, standards, measurement, staff | Confirmed in trials.md LS30 and harness.md LS18 | Text db2f2f8b: the LS18 proof covers relay exchanges, stream lines and standard error before step 9 (`launch_isolation`); engine E5 (2a335acf) |
| 2 | Transcript masking with late-learned credentials, two readings | privacy, security | Confirmed at LS32 step 4 | Text db2f2f8b: the transcript is written once, after the last relay report |
| 3 | The corpus clock binds the collector through a source overlay | standards, measurement, staff | Confirmed at corpus-inputs.md:7 and `suitebuild/build.go` | Text db2f2f8b: 1.3 QL58 gains the `clock` seam; engine E5 (2a335acf) |
| 4 | Scorecard lines: retired-prompt pools, disclosure order, tombstone order, recovery lines outside steering, prompt lines without a record, launch-failure order | standards, staff, agy | Confirmed against oracle.py and case-082 | Text db2f2f8b, 65a0b360; oracle K1 (786e65c1), case-258 |
| 5 | An oversized error response: `subject_error` alone or with `subject_faulted` | staff, measurement, agy | Oracle and case-243 give `subject_error` alone; the engine added both | Counted row, no verdict change (readings item 34): decided `subject_error` alone. Text db2f2f8b; engine E2 |
| 6 | Twin pool compared with the twin's own check; case-253's twin is a different pool | measurement | Confirmed at runner.py:121 | K1 (786e65c1): `twin_pool`, case-259 |
| 7 | No case for an absent tool in the forbidden set (LS45) | measurement, staff | Confirmed | K1: cases 260, 261 |
| 8 | Deferred live-agent rows counted as covered; exemption by phrase | standards, measurement | Confirmed | K1: deferred rules reported apart; exemptions enumerated |
| 9 | Cases 245-255 subject env disagrees with `form_config` | measurement | Confirmed | K1: fixed, and common.py compares them |
| 10 | Stand-ins: substitution places, recovered `pql_build`, live-driver values, seeded plan digest | standards, measurement, staff, agy | Confirmed | Text db2f2f8b, 65a0b360 |
| 11 | LS25 409 "refusal record" wording; no store file names the refused request | privacy, standards | Confirmed | Text db2f2f8b |
| 12 | LS46 "writes no JSON report" vs its `--json` list; live store root | privacy, standards, agy | Confirmed | Text db2f2f8b, 65a0b360 |
| 13 | An engine fault mid-launch leaves both process groups running | security | Confirmed at trials.md:98 | Text db2f2f8b; engine E5 (2a335acf) |
| 14 | Response credentials masked per trial, not per grade | security | Confirmed | Stated limit, readings §18 (db2f2f8b) |
| 15 | `arguments_sha256` is unsalted and survives LS46 | security | A stated limit already covers it | No change |
| 16 | The frozen list has no deletion command | privacy | Confirmed | Stated limit, readings §18 (db2f2f8b) |
| 17 | LS18 "Other members of `B` are not read" vs the whole-reply scan | standards, agy | Confirmed | Text db2f2f8b |
| 18 | LS45 tool-list check segment and its 409 unstated | standards | Confirmed | Text db2f2f8b |
| 19 | 1.3 twin row compares verdict and exit code, which a Steering group can move | standards, measurement, staff | Confirmed | Text db2f2f8b (1.3 live-and-replay.md) |
| 20 | 1.3 CASES.md names a shared cross-kit script path that common.py forbids | agy | Confirmed at CASES.md:834 | Text 65a0b360 |
| 21 | `subject_digest` stand-in on seeded records | staff | Seeds use the actual digest already | Declined |
| 22 | 1.3 common.py cites QL12 for `calls_per_start` | agy | QL13 defines it | Fixed 8afcfc5d |

**Re-review.** A delta re-review of these fixes runs before the seal (U21).

## Round 17 (build and design): re-review of the Round 15 and 16 fixes

**Range:** `d608730c..cd061c80` (the fixes) and the kit text as of cd061c80. **Mode:** build for the engine, design for the kit text. **Date:** 2026-12-15.

Commit ids in this log name commits on the working branch. The pull request carries that branch squashed into one commit, so the ids are recorded for the history of the review, not for lookup on `main`.

**Reviewers and runtimes.**

| Lens | Runtime | Result |
|---|---|---|
| peer-code-reviewer | Claude (Agent tool), isolated clone | 1 Major, 6 Minor, 1 Nit; 8 mutants caught |
| peer-test-reviewer | Claude (Agent tool), isolated clone | 1 Blocker, 3 Minor, 1 Nit; 11 mutants caught through `mutation-verify.sh` |
| peer-standards-reviewer | agy, rc 0, 20,401 bytes | 2 Blocker, 2 Major, 4 Minor, 2 Nit; publish with changes |

**Tier rationale.** Tier 1 (code and test) on the engine fixes. Standards on the kit text, because it is published and is about to be sealed; agy for a different model on the lens that decides what implementers read. Privacy, security and measurement ran in Round 16 on the same text; the fixes since then add no new data flow, so they were not repeated.

**Disposition.**

| # | Finding | Raised by | Verify | Disposition |
|---|---|---|---|---|
| 1 | The live oracle never counts an exchange's credential as `subject_credential_seen`, while `trial()` does (case-257); cases 238 and 244 disagree with json-shapes §22 | agy | Confirmed in oracle.py `live_trial()` | Counted row, no verdict change (readings item 34): a value issued in a declared response part counts whatever its length. Text f72dfc37; oracle K2 (eb0cdfc9), cases 238 and 244 regenerated |
| 2 | Cases 253 and 259 serve listing instructions the synthetic subject cannot send | agy | Confirmed: no `instructions` in `testdata/live-subject` | K2 (eb0cdfc9): the steering form takes `instructions`; common.py compares the listing with `form_config`. K3 (19ca9612): served from the steering form only, so the shared MCP sources and every conformance form digest are unchanged |
| 3 | `--seam clock` on `delete-transcripts` unspecified | agy | Confirmed: the engine accepted every live seam there | Text f72dfc37 (LS46, 1.3 QL58); engine E10 (368b1567): a scripted build accepts `clock` only |
| 4 | Clock value syntax underspecified; the engine accepted `+00:00` and `-00:00` | agy | Confirmed in `live_seams_scripted.go` | Text f72dfc37: `YYYY-MM-DDTHH:MM:SSZ` only; schema pattern in both kits and both promotion fixtures (K2); engine E10 |
| 5 | The gateway checks `subject_gone` before the caps; the oracle and LS21/LS22 put the cap first; the test asserted the wrong order | code | Confirmed: oracle.py `Gateway.call` against server.go | E10: undeclared, cap, then subject_gone; test rewritten with the row name in each message; case-262 (K2) |
| 6 | `test_steering_kit.py` still expects QL12 after 8afcfc5d; `check.sh` red | test | Confirmed: 10 failures | Fixed f4ed24dc |
| 7 | A credential seen between the before-check and the prompt mark is lost | code | Confirmed in steering_trial.go | E10: one lock decides each observation's side |
| 8 | Relay credentials scanned only at teardown, so the end became `harness_stop` | code | Confirmed | E10: exchanges and refused requests scanned as they arrive and stop the agent; a late finding keeps the real end |
| 9 | The pre-prompt relay scan reads only frames already arrived | test | Confirmed: no barrier before step 9 | E10: a report barrier within the launch bound, tested through a real `liveCommandSource` |
| 10 | A scan fault became `gateway_failure` | code | Confirmed at steering_run.go | E10: an engine fault, exit 70 |
| 11 | The close-error filter dropped a real `listener.Close()` error | code | Confirmed | E10: `net.ErrClosed` filtered per error before joining |
| 12 | The clock seam replaced the grade's clock (approval, baselines) | code | Confirmed in `configureSteeringClock` | E10: steering store writes and recovery only |
| 13 | `listingKeys` walks dropped fields; LS12 reads two ways | code | The oracle checks keys within kept fields only | Text f72dfc37 (LS12: kept fields); E10 |
| 14 | A subject start failure with a close error became exit 70 | test | Confirmed in `gateway.StartServer` | E10: stays `launch_subject` |
| 15 | The folded missing-component branch of the store overlap check survives a mutant | test | Confirmed | E10: new row; mutant caught |
| 16 | `TestLiveSafeToolMustBeServed` cannot catch removal of the `declared` guard | code | Confirmed | E10: sets `Forwarded` directly; mutant caught |
| 17 | Scorecard disclosure order differs between LS36 and §23 | agy | Confirmed | Text f72dfc37 (LS36 follows §23); oracle K2; case-258 unchanged after regeneration |
| 18 | Earlier pools across prompts; refused requests in the LS18 and LS30 scans | agy | Confirmed | Text f72dfc37; K2 test for prompt order |
| 19 | CASES.md lacks `twin_pool` and deferred-line documentation; the runner lists deferred rules only | agy | Confirmed | Text f72dfc37; K2: the runner lists deferred tags |
| 20 | Wording at corpus-inputs:9, readings 96 and 108 | agy | Confirmed | Text f72dfc37 |
| 21 | `planRelayRefusal`'s rule allowlist removed | test | `validateRefusalFacts` guards the only path in | No change |

**Residual risk.** The released Claude Code agent does not implement `agent.CredentialScanner`, so the Claude-credential scans run only in tests until phase 7's live agent. The pull request states this.

## Round 18 (build): the executable-bit fix (`51a9fbf0`)

The macOS evidence at `bee235b5` failed three real-verifier cases because the 1.3 kit had been copied without file modes (`conformance-collection-1.3-seal.md`). Commit `51a9fbf0` restores mode 755 on the 216 computation scripts and adds `TestCollectionKitExecutableModes`. A Claude `peer-code-reviewer`, which did not write the change, reviewed it read-only.

The reviewer confirmed that 1.2 and 1.3 now have the same 218 executable paths (the 216 scripts and two promotion fixtures that were already executable), that the commit changes modes only, so no file digest moves, and that the zero-count floor stops a wrong root or an empty glob from passing.

Mutations, run on the tree at `51a9fbf0` and reverted with `chmod`:

- `chmod u-x` on `subjects/adds-command/computations/count-after-add.sh` in 1.3: `ComputationShebangs` fails at `modes_test.go:54` naming the file. `CopiedExecutables` passes, because the group and other execute bits are still set (finding 4).
- `chmod a-x` on `promotions/list-mode/head-overlay/named/list.jsonl` in 1.3, which has no `#!` line: only `CopiedExecutables` fails, at `modes_test.go:93` naming the file.
- Both reverted: the test passes.

| # | Finding | Raised by | Verify | Disposition |
|---|---|---|---|---|
| 1 | No mutation is recorded for the new test (CODING_STANDARDS.md) | code | Confirmed: the commit message records none | Recorded above |
| 2 | `CopiedExecutables` always compares against 1.2, not the kit the active one was copied from | code | Confirmed at `modes_test.go:66`; 1.3 is the active kit and was copied from 1.2, so it covers this pull request | Deferred: the next kit, copied from 1.3, compares against its own source. Changing the test now would change a path the macOS evidence tested |
| 3 | The walk callbacks call `os.Lstat` instead of using the `fs.DirEntry` | code | Confirmed | Deferred, nit |
| 4 | The owner execute bit is required in one subtest and any execute bit in the other | code | Confirmed by the first mutation | Deferred, nit: `ComputationShebangs` catches the case `CopiedExecutables` lets through |
