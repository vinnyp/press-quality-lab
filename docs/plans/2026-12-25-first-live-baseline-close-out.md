# First live baseline: close-out

Written 2026-12-25. This note records the work planned in `docs/plans/2026-12-25-1354-feat-first-live-baseline-plan.md`. The engine was a build of commit `46b27174`, and no engine code changed.

The subjects are real command-line tools and are not named. Tools 1 to 3 are those of `docs/plans/2026-12-24-conformance-1.4-close-out.md`.

## The result

- Tool 1 has an accepted live baseline of 187 checks.
- A second live grade, made minutes later on the same day, was compared with it. All 187 entries are the same, so the comparison reads "not regressed".
- A build of tool 1 with one deliberate defect was caught in replay by the check named beforehand.
- The two live runs made 118 calls. The spare run was not used.

## The live runs

The owner approved each run separately. Both had the scope `conformance`.

| Run | Planned calls | Calls made | Overrun | Planned remote writes | Holds, crediting | Holds, not crediting | Red | Not measured | Result |
|---|---|---|---|---|---|---|---|---|---|
| Anchor | 232 | 59 | none | 0 | 177 | 10 | 0 | 1 | Anchored |
| Compared grade | 232 | 59 | none | 0 | 177 | 10 | 0 | 1 | Not regressed |

- **The check not measured** is the byte bound, because the file declares none. The judge excludes that dimension, so the anchor was not refused. The check is not a baseline entry.
- **Same inputs:** the digests in the two plans are equal, and so are those of the five pinned programs.
- **Comparison:** 187 same, 0 regressed, 0 missing, 0 not compared. The one check outside the baseline is the byte bound above.
- **Recordings:** both were replayed. The two replays agree on every check, with none red. Each leaves 10 checks not measured that held live, all of commands and tools whose recorded body a mask broke (FR-1 of `docs/specs/conformance-collection-1.4-findings.md`).

## What the file declares about rows

These are the 52 commands and 38 tools with a live entry in tool 1's file.

| State | Commands | Tools |
|---|---|---|
| A row location | 15 | 19 |
| A row location, and a reason why it may be empty | 3 | 0 |
| Declared as not returning rows | 15 | 9 |
| Undeclared | 15 | 3 |
| Must not run | 4 | 7 |

- Of the 18 undeclared, 17 change local or remote state and are not run live, so the row rule reads nothing of theirs. The other is a reader that no single location fits (FR-7).
- Every location without a reason returned rows in each run of its command or tool. All three with a reason were empty in at least one run.

## The broken build

- **The break:** one command drops the first row of its answer and still exits with success.
- **The outcome:** caught. In a replay of the anchor's recording, an unmodified rebuild holds the named check, with 176 rows expected and found. The broken build fails it, with 175 found. No other check differs between the two. The check is an entry of the baseline, with the same id.
- **Tries:** one. The break and the check were written down before the anchor. The same break was also tried twice in replays of an older recording before the anchor, and was caught both times. Those trials do not count as the outcome.
- Both builds also show four reds that the graded binary does not. A masked value causes them (FR-1), and they are the same in both.
- This covers one break and one check, in replay. The same red on a held entry in a live grade would be a regression under the judge's rules E3 and R1. That comparison was not run.

## Tools 2 and 3

Their files were corrected and graded offline and in replay of their earlier recordings. No live run was made. These are the replay counts.

| Tool | Red before | Red after | Not measured after |
|---|---|---|---|
| 2 | 0 | 0 | 124 |
| 3 | 22 | 19 | 30 |

- **Corrected:** one reason to be empty in tool 2. In tool 3, printed durations and printed temporary paths are now declared as varying. Three reds went away, and each of those checks still turned red when one undeclared field was made to change.
- **Still red in tool 3:** 17 known defects, and 2 checks of a command that exits with a declared success code on an empty store. Correcting those 2 needs a live run.
- **Not measured in tool 2:** 98 checks belong to 49 commands that need values the file does not have.
- **Byte bounds:** no command of either tool has a setting that bounds its output, so neither file can declare one. The MCP server of tool 2 has such a setting, and its file declares it. That of tool 3 is fixed in code.

## Defects and gaps

- **In tool 1, not covered by the baseline:** three commands and their three tools have no option for a parameter the API requires, so a live call can only fail or never end. The file excludes them with that reason.
- **In tool 1, known before:** two reds in the offline grade, a wrong exit code and a misnamed field. The live grades do not make those two checks.
- **In tool 1, covered by a reason:** two commands ignore their filters when they read the local store, and return nothing.
- **In the rules:** FR-6 and FR-7 are new, and FR-1 has a second case.

## The success criteria

| Criterion | Result |
|---|---|
| A live baseline of a real tool exists, and a later live grade was compared with it | **Met.** Not regressed. |
| A broken build was caught in replay | **Met,** for one break. |
| Every baseline entry that depends on rows was earned on output that held rows, where no reason to be empty is stated | **Met** for the 34 locations without a reason. |
| A tool with a reader that must not run live can have a baseline | **Met.** The file excludes 11 commands and tools, and no gap was left. This was open in the 1.4 close-out. |
| No live run changed remote data or went over its plan | **Met,** as far as the evidence goes: no remote write was planned, and no overrun was reported. |

## What a comparison cannot show

- **Stability over time.** The two runs were minutes apart. They show that the baseline can be used, not that live data will leave it alone for weeks.
- **A tool that starts returning nothing,** unless it has a row location and no reason to be empty. Then the check reads as not measured. With a reason, declared as not returning rows, or undeclared, it can still hold.
- **Fewer rows than before.** The row rule sees only none or some. A check that compares the count, like the one that caught the broken build, does see it.
- **Wrong values,** except where a check reads them.

## How long it lasts

The first value in the file to expire is a record id, about 2027-02-01. That day is inferred from the record's own dates. Replacing the id gives its checks new ids and needs a new anchor.
