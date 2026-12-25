# Conformance collection specification 1.4: seal

The owner ratifies `conformance-collection-1.4/` by merging the pull request that adds it, together with steering collection 1.1 (`steering-collection-1.1-seal.md`). Both are sealed in that pull request.

## What was ratified

- **The folder.** `conformance-collection-1.4/KIT.sha256` lists all 4,889 of its other files. The SHA-256 of `KIT.sha256` is `759c13a41b97410642ababbd573cbdc57ede8c7762e4884a65fb341b9259f8ed`.
- **The text.** The SHA-256 of the `shasum -a 256` lines of `CASES.md`, the six text files and `schema/*.json`, sorted by path, is `a840e56d753128fa97cc20418796de54d5b751ed6be20dec029f63f7fb8b7423`.
- **The corpus.** 852 cases:
  - 247 offline: 210 judge-checked and 37 derivation-only;
  - 319 live: 270 judge-checked and 49 derivation-only;
  - 286 replay: 281 judge-checked and 5 derivation-only.
- **What 1.4 adds.** Three offline probes on bad input (QP15 to QP19), the check that a delete refuses without its confirmation (QP20, QP21), row counting (QP22, QP23), the check of a server's tool hints (QL66), and the declaration that keeps a command or tool from running live, with the gap it leaves (QL67, QL68). Subject file version 1.3 holds the new declarations (QS6, QS13).
- **The carry-forward.** QR2 states that promotions recorded under 1.3, 1.2 and 1.1 carry forward, each matched by its own version's manifest digest and by the two profile digests, which 1.4 keeps. The named list is unchanged.
- **This folder's manifest.** The SHA-256 of `conformance-collection-1.4/suite/manifest.json` is `5857e1dea2fc7a3b2bd70b9cb6989675936f527bdbf068b89c30978e38422aee`.

## The private half

The private half stays outside every repository. It holds 126 cases and a catalogue of 88 seeded mistakes over 71 of them. Its digest, the SHA-256 of the `shasum -a 256` lines of every file under its `cases/` and `catalogue/`, sorted by path, is `e426f97826d3d70693fb89bdfb6b23e3acf6730776bc129d0e141cf68c4656b6`, over 569 files.

It was scored before the seal: the engine agreed with all 126 cases, and all 88 mistakes were caught. The scored build is older than the commit below; no later commit changes the engine. The score is weaker evidence than one made only after a seal, because rules and engine could still change in answer to it. It is scored again after the merge.

Added 2026-12-25, after the merge: a build of the merge commit `46b27174` agreed with all 126 cases and caught all 88 mistakes, and the digest was unchanged. This note first said that the mistakes cover 73 cases. The right count is 71, and it is corrected above. Nothing else in the note depends on it.

## The evidence

Every run is at commit `6255a3112e13ef2291688f1c781ec2c6ff7a9f65`, the last commit that changes a tested path, on macOS 27.2 (build 26B123, arm64) with go1.27.4, in clean detached checkouts, on 2026-12-24 and 2026-12-25. The Linux checks were green on that commit before the runs started. The logs are kept outside the repository.

The `go test` commands run with `GOTOOLCHAIN=local GOPROXY=off GOFLAGS=-mod=readonly`, and the suite's build with the environment `docs/promotion-guide.md` gives.

| Run | Command | Result | Log SHA-256 |
|---|---|---|---|
| Gate, lint | `GATE_PART=lint ./gate.sh --timeout 3600` | passed | `0c66e5a81ae535b2e23101a899eaba88a73d43f4df95db9880c36386c1a8911b` |
| Gate, test | `GATE_PART=test ./gate.sh --timeout 3600` | passed | `4334747b0db794af6fed6590e103517e56a3818969d986e66824610597a3bd86` |
| Gate, necessity | `GATE_PART=test-necessity_test ./gate.sh --timeout 3600` | passed | `8147ced901cf743d2adf55862e72fc2c46824b6183288f13c8d633c5b1f646c2` |
| Gate, scripted, first run | `GATE_PART=test-scripted ./gate.sh --timeout 3600` | one test failed; see below | `7a5f2f546f02054ff427c195f0c199dadce48aef61f887736b0f7de767166e1a` |
| Gate, scripted, rerun | the same command | passed | `0ac380cd3df8c8a28ab6c905f9227ceff166cbb4675ef3936df79a75455e7b5e` |
| Gate, scripted and necessity, first run | `GATE_PART=test-scripted,necessity_test ./gate.sh --timeout 3600` | one test failed; see below | `857751337cc8e0c9814b6493f5dcc548e1b42d5d03a83b28dec678d603f6dd58` |
| Gate, scripted and necessity, rerun | the same command | passed | `1bee1967f8f2f21f34b43959d70cd3ba9b30a2dacaffe566a0d1130ecf7a1169` |
| Checks, kits 1 | `CHECK_SKIP_GATE=1 CHECK_PART=kits-1 ./check.sh` | passed | `85d5718bd7fdf764ae937308f184c06ebb488ba15e24cf8d9591451e17368d91` |
| Checks, kits 2 | `CHECK_SKIP_GATE=1 CHECK_PART=kits-2 ./check.sh` | passed | `e89e14c1b7c2a55a4af640866c39210b7b566b30dbc7de70502d5d24f07a97fb` |
| Checks, corpus 1 | `CHECK_SKIP_GATE=1 CHECK_PART=corpus-1 ./check.sh` | passed | `d6283d5f19f263c080ac1c59fa0603caa54e598091edff9335300b5ce80b7064` |
| Checks, corpus 2 | `CHECK_SKIP_GATE=1 CHECK_PART=corpus-2 ./check.sh` | passed | `550f6acaee2eabbe907b3f9b233938499eb04d5d68c78a18308d207bfe65a1f9` |
| Checks, corpus 3 | `CHECK_SKIP_GATE=1 CHECK_PART=corpus-3 ./check.sh` | passed | `521d8c328a3ab9bf5ac3bbe1ca9aae088d6f4a51aa503f7390bafd71eb29cde8` |
| Launcher evidence | `go test -count=1 -timeout=240m -tags macos_evidence ./cmd/pql ./internal/caseassembly ./internal/confine ./internal/corpusrunner ./internal/docrefs ./internal/importguard ./internal/store ./internal/throwaway ./internal/collect` | passed: every package with tests | `869113465b8dea23935efd9c1ead80404d2de064c15289be47cd4df603712aa6` |
| Published confinement suite | `pql-suite run --scale 1 --out <out>`, built at the same commit | passed: all 13 tests; it wrote nothing to standard output or standard error | the evidence log below |
| Darwin scripted tests | `go test -count=1 -timeout=120m -tags scripted ./...` | passed: every package with tests | `635ad83c48bc60d30cf29b3664a47bf28966bdbaafa386af2d29c3420304fe87` |
| Replay of the recordings | `PQL_PARITY_FORMS=all PQL_PARITY_REPORT=<report> go test -count=1 -timeout=600m -tags 'necessity_test macos_evidence' -run '^TestParityReplay$' -v ./internal/confine` | passed: no mismatch | `70f1581e92582ceaf08b75d8ab43bc325d9335d4ee4ec2247b2e532d3ac2b965` |

- **The suite's outputs.** `promotion-log.json` has SHA-256 `5a8b487b60b1a45f1aa56c1f14fc500c9c9aba805616a70a38dd3786aabeab82` and `promotion-entry.jsonl` has `a6f35130c8288636686ba5bf2a9df2059b9ca5daeab053472ab57bedf57770b0`. The entry names spec version 1.4, the manifest digest above and the tested commit. Its subject and computation profile digests (`97a462b6…6e67`, `587f0f04…9396`) are unchanged from 1.3. The entry is not added to the named list, which already names macOS 27.2.
- **The replay.** The real confinement replayed 2,909 recorded invocations of 87 synthetic programs in 57,980 runs. There was no mismatch, nothing went unevaluated, and every invocation could be served. The report lists 100 extras, 65 from case-179 and 35 from case-797. Both cases script a confinement that was not applied, so their grades ask for runs that the recordings do not name for them. The report's SHA-256 is `20b03c82d4022eeb4df9a68638c43544dd5ba50b202f8704ba7cf46c549791ad`.
- **Load commands.** `otool -l` lists the same 16 load commands, in the same order and with the same two libraries, for `pql` built at this commit and at `main` (`85b0ebcf`).
- **The two reruns.** `TestGroupPublication` failed in one gate part and `TestLiveControl` in another. Both are in `internal/unconfined`, which this pull request does not change, and both give a small program one second to finish. A gate part and a check part were sharing the machine. In `TestGroupPublication` the program ran out of its second; `TestLiveControl` ended at 1.03 seconds with incomplete output. Each part passed when it ran alone at the same commit.

Earlier runs were superseded. At `dec6cc98`, four steps failed on test counts and schema copies that later additions had made out of date. At `9eb3e70d`, every gate and check part passed, and the launcher evidence then failed on a test fixture that still used the 1.0 subject and on case-143, whose expected list of standings had not been brought up to date. The commits that fixed these change tests and their helpers, promotion fixtures, one case's expected value and a check, and no engine code.

## The recordings

`behaviour/` holds recordings of 87 synthetic programs, 33 of them new in 1.4. Each names the commit it was made at. None of those commits is in the history of `main` or of this pull request, because earlier pull requests were squashed and this branch was rewritten before it was first pushed. The commit is provenance only: the replay above ran every recorded invocation again at the tested commit.

## How it was checked

- **Trials before the text.** The rules were tried by hand on real command-line tools before the text was drafted. `docs/plans/2026-12-24-conformance-1.4-change-list.md` records the owner's three decisions from those trials.
- **The text.** Several reviewers, a different-model standards pass and a blind derivation read the draft (`docs/agent-reviews/2026-12-23-collection-1-4-spec-peer-reviews.md`).
- **The engine on real tools.** Before the seal, the engine graded five real tools and two synthetic programs offline and replayed three existing recordings. All 117 verdicts checked by hand agree. Live grades, steering and the refusal check on a tool from another generator were not tried.
- **The corpus.** Every judge-checked case agrees with the judge. `check.sh` runs the corpus on every pull request.
- **The sealed state.** Before the evidence run, a throwaway commit added both digest files, and every kits and corpus part of `check.sh` passed on it. `kits-2` first failed, because `check.sh` did not yet verify the two new kits; the seal commit adds them to its list.
