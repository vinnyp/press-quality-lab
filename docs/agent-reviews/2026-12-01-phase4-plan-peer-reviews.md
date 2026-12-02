# Peer-review gate — phase4-plan (2026-12-01)

**Mode:** requirements. **Reviewers:** peer-product-manager-reviewer, peer-staff-software-engineer-reviewer, peer-test-reviewer, agent-quality-lab:peer-experiment-reviewer (measurement lens), and peer-staff-software-engineer-reviewer on agy as the different-model pass. **persona-version:** cache/1.4.0.

**Subject:** `docs/plans/2026-12-01-1815-feat-first-real-conformance-grade-plan.md` at commit 754a0c4 (round 1).

**Design round:** none. The subject is a requirements-only plan, not a code change; it builds no gate, threshold or check into the engine. The measurement lens ran on the requirements themselves instead of on a design note.

**Tier rationale:** the PRD tier's standing set (product manager, staff engineer, test lens retargeted to "can each row become an objective acceptance test, and does every verification obligation have an injection path?"). The measurement-lens trigger fired, because the plan defines what a real grade's verdicts mean and how they are checked; that persona lives outside `peer-reviewer-agents`, so it ran by direct Agent-tool dispatch with a hand-authored brief, and the Claude pass is its only pass. Privacy, product-marketing and architecture lenses did not apply: the plan handles no personal data, has no end-user copy, and adds no engine component. The different-model pass ran the staff lens on agy, which sees only this public, subject-neutral plan.

**Per-lens runtime:**

- peer-product-manager-reviewer: runtime=claude
- peer-staff-software-engineer-reviewer: runtime=claude
- peer-test-reviewer: runtime=claude
- peer-experiment-reviewer (measurement): runtime=claude (direct dispatch; no cross-model route exists for this persona)
- peer-staff-software-engineer-reviewer (different model): runtime=agy, model gemini-4-neon-high passed with `--model` because the pinned default model is not offered by the installed agy; rc 0, body 23,799 bytes, state clean

A ce-doc-review pass (coherence, feasibility, scope-guardian, adversarial, and codex as the cross-model reviewer) ran before this gate; its corrections are already in commit 754a0c4.

## Round 1

### Findings

#### peer-product-manager-reviewer

Verdict: sound after fixing the Majors.

- Major P-M1: the added scope has no floor and no rule for running late.
- Major P-M2: no ledger class fits a predictable terminal not-measured check (no secret reader, every read honestly writing).
- Major P-M3: "unstable observation" has no evidence standard, which invites rerunning until green.
- Major P-M4: "reachable" has no test and no named decider.
- Minor: FR12 on probe-credited dimensions; FR4 against FR5 for network-only commands; FR19 resolution; no owner acceptance artifact; "final grade" undefined. Nit: FR16a evidence.

#### peer-staff-software-engineer-reviewer

Verdict: ready once four questions are answered; no Blocker.

- Major: confinement for runs other than grade and anchor (the seed helper, subject-file filling, hand-check reruns); `pql` confines only `grade` and `anchor`.
- Major: the declaration rule cannot be applied to fields that only select probes (`byte_bound`, `exit_codes`, `bounding`, bookkeeping) or to a network-only read.
- Major: the seed is frozen in time while grades run weeks apart; the seed digest is in every check id.
- Major: the evidence each ledger class needs is undefined, and so is how "opens the declared store" is shown.
- Minor: supplemental Safety checks can only lower the verdict; FR13's wording forbids the two-step runbooks `determinism` and `idempotency` need; FR14 placement; "final grade"; pql's own home and baseline lookup; computations linking the subject's code; FR18 waits on owner merges.

#### peer-test-reviewer (retargeted)

Verdict: trustworthy after fixing Blockers.

- Blocker B1: a literal expected value added after the oracle review is never re-derived.
- Major: the oracle review's vacuity and perturbation controls are judgement, not executed, and the reviewer is never shown to catch a planted error.
- Major: per-class evidence bar undefined; FR1 has no detector outside `pql` and omits diagnostic runs; bookkeeping paths ungoverned; network-only declaration conflict; planted-secret placement against QH27; seed time semantics; FR16a evidence; privacy controls untestable.
- Minor: seed side files; FR14 pass condition; implicit acceptance tests for FR12 and FR13; FR17 precedence; FR18 pre-fix failure; anchor edge cases; blind oracle; offline-setting evidence; routing owner; greens unaudited; one class per row; undefined "confirmed"; FR3 testability.

#### peer-experiment-reviewer (measurement)

Verdict: not yet sound for "a grade the owner can trust"; the green side is uncontrolled.

- Blocker F1: probe expected values (`exit_codes`, `byte_bound`, the command list and count) may be copied from an observed run, so `execution`, `bounding` and `discoverability` can be green by construction.
- Major: greens are not hand-checked and routing is unverified; FR14 tests two predicates, not every check; literal and routing edits after a red are not re-reviewed; "unstable" is an escape hatch and the anchor retry keeps whichever run passed; the learning write carries state between runbook steps; expected values may depend on the wall clock.
- Minor: source-derived greens; blind oracle; final grade and flakiness; FR16a evidence and baseline note; "unreachable" needs evidence; a marker covers a whole runbook and dimension. Nit: how a public finding is verified.

#### peer-staff-software-engineer-reviewer on agy (different model)

Verdict: proceed after addressing Blockers.

- Blocker F1: the empty-store vacuity rule cannot hold for checks that never read the store (`graceful-failure`, `error-message-quality`, `token-economy`), and literal-only checks skip the oracle review.
- Blocker F2: no executable declaration for a network-only command under QS6.
- Major: the `seeded_state` secret policy was deferred though it decides reachability; FR1 conflates `pql` runs with other steps and could break pql's own store; the hollow-green rule is missing from the success criteria and its anchor effect; anchor-time engine bugs, marker mistakes and confirming-grade failures are unrouted.

### Verify-the-reviewer dispositions

Every Blocker and Major was checked against the sealed text or the code before it was accepted. Rows that several lenses raised are merged.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | Probe expected values could be copied from an observed run (self-agreeing greens) | measurement F1 | accept: `credit-and-routes.md` §2 names the file's declared values as these probes' expected source; QA3 covers authored checks only | fixed: FR4, FR5 (documentation or source only; observed-only greens marked self-agreement, not counted toward FR11) |
| 2 | Literal or routing changes after the oracle review are never re-reviewed | test B1, measurement F4, agy F1 | accept: FR10's trigger named only computations and seed | fixed: FR10 re-review trigger covers any expected value, precondition, predicate, path, routing or seed change; no removal or re-routing without a cited source |
| 3 | Empty-store vacuity cannot apply to checks that never read the store | agy F1 | accept: those dimensions credit on parsing errors and output size, independent of the store | fixed: FR10 and FR33 scope vacuity to store-dependent checks |
| 4 | Network-only command declaration is unexecutable | agy F2, staff, test M5, PM m2 | accept: QP6 runs every `safe`, `writes: false` command (QS6, QP6) | owner ruled (FKD20): honest declaration, gap recorded as a spec finding; FR29 |
| 5 | Probe-selecting fields and bookkeeping paths have no declaration rule | staff, test M4 | accept: QP7 and QS6 make these verdict-relevant | fixed: FR5 defaults; FR30 bookkeeping rule |
| 6 | Confinement for non-grade runs; pql's own home | staff, test M3, agy F4 | accept: `pql` confines only `grade` and `anchor`; the spike recorder was removed | owner ruled (FKD19); FR1 split by run kind |
| 7 | Greens not hand-checked; routing unverified | measurement F2, test m9, m10 | accept: rulebook D7, and routing is a stated limit in §2 | fixed: FR34 green rows reviewed by a non-author; FR15 routing check by the lead |
| 8 | Positive control too thin; vacuity and perturbation not executed; reviewer not proven | measurement F3, test M1, m2 | accept | fixed: FR14 alters every crediting check plus one generated declaration with `failure_kind: predicate`; FR33 empty-store and perturbed-seed controls; FR10 blind review with a planted wrong value |
| 9 | Ledger class evidence undefined; "unstable" escape hatch; no class for unreachable | PM P-M2, P-M3, staff, test M2, measurement F5 | accept | fixed: FR16 minimum evidence per class, "unreachable for this subject" class, five reruns for nondeterministic output |
| 10 | "Reachable" undefined | PM P-M4, measurement F12 | accept | fixed: FR15 closed list of reasons with evidence, a 17-dimension table, lead sign-off and a second reader |
| 11 | Seed time and wall clock | staff, test M7, measurement F7 | accept: the seed digest is in every check id (QE2 preimage) | fixed: FR31 |
| 12 | Learning write carries state between steps | measurement F6 | accept: QA7 shares one home; QA4 reads only the pristine seed | fixed: FR32 |
| 13 | Planted secret placement against QH27 | test M6 | accept: QH27 kills any create along the planted file's path | fixed: FR8 placement rule |
| 14 | `seeded_state` policy deferred | agy F3 | accept | fixed: FR8 allows a `seeded_state` secret only for a file the CLI reads, with a QP10 reason; removed from deferred questions |
| 15 | Hollow green: success criteria and anchor effect; evidence | agy F5, staff, test M8, measurement F11 | accept: QP6 records no open | fixed: FR16a source citation, baseline note, success criteria |
| 16 | Anchor-time engine bugs, marker mistakes, confirming-grade failures; twice-unstable | agy F6, test m6 | accept | fixed: FR20 grade after markers, routing per cause, confirming grade classified; FR21 after the last permitted attempt |
| 17 | Privacy controls untestable | test M9 | accept | fixed: FR37 private term list grep, shown once with a planted term |
| 18 | No floor or rule for running late | PM P-M1, staff | accept as a real gap | owner ruled (FKD21): no fallback scope; the engine plan's 2027-02-06 warning applies; recorded in Dependencies |
| 19 | Supplemental Safety checks can only lower the verdict | staff, PM m1, test n1 | accept: rulebook D1, D4, X4 | owner ruled (FKD22): optional; FR12 |
| 20 | FR13 wording forbids `determinism` and `idempotency` runbooks | staff | accept: their credit conditions need an earlier step | fixed: FR13 rewritten |
| 21 | Minors: final grade, owner summary, FR17 precedence, FR18 pre-fix failure, FR19 resolution, FR3, FR6 evidence, FR22 definitions, FR24 owner of the check, computations linking subject code, marker scope | several | accept | fixed: FR35, FR36, FR17, FR18, FR19, FR3, FR6, FR22, FR24, FR9, FR13 |

No finding was rejected.

## Round 2 (delta verification of aa15321)

**Reviewers:** peer-test-reviewer (claude), peer-experiment-reviewer (claude, direct dispatch), peer-staff-software-engineer-reviewer (agy, gemini-4-neon-high via `--model`; rc 0, body 26,239 bytes, state clean). Brief: check each round 1 row against the current text and look for new Blocker or Major defects the fixes introduced.

**Round 1 rows confirmed resolved by all three:** 3, 5 (except `budget_seconds`), 6, 7, 10, 11, 12, 14, 15, 17, 20, 21; rows 18 and 19 are owner rulings.

### Verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| R2-1 | FR14 demands `failure_kind: predicate` from exit-code checks, which can only give `wrong_exit` | test (Blocker), measurement M1, agy F1 (Blocker) | accept: QO5 (`collection-rules.md`, "An exit code the check does not accept is `not_held` with `wrong_exit`") | fixed: FR14 requires the failure kind QO5 assigns; FAE3 rewritten |
| R2-2 | One control copy, or one swapped store, leaves later runbook steps `earlier_step_failed`, so `determinism` and `idempotency` fail the control by construction | test (Blocker), measurement M2, agy F2 (Blocker) | accept: QA7 "After a failure" | fixed: FR14 alters one check per runbook per copy; FR33 scores the first check per runbook and tests later ones in further copies |
| R2-3 | Empty-store and perturbed-seed arms cannot falsify some genuine checks; "empty store" undefined; preconditions cannot be frozen | test, measurement m3, agy F2 | accept: absence cannot fail `stdout_bytes_at_most` or `stdout_not_contains`; QA9 requires preconditions to be computations | fixed: FR33 predicate-aware arms, helper-initialised empty store, logged perturbation, live preconditions and zero values |
| R2-4 | "Loses its credit" has no mechanism and FR10 forbids the only one; ledger-only downgrades leave the engine's green standing | measurement M3, test | accept: credit is fixed by QA3 from the subject file | fixed: failing checks are removed or rewritten before the anchor; FR10 exempts control and routing evidence; FR36 shows hollow and consistent-with-source greens beside the engine verdict |
| R2-5 | Spec-normative reds (crash, leaked canary, non-success exit) have no class except spec-caused, and would be published as spec errors | measurement M4 | accept: FR16 round 2 required a documented promise for every CLI defect | fixed: real CLI defect accepts a broken documented promise or a failed sealed rule with its requirement; spec-caused must say why the verdict is wrong; FR15 gains an inexpressible-failure reason; FAE11 |
| R2-6 | "Unstable observation" still an escape hatch; the record has no timing fields; `budget_seconds` has no rule | test, measurement M5, agy F4 | accept: QO3 lists an external kill among every `confined_kill`'s possible causes; QO4 already rules on the host | fixed: unstable needs `harness_fault` that does not reproduce on a whole-runbook rerun; `confined_kill` and `over_budget` excluded; FR5 budget rule |
| R2-7 | FR10's re-review trigger misses invocation changes; blind review conflicts with the planted value | test, agy F3, measurement m4 | accept | fixed: trigger keyed to the QE2 check id; planted error moved to a stored row the reviewer compares; the lead settles mismatches |
| R2-8 | FR5 still lets an observed-only probe declaration through | test, measurement m1 | accept | fixed: removed; silence gives `null` and a recorded `empty_target` or N/A |
| R2-9 | FR8 placement is stricter than the sealed template, and has no outcome when no placement fits | test, measurement m7 | accept: the template kills create and unlink only on the home and planted-path directories themselves (`confinement.md` §3); not a two-way reading, the template settles it | fixed: FR8 restated from the template; no legal placement routes to FR15 |
| R2-10 | A failed confirming grade leads nowhere; non-unstable anchor paths are unbounded | test, agy F5, measurement m11 | accept | fixed: FR20 routes each outcome; owner decides after two corrected cycles; FR21 and the success criteria name an unconfirmed baseline |
| R2-11 | Declaring every source-defined command makes one hidden command void every generated check | measurement M6 | accept: QD2 skips hidden commands; QD4 then makes every generated check `precondition_unmet` | fixed: FR4 declares discoverable commands, logs QD2 exclusions, allows source-traced corrections |
| R2-12 | Minors: FR29 covers only QP6; FR30 tests intent; N/A rows and the wall-clock reason; FR12 set; FR22 sources; FR34 consequence; FR16a baseline note; FR35 flips; FR1 detector and second reader; FR13 and FR31 nits | test, measurement | accept | fixed in FR1, FR12, FR13, FR15, FR16a, FR22, FR29, FR30, FR31, FR34, FR35 and the success criteria |

No round 2 finding was rejected.

## Round 3 (delta verification of f61b3be)

**Reviewers:** peer-test-reviewer (claude) and peer-experiment-reviewer (claude, direct dispatch). Brief: check each round 2 row against the current text and look for new Blocker or Major defects the round 2 fixes introduced. The test lens ran two read-only macOS probes in its own scratch directory (access-time behaviour on APFS, and a literal-path `sandbox-exec` deny rule); nothing in the repository was touched.

**Round 2 rows confirmed resolved by both:** R2-1, R2-2, R2-5, R2-8, R2-10, R2-11; R2-3, R2-4, R2-6, R2-7, R2-9 and R2-12 held in substance with the new defects below.

### Verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| R3-1 | FR33 picks checks by "the command opens the store", so the arms remove correct checks whose expected value does not depend on rows | measurement (Blocker), test (Major) | accept: a fixed literal or a capped size cannot move with the seed, and FR33 removed any check that held | fixed: FR33's set is the checks whose expected value the oracle derives from stored rows; others are outside it with a recorded reason; FAE8 rewritten |
| R3-2 | A control result that is neither a pass nor a hold has no disposition, so an untested check keeps crediting; the alteration is not pinned to the credit condition's expectation or direction; the declaration alteration shares a copy | measurement F2, test | accept: QO5 decides the run's end before the predicate; QO5's last bullet ties accepted codes to the command's declaration | fixed: FR14 restated as an invariant on every crediting check in the final file, an oracle-falsified alteration of the credit condition's expectation, a rerun-then-dispose rule for inconclusive results, and copy arrangement left to planning under QO5, QA7 and QA9 |
| R3-3 | The success criterion still says "three control grades" and does not cover checks rewritten or added later | test | accept | fixed: every crediting check id in the final subject file passed FR14 (and FR33 where it applies) or carries a recorded disposition |
| R3-4 | The FR10 planted stored row has no exit, and removing it changes the seed digest and reopens every review | test, measurement M1 | accept: the seed digest is in every check id (QE2) | fixed: the plant sits in a reviewer-only copy that is never graded; the reviewed set is computed on the clean seed; a planted wrong value in the author's set restores a value-level control |
| R3-5 | The FR1 access-time detector cannot see a read | test (Major, shown by a probe), measurement M2 | accept: APFS moves the access time only when it is not after the modification time, the reason QH26 resets it | fixed: FR1 prevents access with a sandbox rule on the owner's real store path and keeps a digest as a write check |
| R3-6 | Minors: record field names (reason, not cause); a panic is `wrong_exit`; no class for a repeating `harness_fault` or an `over_budget` red; QO7's divergence; FR5 `exit_codes` default; FR8 top-level pre-creation; FR10 id rule; stale FF2 and FR22 references | test, measurement | accept: the `sandbox-exec` probe showed a literal-path deny fires only on the directory itself | fixed in FR5, FR8, FR10, FR16, FR22, FF2, FAE11 |

No round 3 finding was rejected. Round 3 had one Blocker, down from two in round 2 and three in round 1; the fixes moved the control-copy mechanics out of the requirements and into planning, which is where the repeated defects came from.

## Round 4 (confirmation of 086f8ac)

**Reviewers:** peer-test-reviewer (claude) and peer-experiment-reviewer (claude, direct dispatch). Both confirmed every round 3 row resolved; neither found a Blocker.

### Verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| R4-1 | FR33 dropped the clause holding the expected value at its clean-seed value, so a computed value recomputes from the altered seed and every correct `idempotency` check holds | measurement (Major) | accept: a computation's `{SEED}` is the seed of the grade it runs in (`collection-rules.md`, QA4); `idempotency` credit needs a computation | fixed: FR33 holds the expected value at its clean-seed value (literal, or a computation over a declared copy of the clean seed's files); preconditions stay live; FAE8 reworded |
| R4-2 | FR14's "the expectation its credit condition rests on" is undefined for dimensions whose credit condition is "none", so altering only a check's own `exit_codes` passes a vacuous literal | test (Major) | accept: QO5 decides `wrong_exit` before the predicate | fixed: FR14 names the alteration per check kind; altering only `exit_codes` never satisfies it; `stdout_empty` route; altered values absent from the real output; FAE12 |
| R4-3 | A QO7 divergence that does not reproduce has no resolving class | test (Major) | accept: QH28 states that another process reading the file looks like the subject's read | fixed: it resolves as engine or host fault citing QH28 with the hit rate; output divergence with a cause inside the subject that does not reproduce becomes an "unresolved CLI-defect candidate", counted resolved and shown in FR36 |
| R4-4 | Minors: FR5's `[0]` default puts network-only commands in QP4; the value plant's location; the budget gloss; FR20's baseline note; FR1's positive control; FR34's discrimination | test, measurement | accept: QS6 makes `null` and `[0]` the same success rule | fixed: network-only commands take `null` with a spec finding on the difference; plant only in a comparison copy; "bookkeeping, store or seed"; baseline notes untested checks; FR1 rule shown once; FR34 rows name a plausible wrong output |

No round 4 finding was rejected.

## Round 5 (confirmation of 70aaf26)

**Reviewers:** peer-test-reviewer (claude) and peer-experiment-reviewer (claude, direct dispatch). Both confirmed the four round 4 rows resolved; neither found a Blocker.

### Verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| R5-1 | FR14's "altered value absent from the real output" cannot be met for `stdout_not_contains` and gives no direction for `stdout_bytes_at_most`, so correct checks would be removed | test (Major), measurement (Major) | accept: QA9 holds `stdout_not_contains` when its string is absent | fixed: FR14 states the alteration per predicate, as both reviewers proposed; FAE13 |
| R5-2 | Dropping the QO7 exclusion lets a QO7 divergence pass as "unstable" after one rerun and earn the anchor retry, skipping the five-rerun bar | test (Major); measurement judged the overlap permitted | accept the test lens: the two classes lead to different anchor outcomes (FR20), so the overlap is not neutral | fixed: unstable excludes a QO7 divergence; FR20 gives a QO7 host-fault refusal one further attempt with its hit rate recorded |
| R5-3 | Minors: FR5's spec finding missing from FR22; FR5's wording beside its fixed rules; a `row_count` 0 alteration needs its precondition dropped | measurement | accept | fixed in FR5, FR14 and FR22 |

No round 5 finding was rejected. The round 5 fixes use the reviewers' proposed wording and were checked against QA9, QO5, QO7 and QH28; they were not sent to a sixth round.

## Gate result

Every Blocker and Major from rounds 1 to 5 is resolved: 24 merged round 1 rows (four by owner ruling), 12 round 2 rows, 6 round 3 rows, 4 round 4 rows and 3 round 5 rows. None was rejected. Blockers by round: 3, 2, 1, 0, 0. Minors are fixed except those the round 4 and round 5 lenses listed below their threshold and left to planning.
