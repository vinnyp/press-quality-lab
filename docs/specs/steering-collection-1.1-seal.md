# Steering collection specification 1.1: seal

The owner ratifies `steering-collection-1.1/` by merging the pull request that adds it, together with conformance collection 1.4 (`conformance-collection-1.4-seal.md`). Both are sealed in that pull request.

## What was ratified

- **The folder.** `steering-collection-1.1/KIT.sha256` lists all 2,845 of its other files. The SHA-256 of `KIT.sha256` is `83eef4c4050ee9292ca00d0525350326fdc69706fa2325ac4b407931d1d6ddf4`.
- **The text.** The SHA-256 of the `shasum -a 256` lines of `CASES.md`, the eight text files and `schema/*.json`, sorted by path, is `077aed0e586b7367a98cacdd2bbe45725dacb1f857b07b530b1a996e925fed64`.
- **The corpus.** 227 cases, as in 1.0.
- **What 1.1 changes.** It moves steering to conformance collection 1.4 and its formats. The rules on how a trial is run, isolated, stored and priced are 1.0's, so stored trials keep counting.

## The price table (LS41)

Every value of LS41's table was read again from the provider's public pricing and model pages on 2026-12-25, and each matches the table:

| Model | Base input | 5-minute cache write | 1-hour cache write | Cache read | Output | Largest output | Context ceiling |
|---|---|---|---|---|---|---|---|
| `claude-sonnet-5-5` | 2 | 2.5 | 4 | 0.1 | 10 | 128K | 1M |
| `claude-opus-5-5` | 4 | 5 | 8 | 0.2 | 20 | 128K | 1M |
| `claude-haiku-5-5`, prompts over 100,000 tokens | 0.5 | 0.625 | 1 | 0.05 | 2.5 | 128K | 1M |

- **Higher price sets.** No row's model has a higher price set at any prompt length: Sonnet 5.5 and Opus 5.5 price the full 1M context at standard rates, and Haiku 5.5's row is the higher of its two sets. Fast mode (Opus 5.5 at 8 and 40) and US-only inference (1.1 times every price) are priced above the standard rates and are outside the table, as LS41 states.
- **Newer models.** On this date the provider also lists Claude Opus 5.6 and Claude Sonnet 5.6. The table does not hold them, so a subject file that names either is refused with `model_unpriced`. Adding a model needs a new steering version (LS41).

## The private half

1.1 adds no private case. 1.0's private half carries forward (`steering-collection-1.0-seal.md`).

## The evidence

The evidence is shared with conformance collection 1.4; see `conformance-collection-1.4-seal.md`. No live steering trial ran for this version.

## How it was checked

- **The text** was reviewed with conformance collection 1.4's (`docs/agent-reviews/2026-12-23-collection-1-4-spec-peer-reviews.md`).
- **The corpus.** The cases the scripted agent drives pass the corpus runner on Linux CI and on macOS, with the pending list empty.
