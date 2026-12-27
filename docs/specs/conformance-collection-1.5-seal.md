# Conformance collection specification 1.5: seal

The owner ratifies `conformance-collection-1.5/` by merging the pull request that adds it, together with steering collection 1.2 (`steering-collection-1.2-seal.md`). Both are sealed in that pull request.

## What was ratified

- **The folder.** `conformance-collection-1.5/KIT.sha256` lists all 5,634 of its other files. The SHA-256 of `KIT.sha256` is `2c5402dc83ed05959878c6b8fc6d66a250397ffd92072b5874173adb33b64e87`.
- **The text.** The SHA-256 of the `shasum -a 256` lines of `CASES.md`, the six text files and `schema/*.json`, sorted by path, is `d8d96734033bcda47dfa3cd079746627cb73a8976b51fe9efe814972b9745aed`.
- **The corpus.** 990 cases:
  - 319 offline: 261 judge-checked and 58 derivation-only;
  - 348 live: 298 judge-checked and 50 derivation-only;
  - 323 replay: 318 judge-checked and 5 derivation-only.
- **What 1.5 fixes.** It fixes the seven findings that `conformance-collection-1.4-findings.md` lists as FR-1 to FR-7 and adds no check. The change list, `docs/plans/2026-12-26-conformance-1.5-change-list.md`, names each changed clause.
- **No carry-forward.** 1.5 changes the subject profile (QH15), so no promotion recorded under an earlier version counts under it. Every macOS release, 27.2 included, is flagged until it is promoted again. The named list is unchanged by this pull request.
- **The profiles.** The subject profile's SHA-256 is `d385a96b8e917357de155c56c2ed28290090d20a1ae95e565a0bb55955eb0079`. The computation profile keeps 1.4's (`587f0f04…9396`).
- **This folder's manifest.** The SHA-256 of `conformance-collection-1.5/suite/manifest.json` is `344c37943ae75931473f927617dcd67030ab943a5bfb1c1651d12e10bc24eeb3`.

## The private half

The private half stays outside every repository. It holds 314 cases and a catalogue of 246 seeded mistakes, 81 of which change a verdict. Its digest, the SHA-256 of the `shasum -a 256` lines of every file under its `cases/` and `catalogue/`, sorted by path, is `65537c121212fe02c92b2470c98b26f98fa334650c6b2d27376ef26fdf5ff7c1`, over 1,465 files.

It was scored before the seal, at `fd250b62`: the engine agreed with all 314 cases, and all 246 mistakes were caught. The later commits change tests, their helpers and a time limit, and no engine code.

Two facts weaken this score:

- **Cases corrected after failing.** 66 private cases disagreed with the engine when first scored and were then corrected. Each was decided from the text by an agent that did not see the engine's answer, and every decision went the engine's way.
- **Exposure.** Four times, material about the private half reached the session that directs this work: parts of 1.4's private case notes, the reports of two authors of private cases, and the report of the agent that made the private recordings. None of it was passed to an agent that wrote engine code.

The private half is scored again after the merge.

Added 2026-12-27, after the merge: a build of the merge commit `231d2ee5` agreed with all 314 cases and caught all 246 mistakes, and the digest was unchanged.

## The evidence

Every run is at commit `9f05fafa40f50e6b9fe0f5f7d0a5a749caf9333a` on macOS 27.2 (build 26B123, arm64) with go1.27.4, in a clean detached checkout, one step at a time, on 2026-12-27. The Linux checks were green on that commit. The logs are kept outside the repository. The `go test` commands run with `GOTOOLCHAIN=local GOPROXY=off GOFLAGS=-mod=readonly`, and the suite's build with the environment `docs/promotion-guide.md` gives.

| Step | Command | Result | SHA-256 |
|---|---|---|---|
| Launcher | `go test -count=1 -timeout=240m -tags macos_evidence ./cmd/pql ./internal/caseassembly ./internal/confine ./internal/corpusrunner ./internal/docrefs ./internal/importguard ./internal/store ./internal/throwaway ./internal/collect` | passed: every package with tests | log `66aab9536c9511e35cbcd9285f68ba6a1fd7d1f971c4f37e7e5daad02ee451ca` |
| Path resolution (FR-5) | `go test -count=25 -timeout=60m -tags 'necessity_test macos_evidence' -run '^TestMacOSSubjectPathResolution' -v ./internal/confine` | passed: both tests, 25 times each | log `8e96543a38c840b42a17ad3bb12ca92bd181ac42ff9a455a67269c95b3389f40` |
| Published confinement suite | `pql-suite run --scale 1 --out <out>`, built at the same commit | passed: all 13 tests | `promotion-log.json` `b88a693a0a5992c97b5179a2ce12ce83bfcf9007a5a9fc4e6c9f484e08409055` |
| Scripted tests | `go test -count=1 -timeout=120m -tags scripted ./...` | passed: every package with tests | log `7d8ab86d42327b839d8787fbbdc0f7e8262f4121574c73180f91c2a64997c02c` |
| Replay of every recording | `PQL_PARITY_FORMS=all PQL_PARITY_REPORT=<report> go test -count=1 -timeout=600m -tags 'necessity_test macos_evidence' -run '^TestParityReplay$' -v ./internal/confine` | passed: 104 forms, 3,392 invocations, no mismatch, none left unevaluated | log `b80d91e67e853785aad0ea0040e1d2b2997fa60f57657e55438f2508904a21e8`, report `a0e1a353d524dd9efc826570fb249b049546775dbd0ef1cd194a41a45de88704` |

- **The suite's outputs.** `promotion-log.json` has SHA-256 `b88a693a0a5992c97b5179a2ce12ce83bfcf9007a5a9fc4e6c9f484e08409055` and `promotion-entry.jsonl` has `9000169df4f866350f1cbb9e090abc0deb47b4dd56c51b4e480ea0005ba2a0bd`. The entry names spec version 1.5, the manifest digest and the two profile digests above, and the tested commit. It is not added to the named list: a promotion needs a run on merged `main` (QR12), which follows in its own pull request.
- **The replay.** The real confinement replayed 3,392 recorded invocations of 104 synthetic programs in 68,205 runs. There was no mismatch, nothing went unevaluated, and every invocation could be served. The report lists 100 extras, 65 from case-179 and 35 from case-797, the same as for 1.4: both cases script a confinement that was not applied.
- **Path resolution.** The two tests of what QH15 answers and refuses are not in the suite's manifest, so a promotion does not show those refusals. They ran 25 times each here.
- **The gate and `check.sh`.** Every part of both is green on Linux at this commit. On macOS every part of both passed on this commit with the two digest files added (see "The sealed state"). Earlier local runs of the gate, at `bb187729`, failed: other checks were sharing the machine, `cmd/pql` ran past its 20 minutes, and tests in `internal/unconfined` and `cmd/pql` that give a program one to three seconds ran out of time. This commit raises the 20 minutes to 30.

An earlier run of the same steps, without the path resolution tests, passed at `0c654654`. The change to the confinement superseded it.

## The recordings

`behaviour/` holds recordings of 104 synthetic programs, 17 of them new in 1.5. Each names the commit it was made at. That commit is provenance only: the replay above ran every recorded invocation again at the tested commit.

## How it was checked

- **Trials before the text.** The file-system question, a pipe as standard input and a delete that previews were tried on macOS before the text was drafted. `docs/plans/2026-12-26-conformance-1.5-change-list.md` records the trials and the owner's decisions from them.
- **The text.** Reviewers for standards, measurement, security and tests, and a staff engineer on a different model, read the draft. Two readers on different models then derived the results of 29 inputs from the text alone (`docs/agent-reviews/2026-12-26-collection-1-5-draft-peer-reviews.md`).
- **The engine.** A code review with a second model, a sweep that broke each new rule on purpose, and a separate review of the change to the confinement are in `docs/agent-reviews/2026-12-26-collection-1-5-build-reviews.md`. That log also lists the known limits that are not fixed.
- **The engine on real tools.** Each rule was tried offline or in replay on the tool that showed its finding, and the masking on a synthetic API. No live API was called for this version before the seal.
- **The corpus.** Every judge-checked case agrees with the judge. `check.sh` runs the corpus on every pull request.
- **The sealed state.** A throwaway commit on top of the tested commit added both digest files. Every kits and corpus part of `check.sh` passed on it, and so did every part of `gate.sh`, run one at a time.
