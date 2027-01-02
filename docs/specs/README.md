# Specifications

This folder holds the specifications for press-quality-lab.

The current specifications are in three folders, and the engine is built against them:

- `judge/`: the judge specification, version 1.1;
- `conformance/`: the conformance collection specification, version 2.0. An offline grade runs without confinement, after an approval;
- `steering/`: the steering collection specification, version 1.3.

They are edited in place, through pull requests. Each has a `CHANGES.md` that lists what differs from the last
sealed version. `approved.json` lists the sets of rules the owner has approved, by digest. It is empty: no set is
approved yet.

`history.md` says where each earlier, sealed version is in git's history and how to check it. The errata notes
beside it still bind where the current text says so. The findings and seal notes are records.

## Running the judge's cases

From the root of the repository. The runner needs a file of digests, so this runs on a copy that has one:

```sh
go build -o bin/pql ./cmd/pql
bash -c 'set -e; root=$PWD; work=$(mktemp -d); source scripts/kit-state.sh
  kit_state "$root/docs/specs/judge" "$work"; cd "$COLLECTION_KIT"
  PYTHONDONTWRITEBYTECODE=1 uv run --with=jsonschema==4.23.0 runner.py --judge "$root/bin/pql judge" --cases cases'
```

Each case directory contains `input.json` and `case.json`. A case runs twice, and the runner refuses
to start if a stray file is present, such as a bytecode cache. `check.sh` runs every kit's cases.
