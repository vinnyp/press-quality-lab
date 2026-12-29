# Judge 1.1: what differs from 1.0

Version 1.0 is the sealed folder `docs/specs/judge-1.0/`. This folder holds the current text. Its rules are 1.0's, except for the ones below. A request that uses neither new field, and whose baseline entries were all made under 1.0, gets the output 1.0 gives, apart from the version string.

**Why there is a new version.** An offline grade no longer runs a command whose author says it can change data in a remote service. Under 1.0 a check that needs such a command could only be Unobserved, and its dimension then blocks a green run. A tool with a remote delete could never pass. Version 1.1 gives such a check a result of its own, which is never green and does not by itself block the run.

| Rule | What changed | Why | Cases | Seeded mistake |
|---|---|---|---|---|
| §1 Left out, Surface; schema `not_run`, `surface` | A plain check can say that it was left out as remote, and that it runs only a help request or an undeclared bare program. Both fields may be omitted | The judge has to tell these apart from a check that could not be measured | 384, 393, 460 to 464, 471 to 476 | An omitted field rejects the request |
| X3 | Evidence for a check that was left out rejects the request | A check cannot be both left out and measured | 450 to 453, 465 to 468, 470 | The evidence is ignored |
| X5 | A prompt or comparison check cannot be left out or be a surface check | Only plain checks run the subject's own commands offline | 454 to 459, 467, 469 | Only plain checks are tested |
| X11 | A retired check may be in the required set when it was left out | Without this, no anchor could follow a relabelled command: N5 asks for the check to be retired, and X11 refused it | 437 to 442, 449, 468, 469 | Every retired check in the set is rejected |
| C0 | A check that was left out is Not run, `remote` | It is neither held nor failed, and nothing went wrong | 384, 385, 398 to 401, 409, 475, 476 | It is Unobserved |
| D6, markers | Only a tested marker makes a dimension XPASS or is listed as stale. A marker is tested when no check of its record and dimension was left out | The failure it expects may be in the check that was left out. Calling the marker out of date would be a claim nobody measured, and N4 would then refuse the anchor | 391, 392, 414 to 422 | Every marker on the dimension counts |
| D7a | A dimension that no other rule decides is NOT-CHECKED when a crediting check on it was left out | It has to be told apart from a dimension nothing covers | 384, 385, 403 to 407, 411, 419 | It is UNCOVERED; or a check that gives no credit is enough |
| G5a | A group with nothing red, gapped, known-defect or green is NOT-CHECKED when a dimension in it is | The same, one level up | 386, 410 to 413 | It is N/A |
| V2 | When a check was left out, a run passes only if a green dimension has a crediting check that held and is not a surface check | A tool whose every command is remote would otherwise pass on its help text | 386 to 397, 445, 473, 474 | The clause is missing; or a surface check satisfies it; or a held check on an N/A dimension does |
| E1, E6 | An entry whose check was left out is Missing | Declaring a command remote must not drop a failing check unseen | 423 to 429 | The entry is Not compared, or is passed over |
| E2, E7, version policy | Entries made under 1.0 and 1.1 compare. No other version does | `held` and `failed` mean the same in both, so live, replay and steering baselines stay valid | 425, 430 to 434, 446, 447 | Only the judge's own version compares; or every version does |
| N5 | An anchor must name a baseline check that was left out as retired | The check leaves the baseline on purpose or not at all. This holds even if the same edit moves the check out of scope | 435, 436, 444, 445, 448, 449, 477 | Only an absent check has to be named |
| §1 Condition; trial rules version | A condition covers the version of the rules for trials, `1.0`, in place of the rulebook version | Those rules did not change, so stored trials keep counting | none: the judge never looks inside a condition | none in the judge; the engine's test of a fixed condition digest holds it |
| Contract §2, §4 and output schema | The wire form of all of the above: `not_run`, `C0`, `D7a`, `G5a`, `NOT-CHECKED`, `remote`, and `rulebook_version` `1.1` | | every case above | A wrong spelling fails the output schema |

The errata of 1.0 (`docs/specs/judge-1.0-errata.md`) still apply to the text carried over, except where it says that a run or a dimension has no other plain word: NOT-CHECKED adds one, "not checked", below the level of a run.
