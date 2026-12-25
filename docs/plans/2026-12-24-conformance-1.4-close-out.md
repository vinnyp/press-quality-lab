# Conformance collection 1.4: close-out

Written 2026-12-25. Collection 1.4 and steering 1.1 were merged and sealed in pull request #93 as commit `46b27174`. This note records the grades made after that with a build of that commit, and says how each success criterion of `docs/plans/2026-12-23-1300-feat-conformance-collection-1-4-plan.md` came out.

The subjects are real command-line tools and are not named. Tools 1 to 3 come from one generator, have an MCP server and call a real API. Tools 4 and 5 are local tools from other authors. The numbers match the order the change list uses.

## The result

- The new checks found no new defect in the five tools.
- They found one wrong declaration in a subject file of ours: two read-only MCP tools declared as writers.
- No verdict was found that differs from the sealed text. Five gaps in the text itself are in `docs/specs/conformance-collection-1.4-findings.md`.
- The live row count was tried only in replay, because no subject file declared a live location when the live grades ran. The plan-only reports had shown this before the runs, and it was missed.

## The private cases

The engine agreed with all 126 private cases and caught all 88 seeded mistakes. The private digest was the same before and after. A changed expected value was reported as a disagreement, so the scoring can fail.

## The offline grades

Each file was graded twice in each scope. The two runs were identical, and so was the trial made before the seal.

| Tool | `safe` commands probed, of all declared | Opt-outs | Green | Red | Not measured |
|---|---|---|---|---|---|
| 1 | 50 of 56 | 0 | 222 | 2 | 10 |
| 2 | 148 of 208 | 0 | 741 | 0 | 2 |
| 3 | 65 of 88 | 0 | 274 | 0 | 10 |
| 4 | 11 of 12 | 0 | 5 | 2 | 43 |
| 5 | 5 of 7 | 0 | 17 | 0 | 10 |

These are the grades with scope `conformance`. The commands left out are declared `destructive`. With `destructive` in scope, 46 declared delete refusals were checked: 45 hold and 1 is not measured (FR-3).

- **Unknown flag:** measured on 266 of the 279 `safe` commands. Every one of them holds.
- **Reds:** the two of tool 1 are defects known before this work, a wrong exit code and a misnamed field. The two of tool 4 come from our file, which declares exit code 0 where the tool exits 2.
- **Not measured,** by cause:

| Cause | 1 | 2 | 3 | 4 | 5 |
|---|---|---|---|---|---|
| The confinement ended the program (`confined_kill`) | 0 | 0 | 0 | 37 | 5 |
| The offline run returned no rows | 2 | 1 | 9 | 0 | 0 |
| The ordinary run failed, so the bad-input checks could not run | 6 | 0 | 0 | 3 | 0 |
| No store declared | 0 | 0 | 0 | 1 | 3 |
| No byte bound declared | 1 | 1 | 1 | 1 | 1 |
| No secret declared | 1 | 0 | 0 | 1 | 1 |

The kills of tool 4 are FR-5; tool 5 starts a child process. Most commands with no rows read a store the seed leaves empty. The failed runs of tool 1 are one command that reads standard input (FR-4) and one that always calls its API.

- **Checked by hand:** 151 verdicts on the five tools, 89 of them passes, and 52 on two synthetic programs. All agree with the engine. The check was not blind: 7 disagreed at first, and each time the script of the person checking had misread the rule.

## The live grades

The owner approved one live run for each of tools 1 to 3, with these planned maximums. None went over its plan, and no run held a remote write.

| Tool | Planned calls | Calls made | Cost | Green | Red | Not measured |
|---|---|---|---|---|---|---|
| 1 | 232 | 59 | 59 of a daily quota | 186 | 1 | 4 |
| 2 | 277 | 79 | $0 | 381 | 0 | 99 |
| 3 | 363 | 176 | $0 | 209 | 22 | 20 |

Green counts every check that holds. For tools 2 and 3 it includes the hint check, which holds and never earns credit.

- **Tool 1's red** is the hint check (QL66). Two tools say they only read, and our file declared them writers, the only way before 1.4 to keep them from running. By their source, neither changes account data: one only reads, and the other sends a search that the API can charge for. In a replay of a copy that declares them readers with `must_not_run`, the hint check holds, both are listed as excluded, and no gap is left.
- **Tool 3's reds** have the same families and commands as its last live grade under 1.2:
  - 17 are defects known then;
  - 2 are a printed duration that our file does not declare volatile, also known then;
  - 3 are gaps in our file, not named before: a printed temporary path, and one command that exits with a declared success code because a fresh home has no store.
- **Not measured:**
  - tool 1: 3 checks of commands with no live entry, and the byte bound;
  - tool 2: 98 checks of 49 commands that need values the file leaves open, and the byte bound;
  - tool 3: 7 where the MCP server ended, 8 where the response had another status than the check needs, 2 where a fault was never served, and one each for a bypassed relay, runs that cannot be compared, and the byte bound.
- **Replays:** those of tools 2 and 3 match the live grades on every check. Tool 1's differs on 6 checks, all not measured in replay, from the masked number that FR-1 describes.

## The live row count, in replay

Copies of the three files were given live row locations and replayed against the same recordings.

| Tool | Locations | Checks not measured, no rows | Rows unreadable | Still unproven, before and after |
|---|---|---|---|---|
| 1 | 23 | 3 | 6 | 55, 31 |
| 2 | 29 | 27 | 0 | 146, 114 |
| 3 | 32 | 10 | 0 | 105, 56 |

- 40 checks had passed on empty output and are now not measured, which is what the rule is for. Most are commands that read a local store the grade does not fill.
- A count made outside the engine agreed on 44 of 45 locations. For the few whose recorded response a mask broke, agreeing means that both found the rows unreadable. The one that differed is a tool whose call failed for an earlier reason, so its rows decided nothing.
- Four checks of tool 1 turned red in this replay. They are not defects of the tool (FR-1).

## The success criteria

| Criterion | Result |
|---|---|
| Each new check has run on a real CLI, or this note says which did not | **Met.** The bad-input probes, the refusal check, the offline row count and the hint check ran. The live row count and `must_not_run` ran in replay only. Not seen on a real CLI: a tool declared `destructive`, the gap check (QL68), and `rows_cut`. |
| No red in the final re-grades, and no sampled hold, is the engine's or the specification's mistake | **Met** for the offline and live grades. The replay of tool 1's edited copy is the exception: four of its reds are a gap in the specification (FR-1). |
| This note gives the counts, the causes and the defects | **Met.** No new defect was confirmed. |
| A CLI refused a live baseline only because of a must-not-run-live reader can have one | **Not shown on a real CLI.** The replay shows the exclusion works and leaves no gap. A live baseline needs another live run, and tool 1's file also has other checks that are not measured. |

## What these numbers do not show

- The crash signatures were fitted to sample crashes and to hand trials of these same five tools. That no tool here crashed says nothing about crashes the signatures have not seen.
- The refusal check holds on tools of one generator, and 39 of the 45 holds share one tool's confirmation code. Those 39 also rest on the confinement ending the confirmed call, so their remote effect was not seen.
- A hold on the long-argument check says little, because most parsers turn the argument away before using it.

## Left open

- The subject files need the corrections named above before their next grade: `must_not_run` for two tools, live row locations, a volatile duration, and byte bounds.
- Steering 1.1 has no price for Opus 5.6 or Sonnet 5.6, and refuses a run that names either. Adding them needs a new steering version.
- The five findings wait for a later collection version.
