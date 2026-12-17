# Steering collection specification 1.0: errata and notes

The files in `steering-collection-1.0/` are sealed and are not edited. LS0 (`steering-rules.md`) lets an erratum make only an editorial correction, one that changes no verdict, stop, exit code, stored byte or stated plan; any other change is a new version in a new folder, ratified by the owner. This is the dated note for corrections and notes on version 1.0. The seal note is `steering-collection-1.0-seal.md`.

Nothing here changes a rule of 1.0, a public case, or what the engine records or exits with for any case of the corpus. Where an entry and a binding rule appear to differ, the rule is right.

The specification was sealed on 2026-12-16.

## 2026-12-16

### E-1. The private half's expected records, corrected

The seal note gives the private half's digest at the seal as `24b907f13eb5358b4e6a6f42d88d1c2dc0b38a16e459eee3c1b1cb1c2c4c29bf`, over 198 files. After the corrections below it is `e5591464e4ad2185259a1d89b14ecf7e29a8daa6e22af7c94980dbfd679fb737`, over 194 files, by the same recipe: the SHA-256 of the `shasum -a 256` lines of every file under its `cases/` and `catalogue/`, sorted by path. The private half now holds 47 cases (41 in steering format and 6 conformance 1.3 derivation-only cases) and its catalogue of 73 seeded mistakes.

**How they were found.** The re-check recorded in the seal note runs the kit's runner checks over each private case and validates the conformance 1.3 cases against 1.3's case schema. It never runs the engine on a case, so it cannot see an expected record that the engine, following 1.0's text, does not produce. Scoring the private half against the merged build (plan U22) ran every private case through the engine, and the engine disagreed with two groups of expected records. In the first group the engine follows the text and the expected records do not; in the second, no engine could match the expected outcome:

1. **LS35, 5 conformance 1.3 cases.** Each case requests a live scope that names steering, and its run is refused or ends before the plan is stated. LS35 puts `steering` in the report of every such run, `null` here, and 1.3's QL60 report carries it. The expected reports left the member out. It was added.
2. **1 conformance 1.3 case.** The case expected an outcome that 1.3's case format cannot express, so no engine could match it. It was removed. Its catalogue entry now names no case; a public engine test still catches the mistake it seeds.

No catalogue entry changes which mistake it seeds, and no remaining case changes its purpose.

The owner approved these corrections on 2026-12-16.

### E-2. An earlier pool's `judged` in a run whose judge does not run

LS36's steering lines list "each earlier pool of a prompt in the file that the run does not judge" with ` not judged`. Read alone, the phrase could cover every earlier pool of a run whose judge does not run: the plan-only run, a run refused after the plan is stated and an `interrupt` stop. The binding text fixes the other reading, and the kit's oracle agrees. LS36 labels as not judged "each one LS10 left out", and `json-shapes.md` §23, which binds as part of LS34, makes an earlier pool's `judged` `false` "when LS10 left the pool out". The oracle computes LS10's kept set in every run with a frozen list, these included. An earlier pool that fits under LS10's bound is `judged: true` and gets no ` not judged` line, whether or not the judge runs. A stop with no frozen list arises only in a first run (LS31), which runs no trial and stores no pool (SR30 in `readings.md`, LS40, LS45), so it lists no earlier pool.

Before pull request #75, the engine computed LS10's kept set only just before the judge, so every earlier pool in a run whose judge does not run was listed as not judged. No public case has such a pool; a private plan-only case does. Pull request #75 computes the kept set in every run with a frozen list, as the oracle does.

Earlier the same day the owner had ruled, on a question that quoted only LS36, that a plan-only run judges no earlier pool. Once LS36's other clause, §23 and the oracle were put to the owner, the owner withdrew that ruling on 2026-12-16 and ruled that `judged` follows LS10 in every run, as the oracle computes. The private case's expected result is again the one the oracle gives, and the kit's own checks find no difference between them.

**A store no run makes.** A store that holds pools but no frozen list cannot come from a run (LS31, LS40); engine tests build one by hand. On such a store the oracle builds no prompt checks, so besides the earlier-pool lines it lists every stored pool in §21's form as not judged. LS7 puts one prompt check for each prompt of the file in every live steering run's required set, and the engine follows LS7, listing only pools of prompts no longer in the file. No case reaches this input, so the difference changes no case. It is recorded here and was reported to the owner with the pull request that adds this entry, not settled in the engine.
