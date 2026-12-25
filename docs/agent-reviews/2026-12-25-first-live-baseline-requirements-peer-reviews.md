# Peer-review gate — first-live-baseline-requirements (2026-12-25)

**Mode:** requirements. **Reviewers:** peer-product-manager-reviewer, peer-staff-software-engineer-reviewer, peer-test-reviewer, agent-quality-lab:peer-experiment-reviewer. **persona-version:** plugin-root/1.4.0 (the experiment reviewer by direct dispatch).

**Design round:** none. The document changes no gate, threshold or verdict. The measurement lens reviewed the requirements themselves.

**Target:** `docs/plans/2026-12-25-1354-feat-first-live-baseline-plan.md`, uncommitted in the working tree during every round.

**Per-lens runtime:**

- peer-product-manager-reviewer: runtime=claude
- peer-staff-software-engineer-reviewer: runtime=claude
- peer-test-reviewer: runtime=claude (retargeted: can each row become an objective acceptance test)
- agent-quality-lab:peer-experiment-reviewer: runtime=claude, hand-authored brief (persona outside peer-reviewer-agents, so the Claude pass is its only pass)

No gate lens ran on a different model. A document review of the first draft, before round 1, included two different-model passes on codex; those are not a gate lens and are not counted as one.

**Tier rationale.** Requirements tier: product, staff engineer and test (retargeted) always. The measurement lens was added because an accepted baseline decides what later counts as a regression. Security, privacy, database, interface, standards and architecture did not run: the document changes no credential handling, personal data, storage, interface, specification or structure.

**Repo state:** `repo-state-check` before and after every round, compare exit 0 each time.

## Round 1

Every reviewer read the whole document (BR1 to BR13). One Blocker, found separately by three reviewers.

| # | Finding | Raised by | Verify | Disposition |
|---|---|---|---|---|
| 1 | Blocker: BR7 stops the live request for any red, so two known offline defects of tool 1 stop it for good | product, staff, test | Confirmed: close-out, the offline grades | Fixed: BR14 stops only for a cause that would refuse the live anchor; BAE6 |
| 2 | Major: a comparison that is not measured still meets the success criterion | product, test, measurement (staff: Minor) | Confirmed: judge R2 | Fixed: each result has a stated reading |
| 3 | Major: no path when the compared grade is not measured | product (staff, measurement: Minor) | Confirmed: BR11 named the anchor only | Owner decision: an unused spare may repeat it; BKD7, BF3, BAE7 |
| 4 | Major: seed records age, and a seed change re-ids every live check | staff, test, measurement | Confirmed: the seed digest is in the live id (QL3, QE2) | Fixed: BR6, BR13, BAE3 |
| 5 | Major: no row requires the live runs to be recorded | test, measurement (product, staff: Minor) | Confirmed: live guide, Recording | Fixed: BR16 |
| 6 | Major: a seed change removes the divergence control and the id match in replay | staff, test | Confirmed: QL42 step 26 | Fixed: BR7 matches by family, probe and name, and replays the other edits first |
| 7 | Major: BR4 leaves out MCP tools that read the store | staff (test: Minor) | Confirmed: QP23 covers the `mcp` checks | Fixed: BR4 |
| 8 | Major: the list of checks with no evidence has no total | test (measurement: Minor) | Confirmed | Fixed: three counts in BR15 |
| 9 | Major: a run that ends early has no outcome | test | Confirmed | Fixed: BR11, BF2, BF3 |
| 10 | Major: no accepted evidence that a temporary condition has passed | test | Confirmed | Fixed: BR11 |
| 11 | Major: BR12 has no end state | test (product, staff: Minor) | Confirmed | Fixed: BR12 |
| 12 | Major: equal binaries are assumed, not checked | test | Confirmed: the plan states the digests | Fixed: BR9 |
| 13 | Major: some regressions read as not measured or as a pass, unstated | measurement | Confirmed: E1, R2, QP23 | Fixed: BR10, BR13 |
| 14 | Major: the row criterion is met by construction and hides coverage | measurement | Confirmed: QP23, N3 | Fixed: BR3 states, counted in BR13 |
| 15 | Major: both runs use one version, so detection is not tested | measurement (test, product: optional) | Confirmed | Owner decision: a broken build graded in replay; BKD8, BR17, BAE8 |
| 16 | Minor: remote writers cannot declare `must_not_run` | staff | Confirmed: QL12, QL15 | Fixed: BR1, BR2 |
| 17 | Minor: scope, quota for each run, overruns, remote writes, a private repeat note, evidence records, BKD6 against QS13 | several | Confirmed | Fixed: BR5, BR8, BR13, BR15, BKD6, Success Criteria |

## Round 2

Every reviewer read the whole revised document (BR1 to BR17). No Blocker. All round 1 findings were resolved, with the leftovers below. The staff engineer found it ready, with Minors only, and confirmed in the engine's code that the divergence control does not hide the red of BR17.

| # | Finding | Raised by | Verify | Disposition |
|---|---|---|---|---|
| 18 | Major: BR17 has no outcome for a miss | measurement | Confirmed | Fixed: caught, not caught and not tested, with every try reported |
| 19 | Major: BR13 says an empty result reads as not measured, which is false for undeclared entries | measurement (test: Minor) | Confirmed: QP23 | Fixed: BR13 |
| 20 | Major: Regressed on an unchanged binary has no met or not met reading | product | Confirmed: R1 | Fixed: not met, and the baseline is not relied on |
| 21 | Major: BR13 asks a public note to say which entries are in a state | product | Confirmed: the repository's rule on private subjects | Fixed: counts only; names and digests stay private |
| 22 | Major: the evidence for a temporary condition fits a provider failure only | test (staff: Minor) | Confirmed: QL40 causes on this machine | Fixed: BR11. Changed or empty live data is not a temporary condition |
| 23 | Major: BR6 asks for evidence no free step can give for a changed API argument | test | Confirmed: QL56 | Fixed: BR6 allows a place in the "no evidence" count |
| 24 | Minor: BR11 and BF3 disagree on a file error after an accepted anchor | product, test | Confirmed | Fixed: BR11 follows BF3 |
| 25 | Minor: a dimension left with no credit refuses an anchor unseen | product, staff | Confirmed: D8, N3 | Fixed: BR14 |
| 26 | Minor: BR17's check is not tied to the baseline | all four | Confirmed: E3 | Fixed: BR17, BR13 |
| 27 | Minor: equal digests leave out the engine, the relay and the computations | staff, measurement | Confirmed: QL26 | Fixed: BR9 |
| 28 | Minor: BR6 leaves out tool and runbook arguments and literal expected values | staff | Confirmed: QL12 | Fixed: BR6 |
| 29 | Minor: the Regressed reading leaves out changed live data | measurement | Confirmed | Fixed: Success Criteria |
| 30 | Nit: "the same replay"; tool calls share a server start | staff | Confirmed: QL43 | Fixed: BR17, BAE8, BR4 |

## Round 3

The product, test and measurement reviewers read the changed text. All round 2 findings were resolved. No Blocker and no Major. The Minors below were fixed and not reviewed again.

| # | Finding | Raised by | Verify | Disposition |
|---|---|---|---|---|
| 31 | Minor: a red for the wrong cause fits none of BR17's outcomes, and "the broken run is not measured" can be read as the whole run's verdict | product, test, measurement | Confirmed | Fixed: BR17 |
| 32 | Minor: "every digest" would include the plan's own, which always differs | test (product and measurement read it as met) | Confirmed: live guide, approval step 1 | Fixed: BR9 |
| 33 | Minor: a replay red is not compared with a live baseline | test | Confirmed: live guide, baseline lanes | Fixed: BR13 |
| 34 | Minor: no evidence rule for a used-up quota or a refused key | test | Confirmed: QL40 | Fixed: BR11 |
| 35 | Minor: an interrupted run may leave no report that holds its cause | product | Confirmed: live guide, Recording | Fixed: BR11 |
| 36 | Minor: live data that changes within one run has no reading | product | Confirmed: QL40 | Fixed: BR11, not a temporary condition |

## Result

Passed after three rounds: no open Blocker or Major. Owner decisions made during the review: BKD6, BKD7 and BKD8.

## Close-out review

After the live runs, a reviewer that did not write the close-out recomputed its numbers from the plans, reports and stored records, and checked FR-1's second case, FR-6 and FR-7 against the sealed text. Every recomputed number matched. No Blocker and no Major.

| # | Finding | Verify | Disposition |
|---|---|---|---|
| 37 | Minor: the comparison's one new check is not named | Confirmed: the report lists one new check, the byte bound | Fixed |
| 38 | Minor: "Tries: one" leaves out two earlier trials on an older recording | Confirmed: private record | Fixed |
| 39 | Minor: the undeclared-field claim rests on one field for each command | Confirmed: private record | Fixed |
| 40 | Minor: tool 2's MCP server does have a size setting | Confirmed: private record | Fixed |
| 41 | Minor: one excluded call may never end rather than fail | Confirmed: the file's reason | Fixed |
| 42 | Minor: a check that compares a count does see fewer rows | Confirmed: the broken build | Fixed |

The reviewer could not confirm the owner's approvals or the provider's own count of calls. The approvals were given in the session that made the runs. The counts are the engine's.
