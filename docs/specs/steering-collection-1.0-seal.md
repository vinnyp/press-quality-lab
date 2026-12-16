# Steering collection specification 1.0: seal

The owner ratifies `steering-collection-1.0/` by merging the pull request that adds it, together with conformance collection 1.3 (SR4; `conformance-collection-1.3-seal.md`). It is sealed in the same pull request.

## What was ratified

- **The folder.** `steering-collection-1.0/KIT.sha256` lists all 2,845 of its other files. The SHA-256 of `KIT.sha256` is `7a505b0e7c840d9316b9de7d946237db3c1b22b4cd91e29c7a77e9b39ba332e2`.
- **The text.** The SHA-256 of the `shasum -a 256` lines of `CASES.md`, the eight text files and `schema/*.json`, sorted by path, is `5cea0ae07e40820b73281d7769238f6206ac4c12e024896c402c11a5afb84d7d`.
- **The corpus.** 227 cases. 163 are phase-6 cases, which the corpus runner drives with the scripted agent and the synthetic subject; 64 are phase-7 cases, written for the live agent and checked here by the oracle and the runner's text checks. `CASES.md` declares the corpus complete. Six rules and two refusal tags are deferred to the live agent by a `Record:` line: LS15, LS16, LS17, LS23, LS37, LS44, `agent_policy_managed` and `agent_unavailable`.
- **The author's decisions.** The owner ratifies the 36 decisions of `readings.md` §17 as written.
- **The captures.** 22 derived captures under `captures/`, each made from the probe's masked captures with the synthetic facts (`docs/spikes/2026-12-13-steering-captures.md`).

## The price table (LS41)

Every value of LS41's table was read again from the provider's public pricing and model pages on 2026-12-15, the seal's date, and each matches the table:

| Model | Base input | 5-minute cache write | 1-hour cache write | Cache read | Output | Largest output | Context ceiling |
|---|---|---|---|---|---|---|---|
| `claude-sonnet-5-5` | 2 | 2.5 | 4 | 0.1 | 10 | 128K | 1M |
| `claude-opus-5-5` | 4 | 5 | 8 | 0.2 | 20 | 128K | 1M |
| `claude-haiku-5-5`, prompts over 100,000 tokens | 0.5 | 0.625 | 1 | 0.05 | 2.5 | 128K | 1M |

- **Higher price sets.** No row's model has a higher price set at any prompt length: Sonnet 5.5 and Opus 5.5 price the full 1M context at standard rates, and Haiku 5.5's row is the higher of its two prompt-length sets. Two modifiers price above the standard rates: fast mode (Opus 5.5 at 8 and 40) and US-only inference (1.1 times every price). LS41 prices standard rates. LS17's closed environment, a fresh configuration directory and `--setting-sources ""` leave neither reachable in a trial, and LS18's managed-settings check refuses a launch where an administrator could set them.
- **Exact counts.** The pages give "128K tokens" and "1M tokens" and no exact count. The table reads them as 128,000 and 1,000,000 tokens; the provider's own examples set `max_tokens` to 128000 for these models.

## The private half

The private half stays outside every repository and is not published. It was written from the draft text alone, with no engine source, by a model other than the one that wrote the text and the engine. It holds 48 private cases (41 in steering format and 7 conformance 1.3 derivation-only cases) and a catalogue of 73 seeded mistakes, 65 of which change an outcome. Its digest, the SHA-256 of the `shasum -a 256` lines of every file under its `cases/` and `catalogue/`, sorted by path, is `24b907f13eb5358b4e6a6f42d88d1c2dc0b38a16e459eee3c1b1cb1c2c4c29bf`.

The kit text changed after the private half was written. A separately dispatched agent checked every private case and catalogue entry against the final text at `bee235b5`. No expected outcome changed and no catalogue entry changed. Eight case files were brought in line with rules made stricter since: seven twins now state `twin_pool`, as R10 of `CASES.md` requires, and one subject file states the tool count its steps set. All 41 steering-format cases pass the runner's draft checks, and the 7 conformance 1.3 cases validate against 1.3's case schema. The digest above was recomputed after those edits.

The private half is scored against the merged build after the seal (plan U22).

## The probe

The paid probe of plan U5 ran on 2026-12-12: 9 trials of the 10 approved, $0.36335 reported by Claude Code against a $5 approval, with Claude Code 2.1.346 and `claude-sonnet-5-5` under the subscription credential. Its record is `docs/spikes/2026-12-12-steering-probe.md`, and the harness profile LS16 and LS17 state comes from it.

## The launcher evidence

The launcher evidence is shared with conformance collection 1.3; see `conformance-collection-1.3-seal.md`.

## How it was checked

- **The G1 gate.** Before any engine unit, five lenses and a different-model standards pass reviewed both draft kits (Round 10 of `docs/agent-reviews/2026-12-13-phase6-pr2-reviews.md`); a delta review (Round 11), a blind derivation (Round 13: of 1,775 claims, 1,696 agreed and every other row was checked against the text) and false-red and false-green traces of every verdict-adjacent row (Round 14) followed.
- **Before the seal.** A kit delta review (Round 16) and a re-review of every fix (Round 17) ran on the final text. Every Blocker and Major is resolved there or recorded with its reason.
- **The corpus.** Every phase-6 case passes the corpus runner on Linux CI and on macOS, with the pending list empty, and every case agrees with the oracle.
