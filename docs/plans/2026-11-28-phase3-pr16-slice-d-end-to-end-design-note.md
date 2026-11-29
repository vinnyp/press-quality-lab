# Design note: PR16, slice d end to end

**Plan group:** `docs/plans/2026-11-24-2115-feat-grade-command-plan.md` PR16. **Unit:** U35.

This note follows the real-producer note, `docs/plans/2026-11-28-phase3-pr15-real-producer-design-note.md`, and its build reviews. Their definitions and controls hold here. Its design review is logged in `docs/agent-reviews/2026-11-28-phase3-pr16-design-note-reviews.md`. Erratum E-58 (owner ruling, 2026-11-28) is part of it.

## Delivery: two pull requests

After PR15, the darwin `observe.Source` exists and parity has proved it against every recording. But `pql grade` still never runs a subject. `ReleasedSource` reports no verified system, so every required check is `network_unverifiable` (KTD21, E-15). The group lands as two pull requests, in order:
- **PR16a, the real verifier in `grade`.** The planning output, the production constructor, the resolver and the parameter table, QH1 and QH2, QE9's proof, and QE20 on the real path. It ends KTD21, and its macOS evidence includes one released `pql grade` of `case-069`.
- **PR16b, the corpus's macOS mode and the ledger.** `case-069` and `case-070` 25 times out of 25 on the released build (KTD6, KTD18). Every rule that is not slice e's leaves KTD22's list.

Each has its own build review and macOS evidence. PR17 waits on both.

## PR16a: the real verifier in `grade`

### One host read per grade

Today the product version is read twice: once by `hostFields` for the record's `host` (KTD8), and once by `Source.Controls` for `SystemNamed`. A test that fakes one cannot fake the other, and the two could disagree.

`grade` reads the host facts once, before any source is built, through a new `Dependencies.Host` whose production default is today's `hostFields`. It returns a typed value: the operating system, the product version, the build and the architecture. The record's `host` keeps its three schema fields, and the whole value goes to the source. `Source.Controls` stops reading the sysctl.

The architecture QH9 cares about is the self-test programs' own, so it comes from `GOARCH`, not from the record's `arch`.

### What planning hands the source

`plan.Plan` holds no binary path, no digest, no resolved seed and no literal values, so a source built from it would resolve links a second time. Planning instead produces one value, `grade.Planned`, that the source consumes and never re-resolves:
- the canonical binary path and its digest, or none when the binary is a placeholder (QS5, as in `case-060`);
- the canonical seed directory, after E-17's resolution, or none when `seed` is null;
- each relative computation executable's canonical path and digest;
- each declared file's canonical path;
- the parsed subject file, for literal environment values;
- the plan itself.

`collect` copies each seeded home from `Planned`'s seed directory, not from the subject file's text, so the seed is resolved once.

The host facts and the launcher, the canonical `os.Executable()`, travel beside it. Every path is canonical, because `NewCopies` and `Copies.Start` refuse any other (the `/var` lesson from PR15a's build review), and because `throwaway.CopyExecutable` opens with `O_NOFOLLOW`.

### The version gate (QH1, QH2)

`confine.NewSource` is untagged and holds the one gate. If the system is not darwin, or `observe.SystemNamed` refuses the product version, it returns a refusing source and calls nothing else. Otherwise it calls the darwin builder it was given.

The refusing source's `Controls` reports the gate's own `SystemNamed`, with `ConfinementApplied` false, and starts nothing: no QH6 probe, no self-test, no calibration. Its `BeforeHome` and `Observe` refuse with exit 70, as `ReleasedSource` does today. Level 1 then decides every required check `network_unverifiable`, and the run reaches the judge (QH1, E-15). QH2 says the engine checks the version "before any check runs", and QH1 never grades on another system, so nothing on such a system needs the sandbox.

The match stays exact. `observe.SystemNamed` already refuses prefixes such as 27.20 and 27.2.1, and its rows stay.

### The darwin builder

The builder runs only past the gate. It:
- builds the grade's `Copies` from the canonical binary, and a separate controls `Copies`, as the PR15a fixtures do. With a placeholder binary there is no subject copy, since QS5 runs nothing. Every subject check is decided at level 2 (`placeholder_unfilled`) and none is served. The grade's `Copies` then comes from a new launcher-only constructor. The controls `Copies` is built as always. `Copies.Unchanged` skips the absent subject copy, and `Start` on a subject invocation with no subject copy is an engine fault, never a quiet `CopyChanged`. The self-test's `SUBJECT` and `SUBJECT_COPY` name an existing empty stand-in file in the control workspace: no self-test witness reads it, and `Arguments` needs no change for those two;
- copies every relative computation executable now, not at first use. `Copies.startWith`'s copy on first use is removed, and an executable it does not hold is an engine fault. Once copies are made up front, `Copies.Unchanged` would fold every computation's copy into the grade-wide fact, which fails too much, as below;
- records each copy's planned digest as the digest it must keep. A copy whose bytes differ from the plan's is changed from the start, and QH8's check before each use then fails it.

**What a changed copy fails** (QH8: "the grade's invocations that would use it"):
- the launcher or the subject's copy: `PrivateCopyUnchanged` is false, and every subject invocation is `harness_fault`, as today;
- a computation's copy: only that computation's runs. `Copies.Start` returns a run with `CopyChanged` for it without starting anything, and level 5 decides each check that uses it `harness_fault`. `Copies.Unchanged` covers the launcher and the subject's copy only.

A file that changed after planning is QH8's changed copy. Nothing in the sealed text treats it differently.

**A system executable that does not exist** (E-23) is not an engine fault. Today two places refuse it before launch: `Copies.Start`'s `resolvedSystemExecutable` and `Arguments`' canonical check of `BIN`. Both change:
- when the path under `/bin` or `/usr/bin` does not exist, `Start` passes it unresolved, in place. `resolvedSystemExecutable` decides that: ENOENT or ENOTDIR on any component means absent, so `/usr/bin/nosuch/tool` and `/usr/bin/true/x` are absent too;
- `Arguments` lets `BIN` be absent for an in-place system executable. Its `BIN_PARENT` is then the deepest of its ancestors that exists as a directory, canonicalised: `/usr/bin` for both `/usr/bin/nosuch/tool` and `/usr/bin/true/x`. Every directory parameter stays a real canonical path, and none grants more than `BIN_DIR` and `USR_BIN_DIR` already do.

The launcher then cannot start it, and the run ends as the computation's failure under QA6. `DECLARED_n` never holds a system executable: `BIN_DIR` and `USR_BIN_DIR` already grant it (E-55).

**The second guard.** The darwin source's `BeforeHome` and `Observe` refuse unless its controls were reported with `SystemNamed`, `ConfinementApplied`, `SelfTestPassed` and `PrivateCopyUnchanged` all true. They do not require `KnownFastWithin` or `ReadCalibrationMoved`: QO4 and QH26 let a grade observe without those, and only change what a run proves.

### The wiring

- `Dependencies` has one source hook, which takes `Planned` and the run's workspace. `SourceInWorkspace` and the default `Source` are removed, and so is `ReleasedSource`. A grade with no hook is an engine fault.
- `cmd/pql` chooses the hook by verifier. The two source-selector files KTD11 allows stay `grade_released.go` and `grade_scripted.go`, and both import `internal/confine` for the shared real hook. `grade.go` imports neither. `TestModuleSource` counts `hidden.go`, KTD14's hidden launcher, as a selector today. It changes to leave out a file whose only uses of `internal/confine` are the hidden-mode entry points, checked by identifier rather than by file name. A `hidden.go` that also selected a source would still count. The scripted build's `--verifier scripted` keeps the scripted source. `--verifier real`, in either build, takes `confine.NewSource` with the production darwin builder, so a binary has one real path.
- **Only `cmd/pql`'s production dependency function passes the production darwin builder,** and an untagged test never starts `sandbox-exec` on the owner's Mac (KTD19). A name check is not enough: untagged `cmd/pql` tests already call `run` with the production dependencies. So the builder is a value in the dependencies, nil unless `main` sets it:
- `main` calls a `cmd/pql` function defined in the two selector files, so `main.go` imports nothing new and the import guard's count stays two;
- `run` alone, as every untagged test calls it, leaves the builder nil;
- the untagged gate in `confine.NewSource` returns the refusing source for a nil builder, whatever the host;
- a `macos_evidence` test passes the builder as a value to its own dependencies, never through process state, so nothing leaks into the untagged tests the same `go test` runs.

Production code imports no `testing` package. Tests that build the binary and run it never grade a valid subject; a guard row lists them and fails if one does.
- The anchor branch builds its source the same way and still ends at QE4's gap. PR17 removes only the gap.
- `cmd/pql/source_release_test.go` flips. Both darwin binaries, released and scripted, must now hold the darwin source's methods, `(*Source).Controls` and `(*Source).Observe`, and the production builder. A symbol check on `confine.NewSource` alone would be brittle, because the compiler may inline it. They must still hold none of `collect.Serve`, `CollectWithOptions`, `NewSourceForTest` or `SourceControlsForTest`.

### The resolver

The resolver turns a key and its `Spec` into a `confine.Invocation`. PR15b's `parityResolver` is test-only and is not reused. The production resolver is an untagged file in `internal/confine`, so its Linux tests run in the gate (U28's untagged builders).

**A subject invocation:**
- `Words`, the offline arguments and the environment names all come from the key, in QS7's order. The key already holds none for a discovery request, which QS7 never gives an offline setting, so the resolver adds nothing to it.
- Only the values are looked up, for the names the key holds. QS7 applies a setting when it lists the invocation's command, and several settings may apply with distinct names. `plan` already finds the command by its longest prefix and merges every setting whose `applies_to` names it. One untagged function in `internal/plan` now returns that merge's arguments, names and literal values, and both `plan` and the resolver use it. `plan` hashes the values (QE2), and the resolver keeps them literal.
- A name the key holds with no value in the merge is an engine fault.
- `Env` carries those declarations, with names in byte order, as QT5's key orders them. `Start` adds QH12's allow-list itself, as today. QH12 names no order. `confine.Environment`'s comment about subject-file order is corrected.

**A computation:**
- `Executable` is the canonical path under the subject directory, and `Copies.Start` maps it to its private copy. An absolute path under `/bin` or `/usr/bin` runs in place (E-55).
- Its other arguments take QA4's three tokens through `decide.Substitute`. That is the one implementation: a single pass that never rescans inserted text. The parity resolver's sequential `ReplaceAll` would rescan.
- `{SEED}` is `Planned`'s canonical seed directory, and `{SUBJECT_DIR}` the canonical subject directory (E-24). The profile's `SEED_n` and `DECLARED_n` lines name the same canonical paths, so a computation reads the paths its arguments name.
- `{CAPTURE:<step>}` is the capture file `collect` wrote in the scratch home. E-25's grammar governs the token.
- `Env` carries no declarations, so the computation gets the allow-list only. QS7 applies a setting by command words, and a computation has none, which QT5's key states: "`offline_args` and `env` empty".
- `DECLARED_n` holds a relative executable's canonical path and each declared file's, from `Planned`, as the parity replay proved. `SEED_n` holds every seed file that is not a directory, and is empty when `seed` is null. A computation that names `{SEED}` when `seed` is null rejects the subject file under QA4 with exit 2, before collection (E-58), so the resolver never meets one.

### The parameter table

The profile's fixed parameters exist today only in test helpers:
- for every invocation: `ROOT`, `RUNTIME`, `VOLUME`, the devices, the zone files, `SERVICES` and `PROTOCOLS`;
- for a computation, also: `BIN_DIR`, `USR_BIN_DIR`, `TTY_DEVICE`, `SUBJECT` and `SUBJECT_COPY`.

`Arguments` fails closed on a missing parameter but accepts a wrong one. A `SUBJECT` naming a decoy, as `controlFixture` does, passes every U31 test while defeating QH17.

PR16a adds one untagged production builder for the table. The resolver and `RunControlSuite`'s subject and computation bases both use it, because QH9 runs the self-test "under the grade's own confinement". A Linux row asserts that `SUBJECT` is the canonical binary and `SUBJECT_COPY` its private copy. The test helpers' copies of the table are removed.

### A self-test that cannot run

`RunControlSuite` returns an untyped error on any architecture but arm64, and `Controls` turns that into exit 70. The spike proved arm64 only. The check moves to an untagged helper in `internal/confine/controls.go`, which takes the architecture and returns a typed `ErrSelfTestUnsupported`. On a named version that error counts as QH9's failed self-test: every required check is `network_unverifiable` (QO1), and the run reaches the judge. Any other error that keeps the suite from starting, such as a workspace it cannot write, stays an engine fault with exit 70.

The helper also maps that error to `SelfTestPassed: false`, and `Source.Controls` calls it.

**A failed self-test names its witness.** When `SelfTestPassed` is false, standard error carries one line for each failing program: its profile, its name and its end facts. The facts are kept for diagnosis already. PR15b's replay saw one such failure, under load, in about 30,000 runs, and could not reproduce it. Without the line, a recurrence would stay undiagnosed. The gate gains a darwin/amd64 build and vet step, so the path compiles, and a Linux row proves the helper.

### QE9's tiers

`record` already writes `live` and `offline` from each key whenever the run is not scripted. PR16a proves them in two ways:
- a Linux row grades `case-069`'s subject with the scripted source serving the recorded `known-good` runs, and `Scripted: false`. It compares every target's and every piece of evidence's tier with `case-069`'s `input.json`;
- the macOS record of `case-069` below, and PR16b's.

### QE20 on the real path

A `macos_evidence` test grades a synthetic subject through `grade.Run` with the production builder, and one check is killed by the confinement. During the run, a hook on `Dependencies` records every home, scratch directory, private copy and launcher copy as it is made. It is nil in production, and the release symbol check forbids any test-only export behind it. Afterwards each recorded path is absent, and so is the run workspace.

### Tests

**Linux-runnable tests** (codex writes them, the gate runs them):
- **The gate.** With a fake darwin builder, the builder is not called for 27.1, 27.20, 27.2.1 or 27.0, nor on Linux, and is called for 27.2 and 27.0.1. Each refused grade of `case-069`'s subject ends with every required check `network_unverifiable`, including those that run nothing (E-15), and exit 4.
- **The sentinel.** A sentinel `bin/subject` writes a file when it runs. A positive control runs it directly and sees the file. Each refused grade leaves no file.
- **The wiring guard:** with a faked darwin 27.2 host and a nil builder, `NewSource` returns the refusing source; `run` on a valid subject leaves the builder nil.
- **The resolver:**
  - QS7's order;
  - a discovery request, `account --help`, against a subject whose `account` and bare-binary settings declare environment names: no declared value is added;
  - two settings with distinct names, both present;
  - the bare binary's setting not applied to `account`;
  - a key name with no value in the merge;
  - `seed: null`;
  - a computation's allow-list-only environment;
  - a token inserted by another token's value left unscanned;
  - a link in the seed's name resolved once, by planning;
  - E-55's in-place path;
  - a capture path.
- **The parameter table:** `SUBJECT` and `SUBJECT_COPY` pinned, through the untagged assembly that feeds the table from `Planned` and the copies' paths as plain strings, so a wrong path at the call site fails too.
- **`Arguments`' absent parameters:** `BIN` for an in-place system executable. Every other absent parameter still refuses.
- **`resolvedSystemExecutable`'s absent branch:** a missing last component, a missing middle directory and a path through a regular file.
- **The seed link:** re-pointed after planning and before collection, the computation's `{SEED}` and every `SEED_n` still name the planned target.
- **E-58,** in `internal/subject/rules.go` beside QA4's other rejections: `{SEED}` anywhere in `argv[1:]`, with `seed` null, exits 2. No other QA4 token can hold `{SEED}`, since capture names exclude braces, so a substring test is `Substitute`'s grammar. `argv[0]` is not rejected.
- **The digest comparison:** the pure function behind QH8's planned-digest check.
- **A placeholder binary:** the builder's copy and parameter plan is an untagged pure function, and a row shows it asks for no subject copy and the reserved absent `SUBJECT`.
- **The second guard's predicate:** each of the four facts false refuses, and `KnownFastWithin` or `ReadCalibrationMoved` false does not.
- **The architecture row**, and **QE9's tier row**.

**macOS tests** (codex writes them, the main session runs them, KTD19):
- PR15a's suite, unchanged, at PR16a's head.
- Through `grade.Run` with the production builder:
  - the planted secret's real read, with its read control;
  - a computation reading its seed file and a capture;
  - a binary changed after planning, decided `harness_fault`;
  - a computation executable changed after planning, failing only that computation's checks;
  - a placeholder binary, reaching `placeholder_unfilled` with exit 4, as `case-060` expects;
  - a missing `/usr/bin` executable, ending as the computation's failure (QA6);
  - a computation trying to read the canonical binary and its private copy, killed (QH17);
  - a failing self-test through `Source.Controls`, decided `network_unverifiable` (QH9);
  - QE20's cleanup.
- One released `pql grade` of `case-069`, through the macOS mode's test file, which lands in PR16a running each real case once. PR16b raises it to 25 repeats and adds `case-070`.
- QH9's second self-test run (U16), taken on PR16a's head.

## PR16b: the corpus's macOS mode and the ledger

### The macOS mode (KTD2.9, KTD6)

A new test file in `internal/corpusrunner`, tagged `darwin && macos_evidence` and not `scripted`:
1. It builds the released `pql` with no tags.
2. It builds the `known-good` form with `formtest.Build` and checks its source digest against the recording's `form_sha256` (QT6).
3. It assembles each real case with `caseassembly.Assemble`, and installs the built form at `bin/subject` in place of the sentinel.
4. It runs `pql grade` as `runGrade` does, with the home, the configuration directory and `TMPDIR` outside the subject directory, and a store home of its own for each run.
5. It compares the record with the case's `input.json` under QE19's comparison, the exit code, the whole judge output, and `pql judge`'s re-judgement. It runs U18's agreement check on each repeat, and requires `judge_rejected` false.

It asserts that the real cases it finds are exactly `case-069`, `case-070` and `case-143`, and that each case off the list completed all 25 repeats.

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
| QH1, QH2 | the gate rows and the sentinel, plus the macOS mode's `case-069` run as `macos_evidence`. QH2's second sentence, a profile the system rejects, keeps `TestClassifyProbe` and `TestLauncherConfinementProbe`. Each `macos_evidence` function cites its rule in its name, doc comment or `t.Run` name, as `gr15-rules.txt` requires | a prefix match: `observe.SystemNamed`'s rows; the builder called before the version check: the gate rows |
| QO1 | `internal/decide/decide_test.go` and `pr12_test.go`'s system rows, and the gate rows | ignore `SystemNamed` in level 1: those rows |
| QE9 | the tier row, and the macOS mode's `case-069` record | every target `live`: the tier row |
| QA4 | the resolver rows, and the computation through `grade` on macOS, beside the existing executable, capture and E-52 rows in `internal/subject` and the cut-capture row in `internal/decide` | a rescanning substitution: the unscanned-token row; a seed link resolved again by the source: the re-pointed seed row |
| QE20 | the cleanup test through `grade` on macOS, beside the existing run-directory and sweep tests | `NewCopies` rooted outside the workspace: the recorded-paths assertion |
| QH9 | the failing self-test through `Source.Controls`, and U16's second run | skip the suite and report a pass: the failing self-test row |
| QH17 | the parameter-table assembly row, and the macOS computation killed reading the binary | `SUBJECT` set to a decoy at the call site: the assembly row |
| QE18 | the planted canary through `grade` on macOS, masked in the record and the scorecard | an unregistered canary: that test |

**PR16b's rows** are not fixed here. Many depend on what the macOS mode's records show, and the rest map existing tests whose mutations must be run again. PR16b's first commit is a ledger note naming, for each remaining rule, its proof and its mutation. It is reviewed before PR16b's code is written. The rules are:
- QA1, QA6, QA7, QS6, QS9, QE8, QE10, QH4, QH5, QH6, QH21, QH24, QH28, QO3, QT1, QT3, QT4, QT6, QP6, QP8, QP12 and QP13. QH28 is proved by its cases, `case-018` and `case-019`, and by the harness-read tests, not as a limit;
- QH10, QH11, QH12, QH13, QH15, QH16, QH18, QH20, QH22 and QH23, from the existing U28 and U31 macOS tests entered as `macos_evidence`;
- QH19 and QP14, as the ledger's first `limit` entries, each naming its bullet under `CASES.md`'s "Not expressible as a case".

## Readings the design settled

None is a two-way reading of the sealed text. The design's author and reviewers grepped the sealed folder and the errata for: `arm64`, `Apple silicon`, `architecture`, `x86`, `amd64`, `intel`, `environment`, `declar`, `order`, `{SEED}`, `QH12`, `QS7`, `binary_digest`, `digest`, `changed after`, `between planning`, `placeholder`, `seed` and `does not exist`.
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
