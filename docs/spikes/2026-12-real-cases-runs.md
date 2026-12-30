# Counted runs of the real offline cases

Unit U13 of `docs/plans/2026-12-28-1441-refactor-simplify-grading-and-specs-plan.md` makes the real offline cases part of the required check `cases`. They must first meet the pass rule of unit U3 on the pull request that adds them (#104). `docs/spikes/2026-12-real-run-trial.md` met that rule for the calls the cases make. It compared evidence and measured no grade, so the rule is applied again here to whole grades.

**Result so far:** the second attempt is under way, with 20 of 30 runs done and all of them clean. The first attempt ended at its first run, on a test outside these jobs. This file is completed when the count is.

| Rule | Limit | Seen |
|---|---|---|
| Clean runs in a row | 30 | 20 |
| Time of the longest `real-cases-part` job | 18 minutes or less in each run | 2.1 to 2.4 minutes, median 2.2 |
| Median whole CI run | 24.6 minutes or less | 20.8 minutes over 10 runs, from 18.2 to 29.3 |
| Whole runs over 25 minutes | a `real-cases` job is not the last to finish | 2 runs, number 5 (26.9 min) and number 9 (29.3 min). In both, `cases-part (kits-2)` was the slowest job and `cases` finished last |

## The rule

It is the rule the trial used, with the same two choices by the owner: the median may be at most 24.6 minutes, and 10 of the 30 are whole CI runs while the other 20 run only these jobs again. One unexplained failure ends an attempt, and there are at most three attempts. On 2026-12-29 the owner also allowed the time limit to be raised if this change needed it. It was not raised.

- **What a run evaluates.** Four `real-cases-part` jobs grade all 310 offline cases with the released binary, and with their calls noted. The `real-cases` job then compares the ids they evaluated with the case directories on disk.
- **What clean means.** In a whole run, every job of the workflow succeeds. In a run of these jobs alone, all four parts and the `real-cases` job succeed.
- **A whole run's time** is from the start of its first job to the end of its last.

## Runs made before counting

Two. They are not counted. The real-cases jobs passed in both.

| Run | Commit | Result | Longest part | Whole run |
|---|---|---|---|---|
| [52654282964](https://github.com/vinnyp/press-quality-lab/actions/runs/52654282964) | `3a235f7b` | four `gate-part` jobs and `race (internal)` failed: the first run of this change on Linux | 1.9 min | 27.7 min |
| [52662857611](https://github.com/vinnyp/press-quality-lab/actions/runs/52662857611) | `b13d507a` | all jobs passed | 2.1 min | 19.7 min |

Between the first and the second, two `cases-part` shards were split so that they finish sooner.

## Attempt 1

It ended at its first run.

| Run | Commit | Result | Longest part | Whole run |
|---|---|---|---|---|
| [52667002775](https://github.com/vinnyp/press-quality-lab/actions/runs/52667002775) | `371a364a` | [`gate-part (test)`](https://github.com/vinnyp/press-quality-lab/actions/runs/52667002775/job/162988898421) failed; the real-cases jobs passed | 1.9 min | 25.4 min |

The test that failed was `TestClaudeOffline/TruncatedSecret`, with "scan failed: connection timeout". It gives `pql` more than 1 MB to read and must succeed, but its setup allowed 1 second, and that machine was slower. The fault was in the test's limit, not in `pql`. Commit `551f8d19` gives tests that must succeed a generous limit and keeps short limits for the tests of a timeout. It also widened the limit of one other test that had come close.

The failure was outside the jobs being counted. It still ended the attempt, because a whole run counts only when every job succeeds.

## Attempt 2

All of them so far are attempts of one CI run, on commit `551f8d19`. The last 10 need a new CI run, because GitHub allows about 50 attempts of one run and these have used them. In each run, 310 cases were on disk and 310 were evaluated, once each. No test was skipped and none failed. "Alone" means that only these jobs were run again, one part after another.

| Run | Parts | Longest part | Whole run | Last job to finish | Slowest job |
|---|---|---|---|---|---|
| [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/attempts/1) | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163014815435), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163014815355), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163014815574), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163014815451) | 2.4 min | 20.7 min | `gate` | `gate-part (test-scripted)`, 19.8 min |
| [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/attempts/2) | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163023911950), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163023912030), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163023912111), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163023912046) | 2.3 min | 20.3 min | `cases` | `cases-part (kits-2)`, 20.2 min |
| [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/attempts/3) | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163032883106), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163032882613), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163032882311), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163032882778) | 2.1 min | 18.2 min | `cases` | `cases-part (kits-2)`, 18.1 min |
| [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/attempts/4) | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163040585566), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163040584853), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163040585288), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163040585488) | 2.2 min | 20.4 min | `cases` | `cases-part (kits-2)`, 20.2 min |
| [5](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/attempts/5) | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163049472421), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163049471695), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163049472123), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163049472180) | 2.2 min | 26.9 min | `cases` | `cases-part (kits-2)`, 26.9 min |
| [6](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/attempts/6) | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163061226332), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163061226203), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163061226221), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163061226277) | 2.1 min | 20.9 min | `gate` | `gate-part (test-scripted,necessity_test)`, 20.8 min |
| [7](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/attempts/7) | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163070299777), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163070299694), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163070299661), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163070299865) | 2.3 min | 20.9 min | `gate` | `gate-part (test-scripted,necessity_test)`, 20.8 min |
| [8](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/attempts/8) | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163079851711), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163079851645), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163079851928), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163079851519) | 2.2 min | 21.2 min | `cases` | `cases-part (kits-1)`, 21.1 min |
| [9](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/attempts/9) | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163089421150), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163089421378), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163089421507), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163089421548) | 2.3 min | 29.3 min | `cases` | `cases-part (kits-2)`, 26.9 min |
| [10](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/attempts/10) | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163103013599), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163103013595), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163103013598), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163103013744) | 2.3 min | 18.5 min | `cases` | `gate-part (test-scripted,necessity_test)`, 18.2 min |
| 11 | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163111904788), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163113502517), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163114743450), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163115995751) | 2.3 min | alone |  |  |
| 12 | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163117261580), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163118886194), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163120145723), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163121379046) | 2.3 min | alone |  |  |
| 13 | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163123074363), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163124398944), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163125760491), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163127089478) | 2.2 min | alone |  |  |
| 14 | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163128438102), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163130162838), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163131512040), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163132500563) | 2.2 min | alone |  |  |
| 15 | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163133890345), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163135282570), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163136656355), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163138111790) | 2.2 min | alone |  |  |
| 16 | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163139504461), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163140909678), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163142298042), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163143670049) | 2.2 min | alone |  |  |
| 17 | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163146449161), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163147840498), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163149226492), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163150609759) | 2.1 min | alone |  |  |
| 18 | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163152382514), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163154235995), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163155691999), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163157159697) | 2.2 min | alone |  |  |
| 19 | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163158640706), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163160102301), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163161601128), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163163054297) | 2.3 min | alone |  |  |
| 20 | [1](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163164954450), [2](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163166837097), [3](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163168700086), [4](https://github.com/vinnyp/press-quality-lab/actions/runs/52674923403/job/163170177636) | 2.4 min | alone |  |  |

## What this does and does not show

- **Steadiness.** Thirty clean runs still allow a true failure rate of up to about 10% (95% confidence). They rule out a job that fails often, not one that fails now and then.
- **Same day, same kind of machine.** The runs used GitHub's `ubuntu-24.04` machines within one day. Later changes to those machines are not covered.
- **Time.** The median comes from 10 runs, and those varied by 11 minutes. The slowest runs were slow because of `cases-part (kits-2)`, which this change did not add.
- **Published cases only.** The runs show that the 310 published cases get their expected result every time. They say nothing about inputs that no case covers.
- **Linux only.** The macOS evidence is in the pull request.
