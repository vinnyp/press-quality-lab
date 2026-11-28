# Design note: PR16, slice d end to end

**Plan group:** `docs/plans/2026-11-24-2115-feat-grade-command-plan.md` PR16. **Unit:** U35.

This note follows the real-producer note, `docs/plans/2026-11-28-phase3-pr15-real-producer-design-note.md`, and its build reviews. Their definitions and controls hold here. Its design review is logged in `docs/agent-reviews/2026-11-28-phase3-pr16-design-note-reviews.md`.

## Delivery: two pull requests

After PR15, the darwin `observe.Source` exists and parity has proved it against every recording. But `pql grade` still never runs a subject. `ReleasedSource` reports no verified system, so every required check is `network_unverifiable` (KTD21, E-15). The group lands as two pull requests, in order:
- **PR16a, the real verifier in `grade`.** The planning output, the production constructor, the resolver and the parameter table, QH1 and QH2, QE9's proof, and QE20 on the real path. It ends KTD21, and its macOS evidence includes one released `pql grade` of `case-069`.
- **PR16b, the corpus's macOS mode and the ledger.** `case-069` and `case-070` 25 times out of 25 on the released build (KTD6, KTD18). Every rule that is not slice e's leaves KTD22's list.

Each has its own build review and macOS evidence. PR17 waits on both.

## PR16a: the real verifier in `grade`

### One host read per grade

Today the product version is read twice: once by `hostFields` for the record's `host` (KTD8), and once by `Source.Controls` for `SystemNamed`. A test that fakes one cannot fake the other, and the two could disagree.

`grade` reads the host facts once, before any source is built, through a new `Dependencies.Host` whose production default is today's `hostFields`. The same facts go to the source and to the record. `Source.Controls` stops reading the sysctl.

The architecture QH9 cares about is the self-test programs' own, so it comes from `GOARCH`, not from the record's `arch`.

### What planning hands the source

`plan.Plan` holds no binary path, no digest, no resolved seed and no literal values, so a source built from it would resolve links a second time. Planning instead produces one value, `grade.Planned`, that the source consumes and never re-resolves:
- the canonical binary path and its digest;
- the canonical seed directory, after E-17's resolution;
- each relative computation executable's canonical path and digest;
- the parsed subject file, for literal environment values;
- the plan itself.

The host facts and the launcher, the canonical `os.Executable()`, travel beside it. Every path is canonical, because `NewCopies` and `Copies.Start` refuse any other (the `/var` lesson from PR15a's build review), and because `throwaway.CopyExecutable` opens with `O_NOFOLLOW`.

### The version gate (QH1, QH2)

`confine.NewSource` is untagged and holds the one gate. If the system is not darwin, or `observe.SystemNamed` refuses the product version, it returns a refusing source and calls nothing else. Otherwise it calls the darwin builder it was given.

The refusing source's `Controls` reports `SystemNamed: false` and starts nothing: no QH6 probe, no self-test, no calibration. Its `BeforeHome` and `Observe` refuse with exit 70, as `ReleasedSource` does today. Level 1 then decides every required check `network_unverifiable`, and the run reaches the judge (QH1, E-15). QH2 says the engine checks the version "before any check runs", and QH1 never grades on another system, so nothing on such a system needs the sandbox.

The match stays exact. `observe.SystemNamed` already refuses prefixes such as 27.20 and 27.2.1, and its rows stay.

### The darwin builder

The builder runs only past the gate. It:
- builds the grade's `Copies` from the canonical binary, and a separate controls `Copies`, as the PR15a fixtures do;
- copies every relative computation executable now, not at first use, so no copy is taken by path in the middle of a grade, and so no computation's budget pays for a first launch;
- compares every private copy's digest with the planned one.

A copy whose digest differs from the plan's is QH8's changed copy: `PrivateCopyUnchanged` is false, every invocation that would use it is `harness_fault`, and the run reaches the judge. QH8 already decides a copy that is not unchanged this way. Nothing in the sealed text treats a file that changed after planning differently.

The darwin source's `Observe` refuses unless its controls were reported confirmed. That gives it the same second guard the refusing source has.

### The wiring

- `Dependencies` has one source hook, which takes `Planned` and the run's workspace. `SourceInWorkspace` and the default `Source` are removed, and so is `ReleasedSource`. A grade with no hook is an engine fault.
- `cmd/pql` chooses the hook by verifier. The scripted build's `--verifier scripted` keeps the scripted source. `--verifier real`, in either build, takes `confine.NewSource` with the production darwin builder, so a binary has one real path.
- **Only `cmd/pql`'s production dependency function passes the production darwin builder.** An untagged test that builds its own dependencies gets no builder, and so the refusing source, on any host. A gate test fails if any untagged test file names the production builder. On the owner's Mac, an untagged test therefore never starts `sandbox-exec` (KTD19).
- The anchor branch builds its source the same way and still ends at QE4's gap. PR17 removes only the gap.
- `cmd/pql/source_release_test.go` flips: the released darwin binaries must now hold `confine.NewSource` and the production builder. They must still hold none of `collect.Serve`, `CollectWithOptions` or the parity resolver.

### The resolver

The resolver turns a key and its `Spec` into a `confine.Invocation`. PR15b's `parityResolver` is test-only and is not reused. The production resolver is an untagged file in `internal/confine`, so its Linux tests run in the gate (U28's untagged builders).

**A subject invocation:**
- `Words`, the offline arguments and the environment names all come from the key, in QS7's order.
- Only the values are looked up. QS7 applies a setting when it lists the invocation's command, and several settings may apply with distinct names. `plan` already finds the command by its longest prefix and merges every setting whose `applies_to` names it. One untagged function in `internal/plan` now returns that merge's arguments, names and literal values, and both `plan` and the resolver use it. `plan` hashes the values (QE2), and the resolver keeps them literal.
- The resolver asserts that the function's names equal the key's. A difference is an engine fault.
- `Env` is the allow-list (QH12) plus those values, with names in byte order, as QT5's key orders them. QH12 names no order. `confine.Environment`'s comment about subject-file order is corrected.

**A computation:**
- The executable is its private copy, or the absolute path under `/bin` or `/usr/bin`, which runs in place (E-55).
- Its other arguments take QA4's three tokens through `decide.Substitute`. That is the one implementation: a single pass that never rescans inserted text. The parity resolver's sequential `ReplaceAll` would rescan.
- `{SEED}` is `Planned`'s canonical seed directory, and `{SUBJECT_DIR}` the canonical subject directory (E-24). The profile's `SEED_n` and `DECLARED_n` lines name the same canonical paths, so a computation reads the paths its arguments name.
- `{CAPTURE:<step>}` is the capture file `collect` wrote in the scratch home. E-25's grammar governs the token.
- `Env` is the allow-list only. QS7 applies a setting by command words, and a computation has none, which QT5's key states: "`offline_args` and `env` empty".
- `DECLARED_n` holds the executable and the declared files, as the parity replay proved. `SEED_n` holds every seed file that is not a directory.

### The parameter table

The profile's fixed parameters exist today only in test helpers:
- for every invocation: `ROOT`, `RUNTIME`, `VOLUME`, the devices, the zone files, `SERVICES` and `PROTOCOLS`;
- for a computation, also: `BIN_DIR`, `USR_BIN_DIR`, `TTY_DEVICE`, `SUBJECT` and `SUBJECT_COPY`.

`Arguments` fails closed on a missing parameter but accepts a wrong one. A `SUBJECT` naming a decoy, as `controlFixture` does, passes every U31 test while defeating QH17.

PR16a adds one untagged production builder for the table. The resolver and `RunControlSuite`'s subject and computation bases both use it, because QH9 runs the self-test "under the grade's own confinement". A Linux row asserts that `SUBJECT` is the canonical binary and `SUBJECT_COPY` its private copy. The test helpers' copies of the table are removed.

### A self-test that cannot run

`RunControlSuite` returns an untyped error on any architecture but arm64, and `Controls` turns that into exit 70. The spike proved arm64 only. The suite now returns a typed `ErrSelfTestUnsupported`. On a named version that error counts as QH9's failed self-test: every required check is `network_unverifiable` (QO1), and the run reaches the judge. Any other error that keeps the suite from starting, such as a workspace it cannot write, stays an engine fault with exit 70.

The gate gains a darwin/amd64 build and vet step, so the path compiles. The architecture predicate is injected, so a Linux row can prove it.

### QE9's tiers

`record` already writes `live` and `offline` from each key whenever the run is not scripted. PR16a proves them in two ways:
- a Linux row grades `case-069`'s subject with the scripted source serving the recorded `known-good` runs, and `Scripted: false`. It compares every target's and every piece of evidence's tier with `case-069`'s `input.json`;
- the macOS record of `case-069` below, and PR16b's.

### QE20 on the real path

A `macos_evidence` test grades a synthetic subject through `grade.Run` with the production builder, and one check is killed by the confinement. During the run, a test hook records every home, scratch directory, private copy and launcher copy as it is made. Afterwards each recorded path is absent, and so is the run workspace.

### Tests

**Linux-runnable tests** (codex writes them, the gate runs them):
- **The gate.** With a fake darwin builder, the builder is not called for 27.1, 27.20, 27.2.1 or 27.0, nor on Linux, and is called for 27.2 and 27.0.1. Each refused grade of `case-069`'s subject ends with every subject-running check `network_unverifiable` and exit 4.
- **The sentinel.** A sentinel `bin/subject` writes a file when it runs. A positive control runs it directly and sees the file. Each refused grade leaves no file.
- **The wiring guard:** no untagged test file names the production builder.
- **The resolver:**
  - QS7's order;
  - two settings with distinct names, both present;
  - the bare binary's setting not applied to `account`;
  - a key whose names differ from the merge;
  - a computation's allow-list-only environment;
  - a token inserted by another token's value left unscanned;
  - a link in the seed's name resolved once, by planning;
  - E-55's in-place path;
  - a capture path.
- **The parameter table:** `SUBJECT` and `SUBJECT_COPY` pinned.
- **The digest comparison:** the pure function behind QH8's planned-digest check.
- **The architecture row**, and **QE9's tier row**.

**macOS tests** (codex writes them, the main session runs them, KTD19):
- PR15a's suite, unchanged, at PR16a's head.
- Through `grade.Run` with the production builder:
  - the planted secret's real read, with its read control;
  - a computation reading its seed file and a capture;
  - a binary changed after planning, decided `harness_fault`;
  - QE20's cleanup.
- One released `pql grade` of `case-069`, built from source as PR16b's mode builds it, compared under QE19. PR16b repeats it.
- QH9's second self-test run (U16), taken on PR16a's head.

## PR16b: the corpus's macOS mode and the ledger

### The macOS mode (KTD2.9, KTD6)

A new test file in `internal/corpusrunner`, tagged `darwin && macos_evidence` and not `scripted`:
1. It builds the released `pql` with no tags.
2. It builds the `known-good` form with `formtest.Build` and checks its source digest against the recording's `form_sha256` (QT6).
3. It assembles each real case with `caseassembly.Assemble`, and installs the built form at `bin/subject` in place of the sentinel.
4. It runs `pql grade` as `runGrade` does, with the home, the configuration directory and `TMPDIR` outside the subject directory, and a store home of its own for each run.
5. It compares the record with the case's `input.json` under QE19's comparison, the exit code, the whole judge output, and `pql judge`'s re-judgement.

On a system QH1 does not name, it reports every real case as not run, and fails.

Every expected entry in `case-069` and `case-070` is `held`. A grade whose confinement was not applied yields `network_unverifiable`, which is a mismatch, never a pass.

**KTD18's repeat.** Each case runs 25 times and passes only 25 of 25. A repeat that is not evaluated fails. The per-grade time is measured on the first run and stated in the pull request.

**`case-143`** is an anchor. It stays pending until PR17, and the mode requires its predicted ending: exit 70 with QE4's gap.

### The pending list

Today the scripted runner requires the three real cases to stay on `pending.txt`. After PR16b:
- `case-069` and `case-070` leave the list.
- The scripted runner skips a case by `input.verifier == "real"`, and still requires exactly the three.
- The scripted runner also asserts that the real cases on `pending.txt` are exactly `case-143`, a literal. A later change that drops one from the list, or adds one, fails on Linux.
- The macOS mode requires every real case off the list to pass 25 of 25, and every one on it to end as predicted.
- `scripts/predict-ratchet.py` and `scripts/validate-corpus-records.py` keep excluding real cases by verifier, not by the list.

Linux CI cannot prove the two cases pass. That proof is the pull request's macOS evidence, as `AGENTS.md` allows.

### The ledger

U35's verification is that KTD22's list holds only slice e's rules. After PR16b these remain: QE1, QE4, QE5, QE16, QE17, QE19 and QT2. Each has a clause only baselines and anchoring reach. QE19 is the conformance rule itself, and its last cases are slice e's.

Every other rule leaves in PR16a or PR16b. Each has a proof whose first body comment line names it, and a mutation that a named test catches (KTD22). A GR15 rule needs a `macos_evidence` entry whatever else it maps to. A rule with no proof and no stated limit in `CASES.md`'s list goes to the owner, not quietly to a limit.

PR16a's rows are fixed here:

| Rule | Proof | Mutation, and the test that fails |
|---|---|---|
| QH1, QH2 | the gate rows and the sentinel, plus the macOS `case-069` run as `macos_evidence` | a prefix match: `observe.SystemNamed`'s rows; the builder called before the version check: the gate rows |
| QO1 | `internal/decide/decide_test.go` and `pr12_test.go`'s system rows, and the gate rows | ignore `SystemNamed` in level 1: those rows |
| QE9 | the tier row, and the macOS `case-069` record | every target `live`: the tier row |
| QA4 | the resolver rows, and the computation through `grade` on macOS | a rescanning substitution: the unscanned-token row; a seed link resolved again by the source: the planning row |
| QE20 | the cleanup test through `grade` on macOS | `NewCopies` rooted outside the workspace: the recorded-paths assertion |
| QH9 | the macOS grade tests, and U16's second run | skip the suite on a named version: the macOS grade tests |
| QH17 | the parameter-table row, and U31's macOS tests | `SUBJECT` set to a decoy: the parameter-table row |
| QE18 | the planted canary through `grade` on macOS, masked in the record and the scorecard | an unregistered canary: that test |

**PR16b's rows** are not fixed here, because each depends on what the macOS mode's records show. PR16b's first commit is a ledger note naming, for each remaining rule, its proof and its mutation. It is reviewed before PR16b's code is written. The rules are:
- QA1, QA6, QA7, QS6, QS9, QE8, QE10, QH4, QH5, QH6, QH21, QH24, QO3, QT1, QT3, QT4, QT6, QP6, QP8, QP12 and QP13;
- QH10, QH11, QH12, QH13, QH15, QH16, QH18, QH20, QH22 and QH23, from the existing U28 and U31 macOS tests entered as `macos_evidence`;
- QH19, QH28 and QP14, as the ledger's first `route` entries naming their stated limits in `CASES.md`.

## Readings the design settled

None is a two-way reading of the sealed text. The design's author and reviewers grepped the sealed folder and the errata for: `arm64`, `Apple silicon`, `architecture`, `x86`, `amd64`, `intel`, `environment`, `declar`, `order`, `{SEED}`, `QH12`, `QS7`, `binary_digest`, `digest`, `changed after` and `between planning`.
- **A computation's environment** is the allow-list only. QH12 builds it "from this allow-list and the subject file's literal declarations (QS7)", and QS7 applies a declaration by command words, which a computation does not have.
- **Environment order** is byte order. QH12 names none, and QT5's keys use byte order.
- **`{SEED}`** names the resolved seed, the only path the profile grants (E-17).
- **Another architecture** on a named version is QH9's failed self-test, not an engine fault. QH1 names versions only, and QO1 never runs a subject without confirmed confinement.
- **A file changed after planning** is QH8's changed copy. No sealed text names another response.
- **The scripted build's `--verifier real`** takes the real path. QT1 restricts the scripted verifier, not the real one.

## Stated limits

- **macOS 27.0.1** is accepted by the exact match but never tested. Evidence comes from 27.2 only (GKD9).
- **An Intel Mac** is never graded. Every check is `network_unverifiable`.
- **Seed and declared files** are read in place by computations. A change to one after planning is not detected. QH8 covers only private copies.
- **The launcher copy** is taken from the file at `os.Executable()`, not from the running image.
- **The released build's real path has no trace.** KTD2.6's served-keys check cannot run on it, so the record, the exit code and the sentinel carry the proof.
