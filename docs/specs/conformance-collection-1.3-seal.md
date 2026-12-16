# Conformance collection specification 1.3: seal

The owner ratifies `conformance-collection-1.3/` by merging the pull request that adds it, together with steering collection 1.0 (SR4; `steering-collection-1.0-seal.md`). It is sealed in the same pull request.

## What was ratified

- **The folder.** `conformance-collection-1.3/KIT.sha256` lists all 4,189 of its other files. The SHA-256 of `KIT.sha256` is `4cb9f6226e860639bac47dbc930a3f5156cf27fc530018adf30bb60ede0d2c1a`.
- **The text.** The SHA-256 of the `shasum -a 256` lines of `CASES.md`, the six text files and `schema/*.json`, sorted by path, is `50f628a1e98b8234d9b1036e26151b0f8dac2e50de2b3dcfb83ffbc54d96761d`.
- **The corpus.** 725 cases:
  - 181 offline: 146 judge-checked and 35 derivation-only;
  - 284 live: 244 judge-checked and 40 derivation-only;
  - 260 replay: 255 judge-checked and 5 derivation-only.
  - The cases carried from 1.2 were migrated by `scripts/migrate-collection-1.3.py`, which changes only the fields `CASES.md` lists. `CASES.md` declares the corpus complete.
- **What 1.3 adds.** The steering part of a live run (§10a, QL64), QL1's table and QL59's numbered `mode_usage` conditions, the stated plan's steering block and the steering cap (QL26, QL27), the Claude credential's binding, recording sets made under 1.2 or 1.3 (QL54, QL55), and the `clock` seam (QL58).
- **The carry-forward.** QR2 states that promotions recorded under 1.2 and 1.1 carry forward, each matched by its own version's manifest digest and by QR18's profile digests, which 1.3 keeps. QL61's launcher evidence below passed before the seal. The named list is unchanged: the 1.1 promotion of macOS 27.2 keeps naming that release.
- **This folder's manifest.** QR2 records this folder's manifest digest here: the SHA-256 of `conformance-collection-1.3/suite/manifest.json` is `8ab3ca4271693d6d2658a9bec142a191b636edefdc95bdf6048ec550930e4c72`.

## The private half

QL63 carries forward 1.2's private half, digest `945d7a8d3031ed1d0e1bbbe06cbf4ab8affe0b5348501106eb25ba960827050c`. Seven derivation-only 1.3 cases were written with steering 1.0's private half, by a model other than the one that wrote this specification and the engine; `steering-collection-1.0-seal.md` records its digest. The 7 cases validate against 1.3's case schema at `bee235b5`. Both are scored against the merged build after the seal (plan U22).

## The launcher evidence (QL61, QR17)

Every run is at commit `51a9fbf0582e9d81d4074c3b53c22a627c578e55`, the last commit that changes a tested path, on macOS 27.2 (build 26B123, arm64), in a clean detached checkout. The logs are attached to the pull request, not committed.

The commands run with `GOTOOLCHAIN=local GOPROXY=off GOFLAGS=-mod=readonly` and go1.27.4, except the suite's build, which uses the environment `docs/promotion-guide.md` gives. The commit adds no `KIT.sha256`, so the corpus run checks a temporary copy of each kit with a generated digest; the next commit adds both digest files, the seal notes and a review-log round and changes no tested path, and Linux CI checks the sealed kits on it.

| Run | Command | Result | Log SHA-256 |
|---|---|---|---|
| Launcher evidence, first attempt | `go test -count=1 -timeout=240m -tags macos_evidence ./cmd/pql ./internal/caseassembly ./internal/confine ./internal/corpusrunner ./internal/docrefs ./internal/importguard ./internal/store ./internal/throwaway ./internal/collect` | one self-test refused; see below | `eef9cc36e88df6860bd7694d28b04f63e2da9e92d88c498c329d1d9b318c104c` |
| Launcher evidence, rerun | the same command | passed: every package | `1be3ea01e3dedf1b180895db5d4401b8948f8c2d72bb5a6c6eda8600630831ce` |
| Published confinement suite | `pql-suite run --scale 1 --out <out>`, built at the same commit | passed; it wrote nothing to standard output or standard error | the evidence log below |
| Darwin scripted tests | `go test -count=1 -timeout=120m -tags scripted ./...` | passed: every package | `679617ea354ce2416f92715c02268a4c4ca1567eb989848d5e7d6a85ab83a7cc` |
| Corpus, both kits | `CHECK_PART=corpus ./check.sh` | passed: 642 conformance records validated, 190 steering steps checked, no pending case with an invalid copy | `b30f289713ebeed360d5a40e910f5dfdd0a57a50df3d93f36fb84ccb976b26db` |

- **The suite's outputs.** `promotion-log.json` has SHA-256 `594bb67b3aef3447d35bc2132df20c989c3517ea8f7b304911142ab53c4804ef` and `promotion-entry.jsonl` has `a11eb1e944b844cac04c00075ba00a77aef7d4d29d1cb6409547d17dc0cd7734`. The entry names spec version 1.3, this folder's manifest digest above and the tested commit; its subject and computation profile digests (`97a462b6…6e67`, `587f0f04…9396`) are QR18's, unchanged. The entry is not added to the named list, which already names macOS 27.2.
- **Load commands.** `otool -l` lists the same 16 load commands, in the same order and with the same two libraries, for `pql` built at this commit and at `main` (`50021f8b`).
- **The self-test refusal.** In the first launcher attempt, `TestMacOSSelfTestPrograms` refused at its start: `profile parameter STDOUT_DEVICE: lstat /dev/fd/1: bad file descriptor`. This is the refusal of issue #54, first seen in 1.2's necessity evidence on `/dev/fd/2`: it comes from resolving a `/dev/fd` path while the sandbox profile is built, in `internal/confine` code on `main` since #34 that this pull request does not change. Every other package passed, `internal/corpusrunner` included. Under LR53 the owner ruled on 2026-12-15 to rerun this step alone at the same commit, as for 1.2. The rerun passed in every package; issue #54 records the second sighting.

One earlier run was superseded:

- At `bee235b5`, the darwin scripted tests and the corpus passed, but the suite and the launcher evidence failed: `TestMacOSRealCorpus_QH2_QE9_QE19` graded cases 069 and 070 with exit 4 and case 143 with exit 5, each with a computation that failed with empty streams. The 1.3 kit had been copied from 1.2 without file modes, so 216 computation scripts under `subjects/*/computations/` had lost their executable bit; the scripted verifier on Linux never runs them, so Linux CI passed. Commit `51a9fbf0` restores the modes, which now match 1.2's, and adds `TestCollectionKitExecutableModes`, which fails when a computation script with a `#!` line, or a file executable in 1.2, is not executable in the active kit. The evidence ran again in full, because the fix changes tested paths.

## How it was checked

- **The G1 gate.** Collection 1.3's change from 1.2 was reviewed with steering 1.0 in Rounds 10 to 14 of `docs/agent-reviews/2026-12-13-phase6-pr2-reviews.md`, including a different-model standards pass, and again in Rounds 16 and 17 before the seal.
- **The corpus.** Every judge-checked case agrees with the judge, cross-checks against its recordings and passes the outcome checker. `check.sh` runs all three, with the live and replay corpus, on every pull request.
- **The build.** It had build gates on each engine range and a re-review of every fix, recorded in the same log.
