# Conformance collection specification 1.1: findings

This note records where version 1.1 of the conformance collection specification gives a wrong or unreachable verdict for a real subject, or leaves a natural subject file or computation without a diagnosis. Phase 4 of the engine plan, the first conformance grade of a real printed CLI, found them (`docs/plans/2026-12-01-1815-feat-first-real-conformance-grade-plan.md`, FR22).

It changes nothing. The files in `conformance-collection-1.1/` are sealed and are not edited, and no entry here corrects, rules on or adds to a clause. This note is separate from the errata note that QE1 names for version 1.1, and no entry here is an erratum. A finding that changes what a conforming engine must do is fixed only by a new specification version, which the owner ratifies (QE1).

Each entry describes the subject's trait generically and never names the subject, its commands or its data. Defects of the subject itself are recorded privately and are not in this note.

Each entry gives:

- the clauses involved, each checked against the sealed text;
- the subject's trait, described generically;
- what the engine did;
- the effect on the verdict;
- whether it changes a verdict;
- whether it touches judge specification 1.0;
- how it was established: a derivation from the sealed text, or a reproduction on a synthetic subject.

## FN-1. A read that writes its store is never probed for side effects

- **Clauses:** QS6 (`writes`), QP6, QP7, QP8 and QP9 of `collection-rules.md`; `credit-and-routes.md` §1 and §2 (`side-effect-integrity`).
- **The trait:** a store-backed CLI whose ordinary reads open the store read-write and change it on every run, for example a schema step or a learning step that records each query.
- **What the engine did:** it followed the text. QS6 defines `writes: false` as "running the command with its offline settings changes nothing in its home outside the bookkeeping paths", so an honest subject file declares such a read `writes: true`. QP6 runs only declared `safe` commands with `writes: false`, so the store-unchanged probe never runs these reads. The write cannot be left out instead: QP7 rejects a bookkeeping path at or above the declared store, and QP8 counts a write-ahead or journal side file that holds one byte or more as a change.
- **Effect on the verdict:** `side-effect-integrity` is measured only on the commands declared not to write. When few commands are left, a green rests on those few. When none is left, the probe is not observed with `empty_target` (QP1). Only the store-unchanged probe credits the dimension (`credit-and-routes.md` §2), so no authored check can fill the gap. A subject file that declares such a read `writes: false` to bring it into the probe makes a false statement under QS6, so its red is a mistake in the subject file, not a measurement. No verdict the specification can give expresses "a read changed the store".
- **Changes a verdict:** no. The engine gives the verdict the text decides for the file it was given. The finding is that the text cannot reach the verdict the trait calls for.
- **Touches judge 1.0:** no.
- **Established by:** derivation from the sealed text.

## FN-2. Two equal success rules, and only one of them is probed

- **Clauses:** QS6 (`exit_codes`) and QS7 of `collection-rules.md`; QP4; QO5; `credit-and-routes.md` §1 and §2 (`execution`).
- **The trait:** a CLI whose commands exit 0 on success, some of which need arguments or the network to run at all.
- **What the engine did:** it followed the text. QS6 says that when `exit_codes` is `null`, "a run of the command succeeds only by exiting 0", which is the same success rule as `[0]`, and QO5 applies that rule to every other check either way. QP4 runs only a `safe` command "with declared `exit_codes`", so a command declared `null` never enters the declared-exit-code probe, and one declared `[0]` does. QP4 runs the command's declared words with any offline arguments QS7 appends, and the subject file has no field that gives a probe invocation further arguments.
- **Effect on the verdict:** a command that needs arguments cannot succeed when QP4 runs it, so it can enter the probe only to fail it. For such a command, and for one that needs the network, the choice between two equally true declarations decides whether `execution` gets a probe check for it. The honest way to keep it out of the probe is `null`. Its `execution` is then measured only by an authored exit-code check, which the credit table allows.
- **Changes a verdict:** not for a given subject file. Two subject files that differ only in `null` against `[0]` state the same fact and can have different required sets, so they can be graded differently.
- **Touches judge 1.0:** no.
- **Established by:** derivation from the sealed text.

## FN-3. A computation that copies a seed file with `cp` is killed

- **Clauses:** QA4 ("What it may read"), QA6 and QO6 of `collection-rules.md`; QH11's template, its computation file block, and QH16 of `confinement.md`; `confinement.md` §8 (stated limits); the next action for `computation_failed` in `collection-contract.md` (QE12).
- **The trait:** a computation, the subject file author's own program, that copies a seed file into its scratch directory with the system's `/bin/cp` before reading the copy. It is a natural way to write a computation, and it does not depend on the subject.
- **What the engine did:** it ran the computation under the computation's confinement. The confinement ended `/bin/cp` with `SIGKILL`; the computation's standard error showed only the shell's "Killed: 9" line for the `cp` command. Under QO6 and QA6 the check was not observed with `computation_failed`. A twin that copies the same file with `/bin/cat "$1" > ./copy.json` ran and its check held.
- **Why the text allows it:** QA4 lets a computation read "each file of the pristine seed by its path". The computation file block grants `file-read-data` on each seed file, while the template refuses `file-read-xattr` and `file-clone` with a kill for every path the profile does not grant more widely. macOS `/bin/cp` copies a file's extended attributes by default. The text does not say which ways of reading or copying a seed file a computation may use, and §8 names `/bin/sh` here-documents among the operations that kill a computation but says nothing of `cp`. The next action for `computation_failed` says to remove "anything its confinement refuses", without naming the operation.
- **Effect on the verdict:** the check is not observed, so its dimension reads HARNESS unless a check there failed (judge rule D4), and the run cannot be green while the check is required. No wrong green or red results. The cost is a gap whose cause a computation author has to find without help.
- **Changes a verdict:** no. A computation that reads the seed file without copying its attributes gives the measured result.
- **Touches judge 1.0:** no.
- **Established by:** first observed while writing computations for a real subject, then reproduced on the synthetic subject. The reproduction built the `form_known_good` form of `testdata/collection-subject` and gave it a copy of the known-good subject file (`conformance-collection-1.1/subjects/known-good/`) and seed, with one runbook step of `list --json` and three `row_count` checks on `/widgets`. Each check's expected value was a computation given `{SEED}/data.json`:
  - `/bin/cp "$1" ./copy.json && grep -c '"name"' ./copy.json` was killed and not observed with `computation_failed`, in each of three grades;
  - the same with `/bin/cat "$1" > ./copy.json` held, in each of three grades;
  - the same with `/bin/cp -X`, which does not copy extended attributes, held, in each of two grades.

  The grades ran with `pql grade` at commit bb130b8 on macOS 27.2 (build 26B123, arm64), a named release. The seed file carried a system-set extended attribute that could not be removed. The `-X` result is consistent with the template's `file-read-xattr` refusal deciding the kill; the reproduction did not identify the refused operation directly.
