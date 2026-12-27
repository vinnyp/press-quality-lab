# Conformance collection 1.5: close-out

Written 2026-12-27. Collection 1.5 and steering 1.2 were merged and sealed in pull request #96 as commit `231d2ee5`. This note records the grades made after that with a build of that commit, and says how each success criterion of `docs/plans/2026-12-25-2223-feat-conformance-collection-1-5-plan.md` came out.

The subjects are real command-line tools and are not named. Tools 1 to 3 come from one generator, have an MCP server and call a real API. Tool 4 is a local tool from another author. The numbers are those of `docs/plans/2026-12-24-conformance-1.4-close-out.md`.

In the tables, "green" counts every check that holds, with or without credit.

## The result

- All seven findings against 1.4 are fixed on the real tool that showed them, with two limits: FR-2 was seen only on empty answers, and FR-5 leaves 8 checks killed for another reason.
- Tool 1 has an accepted 1.5 baseline of 187 checks. Every check carried over from the 1.4 baseline has the same result.
- The three live grades and the paid steering run each ran once, inside their approved plans.
- The engine shows 17 reds in tool 3. All are faults of the tool that were known before.
- No verdict was found that differs from the sealed text, and no new gap in the text was found. There is therefore no findings note for 1.5.

## Each finding, before and after

| Finding | Under 1.4 | Under 1.5 |
|---|---|---|
| FR-1, a mask breaks a recorded response | In tool 1's recording, 16 JSON responses did not parse. A replay left 10 checks not measured, and an unmodified rebuild showed 4 false reds. | In the new recording, 16 responses hold a mask and all of them parse. A replay equals the live grade on all 188 checks, for the recorded program and for an unmodified rebuild. On the old recording the rebuild shows no red. |
| FR-2, a text hint after the JSON | 12 MCP tools of tool 2 and 13 of tool 3 return a hint after their JSON, so no location could read their rows. | 7 of those tools in each name the text item that holds the data, and the rows are read there. All 14 answers were empty, so counting real rows in a named item is not shown. |
| FR-3, a delete that previews | Tool 2: 1 check not measured. | It holds with credit and is counted as a preview. |
| FR-4, a command that reads standard input | Tool 1: 3 checks not measured. | All 3 hold, 2 with credit. |
| FR-5, a question about the file system | Tool 4: 37 checks killed by the confinement. | 8 killed. Those are two commands that start another program, which is still refused. |
| FR-6, one reason to be empty for every run | Tool 1: 7 checks held without credit. | 5 hold with credit. The other 2 read the local store, where the reason still applies. |
| FR-7, one location for two shapes of answer | Tool 1: 1 command had no location. | It has one location for the API answer, 22 rows, and one for the store answer, 1 record. Each was read in every run. |

The other 5 tools of tool 2 and 6 of tool 3 return a report, several lists or an empty object, so no single location fits them. The reason for each is recorded with the private results.

## The private cases

The engine agreed with all 314 private cases and caught all 246 seeded mistakes, at the merge commit. The private digest was unchanged.

## The offline grades

| Tool | `safe` commands probed | Green | Red | Not measured | Last grade under 1.4: green, red, not measured |
|---|---|---|---|---|---|
| 1 | 50 | 226 | 2 | 6 | 223, 2, 9 |
| 2 | 148 | 741 | 0 | 2 | 741, 0, 2 |
| 3 | 65 | 274 | 0 | 10 | 274, 0, 10 |
| 4 | 11 | 13 | 7 | 30 | 5, 2, 43 |

The last 1.4 grade of tool 1 used the file corrected for its first baseline. The 1.4 close-out, with the file before that, gives 222, 2 and 10.

These have the scope `conformance`. With `destructive` in scope as well, tool 2 has 783 green, 0 red and 2 not measured. Under 1.4 it had 782, 0 and 3.

- **Reds of tool 1:** the wrong exit code and the misnamed field that were known before.
- **Reds of tool 4:** all seven come from our file. It declares exit code 0, and the tool exits with an error when it is called without a command or has nothing to import. Five of the seven could not be seen before, because the confinement ended the program first.
- **Not measured,** by cause:

| Cause | 1 | 2 | 3 | 4 |
|---|---|---|---|---|
| The confinement ended the program | 0 | 0 | 0 | 8 |
| The ordinary run failed, so the bad-input checks could not run | 3 | 0 | 0 | 18 |
| The offline run returned no rows | 1 | 1 | 9 | 0 |
| No store declared | 0 | 0 | 0 | 2 |
| No secret declared | 1 | 0 | 0 | 1 |
| No byte bound declared | 1 | 1 | 1 | 1 |

## The live grades

The owner approved the three live runs in advance. Each ran once. None went over its plan, and none planned a remote write.

| Tool | Planned calls | Calls made | Cost | Green | Red | Not measured |
|---|---|---|---|---|---|---|
| 1, anchor | 232 | 59 | 59 of a daily quota | 187 | 0 | 1 |
| 2 | 277 | 79 | $0 | 349 | 0 | 131 |
| 3 | 352 | 176 | $0 | 195 | 17 | 32 |

- **Tool 1's anchor** was accepted. Of the 187 entries, 179 were carried over from the 1.4 baseline with the same result. The other 8 have new ids because their declarations changed. The list of the 8 retired checks was made before the run, and they are the only old checks that are gone. Checks with credit rose from 177 to 182.
- **Tool 2** has 32 fewer green checks than in its 1.4 live grade. They had passed on empty output, and now that their row locations are declared they are not measured.
- **Tool 3's reds:** 12 live reads that rewrite the local store, 3 MCP calls, and 2 checks of one command. The five other reds of its 1.4 live grade came from our file and are gone.
- **Not measured,** by cause:

| Cause | 1 | 2 | 3 |
|---|---|---|---|
| The command needs a value the file leaves open | 0 | 98 | 0 |
| No rows were returned | 0 | 32 | 17 |
| The MCP server had ended | 0 | 0 | 7 |
| The response had another status than the check needs | 0 | 0 | 7 |
| No byte bound declared | 1 | 1 | 1 |

## The replays of the new recordings

- **Recorded program or unmodified rebuild:** tool 1 was replayed with both, tools 2 and 3 with a rebuild. Every replay equals its live grade on every check.
- **First broken build of tool 1,** which drops the first row of an answer: the check named beforehand is red, and nothing else changes. No mask is involved, and the red is not marked.
- **Second broken build of tool 1,** on a command whose responses hold a mask: the named check is red, nothing else changes, and the red is marked as resting on a masked response.

Tool 1's live grade is the first real evidence for the masking itself. Before the seal it had been tried on a synthetic API and on an edited copy of a recording.

## The paid steering run

The owner approved a setup run and one run of 16 trials with a cap of $6.

- **Setup:** no trial and no model call. It stopped with `condition_changed`.
- **Run:** all 16 trials were scored and held. Every answer came from `claude-sonnet-5-6`, the model asked for. The synthetic API logged 16 requests, one for each trial.
- **Cost:** $0.0695143. The sum worked out by hand from the token counts and the price row is the same.

Claude Opus 5.6's price row was checked against the published prices, and no run has used it.

## The promotion

macOS 27.2 was promoted under 1.5 in pull request #97. The confinement suite ran on the merge commit `231d2ee5`, and all 13 tests passed. A build that holds the entry no longer flags that release. The grades above were made before it and carry the flag, which changes no verdict.

## The success criteria

| Criterion | Result |
|---|---|
| An unmodified rebuild of tool 1, replayed on the present recording, has no red that the live grade did not have | **Met,** on the old recording and the new one. |
| The first broken build is still caught in replay. A second break, on a masked response, is caught on the edited copy and on the new recording | **Met.** On the edited copy, tried before the seal, the check named beforehand was red and marked. |
| The 10 checks lost to masking are measured in a replay of the new recording | **Met.** All 10 hold. |
| Every MCP tool with a trailing hint has a row location, or a recorded reason why not | **Met** for tools 2 and 3. In tool 1, the file passes an argument that leaves the hint out. |
| The preview is listed; the standard-input checks are measured; the FR-6 checks credit again except the store run's; the FR-7 command counts rows in every run | **Met.** |
| Tool 4 has no confined kill left, or the system log names another operation than the file-system question for each | **Met.** 8 are left, on two commands. When both were run by hand under the same profile, the log named the start of a child process for each, and not the file-system question. |
| Tool 1 has an accepted 1.5 baseline before about 2027-02-01 | **Met.** |
| This note gives the real result before and after for each finding | **Met.** |

## Not yet shown on a real tool

These rules have cases and tests, but no real tool has exercised them:

- a masked value that the tool sends back in a later request;
- a row counted in a named text item;
- an offline location declared as a single record;
- a store description that no run uses, and its reason;
- a preview that is not shown, or one whose confirmed call does not delete;
- a preview or a refusal that turns red.

## Left open

- **The baseline of tool 1** must be anchored again before about 2027-02-01, when a record id in its file expires.
- **Tool 4's file** declares the wrong exit code for seven commands.
- **Tool 2's file** leaves open the values that 49 commands need.
- **A flaky test.** `TestInterruptDuringControls` failed once on Linux, because it limited the time of a whole run to 200 ms. Pull request #98 makes it check the order of events instead.
- The findings against 1.2 that the plan left out, and the refusal at start-up in issue #54.
