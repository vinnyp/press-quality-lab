---
title: Get the Linux checks green on a commit before a macOS evidence run starts at it
date: 2026-12-01
last_updated: 2026-12-25
category: best-practices
module: macOS evidence
problem_type: best_practice
component: development_workflow
severity: medium
applies_when:
  - A change needs a long macOS evidence run, such as the published confinement suite, at its pull request's head
  - A branch has been built and gated only on a Mac and has not yet been pushed
  - A test asserts on a build of the released binary
  - A pull request seals a kit after its macOS evidence, so the kits' sealed-mode checks run only after the evidence
  - A new collection version becomes the active kit, or cases or synthetic programs are added late
tags: [macos-evidence, ci, linux, goos, cross-compile, workflow, suite, seal, kit-digest]
---

# Get the Linux checks green on a commit before a macOS evidence run starts at it

## Context

A pull request that needs macOS evidence carries a run on a machine the owner controls. That run counts only when the commit tested is the pull request's head, or when every later commit leaves the tested paths unchanged (AGENTS.md, How changes land). For collection 1.1 the evidence was a full run of the published confinement suite, which took over two hours on an Apple-silicon Mac.

The branch for PR #40 was built, gated and checked locally on a Mac across more than 80 commits, and was pushed only when the pull request opened. The full suite run at the head passed. Then the Linux CI ran for the first time and failed the `gate` and `cases` jobs on one test. The fix changed a test under `internal/`, a tested path, so the two-hour run no longer counted and had to be repeated at the new head.

## Guidance

Push the branch, or open the pull request as a draft, and let the Linux checks pass on a commit before starting a multi-hour macOS evidence run at that commit. Start the evidence run only on a commit whose `gate`, `cases` and `scan` jobs are green.

A local `gate.sh` on a Mac does not stand in for the Linux CI. The gate builds for darwin, and vets and lints for both darwin and linux, but it runs the tests only on the host (`gate.sh`, the `darwin-*` and `linux-*` steps beside the test step). A test whose result depends on the host passes on the Mac and can still fail on the Linux runner (`.github/workflows/ci.yml`, `runs-on`).

Green Linux checks on a draft kit say nothing about the same kit sealed. A pull request that seals a kit adds its `KIT.sha256` after the evidence, because the digest covers the final text. So every check that reads the real kit's digest file runs its sealed path for the first time on that commit. In #68 two did and failed, one after the other. On the seal commit, `scripts/check-draft.py` ran the steering runner with the conformance runner's arguments. It already checked a temporary copy with a generated digest, but it chose the runner's arguments from the source kit, which had no digest, so the copy never reached that branch. On the commit that fixed it, `scripts/test_migrate_collection.py` failed, because it required the 1.3 kit to hold no digest file. `check.sh` stops at its first failed step, so the first failure hid the second. Neither fix touched a tested path, so the evidence stood, but a sealed-path failure inside the engine would have forced another full run.

Before the evidence run, make a throwaway commit that adds each kit's `KIT.sha256`, computed with the formula `scripts/kit-state.sh` uses for its temporary copies (that script writes only into a copy, so run the same formula on the real kit). Run `CHECK_SKIP_GATE=1 ./check.sh`, which covers both the kits and corpus parts; the corpus part also reads the kit's state, through `kit_state`. Fix each failure on the branch and run it again until it passes, then drop the throwaway commit. `CODING_STANDARDS.md` (Tests) states the rule for the checks themselves.

A list in `check.sh` that names only sealed kits cannot name the new kit before the seal: `test_every_sealed_kit_is_verified` in `scripts/test_collection_gate.py` fails on a listed draft, and on a sealed kit that is not listed. That edit therefore belongs in the seal commit itself. Try it in the throwaway commit.

Green Linux checks, and a green local gate, also say nothing about the tests that only macOS runs. Files tagged `macos_evidence` and cases that need the real verifier run in neither. Run those first and alone, because they are the short part of the evidence:

1. The launcher evidence, the `go test -tags macos_evidence` command of the seal notes. It took 15 minutes for collection 1.4.
2. The parity replay of the new synthetic programs only: `TestParityReplay` in `internal/confine`, with `PQL_PARITY_FORMS` naming them. It took about 30 minutes for 33 programs.

Start the full suite and the full replay, about 2.5 hours each, only when both pass.

## Why This Matters

In #93, for collection 1.4, a run at a commit whose gate and check parts all passed stopped at the launcher evidence. A fixture still used collection 1.0's subject, and `case-143`, which only the real verifier grades, expected the old list of standings. A try of one new program then failed because the form builder read 1.0's recordings and not the active kit's. All three date from the move to a new active kit, and nothing on Linux ran them. `check_anchor_standings` in `scripts/check-case-ids.py` now catches the `case-143` kind on Linux. The other two kinds still show only on a Mac.

The failing test, `TestSuiteScaleReleaseBoundary` in `internal/formtest/suitebuild/build_test.go`, built `cmd/pql` for the host and required the binary to hold the message "invocation budget required". That message is defined only in `internal/confine/source_darwin.go`, which builds only for darwin. A darwin build held one copy and a linux build none, so the test passed on the Mac and failed on Linux with "release lacks invocation path". The fix builds that one binary for darwin in a subtest (the `DarwinRelease` subtest), as `TestAllowanceProbeReleaseBoundary` in the same file already built for darwin. `CODING_STANDARDS.md` (Tests) now states the rule for tests that inspect the released binary.

The fix took minutes. Repeating the evidence run took over two hours, plus redoing the promotion validator over a temporary clone and the pull request's evidence section. Running the Linux checks first would have caught the test before any evidence run started.

## When to Apply

- Before any macOS evidence run whose result a pull request will carry at its head, such as the release gate's full suite run. A promotion tests a commit already on `main`, whose checks have run.
- Whenever a branch has gone many commits without a push. A branch that is never pushed never gets the Linux checks.

## Examples

Order that cost a rerun on PR #40:

1. Build and gate locally on the Mac, commit by commit.
2. Run the full suite at the head (over two hours).
3. Push and open the pull request. The Linux CI fails on a host-dependent test.
4. Fix the test, push, and run the full suite again at the new head.

Order that avoids it:

1. Build and gate locally, and push the branch or a draft pull request early.
2. Fix anything the Linux checks find.
3. When the head is final and its checks are green, run the macOS evidence at that head.
