# Conformance collection specification 1.2: seal

The owner ratifies `conformance-collection-1.2/` by merging the pull request that adds it. It is sealed in the same pull request.

## What was ratified

- **The folder.** `conformance-collection-1.2/KIT.sha256` lists all 3,908 of its other files. The SHA-256 of `KIT.sha256` is `4594797c7559400142bf3f4b51e1d24840f0dbfe92ed1273cf70b731bd72d7dd`.
- **The text.** The SHA-256 of the `shasum -a 256` lines of `CASES.md`, the six text files and `schema/*.json`, sorted by path, is `0d9d0f198ed28eca946eaeda6cb1cfb5280a30796dcd70b8b80e126a163f5aa3`.
- **The corpus.** 695 cases:
  - 176 offline: 144 judge-checked and 32 derivation-only. They are carried from 1.1 by `scripts/migrate-collection-1.2.py`, which changes only the fields `CASES.md` lists; their judge input and outcome are unchanged.
  - 264 live: 240 judge-checked and 24 derivation-only.
  - 255 replay: 252 judge-checked and 3 derivation-only. 237 are the replay twins of live cases.
  - `CASES.md` declares the corpus complete.
- **The carry-forward.** QR2 states that promotions recorded under 1.1 carry forward, because QL61's launcher evidence passed before the seal. The named list is unchanged: the 1.1 promotion of macOS 27.2 keeps naming that release.

## The private half

The private half stays outside every repository and is not published. It was written from the draft text alone, with no engine source. It holds 42 private cases (39 judge-checked and 3 derivation-only) and a catalogue of 59 seeded collection mistakes, 19 of which change a verdict. Its digest, the SHA-256 of the `shasum -a 256` lines of every file under its `cases/` and `catalogue/`, sorted by path, is `945d7a8d3031ed1d0e1bbbe06cbf4ab8affe0b5348501106eb25ba960827050c`.

A separately dispatched agent re-ran the private cases against `pql` built at `5a1afad3`, with the 1.2 runner. All 39 judge-checked cases passed; the runner does not check the 3 derivation-only cases. The digest above was recomputed and is unchanged.

The private half is scored against the merged build after the seal (plan U23).

## The launcher evidence (QL61, QR17)

Every run is at commit `5a1afad39ce15b9e39211cfecd1680c7204459c9`, the last commit that changes a tested path, on macOS 27.2 (build 26B123, arm64), in a clean detached checkout. The logs are attached to the pull request, not committed.

The commands run with `GOTOOLCHAIN=local GOPROXY=off GOFLAGS=-mod=readonly` and go1.27.4. `<copies>` is a temporary directory outside the checkout that the corpus run fills and the records check reads, and `<report>` is a path outside the checkout.

| Run | Command | Result | Log SHA-256 |
|---|---|---|---|
| Darwin live packages | `go test -count=1 -timeout=60m -tags scripted ./internal/unconfined ./internal/relay ./internal/relaywire ./internal/mcp ./internal/recording ./cmd/pql ./cmd/pql-relay` | passed | `20c312ef03156e69ba5ee09f7b09a219ea45e1ef304d02d36c50128d4e30e45f` |
| Live and replay corpus | `PQL_LIVE_CORPUS=1 PQL_CORPUS_COPIES=<copies> uv run --offline --with jsonschema==4.23.0 -- go test -count=1 -timeout=60m -tags scripted ./internal/corpusrunner` | passed | `a424ffb534c120e993567b27a7687be6dbc18c399f01e82bb95ab07f096c5959` |
| Corpus records | `PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/validate-corpus-records.py --kit docs/specs/conformance-collection-1.2 --pending internal/corpusrunner/pending.txt --copies <copies>` | passed | `b9297cd9d78ffc6c66b8e4c0a9df52090041508cbf6e9a0f2f711a01d9f3fcbe` |
| Launcher evidence | `go test -count=1 -timeout=240m -tags macos_evidence ./cmd/pql ./internal/confine ./internal/corpusrunner ./internal/docrefs ./internal/importguard ./internal/store ./internal/throwaway ./internal/collect` | passed | `392bdb195183a6afb88201d45dce5b21a8aed5a9f84581aafd419077b429f696` |
| Necessity evidence, first attempt | the same packages with `-tags 'necessity_test macos_evidence' -skip '^TestParityReplay$'` | one grade refused; see below | `91b2653daba76c1be73cf73e5d934c13e8dba707e340b67a2208b8007f414a6d` |
| Necessity evidence, rerun | the same command | passed | `49944599d5afd482e95ab4df42772891d2165a7fb8acb6b66eea6e477a3f3838` |
| Parity replay | `PQL_PARITY_FORMS=all PQL_PARITY_REPORT=<report> go test -count=1 -timeout=360m -tags 'necessity_test macos_evidence' -run '^TestParityReplay$' -v ./internal/confine` | passed: 54 forms, 1,415 invocations, 33,886 runs, 0 mismatches, 0 not evaluated, 0 unservable | `c319c54ee524bc9105fb3256715f09d3705d13bb4a7411accc9937d952b334cc` |
| Published confinement suite | `pql-suite run --scale 1`, built at the same commit | passed | `e6407d130377417b632fef9ee99ced2bd0a413bd07f6f0799ad7cdb1733d2054` |

- **Load commands.** `otool -l` lists the same 53 load commands for `pql` built at this commit and at `main` (`d7d06a13`), which is 1.1's set.
- **The suite's outputs.** `promotion-log.json` has SHA-256 `1e158ab7de6a86bb5a6bd23bcd518f04b66d3ea05030c291a80773fb5d0d3f90` and `promotion-entry.jsonl` has `cbbe7f1ee4468f6123878ec574bacceaa54c85d2cc113dd910a289e31f8b34ae`. The subject and computation profile digests are unchanged.
- **The parity replay.** The necessity run skips `TestParityReplay`, which runs on its own as in phase 3, because it needs the forms to replay and a report path. Its report (SHA-256 `fe560e32acf5d18646fc34ae66caf88484295b0e9aa1d80dfcf356ad8354aed4`) also lists 65 extra invocations: case-179's five grades each ran 13 invocations its scripted context did not serve. The harness records extras as inventory, not as failures. A replay of the same form at `main` lists the same 65, so this change did not introduce them.
- **The necessity refusal.** In the first necessity attempt, `TestMacOSRealCorpus_QH2_QE9_QE19/case_069` graded its first 24 repeats normally. The 25th refused with exit 70: `QE16: profile parameter STDERR_DEVICE: lstat /dev/fd/2: bad file descriptor`. The refusal comes from resolving `/dev/fd/2` while the sandbox profile is built, in `internal/confine` code that has been on `main` since #34 and that this pull request does not change. It refused the grade rather than giving a wrong verdict, and about 1,500 earlier grades of this test never failed this way. Under LR53 the owner ruled on 2026-12-08 to rerun this step alone at the same commit and to diagnose the refusal in issue #54.

Three earlier runs were superseded:

- At `a9123db5`, every step that ran passed. Linux CI then failed one live case, case-539: the synthetic subject's `nondeterministic` form printed a nanosecond timestamp, which has an RFC 8785 form on macOS's microsecond clock but not on Linux's, so QL39 measured the output differently. Commit `5e74393f` rounds the nonce to a microsecond, and the run was stopped because that changes a tested path.
- At `5e74393f`, `TestMacOSComputationSurvivorIsolation/2_inspect` failed: its survivor process panicked with exit 2 instead of being killed by the sandbox. The test and its helper program passed pids through files the other side polled, written with `os.WriteFile`, so a poll could read an empty file. A 100 ms gap injected between create and write reproduced the exit 2 in all 24 subtest runs. Under LR53 the failure went to the owner, who ruled on 2026-12-07 to fix the race and run the evidence again in full, with the relay design (LKD15) unchanged. Commit `fe7565a7` writes each handshake file to a temporary file and renames it.
- At `fe7565a7`, every step passed. Linux CI then failed one live case, case-384: its canary check was not measured, with a stimulus status. When the engine graded a CLI subject live, it wrote the relay's Open frame and started the subject at once. The relay reads frames in a loop that runs alongside its HTTP server, so the subject's first request could arrive before the relay had installed the segment. The relay then refused the request as an unknown segment (QL29), and because its running list did not hold the invocation, the invocation was not voided. Delaying the relay's Open by 12 ms or more reproduced it every time. Commits `852839d9`, `ce084cc4` and `5a1afad3` make every Open wait for the relay's acknowledgement before the subject starts, and end the relay as a fault when no acknowledgement comes. Following the owner's 2026-12-07 ruling on the earlier race, the evidence was run again in full, because the fix changes tested paths.

## How it was checked

- **The G1 gate.** A model other than the author's reviewed the text over several rounds, recorded in `docs/agent-reviews/2026-12-02-collection-1-2-g1-reviews.md`. Every finding was applied or rejected with a reason. Both of the requirements review's carried items are resolved: R9-1 and R9-2.
- **Rulings during the build.** Readings the text left open were ruled by the author and written into §12 of `live-and-replay.md` as dated rows. The plan's "Amendments during the build" section lists those that changed the plan.
- **The corpus.** Every judge-checked case agrees with the judge, cross-checks against its recordings, and passes the outcome checker. `check.sh` runs all three, with the live and replay corpus, on every pull request.
- **The build.** It had a review per unit and a PR-wide review in four rounds, the last on the relay Open fix, recorded in `docs/agent-reviews/2026-12-07-phase5-u19-pr-wide-build-reviews.md`.
