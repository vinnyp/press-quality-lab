# Specifications

This folder holds the specifications for press-quality-lab.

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

`conformance-collection-1.3/` is version 1.3 of the conformance collection specification. It makes live mode accept the steering scopes, places a prompt check for each authored prompt, and adds the `steering` members of the stated plan, the record and the report, the `--steering-cap` flag, the subject-file lock and the test entry for the scripted agent (`--agent`, `--agent-script`, `--trial-store`, in `scripted` builds only). It holds its text files, schemas, examples, census catalog, suite manifest, promotion fixtures, 725 cases and a runner. It pairs with `steering-collection-1.0/` and is a draft: it is not yet sealed, and has no `KIT.sha256`. The owner ratifies it by merging the phase 6 pull request that adds it, which seals it. The user guide is [`../steering.md`](../steering.md).

`steering-collection-1.0/` is version 1.0 of the steering collection specification (rules LS0 to LS46). It defines how a live steering trial is run, isolated, observed, stored and priced: the `steering` object of the subject file, the prompt checks, the condition and the pools, the gateway and the harness profile, the scripted agent, the trial store, the steering block of the stated plan, the dollar cap and the scorecard lines. It holds its text files, schemas, examples, a synthetic subject, 220 cases (157 that the scripted agent runs in phase 6 and 63 that need the Claude Code driver, which phase 7 builds) and a runner. It governs the steering part of a run together with `conformance-collection-1.3/` and is a draft: it is not yet sealed, and has no `KIT.sha256`. A released build runs no live steering.

From inside `conformance-collection-1.0/`, run its cases against a judge with:

    uv run --with jsonschema==4.23.0 python -I runner.py --judge "<command>" --cases cases

## Running the cases against a judge

From inside `judge-1.0/`:

    uv run runner.py --judge "<command>" --cases cases

Each case directory contains `input.json` and `case.json`. A case runs twice, and the runner refuses
to start if a stray file is present. Set `PYTHONDONTWRITEBYTECODE=1` so no bytecode cache is written
into the folder.
