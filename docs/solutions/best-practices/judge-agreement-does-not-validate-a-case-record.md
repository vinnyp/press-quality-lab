---
title: A case that agrees with the judge can still hold a wrong record
date: 2026-11-24
last_updated: 2026-12-13
category: best-practices
module: docs/specs/conformance-collection-1.0
problem_type: best_practice
component: testing_framework
severity: high
applies_when:
  - Writing or changing a judge-checked case of the conformance collection corpus
  - Writing private cases or catalogue entries in the public case format
  - Reading a green `cases` step of check.sh as evidence that the corpus is right
  - Generating a kit's expected results with its own oracle script, as the steering kit's `runner.py --write-expect` does
tags: [corpus, test-oracle, judge, recordings, subject-file, case-mode, private-half, live-grading, steering, green-twin]
---

# A case that agrees with the judge can still hold a wrong record

## Context

A judge-checked case of the conformance collection corpus holds two things: `input.json`, the record a collector must send, and `expect`, the judge's output on that record. `./check.sh` (step `cases`) runs the real judge on `input.json` and compares its output with `expect`. That proves only the judge's step from record to verdict. It says nothing about whether the record is the one a collector following the text would produce from the case's subject file, form recording and host.

While building the corpus for PR #12, every case agreed with the judge, and three kinds of wrong case still passed:

- **Outcomes nobody read from the recording.** The authoring script took every outcome it was not told otherwise as held. Two leak cases stated one red check, but their form writes a debug log under `.cache/widgets` on every `account` run, so the store-unchanged check on `account` was also red. The judge cannot see this: it scores whatever outcome the record states.
- **Fields the judge ignores.** QO5 says an `exit_code` check that sees another code is `not_held` with `wrong_exit`; one case said `predicate`. Every verdict is the same either way, so judge agreement cannot catch a wrong `failure_kind`, but QE19 scores it.
- **Subject files the engine would reject.** Two subject files had a runbook step with an empty `checks` list, which `docs/specs/conformance-collection-1.0/schema/subject-file.schema.json` forbids. A third gave an integer to `stderr_contains`, which QA9 rejects. A collector would exit 2 before collection, so the expected record could never exist. Case mode validated `case.json` and `input.json` but not the subject file.

## Guidance

Check each part of a case against its own authority, not only against the judge:

- **The subject file against the schema.** Case mode now validates a judge-checked case's subject file against `docs/specs/conformance-collection-1.0/schema/subject-file.schema.json` (PR #12). QA9's type rules (a whole number for `exit_code`, `stdout_bytes_at_most` and `row_count`; a string for the four string predicates; `null` for `stdout_empty`; `path` only for `json_path_equals` and `row_count`) are not all in the schema, so check them too.
- **Every stated outcome against the recording.** Re-derive each held or not-held outcome, its `failure_kind`, and each signal end from the form's recording (`behaviour/<form>.json`, first confined run) and the case's host, with a checker that reads only the case and the recording, never the script that wrote the case. The checker that caught the errors above evaluates exit-code acceptance (QO5), each QA9 predicate on the kept bytes, the byte bound, the store comparison after QP7's and QP8's exclusions, leaks, and QO3 to QO5 for signal ends with QT4's `kill_attribution`. It is now `scripts/check-case-outcomes.py`, which `check.sh` runs on the public cases; this note records what it must cover.
- **Fields the judge does not score.** Anything QE19 compares and the judge ignores (`failure_kind`, `target_size`, `precondition_observed`, tiers, targets) needs that independent check, because a judge round trip cannot fail on it.

A green `cases` step means the expected outputs are transcribed correctly, and no more.

## The same gap in a private half (collection 1.2)

The private half of collection 1.2 (42 cases and 59 seeded mistakes, kept outside the repository) passed its re-check before the seal: all 39 judge-checked cases agreed with the judge. That re-check fed each case's expected record to the judge and never ran the engine on a case, so it could not see a record the engine would not produce. When the merged engine was scored against the private half (phase 5, U23), its cases were run through the engine's live and replay corpus harness for the first time, and seven groups of cases carried wrong expected records: a subject file naming its binary outside its own directory, which QS8 rejects; a sample size QL52 sets differently; a leak form printing a second line on standard output; a replay twin missing QT6's exemption for a masked part; behaviour counts QL50 sets differently; exchange classes out of QL5's order; and a stale recording digest. The engine followed the sealed text in every one. The private half was corrected after the seal (`docs/specs/conformance-collection-1.2-errata.md`).

The first scoring pass also made report and exit-code comparisons non-fatal so it could run at all, and that hid three of the seven groups. Only a run with every comparison fatal showed them.

So a private or separately generated case set gets the same checks as the public corpus before it is trusted or sealed:

- run every case through the engine's own case harness (for live and replay cases, `TestLiveReplayCorpus` in `internal/corpusrunner`), with every comparison fatal;
- treat any harness change needed to make a case run, such as rewriting a path or relaxing a digest, as a finding about the case until the text shows otherwise;
- keep the private half's own runner able to do this, so a later round re-runs it.

## The same gap in a generated kit (steering 1.0)

The steering kit (`docs/specs/steering-collection-1.0/`) writes its cases' expected results with its own oracle, `oracle.py`, through `runner.py --write-expect`; the runner then checks each case's output against that expect and against the case's `claims`, which are written from the kit's text. During the G1 fixes of phase 6 two gaps of this kind showed up:

- **A defaulted input.** The oracle built the judge's input without the run's claimed tier, and the runner filled in `scripted`. The judge sets aside trials of other tiers, so 30 live cases had expects judged as if every live trial belonged to another tier. Their claims did not state the tier's effect, every expect agreed with the oracle that wrote it, and the draft runner passed. The oracle now claims the run's tier (`test_run_claims_agent_tier` in `scripts/test_steering_oracle.py`).
- **A cross-check that measured nothing.** What exposed the tier error was R10's green-twin check: a not-measured case names a repaired twin that must grade green, and the live twins could not. But that check had itself passed 31 twins whose seed filled the pool, so their final run launched no trial and "green" meant nothing was measured; 36 more twins were byte-identical copies forced by a rule that twins point at each other. The check now requires the twin's final run to launch a trial that is counted and held, and several cases may share one twin (`test_twin_requires_own_counted_held_trial` in `scripts/test_steering_kit.py`). The measurement-lens review of the G1 delta found the gap; rebuilding the twins exposed one more green case used as a twin whose pool was pre-filled in the same way.

The rule these lead to is in `CODING_STANDARDS.md` under Tests: a script that writes expects builds every input from the case's own statement, and a check that grades a case green shows that the run measured something.

## When this applies

Any time cases are written by a script or by hand: adding public cases, building or re-checking a private half, writing catalogue entries, or reviewing a phase 3 build's disagreement with a case. A disagreement makes the case a hypothesis until the record is re-derived from the text and the recording.
