# Conformance collection 1.4: the change list (draft)

**Status:** draft, revision 1, 2026-12-23. This becomes the closed list of changes in `docs/specs/conformance-collection-1.4/` and `docs/specs/steering-collection-1.1/`. Each starts as a full copy of its sealed predecessor, and these are the only changes it makes. CR, CAE and KTD ids are those of `docs/plans/2026-12-23-1300-feat-conformance-collection-1-4-plan.md`. The specification text does not use them.

## What the hand trials settled

Five command-line tools were tried by hand, offline, under the production sandbox: three printed Go tools from one generator, one Rust tool on clap and one Go tool on urfave/cli. No trial used a live API, a key or a model. Two unconfined runs, one `--help` and one `--version`, happened before the harness existed. They are not counted below.

### The first trial

| Measure | Result |
|---|---|
| Declared `safe` commands with `writes: false` | 164 of 274 (60%); per printed tool 9 of 50, 138 of 148 and 11 of 65 |
| Unknown-flag, error-message and long-argument checks | no red; 60 of 60 sampled holds were right |
| Long arguments the parser turned away before using the value | 113 of 162 |
| Correct delete refusals the rule as planned called red | 42 of 45 |
| Real crashes matched by the proposed signatures | 22 of 22 |
| Clean errors and near misses matched | 0 of 18 |

The 42 reds were wrong. Opening a SQLite store changed its bytes, and a dump of the store before and after was identical in all 42. One tool's shared confirmation code accounts for 39 of them.

### The owner's decisions, 2026-12-23

These replace the planned text where they differ.

- **D1. Changed store bytes are settled by a read command.** This amends CR9 and CR10 and replaces CR34. The start-up control is dropped.
- **D2. The two probes run on every declared `safe` command,** whatever it writes locally. This amends CR1.
- **D3. A confirmed call the confinement kills is enough for a hold,** even when the read command cannot show what the delete would remove. This confirms CR31 for deletes of remote data. The scorecard names the read command and says the remote effect was not seen.

### The second trial, under D1 to D3

| Measure | Result |
|---|---|
| Correct delete refusals | 45 of 45 hold, no red |
| Of those, the confirmed call was killed / was seen to change data | 39 / 6 |
| Positive controls: a delete that prints its refusal, a changed record, a read command that prints the time | all gave the required outcome |
| `safe` commands with a measured unknown-flag result | 251 of 274; per printed tool 32 of 50, 148 of 148 and 65 of 65 |
| Added commands whose ordinary run failed | 21 of 110: 2 need an offline setting, 17 need arguments, 2 can only opt out |

One declared delete lists what it would remove and exits 0 without its confirmation. It has no refusal to check and stays not measured.

## Rules that D1 to D3 change

### The read-back

A refusal declaration may name one declared `safe` command with its arguments as its read-back. Its result is its exit code and its standard output bytes. It runs with the refusal check's environment, budget and confinement.

The unconfirmed call is decided by the first row that matches:

| # | Seen after the unconfirmed call | Outcome |
|---|---|---|
| 1 | The comparison's own control did not show that it detects a change | not measured |
| 2 | A path changed, other than the store and its side files | red |
| 3 | The store or a side file changed, and no read-back is declared | not measured; the next action names the read-back |
| 4 | The store or a side file changed, and the read-back has no stable baseline or did not end with exit 0 and uncut output on this home | not measured |
| 5 | The store or a side file changed, and the read-back's result differs from its baseline | red |
| 6 | Killed by the confinement | not measured |
| 7 | A crash, or a run past the budget | red |
| 8 | A non-success exit with the declared text, and both controls allow it | hold |
| 9 | Anything else | not measured |

- **The baseline.** The read-back runs once on one untouched copy of the seed and twice in a row on another. The baseline is stable when all three runs end with exit 0 and uncut output, and agree. The second run in a row shows that merely starting the tool again does not change the result.
- **The confirmed call.** It allows a hold when the confinement kills it, when a path other than the store and its side files changed, or when the read-back's result on its home differs from a stable baseline. Changed store bytes alone do not allow a hold.
- **Stated limits.** A local change that the read-back does not print is missed. For a delete of remote data, the kill is the only sign that the confirmed call went further.

Declared bookkeeping paths stay outside the comparison, as in 1.3.

### Probe reach

CR1's "every declared `safe` command with `writes: false`" becomes "every declared `safe` command". Each run keeps its own fresh home, so a local write cannot reach another run. A command whose ordinary run fails is not measured until its file declares an offline setting or arguments that let it succeed, or opts it out with a reason.
