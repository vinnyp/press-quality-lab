# Peer-review gate — phase7-pr5-build (2026-12-19)

**Mode:** build. **Reviewers:** peer-code-reviewer, peer-test-reviewer, agent-quality-lab:peer-experiment-reviewer (measurement methodology). **persona-version:** cache/1.4.0.

**Design round:** none, a recorded deviation. The change is measurement-shaped: the criteria note (`docs/spikes/2026-12-19-steering-smoke.md`, U22) says what each smoke run proves, and the comparison script (`scripts/compare-steering-smoke.py`, U21) decides whether a run's store can be trusted. The plan orders U21 and U22 in the same pull request, so the note was not reviewed alone before the script was built. The measurement lens reviewed the note and the script together in every round, and no smoke run spends money until this pull request merges, so no spend rested on an unreviewed design.

**Range:** round 1 over `76fe091d..42ec8b08` (plan `docs/plans/2026-12-16-2219-feat-live-claude-code-driver-plan.md`, PR5, units U20 to U22). U20 (the private scoring) and U16's owner step changed no file here; their results are in the pull request description.

**Tier rationale:** Tier 1 (code, test) always. Tier 2 measurement, because the change defines what the smoke runs prove and when a run counts as compared (the measurement-lens trigger). No security lens: the script reads a local store and a log, and the smoke API's key handling is the synthetic `pql-synthetic-` key on loopback; the code lens checked its scrubbing. No other Tier 2 or Tier 3 lens applies.

**Per-lens runtime:**

- peer-code-reviewer: runtime=claude in all six rounds, and in round 1 a second pass runtime=agy, the different-model pass.
- peer-test-reviewer: runtime=claude, rounds 1 and 2.
- peer-experiment-reviewer: runtime=claude, rounds 1 to 6 and the final verification. It belongs to agent-quality-lab, not peer-reviewer-agents, so `review-gate cross-model` cannot run it; the Claude pass is its only pass.

Each reviewer worked in its own clone of the head under review. Python mutants were run by hand and stay UNPROVEN: unittest has no exact single-test knock-out form for `mutation-verify.sh`. Go mutants on the smoke API and the rehearsal were run through `mutation-verify.sh` and caught (round 2).

## Owner rulings during the PR

- **A `null` result cost** (2026-12-19): read as no cost reported, so the trial is charged its worst case, as the kit's oracle reads it. Errata E-24.
- **A result event LS29 cannot classify** (2026-12-19): it adds `transcript_unclassified` only, never `model_service` by LS30's order, as the oracle reads it. Errata E-25.

## Round 1 findings and dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | Item 1 "confirmed" was true by construction: a failed isolation proof is a launch failure, never a trial | measurement Blocker | Confirmed in CASES.md and harness.md LS18, LS30 | fixed in `8047c027`, then `86ee0797` and `7f192f77`: the script re-checks the stored isolation replies itself |
| 2 | Items 2, 7 and 8 had no instrument: a second connection, a helper's end and TERM-to-exit leave nothing in the store | measurement Major | Confirmed: harness.md:148, json-shapes §21 | fixed in `8047c027`: a fourth class, not measurable |
| 3 | The script exited 0 when it had not evaluated everything | measurement Major | Confirmed | fixed in `1a8697ef`: exit 3, incomplete |
| 4 | Cost totals left out recovered trials and launch failures | measurement Major | Confirmed against LS43 | fixed in `1a8697ef` |
| 5 | Write caps unknowable without naming the write tools | measurement Major | Confirmed | fixed in `1a8697ef`: `--write-tool` / `--no-write-tools` required |
| 6 | No positive control | measurement Major | Confirmed | fixed in `16b12246`: the released-binary rehearsal runs the script on its real store and requires a clean result |
| 7 | Denominators mislabelled; smoke 2 limits labelled as trials | measurement Major; code (agy) Major | Confirmed | fixed in `1a8697ef` and `8047c027`: every figure names its unit |
| 8 | The rehearsal test's store glob was inert on Linux | code (agy) Major | Confirmed: macOS-only path | fixed in `16b12246`: `smokeStoreRoot` for both |
| 9 | A tautological assertion in the rehearsal test | code (agy) Major | Confirmed | fixed in `16b12246`: exact outcomes asserted |
| 10 | Unclassifiable result costs handled differently from the oracle | code (agy) Major | Confirmed; two readings | owner ruled (E-24, E-25); script aligned in `1a8697ef`, comments in `8047c027` |
| 11 | API expectations disagreed with `testdata/live-subject/mcp.go` escaping and local refusals | code (agy) Major | Confirmed | fixed in `1a8697ef` |
| 12 | DR12 figures never asserted; no planted faults for end, first call, refusals or cap | test Major | Confirmed | fixed in `928c9e89` |
| 13 | A recovered trial crashed the script with a KeyError, exit 1 | code Major | Confirmed | fixed in `1a8697ef`: every exception exits 2 |
| 14 | Presented keys could reach the smoke API's log through the path or query | code Minor | Confirmed | fixed in `566a53b0` |

## Round 2 (fixes `42ec8b08..8047c027`)

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | Item 1 still rested on `pql`'s own isolation check | measurement Major | Confirmed: the script never read the stored replies | fixed in `fa318400`: independent re-check of `mcp_status` and `get_context_usage` |
| 2 | Item 2 read confirmed for a restart nothing triggered | measurement Major | Confirmed | fixed in `86ee0797`, then classed not measurable in `b7b89a1f` |
| 3 | Exit 0 possible after evaluating less than the run: selection by time, `--record` optional, a recovered trial dropped | measurement Major; test Major; code Minor | Confirmed by the reviewers' probes | fixed in `fa318400`: selection from the record, `no_record` incomplete |
| 4 | `launch_unrecovered`, LS30 row order and publish safety on a non-clean store untested | test Major | Confirmed by surviving mutants | fixed in `06093faf` |
| 5 | `--since` did not filter the API log; unserved names and results over 65,536 characters counted as differences; latency bound unproven for early arrivals; `--write-tool` typo accepted; null arguments; `t.Skip` without python3; a waiter data race | code, test, measurement Minors | Confirmed | fixed in `fa318400`, `06093faf` and `bb9c488e` |
| 6 | The engine bounds a cost's written exponent; the script bounds the adjusted exponent (E-20) | code Nit | Confirmed: `internal/steering/stream.go` | deferred: differs only for a cost with an exponent of seven or more digits, and then fails closed as a difference |
| 7 | (seam check) `--record` was given the report on standard error, which holds only counts | author | Found by running the rehearsal | fixed in `512ad6ff`: the stored record beside the trial store |

## Round 3 (fixes `8047c027..512ad6ff`)

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | A launch stopped at LS24 step 3 or 8 is charged to `spent` but listed in neither record array, so it was skipped | code Major | Confirmed: harness.md:145, plan-and-cost.md:75 | fixed in `7f192f77` |
| 2 | The record alone chose the population; an omitted launch was never checked | measurement Major | Confirmed | fixed in `7f192f77`, completed in `326b448a` and `50b9e777` |
| 3 | Exit 0 alongside a DR14 stop (a limit end, `transcript_unclassified`, an overshoot) | measurement Major | Confirmed | fixed in `7f192f77`: `owner_review`, exit 4 |
| 4 | Record entries compared only as counts; launch-directory files unchecked; overshoots on Claude Code's own ends; unmappable list and search calls; LS18 rows; event shapes; item 2's class; README | code and measurement Minors | Confirmed | fixed in `7f192f77` and `b7b89a1f` |

## Round 4 (fixes `512ad6ff..b7b89a1f`)

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | An omitted launch was excused when `--since` was later than the run's start; two tests asserted exit 0 | measurement Major | Confirmed by running the tests | fixed in `326b448a`: launch-number boundary, `launch_before_run` |
| 2 | A `call_mismatch` trial (DAE8, a DR14 stop) exited 0 | code Major | Confirmed: a test asserted exit 0 | fixed in `326b448a`: `owner_review` |
| 3 | Exit 3 hid an owner stop; launch failures had three dispositions; smoke 1 with no write exited 0; gaps only printed; stopped and failed launch fields; overshoots on `harness_stop`; record order; a no-launch record | code and measurement Minors | Confirmed | fixed in `326b448a` and `eb13fcbb`: precedence 2, 1, 4, 3, 0 |

## Round 5 (fixes `b7b89a1f..eb13fcbb`)

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | The number boundary ignored time below the first listed launch, and an empty record fell back to `--since` alone | code Major; measurement Major | Confirmed: a test asserted exit 0 | fixed in `50b9e777`: a launch belongs to the run by number or by a trusted moment |
| 2 | A run with no launch read clean and suppressed DR8's `no_write_forwarded` | measurement Major; code Minor | Confirmed | fixed in `50b9e777`: `no_launch` incomplete; the checklist compares only the smoke runs |
| 3 | A launch failure not last; item 2's denominator not computed; docs listed launch failures under exit 3 | measurement Minors; code Nit | Confirmed | fixed in `50b9e777` and `ab577ab5` |

## Round 6 (fixes `eb13fcbb..ab577ab5`)

The code lens found no Blocker or Major.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | A launch left `launched` below the boundary exited 0, though LS33's recovery resolves every such launch before a record is written | measurement Major | Confirmed against LS33 and the reviewer's probe | fixed in `49ba4d20`: `launch_unrecovered` before the boundary test |
| 2 | `launch_failed` and `condition_changed` stops checked in one direction only | code Minor; measurement Minor | Confirmed against json-shapes §23 and LS45 | fixed in `49ba4d20` |
| 3 | `--since` must be taken just before the run, and the store compared in place | code Minor; measurement Minor | Confirmed: a copy resets the file times read for stopped and failed launches | fixed in `42aeced1` |
| 4 | The help text's exit-3 list left out `no_launch` | code Nit | Confirmed | fixed in `49ba4d20` |

## Verification of round 6

The measurement reviewer re-checked round 6's fixes at `42aeced1` and found no new Blocker or Major. Its probes: the round-6 input (launch 3 left `launched`, trial 4, record `[4]`, `--since` after launch 3) now exits 3 with `launch_unrecovered`, where it exited 0 before; a `launch_failed` record with no failure entry exits 1 with `record_entry`; a `condition_changed` record that lists trials with no stopped launch exits 1 with `stop_kind`, and with a stopped launch exits 3. The suite passes (219 tests).

## Result

No Blocker or Major is open. One Minor is deferred (round 2, item 6). The comparison script has 219 tests, and the released-binary rehearsal (`TestSmokeRehearsalReleased`) requires it to report the 32-trial rehearsal clean and complete: every trial's listing re-checked, all 64 API requests matched, and empty `differences`, `incomplete` and `owner_review`.
