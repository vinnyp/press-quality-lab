# Seeded-mistake runner: design and reviews

Unit U17 of `docs/plans/2026-12-28-1441-refactor-simplify-grading-and-specs-plan.md` (WR27, WR29, KTD12).

**Design round:** Round 1 (design)

## Design note (revision 3)

A seeded mistake is a fault put into `pql` on purpose. The runner answers one question for each: does the named test notice it? A version is not approved while any answer is missing.

### One file for each mistake

`docs/specs/<specification>/mistakes/<id>.json` holds:

- `id`, the same as the file's name and unique across the three folders; `rules`, each of which exists; and `fault`, a sentence in plain words;
- `status`: `runnable` or `pending`. A pending file has only the members above;
- `edits`: at least one, each with `file`, `find` (not empty) and `replace`. Together they must change the tree;
- `test`: `job`, `package` and the full test name, subtest included;
- `expect`: text that the failed assertion prints;
- `wrong`: the wrong value, which must be part of `expect`. Where the assertion prints none, a reason stands in its place, and the report lists that mistake for a reviewer.

`job` names a row of one table in the runner. A row is one `go test` command of a required job in `gate.sh`, `check.sh` or `ci.yml`: its tag, packages, `-run` pattern, environment, and whether it needs `uv`. The environment comes from the table, never from a mistake. The table leaves out the variables that select a part, and points output paths at the mistake's own temporary folder. A test checks that each row's command line is still in those files. The `race` jobs are advisory and are not rows.

The owner's waivers are in `docs/specs/waived-mistakes.json`, by id and with a reason. A waived file must exist and be valid. A waiver for a missing file is refused.

### What each result means

| Result | Exactly when | It does not show |
|---|---|---|
| Caught | Every step below held | That other faults are noticed, or that another test would notice this one |
| Not caught | Steps 1 to 5 held and the named test passed | That no other test notices it |
| Not evaluated | Any other outcome, with the step and the reason | Anything about the test |
| Pending | The file has no edits yet | Anything |
| Waived | The owner's file names it, pending or not. It is not run | Anything |

1. **Allowed file.** Each edited file is in the source or embedded files that `go list -deps` gives for `cmd/pql` and `cmd/pql-relay` with no tag, and also in the list for the test's own tag, on this system. An edit in a file that the test's tag or system leaves out is not evaluated.
2. **Unchanged run.** The named test passes in the unchanged clone, and no subtest of it is skipped. It does not print the expected text. This runs once for each distinct test.
3. **Broken-engine run.** In a second clone, `pql` exits 70 as soon as it starts and the judge function returns no output and 70. The named test must not print the expected text there. This runs once for each distinct test. That clone must build, and the test must start and end by itself: a failed build, a skip, a time-out or a missing test is "not evaluated". If the test passes there, the control had no effect, and the report says so beside the result. If the runner's own breaking edit no longer applies, the whole run is refused.
4. **Edit and build.** Each `find` matches exactly once. The edits are committed, because some tests build `pql` from a commit. Both commands build with no tag and with `scripted`, CGO off, and the test's package compiles with its own tag. An edit that passes this cannot break a nested build of the commands.
5. **Changed run.** It ends by itself within the time limit, and the test process does not panic. A panic is seen as `panic:` in output that is not from a failed assertion.
6. **The named test notices.** `go test -json` reports `fail` for exactly that name. The expected text is in that test's own failed-assertion output, which Go marks `"OutputType":"error"` and `"error-continue"`. A subtest's text does not count for its parent. The package's exit code is never used, since a parent may fail only because one case was selected.

A fault that would panic the test process needs a test that recovers the panic and asserts on it. A fault that shows as exit 70 or as no output needs a test that calls the command in its own process, or one that prints more than the code. A child program that writes `panic:` straight to the test's error stream is not evaluated, which fails safe.

### Results of a run

- The report gives the commit, every mistake by id with its result, the matched line or the step and reason, and the counts. The counts add up to the files on disk.
- It lists each mistake removed since the last approved version, or says that no version is approved yet.
- Exit 0: every mistake is caught or waived. Exit 1: at least one is not caught, whatever else happened. Exit 2: none is uncaught, but one is pending or not evaluated, or the run was refused. The last line states the result and the counts, because `go run` hides the exit code.
- Refused: a missing or empty folder of the three, a stray file or folder in one, a tree with uncommitted changes, and a folder whose mistakes are all waived.
- `--only` runs some of them for an author. It exits 1 or 2 as above, and 3 where a full run would give 0.

### Trust and test hygiene

`--throwaway-environment` is the only security boundary. By it the user says that this is a container, virtual machine or spare account with no credentials. The runner cannot check that, and says so. A mistake runs as the user, can use the network, can read the account's real home and can alter the build cache.

The rest only stops honest mistakes from disturbing one another: a clone for each worker, reset between mistakes; a new `HOME` and temporary folder for each; a short environment with `GOPROXY=off` and a made-up commit identity; and a process group that is killed at the time limit. `GOCACHE`, `GOMODCACHE` and `UV_CACHE_DIR` are found before `HOME` is replaced. Each worker gets a share of the processors, so that budgets inside the tests still hold.

The runner refuses to start as root, with another Go version, or without offline `jsonschema`. The run that counts for approval is on Linux x86-64, like the required jobs. On a Mac some mistakes may be not evaluated.

### The quick check

`pql-mistakes --check` runs on every pull request, from `check.sh`. It uses the same code for the file form, allowed files and matching, and checks that the top-level test exists. It also reads the tables of the three `CHANGES.md` files: each row needs a mistake id, or `none:` and a reason. It starts no test, so it says "applies", never "caught". It lists files for linux/amd64 on every system, so it gives one answer on a Mac and in CI. It accepts uncommitted changes and needs no `--throwaway-environment`, because it runs no mistake. The plan names a Python script for this; one program avoids writing the rules twice.

Some faults in those tables are in the test harness, not in `pql`, such as an altered recording that passes. They take `none:` and name the control that tests them. The runner is not widened to edit tests or Python.

### Known ways to be wrong

| Route | Kind | Guard |
|---|---|---|
| A nested build fails and the test fails for that | False caught | Step 4, then the expected text |
| A dead engine gives the expected text | False caught | Step 3. It sees only what a test prints before it stops, so it says little about the stored judge cases and the live and steering corpora |
| General text, such as "report differs" | False caught | `wrong`, and a reviewer where there is none. "did not reach its end" is refused |
| Another assertion of the same test prints the text | False caught | None. The report shows the line |
| The edit breaks far more than the stated fault | Weak caught | Step 3 in part. A reviewer reads the edit |
| A flaky test | False caught | The unchanged run, once |
| Load makes a program overrun its own budget | False caught | The share of processors. Text about a budget is refused unless the fault is about one |
| A test that reads source text notices the spelling of the edit | Weak caught | The report marks tests in `internal/importguard` and `internal/docrefs` |
| The required jobs change | False caught | The test of the table |

### Changes elsewhere

The steering runner's list of allowed folders gains `mistakes`. The import guard gains an exemption for `cmd/pql-mistakes`, which starts `go`. The check for requirement numbers under `docs/` skips the code in a mistake file. Folders are added only with files in them.

### Positive controls

Tests of the runner use a small made-up Go module. One mistake is caught. Others show every other result: no match; two matches; edits that cancel out; a broken build, in each tag; text that the broken engine also prints; text only in a log line; text from another subtest; a panic in the test, and one in a child program; a skipped test, and a skipped subtest; a misspelt subtest; a time limit; an edit to a test, and to a file the test does not compile; a test outside the table; a comment-only edit; a pending file; an empty folder; a stray file; and a stale waiver.

### First measurement

The ten are fixed in the log before any is run: a stored judge case, a judge unit test, a real offline case, a live or replay case, a steering case, a test that starts `pql`, one Linux-only file, and three rules older than this work. The rest are written as pending. The report gives:

- the time for each kind, and the projected time for all;
- the attempts each needed, and why any could not be made runnable;
- three repeats at the planned number side by side;
- how often an edit of the same length, taken at random from product code 30 commits back, still matches once today.

It says nothing about how many private mistakes can be made runnable. U22's random sample of 30 answers that. The owner set the limits on 2027-01-01, before the measurement. Go on if all three hold:

- a full run is projected to take 4 hours or less on one machine;
- no more than 1 in 5 edits stop matching after 30 commits;
- at least 8 of the ten can be made runnable.

## Round 1 (design): findings

Reviewers: a measurement-methodology reviewer (Claude) and a staff-engineer review (Gemini, through `agy`). Both asked for changes before any code.

| # | Finding | Raised by | Verify | Disposition |
|---|---|---|---|---|
| 1 | Expected text that any broken engine, a wanted-value dump or a cleanup step prints counts as caught (Blocker) | both | Confirmed in `internal/judge/rules11_test.go` and `cmd/pql/parallel_build_test.go`; Go's output marks confirmed by a run | Steps 3, 4 and 6 |
| 2 | No job or environment, so live, replay, steering and schema tests skip (Blocker) | both | Confirmed in `check.sh` and `internal/corpusrunner` | The table of jobs |
| 3 | A new `HOME` hides Go's and uv's caches, and `git commit` has no identity (Blocker) | both | Accepted from the code cited | Caches found first; made-up identity |
| 4 | Empty folders, stray files, skipped subtests and stale waivers can pass (Blocker) | both | Accepted | Refusals; exact events |
| 5 | Removed mistakes are not listed, as WR27 asks (Blocker) | Gemini | Confirmed in the plan | In the report |
| 6 | Existing guards reject the new folders and command (Blocker) | Gemini | To be shown by the build | "Changes elsewhere" |
| 7 | Selecting one real case fails its parent (Blocker) | both | Accepted from the code cited | The exact name decides. No case selector until the measurement shows a need |
| 8 | An edit can be in a file the test never compiles (Major) | both, with opposite fixes | The union of systems and tags would allow such an edit | Step 1 uses the stricter list |
| 9 | Any panic text should be refused | Gemini | Too broad: a test may rightly report that a child crashed | Only a panic of the test process; step 3 covers the rest |
| 10 | Harness faults cannot be expressed; change lists hold no ids (Major) | both | Confirmed | `none:` with a named control; every row checked |
| 11 | The first measurement would be unrepresentative, with no limits set first (Major) | Claude | Accepted | Rewritten |
| 12 | "Isolation" claims too much (Major) | Gemini | Accepted | Renamed and stated |
| 13 | Load from running side by side (Major) | both | Accepted | Processor shares, process groups, repeats |
| 14 | A clone for each mistake, a second program in Python and repeated unchanged runs are too heavy (Major) | both | Accepted | Cut |

## Round 2 (design): confirmation

The methodology reviewer read revision 2 and said to build once three points were in the note. Revision 3 holds them.

| # | Finding | Disposition |
|---|---|---|
| R1 | The broken-engine run passed when it had measured nothing (Major) | Step 3 |
| R2 | That run says little for three kinds of case test (Major) | `wrong`, and the table of known ways |
| R3 | The quick check would fail on every Mac (Major) | It lists files for linux/amd64 |
| R4 to R8 | Refusals of the quick check, job variables, faults that show as exit 70, two wordings | Taken |

The stricter list of allowed files (round 1, finding 8) was confirmed.

## The ten, fixed before any was run

Chosen on 2027-01-01 from the rules and the change lists, without trying one. A mistake that cannot be made runnable stays in the count as a failure. It is not replaced.

| Id | Kind | Rule | Fault |
|---|---|---|---|
| `judge-d7a-uncovered` | Stored judge case | D7a | A dimension whose crediting check was left out is UNCOVERED |
| `judge-e1-left-out` | Judge unit test | E1 | A baseline entry whose check was left out is Not compared, not Missing |
| `judge-c3-empty-held` | Older rule, judge | C3 | A held check with an empty target stays held |
| `offline-qs14-unstated-local` | Real offline case | QS14 | A command with no statement counts as local |
| `offline-qr21-uncommitted` | Test that starts `pql` | QR21 | A build with uncommitted changes reports an approved set |
| `offline-qe26-terminal-linux` | Linux-only file | QE26 | Input that is not a terminal counts as one, so a piped `yes` approves |
| `offline-qp13-bound-held` | Older rule, offline | QP13 | A leak scan that reached its bound counts as complete |
| `live-ql66-hint` | Live or replay case | QL66 | A hint that contradicts the file is not reported |
| `live-ql67-must-not-run` | Older rule, live | QL67 | A tool marked `must_not_run` is run |
| `steering-ls1-version` | Steering case | LS1 | A version 1.5 subject file with `steering` is rejected |

## First measurement: result (2027-01-01)

At 95cbf803. Nine ran together in a throwaway Linux virtual machine (arm64, 10 processors, no network, no files of the host). `live-ql66-hint` ran on macOS (arm64), because the corpus tests run only on darwin/arm64 and linux/amd64. So no machine used here evaluates all ten. A linux/amd64 machine should, and that is not yet tried.

| Limit | Result | Holds |
|---|---|---|
| A full run of 4 hours or less | Nine mistakes: 124, 126 and 130 s with four workers. `live-ql66-hint` alone: 29, 29 and 26 s. 75 public mistakes come to about 20 minutes, and 400 to less than 2 hours | Yes |
| No more than 1 in 5 edits stop matching | 19.7% of 40,000 random edits from 830f1a2f to 95a130e1. 13.7 points are files that were deleted, nearly all with the confinement. Of edits in files that remain, 6.9% | Yes, narrowly |
| At least 8 of the ten made runnable | 10 of 10, each caught, the same in every repeat | Yes |

- **Attempts.** Seven needed two runs and three needed three. The usual cause was a wrong guess at the text the failing test prints.
- **Gaps found.** Three tests gained an assertion, for QR20, QE26 and LS1. No test had held those faults.
- **Weaker than planned.** `steering-ls1-version` is held by a reader test. No stored steering case uses a version 1.5 file. `offline-qr21-uncommitted` tests QR20, not QR21.
- **Projection.** It scales the average of these ten and assumes the rest cost about the same. A set with more corpus cases takes longer.

## Run of all the public mistakes (2027-01-01)

**An earlier result is withdrawn.** At a5ff2d02 all 77 were reported caught. A test review then showed that `judge-x5-plain-only` was caught by any broken judge: its test prints the expected text when its first, valid request goes wrong. A line added to the test's helper in the same change had hidden that from step 3. `offline-qd3-unused-unstated` expected `held`, which `not_held` contains. Twelve mistakes now expect text that names their own wrong result, the broken judge answers `{}` in place of nothing, and the runner refuses a bare word.

At e39c5726: 101 mistakes, all runnable. Every one was caught, on two machines. An earlier run at a1218b93 had caught all 77 that existed then.

| Machine | Ran | Result | Time |
|---|---|---|---|
| A throwaway Linux virtual machine, arm64, four workers, no folder of the host, no network | 101 | 100 caught, 0 not caught, 1 not evaluated | 7 min 25 s, with the build of the runner |
| macOS, arm64 | the 1 left over | caught | 8 s |

- **The one.** `live-ql2-refused-relay` uses a test that runs only on darwin/arm64 and linux/amd64.
- **Not shown.** No single machine has evaluated all 101, so the runner has never exited 0. That needs linux/amd64. Under emulation on an arm Mac, Go itself crashed. The run before the approval of a version has to find such a machine.
- **Reasons instead of values.** Four mistakes give a reason in place of a wrong value, because the test prints none: `offline-qe2-remote-in-id`, `offline-qh25-removed`, `offline-qh3-removed` and `offline-qh8-removed`. The runner marks them for a reviewer.
- **A rename can empty a mistake.** A fix gave one test a further level of subtests. `--check` still passed, and only a run showed that the mistake's test no longer printed its text. `--check` is no evidence that a mistake is caught.
- **Found on the way.** One fault in the engine: a file with a `live` part was held to an older list of names for its offline settings (QS7, QL21). Several rules had no test that noticed their removal; each has one now.

## Build reviews (2027-01-01 and 2027-01-02)

Scope: the runner, the mistakes, the change report, the guide and the change lists. The publishing script has its own record and its own pull request. None of the reviewers wrote the change.

| Review | Result | What became of it |
|---|---|---|
| Code review, Claude | The report read old rows and not the live cases; it ran in no check; an interrupted run could leave programs behind | Fixed in 17f1b84b and 8f6a6cd1. The report runs in `check.sh` |
| Test review, Claude | `judge-x5-plain-only` was caught by any broken judge, and others expected a bare word | Fixed in 8f6a6cd1. The first run of the mistakes is withdrawn, as above |
| Second model, Gemini, at a1218b93 | 2 Blocker, 6 Major, 5 Minor | All 13 confirmed and fixed in 2e372fa8, 1a41357e, c6741e0f and a04aa881. The Blockers were text that came from a `want` line, and a comparison in which `0` equals `false` |
| Audit of the change lists, each row against the old and new text | No false row for the judge or steering. For conformance, rows filed QL6, QL7, QL8 and QO6 as wording, and the only mistake of several other rules tested a part that had not changed | Rows corrected in 59241dba. Ten mistakes added in fc2df808 |
| Test review of the ten mistakes of fc2df808, Claude, at a4c27a91 | 2 Major, 2 Minor, 1 Nit. A wording fault of QE22 printed QL7's text. QO6's test used a program that had ended by itself, so a wrong order of the two checks passed every test of the package | All confirmed and fixed in 58d522c4 |

After 58d522c4 the five mistakes whose test or edit had changed were run again on macOS, and each was caught. The run of all 101 above is of the commit before those fixes. The whole set runs again before a version is approved.
