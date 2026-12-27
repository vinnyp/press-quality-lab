# Steering collection specification 1.2: seal

The owner ratifies `steering-collection-1.2/` by merging the pull request that adds it, together with conformance collection 1.5 (`conformance-collection-1.5-seal.md`). Both are sealed in that pull request.

## What was ratified

- **The folder.** `steering-collection-1.2/KIT.sha256` lists all 2,849 of its other files. The SHA-256 of `KIT.sha256` is `8659b6f2a1bb9ca99b7ca0df32f90a2cc35379f93fb0a3cfad8a63486d40a0ce`.
- **The text.** The SHA-256 of the `shasum -a 256` lines of `CASES.md`, the eight text files and `schema/*.json`, sorted by path, is `1d87f53a2564431e0e0a5a0f2660e16025fb6bf336f228957cc49addc806276f`.
- **The corpus.** 227 cases, as in 1.1.
- **What 1.2 changes.** It moves steering to conformance collection 1.5 and its formats, and adds Claude Sonnet 5.6 and Claude Opus 5.6 to the price table. The rules on how a trial is run, isolated and stored are 1.1's, so stored trials keep counting.

## The price table (LS41)

Every value of LS41's table was read again from the provider's public pricing and model pages on 2026-12-27, and each matches the table:

| Model | Base input | 5-minute cache write | 1-hour cache write | Cache read | Output | Largest output | Context ceiling |
|---|---|---|---|---|---|---|---|
| `claude-sonnet-5-6` | 2 | 2.5 | 4 | 0.1 | 10 | 128K | 1M |
| `claude-opus-5-6` | 4 | 5 | 8 | 0.2 | 20 | 128K | 1M |
| `claude-sonnet-5-5` | 2 | 2.5 | 4 | 0.1 | 10 | 128K | 1M |
| `claude-opus-5-5` | 4 | 5 | 8 | 0.2 | 20 | 128K | 1M |
| `claude-haiku-5-5`, prompts over 100,000 tokens | 0.5 | 0.625 | 1 | 0.05 | 2.5 | 128K | 1M |

- **Sources.** `https://platform.claude.com/docs/en/about-claude/pricing` and `https://platform.claude.com/docs/en/models/overview`.
- **Higher price sets.** No row's model has a higher price set at any prompt length: the Sonnet and Opus rows' models price the full 1M context at standard rates, and Haiku 5.5's row is the higher of its two sets. Fast mode (Opus 5.6 and Opus 5.5 at 8 and 40) and US-only inference (1.1 times every price) are priced above the standard rates and are outside the table, as LS41 states.
- **Models the table does not hold.** A subject file that names any other model, Claude Fable 5.2 included, is refused with `model_unpriced`. Adding a model needs a new steering version.

## The private half

1.2 adds no private case. 1.0's private half carries forward (`steering-collection-1.0-seal.md`).

## The evidence

The evidence is shared with conformance collection 1.5; see `conformance-collection-1.5-seal.md`. No live steering trial ran for this version before the seal.

Added 2026-12-27, after the merge: one approved run of 16 trials used Claude Sonnet 5.6. The model served was the one asked for, and the reported cost equals the cost worked out by hand from the token counts (`docs/plans/2026-12-26-conformance-1.5-close-out.md`). No run has used Claude Opus 5.6.

## How it was checked

- **The text** was reviewed with conformance collection 1.5's (`docs/agent-reviews/2026-12-26-collection-1-5-draft-peer-reviews.md`).
- **The corpus.** The cases the scripted agent drives pass the corpus runner on Linux CI and on macOS, with the pending list empty.
- **The two new prices.** A test checks the planned cost of a trial for Claude Opus 5.6 and Claude Sonnet 5.6 against the table.
