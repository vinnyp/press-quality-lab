# Peer-review gate — phase 3 PR16 design note, slice d end to end (2026-11-28)

**Mode:** design.

**Reviewers:**
- peer-architecture-reviewer, because the seam between `grade`, the production darwin source and the resolver is the core of PR16a;
- a different-model review on agy (gemini-4-argon-high). Its first two attempts passed the dispatcher's 15-minute bound and were killed with no result, so it ran on the revised note with a 30-minute bound.

## Round 1 (note at 7edbb20, architecture)

**Verdict:** no Blocker, six Majors.

| # | finding | verify | disposition |
|---|---|---|---|
| 1 | "The one setting whose command words prefix the invocation's words" contradicts QS7, which applies several settings with distinct names. A valid subject with two settings on one command would exit 70 | Confirmed against QS7, `plan.offline` and the parity resolver | Names from the key; values from `plan`'s merge through one shared function |
| 2 | `plan.Plan` lacks the binary path, its digest, the resolved seed and literal values, so the source would resolve links a second time | Confirmed against `plan.go` and `inputs.go` | `grade.Planned`, which the source consumes and never re-resolves |
| 3 | Computation executables are copied lazily by path and never compared with their planned digest | Confirmed against `Copies.startWith` | Every copy made up front and pinned to its planned digest |
| 4 | The profile's fixed parameters exist only in test helpers, and a wrong `SUBJECT` passes every U31 test while defeating QH17 | Confirmed against `arguments.go` and the fixtures | One untagged production builder, shared with the self-test, and a row pinning `SUBJECT` and `SUBJECT_COPY` |
| 5 | The version rows cannot catch their named mutations on Linux, and an untagged test would start `sandbox-exec` on the owner's Mac (KTD19) | Confirmed by reading the launcher's fast mode and `pipeline_test.go` | One untagged gate in `confine.NewSource`, with a fake builder in the Linux rows |
| 6 | PR16a would end KTD21 without running the released binary's real path on macOS | Confirmed | PR16a's evidence includes one released `pql grade` of `case-069` |
| 7 | Minors: two source hooks, the digest mismatch's reading, the darwin source's second guard, the Linux digest row, the QE20 test, another architecture, the pending list's Linux check, the ledger's attributions | Confirmed | Each fixed in the note |

## Round 1b (note at 2a1d165, agy)

**Verdict:** two Blockers, five Majors. Its typo finding quoted text the note does not hold, and was disregarded.

| # | finding | verify | disposition |
|---|---|---|---|
| 8 | Discovery keys hold no offline names (QS7, QD2), so asserting the merge's names equal the key's would fault every help request on a subject with environment settings (Blocker) | Confirmed against `plan.SubjectKey` | Values looked up only for the names the key holds |
| 9 | A placeholder binary (QS5, `case-060`) on a named version would fault in the builder (Blocker) | Confirmed against `case-060` | No subject copy for a placeholder |
| 10 | Copies not pinned to the planned digest; a changed computation copy failing the whole grade, against QH8; the lazy copy and the executable's key | Confirmed against `process_darwin.go`, `level5.go` and `discovery.go` | Planned digests; `Copies.Unchanged` narrowed to the launcher and the subject's copy; the lazy copy removed |
| 11 | A missing `/usr/bin` executable (E-23), declared files' canonical paths, `seed: null`, and the seed copied from the subject file's text | Confirmed | Each added to `Planned` and the resolver |
| 12 | The second guard's predicate, the host's operating system, and the architecture check living only in darwin files | Confirmed | Four named facts; a typed host; an untagged helper |
| 13 | A third `internal/confine` importer in `cmd/pql` trips `TestModuleSource` | Confirmed against `importguard_test.go` | The two selector files import it; the guard leaves out the hidden launcher |
| 14 | QH28 cannot be a `limit` entry: `CASES.md` lists it under no "Not expressible" bullet, and cases 018 and 019 cover it. QH9's mutation could pass | Confirmed against `CASES.md` and `ledger_test.go` | QH28 proved by its cases; QH9 by a failing self-test row |
| 15 | Minors: the macOS mode's case list and agreement check, the release symbol checks | Confirmed | Each fixed |
| 16 | `{SEED}` when `seed` is null has no rule | Confirmed by grep of the sealed folder and the errata; no case does it | Put to the owner, who ruled E-58: the subject file is rejected under QA4 |

## Round 2 (delta, 2a1d165 to b4f4ef8, architecture)

**Verdict:** no Blocker, three Majors.

| # | finding | verify | disposition |
|---|---|---|---|
| 17 | A missing `/usr/bin` executable is still refused before launch by `Copies.Start` and `Arguments`, and the Linux row cannot reach either | Confirmed against `executable.go` and `arguments.go` | Both changes named; macOS row |
| 18 | The placeholder design needs a parameter `Arguments` refuses and a `Copies` constructor that does not exist | Confirmed | A launcher-only constructor; macOS row |
| 19 | A name check does not keep untagged tests off the production builder: they already call `run` with the production dependencies | Confirmed against `subject_warning_test.go` | The builder is a value only `main` sets |
| 20 | Minors: the QH17 call site, the seed relink row, where E-58 lives, the macOS mode's file in PR16a, the gate over the whole required set, the import guard's exemption by name, the QE20 hook, the `Env` wording, the refusing source's `SystemNamed` | Confirmed | Each fixed |

## Round 3 (confirmation, b4f4ef8 to b3cd649, architecture)

**Verdict:** no Blocker or Major. All three Majors resolved.

| # | finding | disposition |
|---|---|---|
| 21 | Arming from `main` could add a third `internal/confine` importer, leak under the evidence tag, and prove nothing on Linux | The builder is a value set through the selector files; evidence tests pass it as a value; the nil check is in the untagged gate |
| 22 | "Only in the self-test's base" names no signal for an absent `SUBJECT` | An existing empty stand-in file; `Arguments` unchanged for those two |
| 23 | A missing middle directory under `/usr/bin` still faults | ENOENT or ENOTDIR on any component means absent; Linux row |
| 24 | Which `Copies` is launcher-only was ambiguous | The grade's, for a placeholder; the controls `Copies` unchanged |
| 25 | Nits: E-58's grammar, and the assembly's input on Linux | Fixed |
