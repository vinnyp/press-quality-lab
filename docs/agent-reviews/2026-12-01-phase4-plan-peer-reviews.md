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
