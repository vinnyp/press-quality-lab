# Trial of real offline runs in CI

Unit U3 of `docs/plans/2026-12-28-1441-refactor-simplify-grading-and-specs-plan.md` asks whether the scripted offline cases can run for real in CI, without the macOS confinement, quickly and with the same result every time. This file holds the rule and the result.

**Result:** passed at the first attempt, on 2026-12-29. All 30 runs were clean.

| Rule | Limit | Seen |
|---|---|---|
| Clean runs in a row | 30 | 30 |
| Time of the `real-runs` job | 18 minutes or less in each run | 3.5 to 5.5 minutes, median 4.7 |
| Median whole CI run | 24.6 minutes or less | 21.9 minutes over 10 runs, from 16.9 to 25.4 |
| Whole runs over 25 minutes | `real-runs` is not the last job to finish | 1 run (number 6), where `gate-part (test-scripted)` finished last |

No job of any kind failed in the 10 whole runs.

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

## The counted runs

One attempt was made. All 30 runs are attempts of one CI run, on commit `ce1ae25d`. In each, 316 cases and 36 control tests passed, none was skipped, and 9,270 calls (6,237 distinct) gave the 32 expected differences and no other. "Alone" means that only the `real-runs` job was run again.

| Run | `real-runs` job | Whole run | Last job to finish |
|---|---|---|---|
| [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/1) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162150361090)) | 5.5 min | 24.2 min | `gate-part (test-scripted,necessity_test)` |
| [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/2) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162161733527)) | 3.6 min | 21.1 min | `cases-part (corpus-2)` |
| [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/3) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162171629345)) | 5.1 min | 19.4 min | `gate-part (test-scripted,necessity_test)` |
| [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/4) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162180519363)) | 3.5 min | 16.9 min | `gate-part (test-scripted,necessity_test)` |
| [5](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/5) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162188366819)) | 4.8 min | 19.8 min | `gate-part (test-scripted,necessity_test)` |
| [6](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/6) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162197313049)) | 3.8 min | 25.4 min | `gate-part (test-scripted)` |
| [7](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/7) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162208737626)) | 4.8 min | 22.8 min | `gate-part (test-scripted)` |
| [8](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/8) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162218923972)) | 5.3 min | 23.8 min | `gate-part (test-scripted,necessity_test)` |
| [9](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/9) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162229620233)) | 4.8 min | 20.0 min | `gate-part (test-scripted)` |
| [10](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/10) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162238382125)) | 3.6 min | 23.4 min | `gate-part (test-scripted)` |
| [11](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/11) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162248491019)) | 3.9 min | alone |  |
| [12](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/12) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162250243279)) | 5.3 min | alone |  |
| [13](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/13) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162252659454)) | 5.4 min | alone |  |
| [14](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/14) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162255020675)) | 4.2 min | alone |  |
| [15](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/15) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162257052510)) | 5.3 min | alone |  |
| [16](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/16) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162259414952)) | 3.9 min | alone |  |
| [17](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/17) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162261184576)) | 4.2 min | alone |  |
| [18](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/18) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162263204796)) | 3.6 min | alone |  |
| [19](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/19) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162264960514)) | 4.8 min | alone |  |
| [20](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/20) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162267327428)) | 4.6 min | alone |  |
| [21](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/21) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162269453301)) | 4.8 min | alone |  |
| [22](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/22) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162271842777)) | 5.4 min | alone |  |
| [23](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/23) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162274284094)) | 3.7 min | alone |  |
| [24](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/24) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162276017819)) | 3.9 min | alone |  |
| [25](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/25) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162277787776)) | 5.5 min | alone |  |
| [26](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/26) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162280496961)) | 5.4 min | alone |  |
| [27](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/27) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162282909883)) | 4.1 min | alone |  |
| [28](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/28) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162284950809)) | 4.9 min | alone |  |
| [29](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/29) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162287294835)) | 4.7 min | alone |  |
| [30](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/attempts/30) ([job](https://github.com/vinnyp/press-quality-lab/actions/runs/52419155198/job/162289332146)) | 3.7 min | alone |  |

## The 32 expected differences

Every one appeared in every run, with the value the list gives. All come from the confinement being absent.

| Differences | Cause |
|---|---|
| 11 | A delete that the confinement had cut off from the network. It now reaches a closed local port, is refused, and the program exits 4 |
| 17 | Calls of case-095, whose program cannot be started. The recorded exit code, 71, came from the sandbox launcher. Now nothing starts and there is no exit code |
| 4 | Fields of one call in case-051. The confinement killed a computation that ran the program under test. The program now runs, finds no store and exits 5 |

## What this does and does not show

- **Steadiness.** Thirty clean runs still allow a true failure rate of up to about 10% (95% confidence). They rule out a job that fails often, not one that fails now and then.
- **Same commit, same day.** All the runs used one commit and GitHub's `ubuntu-24.04` machines within about six hours. Later changes to those machines are not covered.
- **Time.** The median comes from 10 runs, and whole runs varied by more than 8 minutes. The trial shows that the job fits the limit. It does not show that CI became faster than the 22.6 minutes before it.
- **Evidence, not verdicts.** The trial compares what each call did with its recording. It does not show that a grade reached without the confinement is right.
- **Control calls** that belong to the sandbox are answered from the recording, as in the scripted cases, and are not counted among the 9,270.
- **macOS.** The same cases passed once on a Mac before the trial, with the same 32 differences. They were not repeated there.

## For the units that follow

- Case-084, case-085 and case-086 prove little without the sandbox.
- The verdict of case-097 has to be worked out again.
- WR33 needs its own test that a link is not followed.
- If the harness is killed during case-055, an idle `sleep 600` can outlive it.
