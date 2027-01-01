# Seeded-mistake runner: design and reviews

Unit U17 of `docs/plans/2026-12-28-1441-refactor-simplify-grading-and-specs-plan.md` (WR27, WR29, KTD12).

**Design round:** Round 1 (design)

## Design note

A seeded mistake is a fault put into `pql` on purpose. The runner answers one question for each: does the named test notice it? A version is not approved while any answer is missing.

### One file for each mistake

`docs/specs/<specification>/mistakes/<id>.json` holds:

- `id`, `rules` and `fault`, a sentence in plain words;
- `status`: `runnable` or `pending`. A pending one has only the members above;
- `edits`: each has `file`, `find` and `replace`;
- `test`: the package, the full test name with any subtest, and the build tag;
- `expect`: text that the failed assertion prints.

The owner's waivers are in one separate file, `docs/specs/waived-mistakes.json`, by id and with a reason. A mistake cannot waive itself.

### What each result means

| Result | Exactly when | It does not show |
|---|---|---|
| Caught | Every step below held | That other faults are noticed, or that another test would notice this one |
| Not caught | Steps 1 to 4 held and the named test passed | That no other test notices it |
| Not evaluated | Any other outcome, with the step and the reason | Anything about the test |
| Pending | The file has no edits yet | Anything |
| Waived | The owner's file names it. It is not run | Anything |

1. The mistake file is valid. Each edited file is one that `go list -deps` names as a source or embedded file of `cmd/pql` or `cmd/pql-relay`. That leaves out tests, cases, expected results and recordings.
2. The test belongs to a required CI job. In the unchanged clone it runs, passes, is not skipped, and does not print the expected text.
3. Each `find` matches exactly once in its file and the result differs. The edits are committed in the clone, because some tests build `pql` from a commit.
4. Both commands and the test's package build.
5. The named test itself reports a failure, read from `go test -json` by its exact name. The expected text is in the output of that test or of its subtests. The run did not time out, panic, or stop in a build.

A failure without the expected text is "not evaluated", not "caught": the test may have failed because something nested did not build.

### Results of a run

- Counts of all five results add up to the files on disk. The report gives the commit.
- Exit 0: every mistake is caught or waived. Exit 1: at least one is not caught. Exit 2: none is uncaught, but at least one is pending or not evaluated, or the run was refused.
- An empty set, a missing folder and a tree with uncommitted changes are refused.
- `--only` runs some of them for an author. It always exits 3 on success and says that the run is partial, so it can never stand for a full one.

### Isolation

A mistake is someone else's code. The runner starts only with `--throwaway-environment`, by which the user says so, and it cannot check that claim. Each mistake gets its own clone, `HOME` and temporary folder, an environment built from a short list, and no network access for Go's module downloads. Mistakes run side by side up to a stated limit. The build cache is shared: Go keys it by content, and `-count=1` stops a stored test result from being used.

### The quick check

`scripts/check-mistakes.py` runs on every pull request. It checks each file's form, that each edit matches once in an allowed file, that the top-level test exists in a package a required job runs, and that each id named in a `CHANGES.md` exists. It runs no test, so it says "applies", never "caught". It does not check subtest names.

### Known ways to be wrong

| Route | Kind | Guard |
|---|---|---|
| A nested build fails and the test fails for that | False caught | The expected text |
| The expected text is general, such as `FAIL` or the test's name | False caught | Refused when it is under 12 characters, is in the test's name, or is printed by the unchanged run. A reviewer judges the rest |
| Another assertion prints the same text | False caught | None in the runner. The report shows the line that matched |
| The edit breaks far more than the stated fault | Weak caught | None in the runner. A reviewer reads the edit |
| The test was already failing or flaky | False caught | The unchanged run must pass. A flaky test can still slip through once |
| Load makes a test time out | False caught or not caught | A time limit is "not evaluated" |
| The edit changes a comment only | None | The test passes, so it is "not caught" |
| The required jobs change and a named test no longer runs | False caught | The table of jobs is compared with `gate.sh` and `ci.yml` by a test |

### Positive controls

Tests of the runner use a small made-up Go module. One mistake is caught. Others show each remaining result: no match, two matches, a broken build, a broken nested build, a skipped test, a time limit, an edit to a test, a test no required job runs, a comment-only edit, a pending file and an empty set.

### First measurement

Ten mistakes from the change lists are made runnable first, across all three specifications, and the rest are written as pending. The report gives the time for the ten, the projected time for all, and how many of the ten edits stopped matching in the last 30 commits on `main`. The owner then decides whether to go on.
