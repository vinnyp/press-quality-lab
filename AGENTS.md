# press-quality-lab: contributor and agent guide

A measurement engine for agent-facing command-line tools, written in Go. The README is the entry point. This file holds the rules that apply when you write code or documents here, whether you are a person or an agent.

## Where things are

- `docs/plans/`: plans. Start with `docs/plans/2026-11-21-engine-plan.md`: the goal, the milestone, the phases and what is not yet specified.
- `docs/specs/`: specifications. `docs/specs/judge-1.0/` is the judge specification, version 1.0.
- `docs/specs/judge/`, `docs/specs/conformance/` and `docs/specs/steering/` are the current specifications (judge 1.1, conformance collection 2.0, steering 1.3). The engine is built against them. They are edited in place through pull requests, and each folder's change list (such as `docs/specs/conformance/CHANGES.md`) says what differs from the last sealed version. `docs/specs/approved.json` lists the sets of rules the owner has approved; it is empty, and every result says so.
- `docs/requirements.md`: the requirements (R1 to R175) and acceptance examples (AE1 to AE107) that the specifications cite. Their numbers and wording do not change, and actors A1 to A4 and flows F1 to F5 keep their ids.
- The engine's command is `pql`, under `cmd/pql`; the plan's §4 gives the intended package layout.
- Live and replay grading (collection specification 1.2, `docs/specs/conformance-collection-1.2/live-and-replay.md`; plan `docs/plans/2026-12-02-1200-feat-live-and-replay-grading-plan.md`) added `cmd/pql-relay`, the companion executable that carries every API exchange, and these packages under `internal/`:
  - `internal/relay`: the bounded upstream transport; `internal/relaywire`: the pipe protocol between `pql` and `pql-relay`;
  - `internal/recording`: recording sets and their content digests; `internal/livecapture`: what a live grade learns to mask, and capture of its exchanges;
  - `internal/livemask` and `internal/credentialtext`: masking and the forms a credential value is searched in, in memory;
  - `internal/unconfined`: starting approved subjects with no confinement, in every mode; `internal/ruleset`: which rules a build holds and whether they are approved; `internal/mcp`: the stream boundary for MCP server exchanges;
  - `internal/fakeapi`: fixture-driven upstreams for synthetic live tests; `internal/livesubjecttest`: drives the synthetic live subject, `testdata/live-subject`, from the gate.
- Steering grades (steering collection specification 1.0, `docs/specs/steering-collection-1.0/`, paired with conformance collection 1.3, `docs/specs/conformance-collection-1.3/`; plan `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`) added these packages under `internal/`. Both kits are sealed. The live driver for Claude Code is in `cmd/pql/steering_claude.go`, `cmd/pql/steering_trial.go` and `cmd/pql/steering_agent.go`, with the stream, isolation and launch rules in `internal/steering` and the copy of the installed Claude Code in `internal/throwaway`; phase 7 added no package. The user guide is `docs/steering.md`:
  - `internal/steering`: conditions, pool counts, scheduling and judge input, with no I/O; `internal/agent`: the observations an agent under test returns;
  - `internal/gateway`: the parent-side listener and launch handshake for the MCP gateway; `internal/gatewaywire`: the helper's hello and length-prefixed messages;
- Collection 1.4 (`docs/specs/conformance-collection-1.4/`) and steering 1.1 (`docs/specs/steering-collection-1.1/`; plans `docs/plans/2026-12-23-1300-feat-conformance-collection-1-4-plan.md` and `docs/plans/2026-12-24-conformance-1.4-change-list.md`) are sealed, and they pair. They add three offline probes on bad input (QP15 to QP19), the delete-refusal check (QP20, QP21), row counting (QP22, QP23) and the declarations `probe_opt_outs`, `refusal` and `rows` (QS6, QS13) of a version 1.3 subject file. In live and replay they add the tool declaration `destructive` and the entry declaration `must_not_run` (QL12), the hint check (QL66) and the exclusion and its gap (QL67, QL68).
- Collection 1.5 (`docs/specs/conformance-collection-1.5/`) and steering 1.2 (`docs/specs/steering-collection-1.2/`; plan `docs/plans/2026-12-25-2223-feat-conformance-collection-1-5-plan.md`, change list `docs/plans/2026-12-26-conformance-1.5-change-list.md`) are sealed, and they pair. They are the last sealed versions. They add no check. They add the declarations `preview`, `stdin`, `single_record`, `item`, a `store` description and a reason for each description (QS6, QS7, QS13) of a version 1.4 subject file, masks that keep a JSON body valid (QL69) and the replay guard for older recordings (QL70). They also change the subject profile (QH15), so no promotion made under an earlier version counts (QR2).
- `docs/live-grading.md`: the user guide to live and replay grades. `docs/steering.md`: the user guide to steering grades. `docs/offline-checks.md`: the user guide to offline grades. `docs/release-notes.md`: what changed for users, how to upgrade and how to go back.
- An offline grade runs the subject with the user's own privileges, after an approval, in throwaway homes set by environment only. `internal/confine`, `internal/standing` and `named/` belong to the earlier confined grades: no released grade reaches them, and `docs/plans/2026-12-28-1441-refactor-simplify-grading-and-specs-plan.md` removes them.
- `docs/solutions/`: documented solutions to past problems (bugs, best practices, workflow patterns), organized by category with YAML frontmatter (`module`, `tags`, `problem_type`).
- `CODING_STANDARDS.md`: the rules code here follows, including the code rules below. Read it before writing or reviewing code, and update it when a change adds or retires a rule.
- `REVIEW.md`: how review works here, the severity of a finding and the evidence it needs. Read it before reviewing a change or acting on a finding. It repeats the claim-to-verify rule under Review; change both together.
- `CONCEPTS.md`: the project's shared domain vocabulary, terms with a project-specific meaning such as a sealed specification. Relevant when orienting to the project or discussing its concepts.

## Specifications are the authority

- Build from the specification's text, for every input its schemas allow. The cases are examples of the rules, not the rules.
- A sealed specification folder is never edited. Its digest file lists every file in it. A rule that needs changing gets a new version in a new folder, ratified by the owner.
- Editorial corrections and notes on a sealed specification go in its dated errata note beside the folder (`docs/specs/judge-1.0-errata.md` for version 1.0), never in the folder.
- If the rulebook, the contract and the schemas disagree on some input, or the text can honestly be read two ways, stop and report the input and both readings. Do not pick one quietly and do not work around it in the engine.
- The judge decides every verdict. Code that collects evidence reports what it saw for one check or one trial and nothing above that: no requiredness, no rollups, no comparison, no verdict.

## Nothing is ported

This engine replaces an earlier one. That engine's code is reference only and its outputs are not an oracle. Do not copy code from it, and do not look for other implementations of the judge on this machine or elsewhere.

## Public by default

This repository is public. Every tracked file and every commit message must be safe to publish:

- no real names, emails or usernames other than the repository's own GitHub URL;
- no absolute paths under a user's home directory;
- no names, hosts or data of private subjects. A real subject's file lives outside this repository;
- no secrets, tokens or credentials, and no file that holds them.

Commit author names and email addresses are the owner's choice and are not covered by the rule against real names and emails.

Test subjects in this repository are synthetic.

## How changes land

- Every change reaches `main` through a pull request, including the maintainer's. No direct push to `main`.
- Work that creates a branch or a commit is done in a dedicated git worktree, not in a checkout another session may be using.
- A branch and its worktree last only as long as their work. GitHub deletes a merged pull request's branch. When a pull request merges or closes, whoever opened it removes its worktree and local branch, deletes its remote branch if GitHub did not, and prunes remote-tracking refs. A worktree made for a coding agent's run is removed once its result is committed or dropped; a diff worth keeping from a failed run is first saved as a patch outside the repository.
- Commit subjects follow Conventional Commits (`feat:`, `fix:`, `docs:` …).
- Hooks and checks are never skipped (`--no-verify` and its equivalents are not used).
- CI must be green before a merge. A local run is not a substitute for checking the pull request's own checks, with one exception, for evidence that needs macOS.
- The `ci` workflow runs the pull request's own definition, so a pull request that changes `.github/workflows/` can turn `gate`, `cases` and `scan` green without running them. Only `promotion` runs `main`'s definition. A reviewer reads such a change's workflow diff before trusting those three checks (`REVIEW.md`).
- GitHub Actions run on Linux only. Evidence that needs macOS, such as a run of the real verifier, comes from a run on a machine the owner controls. The one exception is a promotion of a macOS release to the named list (collection specification 1.1, `docs/specs/conformance-collection-1.1/release-gate.md` QR12): its evidence log comes from a contributor's machine, and the `promotion` required check decides whether it counts. Otherwise the pull request states:
  - the exact commit tested;
  - the macOS version and build;
  - the command;
  - the run's result, with its log attached or its summary and the log's SHA-256.

  That run counts as the pull request's macOS evidence when the commit tested is the pull request's head, or when every later commit leaves the tested paths unchanged. The reviewer checks which of the two holds. The run never replaces the Linux checks, which must still be green.
- No workflow targets a macOS runner. A pull request that adds one, even for a single run, needs the owner's approval first.
- After a solved, verified problem, automatically invoke the `ce-compound` skill with `mode:non-interactive` at the completion checkpoint when the work corrected a wrong belief about how something behaves: an approach that failed, a review finding that exposed a real defect, or an assumption, document, or first diagnosis that turned out wrong. A naming, style, or preference change does not count. Work that went as first planned does not need it. Do not judge whether the lesson deserves a document: `ce-compound` decides whether it qualifies and what holds it (a test, a lint rule, a coding standard, or a learning), and writes nothing when nothing qualifies. Capture at the checkpoint so what it writes can ship in the PR that produced it, and only where the repository treats captured learnings as tracked, committed knowledge.
- Write every report, summary, or handoff to the user through the `ce-noslop` skill. This applies when you are the top-level agent writing to the user, not when you are a subagent reporting to its caller. Do not apply it to code, config, verbatim quotes, or text the user asked to post as written.

## Checks

`gate.sh` runs the Go build, lints and tests with pinned tools and the network off.
The tests check that every R and AE number cited under `docs/` resolves to exactly one entry in `docs/requirements.md`. They also check that the clause ids, requirement, actor and flow ids, and quoted repository paths cited in `AGENTS.md`, `CODING_STANDARDS.md`, `REVIEW.md` and `CONCEPTS.md` resolve.
`gate.sh` uses the `go` first on PATH and requires go1.27.4 (`GOTOOLCHAIN=local`); a machine with another Go puts go1.27.4 first on PATH.
`check.sh` runs the gate by default (`CHECK_SKIP_GATE=1` skips it), builds the binary, verifies the kit digest and file set, and runs the published cases. It also reports the live corpus's coverage, tests the synthetic recording generator and checker, and validates the recording sets and stated plans the engine writes against their schemas.
`scan.sh` checks tracked files and an optional commit range for home paths, emails and secrets with gitleaks.
Only noreply@anthropic.com and addresses at `users.noreply.github.com` are allowed emails.
The `ci` workflow runs parallel Linux jobs: `gate-part` splits the gate into lint and test parts, `cases-part` runs `check.sh`'s kits and corpus parts as seven shards (`kits-1` to `kits-3` and `corpus-1` to `corpus-4`), and `scan` scans tracked files and commits. CI skips the gate inside `check.sh`; the required checks `gate` and `cases` aggregate their parallel parts and fail unless every part succeeds. Every job fails at once on a draft pull request with "not evaluated", runs in full when it is marked ready for review and on each later push, and a newer run on the same pull request cancels the older one; a draft pull request's own runs never pass these checks. A run that failed because the pull request was a draft is not fixed by re-running it; push again, or convert it to draft and mark it ready again.
The `race` job is a matrix of three independent jobs (`fail-fast: false`, each its own 60-minute job), each running Go's race detector with cgo on: `internal` runs the steering packages under `internal/` (including `internal/unconfined` and `internal/corpusrunner`) with the `scripted` tag; `cmd-scripted` and `cmd-released` run the steering, gateway, trial, Claude, launch, live-transcript and lowered-relay tests in `cmd/pql` with the `scripted` tag and in the released (untagged) build. It exists because the gate never runs with `-race`, and its tagged parts force cgo off, so a data race in the concurrent steering code is otherwise invisible. It is advisory: no required check depends on it, so a failure shows red without blocking a merge, until the owner makes it required (the matrix reports three checks, `race (internal)`, `race (cmd-scripted)` and `race (cmd-released)`). Tests in `cmd/pql` outside those name patterns are not run under `-race`.
The `real-cases-part` job runs every offline case on Ubuntu in four independent parts, with fail-fast disabled and a 30-minute limit per part. Each part evaluates its cases with the released binary and with calls noted, then uploads a summary. The `real-cases` job requires every part to succeed and checks their summaries against the offline case directories on disk, rejecting missing, extra or repeated ids. These jobs remain independent of `gate` and `cases` until the counted CI runs meet the plan's pass rule.
The `promotion` workflow runs the required check of the same name on `pull_request_target`, from the base revision's own definition, for every pull request; it passes at once when the named list and its logs are untouched.
The confinement spike's suite and its recorder were removed after the conformance collection specification was sealed. Its record is `docs/spikes/2026-11-28-confinement.md`, and its code stays in the history: commit 490d650 is the last commit on `main` that holds it. Record offline synthetic forms with `go test -tags 'necessity_test macos_evidence' ./internal/confine -run '^TestRecordBehaviour$' -count=1 -v` on macOS outside an agent sandbox. Set `PQL_RECORD_FORM`, `PQL_RECORD_SUBJECT` (the subject folder), and `PQL_RECORD_OUTPUT` (a new absolute path outside the repository). Set `PQL_RECORD_KEYS` to a JSON file with `violating` (a boolean), `decoys` (decoy names), and `keys` (the invocation key list), and optionally `key_decoys` (one list of decoy names for each key, in place of `decoys` for that key), or set `PQL_RECORD_COMPARE` to a sealed recording to record and compare its own keys and decoys. Set `PQL_RECORD_PLAN` to the form invocation plan when keys need facts absent from the subject plan; it defaults to `testdata/collection-subject/plans/<form>.json`. The recording plan supplies each additional key’s budget, store-control and planted facts; missing facts stop the recorder before launch. The recorder reports machine and build differences separately from behaviour differences; sealed recordings are never replaced. The recorder refuses requests that disagree with the recording plan, missing controls, invalid decoy observations, cut computation inputs, absolute paths, behaviour differences in compare mode, and source changes under `internal/`, `cmd/` or `testdata/`; refusals leave no output file. For a deliberate comparison of changed sources, `PQL_RECORD_ALLOW_DIRTY=1` permits those source changes in compare mode only. The corpus continues to use its sealed offline recordings. Live cases record in-run sets for their replay twins, as collection specification 1.2 allows.

Install the pinned tools once, then run `go mod download`:

```sh
GOBIN="$HOME/.gate-tools/go/bin" go install honnef.co/go/tools/cmd/staticcheck@v0.8.2
GOBIN="$HOME/.gate-tools/go/bin" go install github.com/kisielk/errcheck@v1.30.0
GOBIN="$HOME/.gate-tools/go/bin" go install github.com/nishanths/exhaustive/cmd/exhaustive@v0.17.1
```

The sealed specification digest must keep verifying:

    cd docs/specs/judge-1.0 && shasum -a 256 -c KIT.sha256

Run Python there with `PYTHONDONTWRITEBYTECODE=1`; a stray file makes the case runner refuse to start.

## Tests

- Test the rules, not only the given cases. A test must fail when the rule it guards is broken; check that by breaking the rule.
- A check that could not evaluate its subject never reports a pass.
- `CODING_STANDARDS.md` holds the rest of the rules tests must meet.
- No grade confines its subject. A test of an offline grade uses the synthetic offline subject with test-owned homes and never writes to the real home. A test of a live or replay grade uses the synthetic live subject and the fake API on loopback only, never a real API or a real key. A recording tracked in the repository must hold both synthetic facts, and the gate test recognises recordings by their content (QL24).
- Cobra (`github.com/spf13/cobra`) is the approved command framework, used under `cmd/` only. The import-guard test enforces this. Any other dependency beyond the standard library is a deliberate, reviewed addition. The gate runs with the network off.

## Review

A non-trivial change is reviewed before it merges by someone, or some agent, that did not write it. Specifications and each phase of the plan also get one review by a different model. Treat a reviewer's finding as a claim to verify against the text and the code before acting on it.

## Spending

Nothing calls a model or a subject's live API unless the owner has approved the planned count and expected cost for that run.
