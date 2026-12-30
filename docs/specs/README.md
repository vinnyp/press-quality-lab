# Specifications

This folder holds the specifications for press-quality-lab.

The current specifications are in three folders, and the engine is built against them:

- `judge/`: the judge specification, version 1.1;
- `conformance/`: the conformance collection specification, version 2.0. An offline grade runs without confinement, after an approval;
- `steering/`: the steering collection specification, version 1.3.

They are edited in place, through pull requests. Each has a `CHANGES.md` that lists what differs from the last
sealed version. `approved.json` lists the sets of rules the owner has approved, by digest. It is empty: no set is
approved yet.

The folders below are earlier versions. Each is sealed and is never edited.

`judge-1.0/` is version 1.0 of the judge specification, sealed 2026-11-19. It contains the rulebook,
the contract, schemas, the evidence-record description, examples, 383 cases, and a runner. Its files
must not be edited: a changed rule means a new version in a new folder. `judge-1.0/KIT.sha256` lists
a SHA-256 digest for every other file in the folder.

`judge-1.0-errata.md` is the dated errata note for version 1.0. The sealed folder is never edited;
corrections and notes go in the errata note.

`conformance-collection-1.0/` is version 1.0 of the conformance collection specification: how the
engine turns a subject file and a requested scope into the record the judge decides, and how it
confines the subject on macOS.
It was ratified by the owner and sealed on 2026-11-24. It holds the four text files, schemas,
examples, a synthetic subject's 54 forms with their recordings, 152 cases and a runner, and
`conformance-collection-1.0/KIT.sha256` lists a SHA-256 digest for every other file in it. Its files
must not be edited. `conformance-collection-1.0-seal.md` records what was ratified, and
`conformance-collection-1.0-errata.md` is its errata note.

`conformance-collection-1.1/` is version 1.1 of the conformance collection specification. It grades on any
macOS release whose confinement passes its proof before any check, records each grade's standing (named or
flagged) against the named list `named/list.jsonl`, and defines the published confinement suite and the
`promotion` check that add a release to that list. It holds its text files, schemas, examples, census catalog,
suite manifest, corpus list, promotion fixtures, cases and a runner. The owner ratifies it by merging the
pull request that adds it, which seals it. `conformance-collection-1.1/KIT.sha256` lists a SHA-256 digest for
every other file in it, and its files must not be edited. `conformance-collection-1.1-seal.md` records what was
ratified.

`conformance-collection-1.1-findings.md` is the findings note for version 1.1. It records where the sealed
text gives a wrong or unreachable verdict for a real subject, or leaves a natural subject file or computation
without a diagnosis. Each entry describes the subject's trait generically and never names the subject. Phase 4's
first real conformance grade produced the findings. The note changes nothing in the sealed folder and is separate from any
errata note; a finding that changes a verdict is fixed only by a new version.

`conformance-collection-1.2/` is version 1.2 of the conformance collection specification. It adds live grading against a subject's real API and replay grading against a recording of a live grade (`live-and-replay.md`, family QL), and the `pql-relay` companion executable that carries every exchange. It holds its text files, schemas, examples, the synthetic live subject's recordings, cases and a runner. An offline grade decides the same outcomes, ids and exit codes as under 1.1; its record, baseline and report take 1.2's version strings. The owner ratifies it by merging the pull request that adds it, which seals it. `conformance-collection-1.2/KIT.sha256` lists a SHA-256 digest for every other file in it, and its files must not be edited. `conformance-collection-1.2-seal.md` records what was ratified, and `conformance-collection-1.2-errata.md` is its errata note. The user guide is [`../live-grading.md`](../live-grading.md).

`conformance-collection-1.2-findings.md` is the findings note for version 1.2. Phase 5's first live and replay grade
of a real subject produced it. Like the 1.1 note, it changes nothing in the sealed folder, describes each subject
trait generically, and is separate from the errata note.

`conformance-collection-1.3/` is version 1.3 of the conformance collection specification. It makes live mode accept the steering scopes, places a prompt check for each authored prompt, and adds the `steering` members of the stated plan, the record and the report, the `--steering-cap` flag, the subject-file lock and the test entry for the scripted agent (`--agent`, `--agent-script`, `--trial-store`, in `scripted` builds only). It holds its text files, schemas, examples, census catalog, suite manifest, promotion fixtures, 725 cases and a runner. It pairs with `steering-collection-1.0/`. The owner ratified it by merging the phase 6 pull request that added it, which sealed it on 2026-12-16. `conformance-collection-1.3/KIT.sha256` lists a SHA-256 digest for every other file in it, and its files must not be edited. `conformance-collection-1.3-seal.md` records what was ratified. The user guide is [`../steering.md`](../steering.md).

`steering-collection-1.0/` is version 1.0 of the steering collection specification (rules LS0 to LS46). It defines how a live steering trial is run, isolated, observed, stored and priced: the `steering` object of the subject file, the prompt checks, the condition and the pools, the gateway and the harness profile, the scripted agent, the trial store, the steering block of the stated plan, the dollar cap and the scorecard lines. It holds its text files, schemas, examples, a synthetic subject, 227 cases (163 that the scripted agent runs and 64 that need the Claude Code driver) and a runner. It governs the steering part of a run together with `conformance-collection-1.3/`, and was ratified and sealed with it. `steering-collection-1.0/KIT.sha256` lists a SHA-256 digest for every other file in it, and its files must not be edited. `steering-collection-1.0-seal.md` records what was ratified, and `steering-collection-1.0-errata.md` is its errata note.

`conformance-collection-1.4/` is version 1.4 of the conformance collection specification. It adds three offline probes on bad input (a made-up flag, whether the error names it, and a very long argument), the check that a delete refuses to act without its confirmation, row counting so that an empty answer earns no credit, the check of a server's tool hints, and the declaration that keeps a command or tool from running live, with the gap it can leave. It also adds subject file version 1.3 and the list of what a verdict covers. It holds its text files, schemas, examples, census catalog, suite manifest, promotion fixtures, 852 cases and a runner. It pairs with `steering-collection-1.1/`. The owner ratifies it by merging the pull request that adds it, which seals it. `conformance-collection-1.4/KIT.sha256` lists a SHA-256 digest for every other file in it, and its files must not be edited. `conformance-collection-1.4-seal.md` records what was ratified. The user guides are [`../offline-checks.md`](../offline-checks.md) and [`../live-grading.md`](../live-grading.md).

`conformance-collection-1.4-findings.md` is the findings note for version 1.4. The re-grades of five real command-line tools after the seal produced it. Like the earlier findings notes, it changes nothing in the sealed folder and describes each subject's trait without naming the subject.

`steering-collection-1.1/` is version 1.1 of the steering collection specification. It moves steering to conformance collection 1.4 and its formats. The rules on how a trial is run, isolated, stored and priced are 1.0's, so stored trials keep counting. It holds 227 cases and a runner, and is ratified and sealed with `conformance-collection-1.4/`. `steering-collection-1.1/KIT.sha256` lists a SHA-256 digest for every other file in it, and its files must not be edited. `steering-collection-1.1-seal.md` records what was ratified.

`conformance-collection-1.5/` is version 1.5 of the conformance collection specification. It fixes what the findings note for version 1.4 lists: masks keep a JSON body valid (QL69), a red that rests on a masked response is guarded or marked in a replay (QL70), a tool's rows can be read from one text item, each of a command's outputs has its own row description, a delete may declare a preview, and an offline run may be given standard input. The confinement lets a tool resolve a path in its home, so no promotion of a macOS release made under an earlier version counts, and each release is flagged until it is promoted again. It adds subject file version 1.4 and recording version 2. It holds its text files, schemas, examples, census catalog, suite manifest, promotion fixtures, 990 cases and a runner. It pairs with `steering-collection-1.2/`. The owner ratifies it by merging the pull request that adds it, which seals it. `conformance-collection-1.5/KIT.sha256` lists a SHA-256 digest for every other file in it, and its files must not be edited. `conformance-collection-1.5-seal.md` records what was ratified, and [`../plans/2026-12-26-conformance-1.5-change-list.md`](../plans/2026-12-26-conformance-1.5-change-list.md) lists every change from version 1.4. The user guides are [`../offline-checks.md`](../offline-checks.md) and [`../live-grading.md`](../live-grading.md).

`steering-collection-1.2/` is version 1.2 of the steering collection specification. It moves steering to conformance collection 1.5 and adds two rows to the price table. The rules on how a trial is run, isolated and stored are 1.1's, so stored trials keep counting. It holds 227 cases and a runner, and is ratified and sealed with `conformance-collection-1.5/`. `steering-collection-1.2/KIT.sha256` lists a SHA-256 digest for every other file in it, and its files must not be edited. `steering-collection-1.2-seal.md` records what was ratified.

From inside `conformance-collection-1.0/`, run its cases against a judge with:

    uv run --with jsonschema==4.23.0 python -I runner.py --judge "<command>" --cases cases

## Running the cases against a judge

From inside `judge-1.0/`:

    uv run runner.py --judge "<command>" --cases cases

Each case directory contains `input.json` and `case.json`. A case runs twice, and the runner refuses
to start if a stray file is present. Set `PYTHONDONTWRITEBYTECODE=1` so no bytecode cache is written
into the folder.
