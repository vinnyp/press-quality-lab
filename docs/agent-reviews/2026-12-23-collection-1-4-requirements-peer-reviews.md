# Peer-review gate — collection-1-4-requirements (2026-12-23)

**Mode:** requirements, five rounds (rounds 3 to 5 checked changed rows only). **Reviewers:** peer-product-manager-reviewer, peer-staff-software-engineer-reviewer, peer-test-reviewer, peer-standards-reviewer, agent-quality-lab:peer-experiment-reviewer. **persona-version:** cache/1.4.0 (the experiment reviewer by direct dispatch).

**Design round:** none. The document is the requirements for a new specification version. The measurement lens reviewed the requirements themselves in every round; the specification text gets its own review before it is sealed.

**Target:** `docs/plans/2026-12-23-1300-feat-conformance-collection-1-4-plan.md`, uncommitted in the working tree during every round.

**Per-lens runtime:**

- peer-product-manager-reviewer: runtime=claude
- peer-staff-software-engineer-reviewer: runtime=claude
- peer-test-reviewer: runtime=claude (retargeted: can each row become an objective acceptance test)
- peer-standards-reviewer: runtime=claude
- agent-quality-lab:peer-experiment-reviewer: runtime=claude, hand-authored brief (persona outside peer-reviewer-agents, so the Claude pass is its only pass)

No gate lens ran on a different model. A separate document review of the same draft, run beside round 1, included two different-model passes on codex; those are not a gate lens and are not counted as one.

**Tier rationale.** Requirements tier: product, staff engineer and test (retargeted) always. The measurement lens fires because the document adds checks and changes what earns credit. The standards lens fires because the output is a sealed, versioned specification. Security, privacy, database, interface and architecture did not run: the document adds no credential, personal data or storage, and the architecture belongs to the implementation plan.

**Repo state:** `repo-state-check` before and after every round, compare exit 0 each time.

## Round 1

Every reviewer read the first draft (CR1 to CR30).

- **peer-product-manager-reviewer:** one Blocker (zero rows can be the right answer) and Majors on inconclusive controls, objective wording and reach.
- **peer-staff-software-engineer-reviewer:** one Blocker (the same zero-row rule) and Majors on a probe with no command, CLIs with no store, non-zero success codes, inconclusive controls, corpus re-recording and an excluded sync.
- **peer-test-reviewer:** Majors on the zero-row rule, the oversized argument crediting, and terms no test could settle.
- **peer-standards-reviewer:** two Blockers (the zero-row rule against the `nonsense` check; a probe left empty still placing `empty_target`) and Majors on success codes, crash scope, control endings, the destructive declaration and older formats.
- **peer-experiment-reviewer:** two Blockers (an oversized argument could earn credit for an unrelated error; the refusal check could go green although the delete ran) and Majors on what the controls prove.

## Round 2

Every reviewer read the revised draft (CR1 to CR33). All round 1 Blockers were resolved. The revision introduced one Blocker and seven further Majors, items 9 to 16 below.

## Round 3

The staff engineer, standards and measurement reviewers read the changed rows. All round 2 findings were resolved. New: one Blocker and two Majors, items 17 to 19.

## Round 4

The standards and measurement reviewers read the changed rows. All round 3 findings were resolved. No Blocker. New: two narrow Majors, items 20 and 21.

## Round 5

The standards and measurement reviewers read the last two fixes. Both findings were resolved and neither reviewer has a Blocker or Major left. The product and test reviewers last read the document in round 2; their open Majors there (items 9 to 12 and 16) were re-checked by the staff engineer, standards or measurement reviewer, who had raised the same points, not by them.

Two Minors go to the specification draft: define "no file with content" in QP9's words, and have the red for changed data also suggest declaring the store, since QP8's side-file exclusions depend on it.

## Verify-the-reviewer dispositions

Each Blocker and Major was checked against the sealed text before it was accepted.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | Blocker: zero rows treated as unproven even where no rows is the right answer | product, staff, test, standards | confirmed, QL52 | fixed: CR16's closed list, CAE17 |
| 2 | Blocker: a probe with no command left still places `empty_target` | standards, staff | confirmed, QP1 and QL43 | fixed: CR1, CR19, CAE5, CAE20 |
| 3 | Blocker: the oversized-argument check could credit for an unrelated error | measurement, test | confirmed | fixed, owner decision: it can only fail (CR6, CKD11) |
| 4 | Blocker: the refusal check could go green although the delete was not stopped by the missing confirmation | measurement | confirmed | fixed, owner decision: a confirmed control run offline (CR31, CKD9) |
| 5 | Major: declared success codes may be non-zero | staff, standards | confirmed, QS6 | fixed: CR4, CAE13 |
| 6 | Major: API-only CLIs lose a green to not measured | staff | confirmed, QO3 | fixed, owner decision: no probe without a local store (CR1, CKD12) |
| 7 | Major: inconclusive controls, crash scope, optional or required destructive declaration, older files and recordings, excluded sync | several | confirmed | fixed: CR7, CR11, CR12, CR18, CR19, CR22, CR25 |
| 8 | Major: offline cases must be re-recorded and the recorder no longer exists | staff | confirmed, `AGENTS.md` | fixed: CR33 |
| 9 | Blocker: "may be empty" made crediting depend on the run's rows | standards, staff (Blocker); product, test, measurement (Major) | confirmed, judge 1.0 required set and QA3 | fixed: never credits, fixed from the file (CR16, CKD13, CAE10) |
| 10 | Major: CR2's order for kills contradicted CR10 and CR31 | test, staff | confirmed | fixed: CR2 |
| 11 | Major: a correct refusal is red on a CLI that writes its store at start-up | product, measurement, staff | confirmed, findings FN-1 and FL-5 | fixed: start-up control (CR34, CAE26) |
| 12 | Major: zero rows and an unreadable location were not told apart | test, standards | confirmed | fixed: CR35, CAE27 |
| 13 | Major: the two delete calls could differ by more than the confirmation | measurement | confirmed | fixed: the engine builds the confirmed call (CR9) |
| 14 | Major: "local store" could mean two fields | standards | confirmed, QS4 and QS9 | fixed: `store_backed` (CR1) |
| 15 | Major: correct API deletes could never hold | staff | confirmed | fixed: the check has its own environment (CR9, CAE28) |
| 16 | Major: "may be empty" can cost more than declaring nothing | test, standards, staff | confirmed | accepted as a cost and CKD13 reworded; reported to the owner |
| 17 | Blocker: CAE26 allowed a hold that CR10 rules out | standards (Blocker); staff, measurement (Major) | confirmed; an error in the round 2 fix | fixed: CAE26, CR34 |
| 18 | Major: the judge turns an empty held check into not observed | standards | confirmed, C3 and QE7 | fixed: such a check is not marked empty-satisfiable (CR16) |
| 19 | Major: a placeholder "counts as left out" conflicts with the placeholder override | standards | confirmed, QS5 and QL9 | fixed: a placeholder is not allowed (CR12, CR14) |
| 20 | Major: a start-up control that changes data and then fails had two readings | standards | confirmed | fixed: an observed change counts (CR34, CAE26) |
| 21 | Major: with no declared store, a removed record file went unseen | measurement | confirmed, QS9 and QP9 | fixed: the whole home is compared (CR10, CAE29) |

**Not adopted:** probing commands declared `writes: true` (product, Major). A probe there could not tell a rejected flag from a real write. The scorecard reports how many commands the probes reach, and a low count returns CR1 to the owner.

**Deferred Minors:** the numbers the 1.4 text will cite and the new maximum check count are listed for planning in the document. The report and behaviour format versions, the `AGENTS.md` sentence about recording, and showing when a may-be-empty determinism check compared nothing are left to the specification draft.
