# Conformance collection specification 1.1: seal

The owner ratifies `conformance-collection-1.1/` by merging the pull request that adds it. It is sealed in the same pull request. The folder is unchanged from commit 7273465 to that pull request's head.

## What was ratified

- **The folder.** `conformance-collection-1.1/KIT.sha256` lists all 1,509 of its other files. The SHA-256 of `KIT.sha256` is `54d3b169c31d86b183a65603312b30acd3faa30ade8019a1bbb843b40987fd46`.
- **The text.** The SHA-256 of the `shasum -a 256` lines of `CASES.md`, the five text files and `schema/*.json`, sorted by path, is `3bbecb2d0a408b58d31cd45ef9b4d08abfff6b8d6b6f4f13181c56e380163100`.
- **The corpus.** 176 cases: 144 judge-checked and 32 derivation-only. The 152 cases carried from 1.0 were migrated by `scripts/migrate-collection-1.1.py`, which leaves every recording unchanged; `case-158` to `case-181` are new. `CASES.md` declares the corpus complete.
- **The recordings.** `behaviour/` and `subjects/` are byte-identical to 1.0's.
- **The named list.** `named/list.jsonl` starts with its header and no entries (QR17).

## The private half

The private half stays outside every repository and is not published. It carries 1.0's 72 private cases into 1.1 with no new cases, migrated by the same script's per-case rules, and the catalogue of 40 seeded collection mistakes unchanged. Its digest, the SHA-256 of the `shasum -a 256` lines of every file under its `cases/` and `catalogue/`, sorted by path, is `e69c3c677e27b5891a2ca995fa906d6f1a81041f34449238415b020e30650458`, taken at the seal. 1.0's private half is unchanged.

The private-scoring party scored it on commit 0382c6e, whose code the pull request's head leaves unchanged. All 69 scripted cases agree with the build. All 55 judge-checked cases pass the kit's runner. The 3 real-verifier cases each pass 25 of 25 runs on macOS 27.2 (26B123). The catalogue catches all 40 seeded mistakes.

## How it was checked

- Every judge-checked case agrees with judge 1.0, cross-checks against its form's recording, and passes the outcome checker; `check.sh` runs all three.
- The text had design reviews by standards, staff-engineer, security and measurement lenses, a different-model standards pass, and a different-model delta review after the build. The build had a review per unit and a final code review. `docs/agent-reviews/2026-11-29-collection-1-1-spec-peer-reviews.md` records every round.
- The pull request carries QR17's macOS evidence: a full suite run on macOS 27.2 at its head, and the head's own validator run over a temporary clone. It records each command and result.
