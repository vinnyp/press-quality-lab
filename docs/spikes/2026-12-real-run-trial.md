# Trial of real offline runs in CI

Unit U3 of `docs/plans/2026-12-28-1441-refactor-simplify-grading-and-specs-plan.md` asks whether the scripted offline cases can run for real in CI, without the macOS confinement, quickly and with the same result every time. This file holds the rule and, when the trial ends, its result.

**Status:** counting has started. No result yet.

## What was fixed before the first counted run

- **The rule** is U3's: 30 runs in a row in which the `real-runs` job finds no unexplained difference and takes 18 minutes or less. One unexplained failure ends the attempt. There are at most three attempts.
- **The time comparison.** The median whole run must be within 25 minutes, and no more than 2 minutes over the median before the trial. The plan quotes 17.8 minutes, the median of 54 passing runs. CI had become slower by the time the trial was ready, without this job: the 13 passing runs from the merge of collection 1.5 to the end of 2026-12-28 had a median of 22.6 minutes. On 2026-12-28 the owner chose 22.6 as the baseline, so the median may be at most 24.6 minutes.
- **Whole runs and job runs.** This was changed after counting began: every run was to be a whole one. On 2026-12-28, when the first counted run had finished clean and the second was in progress, the owner chose to make the first 10 of the 30 as whole CI runs and the other 20 as re-runs of the `real-runs` job alone. Each job has its own machine, so a re-run of the job tests its steadiness as well as a whole run does. The median whole run is taken from the 10.
- **A whole run's time** is from the start of its first job to the end of its last.
- **The expected differences** are the 32 in `testdata/real-runs/expected-differences.json`. Each names its cause and the value expected on Linux. None was added or changed after the first run on Linux.

## Runs made before counting

One. It is not counted.

| Run | Commit | Result | `real-runs` job | Whole run |
|---|---|---|---|---|
| [52413670443](https://github.com/vinnyp/press-quality-lab/actions/runs/52413670443) | `bd41c149` | all jobs passed; 316 cases, 9,270 calls, 32 expected differences, none unexplained | 5.0 min | 23.6 min |
