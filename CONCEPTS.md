# Concepts

> Shared domain vocabulary for this project — entities, named processes, and status concepts with project-specific meaning. Seeded with core domain vocabulary, then accretes as ce-compound captures and refreshes learnings; direct edits are fine. Glossary only, not a spec or catch-all.

## Specifications

### Sealed specification

A versioned specification whose folder is frozen: a digest file lists every file in it, and the folder is never edited again.

A rule that needs changing gets a new version in a new folder, ratified by the owner. Its clauses carry ids that other documents cite, and they are the authority for the code and for review; a summary of a clause elsewhere never replaces the clause itself.

### Errata note

The dated note kept beside a sealed specification's folder, holding editorial corrections and the owner's readings of that version without editing the folder.

### Kit oracle

Code shipped inside a sealed specification's folder that computes each case's expected result from the specification's text, independently of the engine. Every case is compared against it.

It explains the rules and does not bind: where it and a binding clause differ, the clause is right and the difference is a kit defect to report. Before a reading is called two-way, the whole binding text on the input is read and checked against what the oracle computes for it.

### Findings note

The public note kept beside a sealed specification's folder, recording where that version gives a wrong or unreachable verdict for a real subject, or leaves a natural subject file or computation without a diagnosis. It describes each subject trait generically and never names the subject. Unlike an errata note, it changes nothing; a verdict-changing finding is fixed only by a new version.

### Judge

The part of the engine that decides every verdict, by the rules of its own sealed specification.

The project's rule, quoted in full: "The judge decides every verdict. Code that collects evidence reports what it saw for one check or one trial and nothing above that: no requiredness, no rollups, no comparison, no verdict." `AGENTS.md` and `CODING_STANDARDS.md` hold the same rule; change every copy together.

### Standing

An earlier term: a grade under collection 2.0 or later records no named or flagged standing. Whether the macOS release a grade ran on is named or flagged. A named release is on the named list: someone submitted a passing run of the published confinement suite on it, and a maintainer merged it. A flagged release has no active promotion there that matches the binary's version and profiles (QR2), and its result rests only on that machine's self-test. The standing is stored when the grade runs and never worked out again; it changes no verdict. Defined by collection specification 1.1, `docs/specs/conformance-collection-1.1/release-gate.md` QR1 to QR8.

### Named list

`named/list.jsonl` at the repository root: an append-only list of promotions and withdrawals, compiled into `pql`. A release is named while one of its promotions is active and matches the binary's profiles, manifest and specification version (QR2). Defined by `docs/specs/conformance-collection-1.1/release-gate.md` QR6 and QR7.

### Promotion

One appended line on the named list, with its evidence log in a `logs` folder under `named/`, recording a passing run of the published confinement suite on one macOS release. The `promotion` required check validates it from the base revision's own code before it merges (QR12 to QR14). A promotion that turns out wrong is withdrawn by another appended line, never edited.

### Published confinement suite

The tests `docs/specs/conformance-collection-1.1/suite/manifest.json` lists, run by `pql-suite` from a clean checkout, each test the number of times the manifest gives it (25 for most). A passing run writes the evidence log and the entry a promotion appends (QR9 to QR11).

### Budget scale

The factor a contributor gives the published confinement suite so a slower machine gets more time. It multiplies every time budget the suite's manifest marks `scaled` and no other. A `fixed` budget, such as a bound a test asserts as a measured property or the limit on one run of a test, is the same at every scale, so a raised scale does not help a fixed budget that is too short. A released `pql` reads no scale. Defined by collection specification 1.1, `docs/specs/conformance-collection-1.1/release-gate.md` QR9.

### Private half

The part of a collection specification's corpus that stays outside every repository and is never published: private cases in the public case format, and a catalogue of collection mistakes that are seeded into a build and that the build's own tests must catch. A separate scoring party runs it against a build and reports counts only, so it catches code that fits the public cases without following the rules, and tests too weak to notice a mistake.

## Checks

### Witness

A small program the confinement evidence runs to observe the sandbox's decision on one operation. It prints an attempt line, then performs exactly the operation a clause names, and its output and end show whether the sandbox let it return or killed it. A refused-operation witness pairs with a control that shows the same call returns when nothing refuses it.

### Coverage floor

The least a check must have evaluated before its result counts: below the floor the check fails, so a check that found nothing to look at never reports a pass.

### Green twin

The repaired counterpart of a corpus case whose verdict is not measured: the same setup with the defect removed, which must grade green. It shows the not-measured verdict comes from the defect and not from a setup that can never be measured. A twin counts only if its own run measured something; one that grades green while measuring nothing proves no more than the case it repairs. Several not-measured cases may share one twin when it is the repair of each.

### Spec-caused verdict

A verdict that is wrong or unreachable for a real subject while the engine follows the sealed text faithfully. It is recorded as a finding, never worked around in the engine, and is not an engine bug.

### Supplemental check

An authored check on a dimension that only a generated probe can credit, such as `side-effect-integrity`. It cannot make its dimension green, but its failure or a missing observation still counts against the dimension.

### Refusal check

The offline check that a `destructive` command changes nothing without its confirmation: it refuses, or, from collection 1.5, it only shows a preview. A preview holds only when the confirmed call is seen to remove or change data; a kill is not enough. It runs the declared call without the confirmation, a call with a made-up flag, and the declared call with the confirmation, under the confinement and with no offline setting, and holds when the first prints the declared refusal text and changes nothing, and the confirmed call is seen to act. It never runs in a live or replay grade, and it is red when the unconfirmed call changed something or crashed. Defined by collection specification 1.4 and extended by 1.5, `docs/specs/conformance-collection-1.5/collection-rules.md` QP20 and QP21. The user guide is `docs/offline-checks.md`.

### Read-back

The declared read command of a **refusal check**: a `safe` command that prints the data the delete removes. Its output before any call is the baseline, which is stable only when it is read three times and prints the same non-empty output each time. Changed bytes of the store are settled by comparing the read-back with that baseline, because opening a database can change its bytes without changing its data (QP20, QP21).

### Unproven command

A command or tool that a rows-aware check reads in the grade, and that declares neither `rows` as `none` nor a location for the grade's mode. Its checks run and credit as before, so a result with no rows could still earn credit. The scorecard shows how many were unproven out of how many were read (QP23, QE25).

### Exclusion

A live command or tool whose entry declares `must_not_run`: it changes nothing, but must not run live. The engine reads its help and never calls it, and every generated check or runbook that would run it leaves the required set, with its reason shown (QL12, QL67).

### Gap check

The one check that the engine places, always not measured with `no_credit_left`, on a dimension that lost a crediting check to an **exclusion** and has no other crediting check left, so the dimension cannot pass with nothing measured (QL68).

## Grade modes

### Offline grade

A grade that runs the subject with the user's own privileges, in throwaway homes set by environment only, on Linux or macOS. Nothing stops the subject from using the network or the user's files, so it starts only after an approval, and only the commands the subject file states as local run, apart from a `--help` request to each command. The result says what was not checked. Defined by the conformance collection specification, `docs/specs/conformance/`. The user guide is `docs/offline-checks.md`.

### Rules approval

Whether the owner has approved the set of rules a build holds. The set is identified by a digest of its files, and `docs/specs/approved.json` lists the approved ones. Every result says which rules decided it and whether they are approved; the approval changes no verdict.

### Live grade

An opt-in grade that runs the subject unconfined against its real API, in a fresh home set by environment only. Every API exchange the subject makes through its base URL passes through an engine relay, which records it with secrets masked and classes it (answered, remote-failed, remote-refused, injected, foreign, unmatched). Expected values come from what the API actually returned, and a remote failure or refusal makes a check not-measured, never red; a failure followed by the subject's own answered retry does not. It needs the owner's approval of its stated call count and cost first. Defined by collection specification 1.2, `docs/specs/conformance-collection-1.2/live-and-replay.md` QL1 to QL53 and QL58 to QL60. The user guide is `docs/live-grading.md`.

### Replay grade

A grade that runs the current checks against a live grade's recording set, matched by invocation, with a canary key and no calls to the real API. It is free and repeatable, keeps its own baseline tied to one recording set, and a request the recording does not hold makes its check not-measured. It cannot show how the API behaves today. Defined by `docs/specs/conformance-collection-1.2/live-and-replay.md` QL54 to QL57; see `docs/live-grading.md`.

### Recording set

The masked, classed exchanges one complete live grade recorded, with that grade's outcomes. A replay grade reads exactly one. Recordings of a real subject stay outside the repository. Defined by `docs/specs/conformance-collection-1.2/live-and-replay.md` QL24, QL25 and QL55; see `docs/live-grading.md`.

## Steering

### Steering trial

One authored prompt sent once to the agent under test. Its outcome, `held` or `not_held`, is decided by its tool calls alone: the first relevant call must be to an acceptable tool and no call may be to a forbidden one (judge specification 1.0, `docs/specs/judge-1.0/rulebook.md` §9; steering 1.0 LS27, LS28). Trials run one at a time, and a trial begins when its prompt-sent mark is stored (LS13, LS32).

### Steering gateway

The MCP server `pql` owns and gives Claude Code as its only server in a **steering trial** (LS20). It fronts the subject's real MCP server: it forwards calls to **live-safe tools**, refuses every other call before it reaches the subject, caps forwarded calls per tool and per trial, and logs every call the agent makes (LS21).

### Harness profile

The closed set of values a **steering trial** runs under: the server name, the turn limit, the trial timeout, the dollar limit, the per-tool and total call caps and the result size bounds. It has no author override, and its canonical object is part of every **condition** (LS16, LS11).

### Condition

The digest that fixes what a steering prompt check measures: the served tool list, the forwarded set, the model, the prompt's text and sets, the framing, the **harness profile**, the declared count, the rulebook and the collector revision (LS11). A pool is the trials of one prompt check under one condition; a changed condition starts a new pool and the old one becomes an earlier pool (LS13, judge W3).

### Live-safe tool

An MCP tool the subject file marks safe to run live in a **steering trial**, with the agent choosing its arguments; write tools may be marked. A call to any other tool is refused but still counts as called. It is separate from collection 1.2's `remote_safe`, which certifies a writer only with a fixed argument.
