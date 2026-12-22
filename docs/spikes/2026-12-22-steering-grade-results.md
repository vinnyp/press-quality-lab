# First real steering grade: results, 2026-12-22

Phase 8 of `docs/plans/2026-11-21-engine-plan.md` graded the owner's chosen real CLI in both scopes, following `docs/plans/2026-12-21-1429-feat-first-real-steering-grade-plan.md`. Conformance was graded offline in the default scope, with no model call; steering ran live trials of Claude Code against a model. Every paid run fit the owner's approval of 2026-12-21: at most $50 in all, under the plan's gates. This record gives whole-run figures only (NR18, DR11). It names no tool, prompt, call argument, result, digest or local path, and it says nothing about any single prompt. The per-prompt verdicts, the hand-read results, the stops and the findings about the CLI are in a private close record outside this repository.

## What the steering verdict measures

The steering verdict measures the agent's first tool choice for each prompt. A trial is held when its first call is to a tool the prompt's acceptable set names. A trial also reads not held when any call on any turn is to a tool in the prompt's forbidden set, or when it ends at one of LS16's limits: turns, time or dollars. Each prompt's verdict comes from the count of held trials in its pool (judge rulebook §9). At 40 counted trials, green needs at least 37 held and red is 27 or fewer. Between them the verdict is P5, undecided.

## Results

| Scope | Exit code | Verdicts |
|---|---|---|
| Conformance, offline, default scope | 3 (`PROVISIONAL`) | the same dimension states as phase 4's grade of the same build |
| Steering, live | 1 (`FAILED`) | 5 prompts: 4 green (P3), 1 red (P4), 0 undecided (P5), 0 in any other class |

- **Conformance.** The build was graded with phase 4's subject file at a fresh path. All 82 checks paired with phase 4's grade by check id, with no result changed and no check present in only one grade. A second offline grade used the steering subject file. That file carries none of phase 4's known-defect markers and no planted secret, so it exited 1. The private close record explains each difference.
- **Steering.** No prompt's text or sets changed under NR4, no pool was restarted, and no prompt was re-measured after an engine defect.
- **Trials:** 200 run and 200 counted, 0 errored, 0 launch failures, 0 replacements, 0 recovered. Each prompt was declared at 40.
- **Cost:** $31.573137 reported and $31.573137 charged, equal to the sum of the runs' `spent`. The two setup runs spent $0.

## How the runs were made

- **Build:** released `pql` and `pql-relay`, built with cgo off and no build tags from commit `4599aee8` on `main`, whose CI was green. That commit recorded every counted trial; no engine-fix build was needed.
- **Claude Code:** one checked copy of version 2.1.354 served every run. No trial ran another version.
- **Machine:** macOS 27.2, build 26B123.
- **Model and credential:** `claude-sonnet-5-5` on the owner's Claude subscription login.
- **Sequence:** a plan at cap `0`; the first setup run, which stored the tool list and stopped `condition_changed`; a second setup run, which stopped at its cap of `0` with the list unchanged and ran no trial. Run 1 then graded the first prompt under a cap of 14 (NR9). After its checkpoint (NR10), the other four prompts were added unchanged and run 2 graded them under a cap of 46.29 (NR11). Before each run the sets file reproduced every condition digest the plan stated, and the machine's digests matched the run ledger.
- **Command,** with the subject file as a placeholder: `pql grade <subject-file> --mode live --scope steering --steering-cap <cap> --approve <approval> --json`

## Checks after each run

| | Run 1 | Run 2 |
|---|---|---|
| Window (UTC) | 17:52:49Z to 17:58:43Z | 18:04:13Z to 18:37:22Z |
| Stop | `completed` | `completed` |
| Trials | 40 | 160 |
| Comparison exit | `0`, clean | `4`: no difference, 36 items for the owner |
| Build check | clean | clean |
| Charged total against `spent` | equal | equal |
| Credential scans | no hit | no hit |
| Public summary SHA-256 | `8e5808b6…a121` | `2b0ba31d…8d44` |

The comparison is `scripts/compare-steering-grade.py` at `4599aee8`, and each run's figures here come from its `--public-summary` output. Run 2's 36 owner items are 18 trials that ended at the dollar limit, each listed twice: once by its end kind and once because Claude Code reported a cost above its own $0.50 limit, between $0.50 and $0.72. That is a stop for the owner (NR21). On 2026-12-22 the owner ruled that no harness evidence was missed (R30): no upstream exchange failed, every forwarded call was answered, and no limit trial made a forbidden call. Each of the 18 reads not held, as LS28 requires.

## Hand read

A reader that built neither the driver nor the prompts read a sample of 15 trials. The sample was picked by a rule recorded before run 1's first trial, three per prompt, and includes one trial that ended at the dollar limit. The reader was a headless Claude Code session confined to the extracted trials. For each trial it reported the first call, the outcome and any harness evidence. It agreed with the record on all 15 trials. The owner read one trial per prompt, drawn by the same rule, each set out as its transcript, its journal and its recorded outcome side by side, and each agreed with the record.

## Measured limits

| Measure | LS16 limit | Largest seen |
|---|---|---|
| Turns per trial | 12 | 10, over 200 trials |
| Wall time per trial | 1200 s | 30 s |
| Cost per trial | 0.50 | 0.7194; 18 trials over, all ended by Claude Code at its limit |
| Forwarded calls per tool | 8 | 7 |
| Forwarded calls in all | 24 | 8 |
| Call latency, upper bound | 30 s | 1.03 s, over 423 calls |
| Result size | 65,536 characters, 1,048,576 bytes | 58,202 characters, 64,855 bytes |

Of 431 calls, 423 were forwarded and 8 were refused at the gateway because the run did not forward that tool. No call was rejected, unpaired or unjournaled, and no API retry, gateway failure, launch isolation failure or unknown event shape appeared.
