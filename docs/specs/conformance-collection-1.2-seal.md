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

A separately dispatched agent re-ran the private cases against `pql` built at `fe7565a7`, with the 1.2 runner. All 39 judge-checked cases passed; the runner does not check the 3 derivation-only cases. The digest above was recomputed and is unchanged.

The private half is scored against the merged build after the seal (plan U23).

## The launcher evidence (QL61, QR17)

Every run is at commit `fe7565a74be3cb6f03c1c59e975d1598acd4c32f`, the last commit that changes a tested path, on macOS 27.2 (build 26B123, arm64), in a clean detached checkout. The logs are attached to the pull request, not committed.

The commands run with `GOTOOLCHAIN=local GOPROXY=off GOFLAGS=-mod=readonly` and go1.27.4. `<copies>` is a temporary directory outside the checkout that the corpus run fills and the records check reads, and `<report>` is a path outside the checkout.

| Run | Command | Result | Log SHA-256 |
|---|---|---|---|
| Darwin live packages | `go test -count=1 -timeout=60m -tags scripted ./internal/unconfined ./internal/relay ./internal/relaywire ./internal/mcp ./internal/recording ./cmd/pql ./cmd/pql-relay` | passed | `5f6fb3e260c11971c03b65dd0bd90c682160c0e268088c444f1d636c0608190d` |
| Live and replay corpus | `PQL_LIVE_CORPUS=1 PQL_CORPUS_COPIES=<copies> uv run --offline --with jsonschema==4.23.0 -- go test -count=1 -timeout=60m -tags scripted ./internal/corpusrunner` | passed | `9f4eaff93259faf1b01e2c755fdea4890fb3082ee33128436c9b9ad7967cdac0` |
| Corpus records | `PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/validate-corpus-records.py --kit docs/specs/conformance-collection-1.2 --pending internal/corpusrunner/pending.txt --copies <copies>` | passed | `b9297cd9d78ffc6c66b8e4c0a9df52090041508cbf6e9a0f2f711a01d9f3fcbe` |
| Launcher evidence | `go test -count=1 -timeout=240m -tags macos_evidence ./cmd/pql ./internal/confine ./internal/corpusrunner ./internal/docrefs ./internal/importguard ./internal/store ./internal/throwaway ./internal/collect` | passed | `a02f38ac35ee7b40568a9e12bc916873e93770ef9bcd10ca29984c135a6f6322` |
| Necessity evidence | the same packages with `-tags 'necessity_test macos_evidence'` | every test passed except `TestParityReplay`, which refused to start because the run did not set `PQL_PARITY_FORMS` and `PQL_PARITY_REPORT` | `8070ff0b1a82d9ee8bda0661ec642c6af1332594fee88296404da423b5da7f89` |
| Parity replay | `PQL_PARITY_FORMS=all PQL_PARITY_REPORT=<report> go test -count=1 -timeout=360m -tags 'necessity_test macos_evidence' -run '^TestParityReplay$' -v ./internal/confine` | passed: 54 forms, 1,415 invocations, 33,886 runs, 0 mismatches, 0 not evaluated, 0 unservable | `a7ae4943855f2c1efd9a695e6a8a46f4e90215b80e28435d9bfd9953977cfd2a` |
| Published confinement suite | `pql-suite run --scale 1`, built at the same commit | passed | `aca58b1af04c96bab58298c7868cd1eda252cbb91c11b52516b87e9cb1ae445b` |

- **Load commands.** `otool -l` lists the same 53 load commands for `pql` built at this commit and at `main` (`d7d06a13`), which is 1.1's set.
- **The suite's outputs.** `promotion-log.json` has SHA-256 `56a28597395c6afa4c5aaa5483dda12479c7af71a25df6b9485d06f52a463187` and `promotion-entry.jsonl` has `f29b02c60054282c76f297ec753fa5eaf8a03fbb5fcf29cc1fc57ef6a84e45f0`. The subject and computation profile digests are unchanged.
- **The parity replay.** The necessity run follows phase 3's practice of running `TestParityReplay` on its own, because it needs the forms to replay and a report path. Its report (SHA-256 `f1892921fccc08d65dfc19038a08bc995d1ba211b71ab6c6f7b77bd2c3dc5d69`) also lists 65 extra invocations: case-179's five grades each ran 13 invocations its scripted context did not serve. The harness records extras as inventory, not as failures. A replay of the same form at `main` lists the same 65, so this change did not introduce them.

Two earlier runs were superseded:

- At `a9123db5`, every step that ran passed. Linux CI then failed one live case, case-539: the synthetic subject's `nondeterministic` form printed a nanosecond timestamp, which has an RFC 8785 form on macOS's microsecond clock but not on Linux's, so QL39 measured the output differently. Commit `5e74393f` rounds the nonce to a microsecond, and the run was stopped because that changes a tested path.
- At `5e74393f`, `TestMacOSComputationSurvivorIsolation/2_inspect` failed: its survivor process panicked with exit 2 instead of being killed by the sandbox. The test and its helper program passed pids through files the other side polled, written with `os.WriteFile`, so a poll could read an empty file. A 100 ms gap injected between create and write reproduced the exit 2 in all 24 subtest runs. Under LR53 the failure went to the owner, who ruled on 2026-12-07 to fix the race and run the evidence again in full, with the relay design (LKD15) unchanged. Commit `fe7565a7` writes each handshake file to a temporary file and renames it.

## How it was checked

- **The G1 gate.** A model other than the author's reviewed the text over several rounds, recorded in `docs/agent-reviews/2026-12-02-collection-1-2-g1-reviews.md`. Every finding was applied or rejected with a reason. Both of the requirements review's carried items are resolved: R9-1 and R9-2.
- **Rulings during the build.** Readings the text left open were ruled by the author and written into §12 of `live-and-replay.md` as dated rows. The plan's "Amendments during the build" section lists those that changed the plan.
- **The corpus.** Every judge-checked case agrees with the judge, cross-checks against its recordings, and passes the outcome checker. `check.sh` runs all three, with the live and replay corpus, on every pull request.
- **The build.** It had a review per unit and a PR-wide review in two rounds, recorded in `docs/agent-reviews/2026-12-07-phase5-u19-pr-wide-build-reviews.md`.
