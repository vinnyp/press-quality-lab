# Contributing a version

This page takes you from an idea for a rule to a set of rules that is ready for the owner to approve. You need Linux or macOS. You do not need a private file, a paid run, a real API, a credential or a Mac.

Set up the tools first, as "Checks" in `AGENTS.md` says.

## The short form

1. Open an issue or a draft pull request that says what the rule should decide, and why.
2. Change the text, the cases, the mistakes and the change list in one pull request.
3. Run the checks.
4. Arrange a review by someone, or a model, that did not write it.
5. The owner merges. When enough rules have gathered, the version is made ready and the owner approves it.

Your pull request does not need to be a whole version. Most are one rule.

## 1. Propose the rule

Say which tool behaviour the rule is about, what a grade says about it now and what it should say. Describe a real tool only by its traits. Never name it, and never attach what it printed.

If the current text can honestly be read two ways, give the input and both readings. The owner decides which one holds.

## 2. Write it

There are three specifications, each in one folder: `docs/specs/judge/`, `docs/specs/conformance/` and `docs/specs/steering/`. Edit the text in place.

A rule change has four parts, in the same pull request:

| Part | Where | What it must do |
|---|---|---|
| The text | The specification's `.md` and `schema/` files | Decide every input the schemas allow. The cases are examples of it |
| Cases | `cases/` in the same folder | Take the expected result from the text, by hand. Never copy it from what the engine printed |
| A seeded mistake | `mistakes/` in the same folder | Break the engine's use of the rule in one way that a test catches |
| A row | `CHANGES.md` in the same folder | Name the rule, what changed, why, the cases and the mistake. Read the file's opening paragraphs too: your change may make one of them untrue |

If a rule can have no case or no mistake, the row says `none:` and the reason.

**The version number.** `docs/specs/approved.json` lists the approved sets. If the number that the specification carries now is in that list, raise it. If it is not, keep it. While the list is empty, no number changes. The folder keeps its name. The number stands in the specification's texts and schemas and in `internal/ruleset/ruleset.go`; the tests of that package and `scripts/check-approved.py` fail while they disagree.

**A case** is a folder. Its `case.json` names the rules it tests and what to expect, and the files beside it are the input. Copy the nearest existing case, give it the next free number and change it. Each specification's `CASES.md` describes its own format. In a judge case, `side` is one of `green`, `red`, `known_defect`, `not_measured`, `rejected`, `anchored` and `refused`, and `expect` always holds `exit_code`. `internal/judge/version_test.go` holds the number of judge cases, so a new one changes it.

To run the judge's cases, from the root of the repository:

```sh
go build -o bin/pql ./cmd/pql
bash -c 'set -e; root=$PWD; work=$(mktemp -d); source scripts/kit-state.sh
  kit_state "$root/docs/specs/judge" "$work"; cd "$COLLECTION_KIT"
  PYTHONDONTWRITEBYTECODE=1 uv run --with=jsonschema==4.23.0 runner.py --judge "$root/bin/pql judge" --cases cases'
```

`./check.sh` runs the cases of all three specifications.

**A mistake** is one JSON file, named by its id:

- `id`: the file's name without `.json`;
- `status`: `runnable`, or `pending` while it is only a description;
- `rules`: only the rules that this fault breaks;
- `fault`: one plain sentence;
- `edits`: a file, the exact text to find, which must occur once, and its replacement;
- `test`: the test that must fail, as `job`, `package` and `name`. `cmd/pql-mistakes/jobs.go` lists the jobs, which are the test runs that CI makes;
- `expect`: text that the failure prints, naming the wrong result. Text that any broken engine would print proves nothing, and neither does text from a `want` line. One bare word is refused, since `held` is also in `not_held`;
- `wrong`: the wrong value itself, which `expect` must contain. If the test prints no value, write `{"reason": "..."}`, and a reviewer looks at it.

`docs/specs/judge/mistakes/judge-v2-surface.json` is a short example. A pending mistake has to be made runnable before the version is approved. `go run ./cmd/pql-mistakes --check` says whether your files are well formed and still apply. To show that yours is caught, commit it and run it alone, in a throwaway environment with no credentials. The runner needs a clean tree and the Go version in `.go-version`, and for a case of the corpus also `uv` with `jsonschema` 4.23.0 already downloaded:

```sh
go build -o bin/pql-mistakes ./cmd/pql-mistakes
./bin/pql-mistakes --throwaway-environment --only <id>
```

A run of chosen mistakes exits 3 when all of them were caught, because it is not the full set. Through `go run` the shell would see 1.

**A new or changed synthetic program** needs a recording. Record it on Linux or macOS:

```sh
uv run --with=jsonschema==4.23.0 python -I -B scripts/record-offline.py --scratch <new-folder> --record --form <form>
```

The recorder never writes over a recording. If you changed a program that has one, `git rm docs/specs/conformance/recordings/<form>.json` first. The recorder refuses output that holds your machine's names or paths. Before your first push, run its check on what you made, and read the files yourself:

```sh
uv run --with=jsonschema==4.23.0 python -I -B scripts/check-recordings.py <the recording>
```

A push is public at once and cannot be taken back. **Nothing recorded from a real tool is ever committed or attached**, even with names removed. A grade of a real tool may teach you something about a rule, but no version needs one.

## 3. Run the checks

Commit first. `check.sh` refuses files under `docs/specs` that git does not hold as they are, `scan.sh` reads what git holds, and the last command reads commits. `scan.sh` needs gitleaks 8.30.1 on the PATH; `check.sh` needs `uv`.

```sh
./gate.sh
CHECK_SKIP_GATE=1 ./check.sh
./scan.sh
python3 -I -B scripts/version-changes.py
```

The last one compares your commit with the last approved set, and with the last commit before this way of working when no set is approved. It lists changed rules, removed cases, changed expectations, changed recordings and removed mistakes. It exits 1 when a changed rule has no complete row, and 2 when it could not compare, for example in a shallow clone.  Put the changed rules and every `ERROR` line in the pull request, and attach the rest if it is long.

Changed expectations deserve the most care. Each one is either the point of your change or a mistake in it. Say which.

CI runs everything again on Linux when the pull request is ready for review. `SCAN_COMMITS=origin/main..HEAD ./scan.sh` also reads your commit messages.

## 4. Get it reviewed

You arrange the review. The reviewer is a person or a model that did not write the change. The review names the commit it read and what became of each finding, and it covers any change to workflows or check scripts. `REVIEW.md` says how findings are ranked and what evidence they need.

Three further checks are useful and optional: someone derives the cases' results from the text alone, another model writes mistakes, or a different model reviews as well.

## 5. Make a version ready

Ready for approval means that all of this is true of **one commit on `main`**, the one that will get the tag:

- [ ] One independent review of the whole difference from the last approved set, with what became of each finding.
- [ ] A full mistake run on linux/amd64, in a throwaway environment, that exits 0. It takes a few minutes. Another kind of machine leaves some mistakes not evaluated, and emulating amd64 on an arm Mac has crashed Go. A reviewer reads the ones that the runner marks for attention. Every mistake is caught, or the owner has waived it with a reason in `docs/specs/waived-mistakes.json`. A pending mistake or one that was not caught blocks approval.
- [ ] One run of the real cases on a Mac, by the owner or anyone who has one, in a throwaway account with no credentials.
- [ ] The report of `scripts/version-changes.py`, exit 0, and the number of cases and mistakes in each specification.
- [ ] A complete `CHANGES.md` in each specification that changed.
- [ ] For a new steering version, every value of the price table (LS41) read again from the provider's public pages, with the date. A price that changed is a rule change.

```sh
go build -o bin/pql-mistakes ./cmd/pql-mistakes
./bin/pql-mistakes --throwaway-environment --jobs 4
go test -tags real_cases ./cmd/pql -run '^TestRealCases' -count=1 -timeout=90m -v
```

If another commit is to be tagged instead, its evidence is made again. Evidence from an earlier commit does not count.

## 6. Approval

Only the owner approves, in this order:

1. The owner checks the evidence and the digests of the three specifications.
2. The owner puts the tag `rules-<n>` on that commit and pushes it. The tag is never moved or deleted.
3. A pull request adds the evidence, as `docs/specs/reviews/rules-<n>.md`, and the entry in `docs/specs/approved.json`. CI fetches the tag and computes the digests again from it.
4. The owner merges it.

No rule change merges between steps 2 and 4. A build of the tag itself says "not approved", because its own list has no entry yet. The commit that adds the entry is the one to install, and `README.md` gives the command that finds it.

GitHub shows that the owner's account did these steps. It cannot show that a program with that login did not.

## An urgent fix while new rules are under way

After the first rule change merges, every build of `main` says that its rules are not approved, until the next approval. A fix that users need before then goes out like this:

1. The fix lands on `main` by pull request, as always.
2. The owner makes a short branch from the last approved commit to install, and applies only the fix to it. The specifications and the approval list stay as they are, so a build of it still reports the approved set.
3. The gate and the cases pass on that branch.
4. The install section of `README.md` names the branch's commit until the next version is approved. Then the branch is removed.

A fix that needs a change to a rule is not an engine fix. It waits for a version.
