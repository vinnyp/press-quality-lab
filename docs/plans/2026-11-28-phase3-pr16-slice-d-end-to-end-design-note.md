# Design note: PR16, slice d end to end

**Plan group:** `docs/plans/2026-11-24-2115-feat-grade-command-plan.md` PR16. **Unit:** U35.

This note follows the real-producer note, `docs/plans/2026-11-28-phase3-pr15-real-producer-design-note.md`, and its build reviews. Their definitions and controls hold here. Its design review is logged in `docs/agent-reviews/2026-11-28-phase3-pr16-design-note-reviews.md`.

## Delivery: two pull requests

After PR15, the darwin `observe.Source` exists and parity has proved it against every recording. But `pql grade` still never runs a subject. `ReleasedSource` reports no verified system, so every required check is `network_unverifiable` (KTD21, E-15). The group lands as two pull requests, in order:
- **PR16a, the real verifier in `grade`.** The production constructor, the resolver, QH1 and QH2, QE9's proof, and QE20 on the real path. It ends KTD21.
- **PR16b, the corpus's macOS mode and the ledger.** `case-069` and `case-070` 25 times out of 25 on the released build (KTD6, KTD18). Every rule that is not slice e's leaves KTD22's list.

Each has its own build review and macOS evidence. PR17 waits on both.

## PR16a: the real verifier in `grade`

### One product version per grade

Today the version is read twice: once by `hostFields` for the record's `host` (KTD8), and once by `Source.Controls` for `SystemNamed`. A test that fakes one cannot fake the other, and the two could disagree.

`grade` reads the host facts once, before the source is built, through a new `Dependencies.Host` whose production default is today's `hostFields`. The product version goes to the source constructor, and the same facts go to the record. `Source.Controls` stops reading the sysctl.

### The system check comes first (QH1, QH2)

On a product version `observe.SystemNamed` does not accept, `Controls` returns `SystemNamed: false` and runs nothing: no QH6 probe, no self-test, no calibration. QH2 says the engine checks the version "before any check runs", and QH1 never grades on another system, so nothing on such a system needs the sandbox. Level 1 then decides every required check `network_unverifiable`, and the run reaches the judge (QH1, E-15).

The match stays exact. `observe.SystemNamed` already refuses prefixes such as 27.20 and 27.2.1, and its rows stay.

### The production constructor

`confine.NewSource(Config)` replaces the test-only `NewSourceForTest` as the only way to build a darwin source. `Config` carries:
- the plan;
- the run's `*throwaway.Workspace`, which the absent-planted path needs;
- the product version from `grade`;
- the launcher, the canonical `os.Executable()`, since the released `pql` is its own hidden launcher.

It builds the grade's `Copies` from the subject binary and a separate controls `Copies`, as the PR15a fixtures do. Every path it is given is canonical, because `NewCopies` and `Copies.Start` refuse any other (the `/var` lesson from PR15a's build review).

After the binary is copied, the private copy's digest is compared with the plan's `binary_digest`. The plan read the binary through `os.Root`, and the copy reads it again by path. A mismatch ends the grade with exit 70 before any check runs, naming QH8 with the cause `subject binary changed after planning`.

On a system other than darwin, `confine.NewSource` returns a source whose `Controls` reports `SystemNamed: false` and whose `BeforeHome` and `Observe` refuse with exit 70, as `ReleasedSource` does today. Linux therefore takes the same path as an unnamed macOS version, and the refusal stays as a second guard.

### The wiring

- `Dependencies.SourceInWorkspace` widens to take the plan as well as the workspace. `grade` calls it after the plan exists, as it does now.
- `cmd/pql` sets it in both builds. The scripted build's `--verifier real` uses the same constructor, so a binary has one real path.
- `ReleasedSource` and the default `Source` are removed. A grade with no source constructor is an engine fault.
- The anchor branch builds its source the same way and still ends at QE4's gap. PR17 removes only the gap.
- `cmd/pql/source_release_test.go` flips: the released darwin binaries must now hold `confine.NewSource`, and must still hold none of `collect.Serve`, `CollectWithOptions` or the parity resolver.

### The resolver

The resolver turns a key and its `Spec` into a `confine.Invocation`. PR15b's `parityResolver` is test-only and is not reused. The production resolver is an untagged file in `internal/confine`, so its Linux tests run in the gate (U28's untagged builders).

**A subject invocation:**
- `Words` is the key's words, then its offline arguments, in QS7's order.
- `Env` is the allow-list (QH12) plus the literal values of the key's environment names, from the one setting whose command words prefix the invocation's words. A missing value is an engine fault.
- Names are in byte order, as QT5's key orders them. QH12 names no order. `confine.Environment`'s comment about subject-file order is corrected.

**A computation:**
- The executable is the canonical path under the subject directory, or the absolute path under `/bin` or `/usr/bin`, which runs in place (E-55).
- Its other arguments take QA4's three tokens in one pass that never rescans inserted text. There is one implementation of the substitution, shared with `decide`. Sequential `ReplaceAll`, as the parity resolver did, would rescan.
- `{SEED}` is the seed directory after E-17's link resolution, and `{SUBJECT_DIR}` is the canonical subject directory (E-24). The profile's `SEED_n` and `DECLARED_n` lines name the same canonical paths, so a computation reads the paths its arguments name.
- `{CAPTURE:<step>}` is the capture file `collect` wrote in the scratch home. E-25's grammar governs the token.
- `Env` is the allow-list only. QS7 applies a setting to an invocation by its command words, and a computation has none, which QT5's key states: "`offline_args` and `env` empty".
- `DECLARED_n` holds the executable and the declared files, as the parity replay proved. `SEED_n` holds every seed file that is not a directory.

**Shared with `plan`.** `plan` already decides which settings apply to a key, but it keeps only hashed values (QE2). One untagged function in `internal/plan` returns the arguments, the names and the literal values, and both the plan and the resolver use it.

### A self-test that cannot run

`RunControlSuite` returns an error on any architecture but arm64, and `Controls` turns that into exit 70. The spike proved arm64 only. On a named version on another architecture, the suite reports that it could not run, and that counts as QH9's failed self-test: every required check is `network_unverifiable` (QO1), and the run reaches the judge. An error that prevents the suite from starting at all, such as a workspace it cannot write, stays an engine fault with exit 70.

### QE9's tiers

`record` already writes `live` and `offline` from each key whenever the run is not scripted. PR16a proves them in two ways:
- a Linux row, which grades `case-069`'s subject with a fake source that serves the recorded `known-good` runs and `Scripted: false`, and compares every target's and every piece of evidence's tier with `case-069`'s `input.json`;
- the macOS records of PR16b.

### QE20 on the real path

A `macos_evidence` test grades a synthetic subject through `grade.Run` with the production constructor. One check is killed by the confinement. Afterwards no home, scratch directory, private copy or launcher copy remains under the run workspace, and the workspace itself is gone.

### Tests

**Linux-runnable tests** (codex writes them, the gate runs them):
- The released path on Linux, and with `Host` reporting 27.1, 27.20, 27.2.1 or 27.0, grades `case-069`'s subject with every subject-running check `network_unverifiable` and exit 4. A prefix match turns the version rows red.
- A sentinel `bin/subject` writes a file when it runs. A positive control runs it directly and sees the file. Each grade above leaves no file.
- The resolver's rows: QS7's order, one environment setting chosen among several, a missing value, a computation's allow-list-only environment, a token inserted by another token's value left unscanned, a link in the seed's name resolved, E-55's in-place path, a capture path.
- The digest check after the copy.
- QE9's tier row.

**macOS tests** (codex writes them, the main session runs them, KTD19):
- PR15a's suite, unchanged, at PR16a's head.
- Through `grade.Run` with the production constructor: the planted secret's real read with its read control, a computation reading its seed file and a capture, and QE20's cleanup.
- QH9's second self-test run (U16), taken on PR16a's head after PR15.

## PR16b: the corpus's macOS mode and the ledger

### The macOS mode (KTD2.9, KTD6)

A new test file in `internal/corpusrunner`, tagged `darwin && macos_evidence` and not `scripted`:
1. It builds the released `pql` with no tags.
2. It builds the `known-good` form with `formtest.Build` and checks its source digest against the recording's `form_sha256` (QT6).
3. It assembles each real case with `caseassembly.Assemble`, and installs the built form at `bin/subject` in place of the sentinel.
4. It runs `pql grade` as `runGrade` does, with the home, the configuration directory and `TMPDIR` outside the subject directory, and a store home of its own for each run.
5. It compares the record with the case's `input.json` under QE19's comparison, the exit code, the whole judge output, and `pql judge`'s re-judgement.

It reports every real case as not run on a system QH1 does not name, and fails rather than passes in that case.

**KTD18's repeat.** Each case runs 25 times and passes only 25 of 25. A repeat that is not evaluated fails. The per-grade time is measured on the first run and stated in the pull request.

**`case-143`** is an anchor. It stays pending until PR17, and the mode requires it to fail: today it exits 70 with QE4's gap.

### The pending list

Today the scripted runner requires the three real cases to stay on `pending.txt`. After PR16b:
- `case-069` and `case-070` leave the list.
- The scripted runner skips a case by `input.verifier == "real"`, and still requires exactly the three.
- The macOS mode requires every real case off the list to pass 25 of 25, and every one on it to fail.
- `scripts/predict-ratchet.py` and `scripts/validate-corpus-records.py` keep excluding real cases by verifier, not by the list.

Linux CI cannot prove the two cases pass. That proof is the pull request's macOS evidence, as `AGENTS.md` allows.

### The ledger

U35's verification is that KTD22's list holds only slice e's rules. After PR16b these remain: QE1, QE4, QE5, QE16, QE17, QE19 and QT2. Each has a clause only baselines and anchoring reach. QE19 is the conformance rule itself, and its last cases are slice e's.

Every other rule leaves in PR16a or PR16b, each with a proof whose first body comment line names it and a mutation a named test catches (KTD22). A GR15 rule needs a `macos_evidence` entry whatever else it maps to. A rule with no proof and no stated limit in `CASES.md`'s list goes to the owner, not quietly to a limit.

| Rule | PR | Proof | Mutation |
|---|---|---|---|
| QH1, QH2 | 16a | the version rows and the sentinel, plus `macos_evidence` | a prefix match; the probe run before the version check |
| QO1 | 16a | the same rows | ignore `SystemNamed` |
| QE9 | 16a | the tier row, and PR16b's records | every target `live` |
| QA4 | 16a | the resolver rows, and the computation through `grade` on macOS | rescanning substitution; an unresolved seed link |
| QE20 | 16a | the cleanup test through `grade` on macOS | skip the private copies' removal |
| QH9 | 16a | U16's second run | skip the suite on a named version |
| QE18 | 16a | the planted canary through `grade` on macOS, masked in the record and the scorecard | an unregistered canary |
| QA1, QA6, QA7, QS6, QS9, QE8, QE10, QH4, QH5, QH6, QH21, QH24, QO3, QT1, QT3, QT4, QT6, QP6, QP8, QP12, QP13 | 16b | the macOS mode's records, the existing tests, or a new row, each named in the pull request | one per rule, named in the pull request |
| QH10, QH11, QH12, QH13, QH15, QH16, QH17, QH18, QH20, QH22, QH23 | 16b | the existing U28 and U31 macOS tests, entered as `macos_evidence` | one per rule |
| QH19, QH28, QP14 | 16b | the ledger's first `route` entries, naming their stated limits in `CASES.md` | none: a stated limit |

## Readings the design settled

None is a two-way reading of the sealed text. This note's author grepped the sealed folder and the errata for: `arm64`, `Apple silicon`, `architecture`, `x86`, `amd64`, `intel`, `environment`, `declar`, `order`, `{SEED}`, `QH12` and `QS7`.
- **A computation's environment** is the allow-list only. QH12 builds it "from this allow-list and the subject file's literal declarations (QS7)", and QS7 applies a declaration by command words, which a computation does not have.
- **Environment order** is byte order. QH12 names none, and QT5's keys use byte order.
- **`{SEED}`** names the resolved seed, the only path the profile grants (E-17).
- **Another architecture** on a named version is QH9's failed self-test, not an engine fault. QH1 names versions only, and QO1 never runs a subject without confirmed confinement.
- **The scripted build's `--verifier real`** takes the real path. QT1 restricts the scripted verifier, not the real one.

## Stated limits

- **macOS 27.0.1** is accepted by the exact match but never tested. Evidence comes from 27.2 only (GKD9).
- **An Intel Mac** is never graded. Every check is `network_unverifiable`.
- **The released build's real path has no trace.** KTD2.6's served-keys check cannot run on it, so the record, the exit code and the sentinel carry the proof.
