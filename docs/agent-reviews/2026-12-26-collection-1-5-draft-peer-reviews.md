# Reviews of the drafts of conformance collection 1.5 and steering 1.2

Date: 2026-12-26. Drafts read: commit `4ec2f470`. Corrected in `b3fa5bee` and the commit that adds this file. The change list's row C37 names what changed.

Reviewers, none of whom wrote the drafts: standards, measurement, security and tests, each on Claude, and a staff engineer on a different model (Gemini, through `agy`). The writer checked each finding against the text before acting on it.

| Finding | Raised by | Check | Disposition |
|---|---|---|---|
| Overlapping replacements in a JSON body can be joined in two ways | engineer B1 | confirmed on `1234567887654321` with two masked values | QL69: one ordered list |
| Where a plain spelling is looked for, and what wins over it | engineer B2 | confirmed | QL69 |
| A canary inside a longer number can match a request that was never recorded | engineer B3 | confirmed | QL56 |
| Nothing makes a set with missing or extra `masks` unusable | engineer B4, standards M6 | confirmed | QL55 |
| The case schema refuses every new tag, and no check notices | tests, Blocker | confirmed | pattern, and a kit check shown to fail when a tag is missing |
| QT5 as drafted makes three published recordings invalid | tests | confirmed: they are `1.1` with no `refusal` key | QT5, schema, example 111 |
| A check can hold on a body a mask broke | measurement M1 | confirmed: the guard read only `not_held` | the owner chose to guard both; QL70, R125, AE75 |
| A preview that deletes can hold | measurement M2 | confirmed by walking QP21's rows | QP21 |
| A red after an earlier tool call carries no mark | measurement M3 | confirmed; R126 asks for the mark | QL70 |
| The scan can pass over a secret in a base64 run or a redirect | security 1, 2 | confirmed: "replaced or wrote" covers both | QL23 |
| Overlapping parts of a standard input, and one inside a JSON string | security 3, 4 | confirmed | QE18 |
| A number written with an exponent is not masked | security 5 | confirmed; 1.4 has the gap too | the sentence corrected, and a stated limit |
| QO3 says such checks are never red | standards M8 | confirmed: rows 3 and 4 of QP21 and QO7 come first | QO3 |
| QL40, QL58, QR9, the readings rows and QE25 lag the new clauses | standards, engineer | confirmed | corrected |
| The lists of masks accept what the text forbids | tests | confirmed | schema, with a failing example for each rule |
| `listed.masks` and `listed.stdin` are not tied to the mode | tests | confirmed | schema, with failing examples |
| The kit reads only `live` for a store check's credit | tests, engineer | confirmed | `common.py` |
| A case cannot show that a replacement is right | tests | confirmed: a set's bytes are never compared | engine tests prove it; C37 says so |
| `row:QL70.live_outcome_stands` has no possible case | tests | confirmed | an entry in `CASES.md` when the cases migrate |
| Name the kind of the red a guard replaced | measurement m4 | true, and no verdict depends on it | declined: the entry names the check and its live outcome |
| A base64 value echoed with `\/`, and a secret holding a quote in JSON, match no form | security | 1.4 has both gaps | left for a later version |

Not checked by any reviewer: the prices against the provider's pages (done on the date of the seal), and real confinement behaviour.

## Blind derivation

Two readers on different models, one of them Gemini, derived the results of 29 inputs from the text alone, at commit `8eb19757`. The writer had recorded the expected results first. Both readers gave the expected result for every input, except where they called the text open: the span of a mask in quotes (both), and `behaviour_version` (one gave both readings, the other the expected one).

| Open to two readings | Raised by | Disposition |
|---|---|---|
| Whether the listed span of a mask in quotes includes the quotes | both | QL55: it does |
| `behaviour_version` with no `refusal` key and `kept` text of a cut stream | both | QT5 |
| One `j` for the set, or one for each number | Gemini | QL69: one for the set, as the limits already assumed |
| Which bodies are JSON when a canary takes a number mask | Gemini | QL56: those of QL69 |
| Whether a match that is exactly an array is held by that array | Gemini | QL69: it is |
| Encoded masks in the mark of an old set | Gemini | QL70: they count |
| What is trimmed and counted in a standard input | Gemini | QE18 |
| Which reason comes first for an unused `store` description | Gemini | QE25 |
| `confirmed_removed_file` where the sign does not count | Gemini | QE25: it says what was seen |
| A stale steering version in `collection-rules.md` | Claude | corrected |

## Found while building

| Open or wrong in the text | Raised by | Disposition |
|---|---|---|
| A grade that writes no recording set was to agree with one that does on when no number mask is free. It cannot: a value learned late can make an earlier number a masked one | the coding worker, with two histories that need different answers | QL69: such a grade gives no number masks |
| Two adjacent masks in one base64 run shared a character, so their spans overlapped, and padding belonged to neither | the reviewer of the masking code | QL23: the first mask has the shared character, and the padding belongs to the mask before it |
| Whether a line's own line feed belongs to the line, for a match that begins at it | checking the fixes to the masking code | QL69, row `lines`: it does not, and it is kept |

The review of the masking code (`internal/livemask`, commit `faff2ed0`) found no leak that the final scan accepts and no body that stopped parsing, in several hundred thousand random sets. It found one wrong replacement (a text mask over a whole number overwritten by a number mask), base64 spans that were too short, one span for the two masks of a Basic-auth form, five steps whose cost grew with the square of the input, a match in outer whitespace that was dropped, and three lint failures. Each was reproduced by a failing test and fixed. The inputs that took 5 to 30 seconds now take about 0.2 seconds.

The review of recording version 2 (commit `8b9dfb3f`) wrote and read about 16,000 random sets. It found no leak, no wrong match and no refusal of a set the writer called usable, and sets of versions 1.2 to 1.4 were read and matched as before. It found two gaps in replay, both confirmed against the text: request assertions still used the version 1 rule for canaries (QL46, QL56), and QL57's second draw of a canary was missing. Both are with a coding worker. Three readings became stated limits in section 12 of `live-and-replay.md`.
