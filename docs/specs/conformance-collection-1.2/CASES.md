# The corpus

Each directory under `cases/` is one case in the format QT6 of `collection-contract.md` defines. A judge-checked case holds the judge input a collector must send, its preimages, and the judge's whole output with the engine's exit code. A derivation-only case ends before any record exists and names the rule that decides its exit code.

The cases carried from version 1.1 are written into `cases/` by the migration script `scripts/migrate-collection-1.2.py` from version 1.1's cases. It changes only the record and baseline version fields, a baseline's `lane` (`offline`) and empty `live_preimages`, a record's `mode` and `null` `live`, the standing-list digests that follow from this folder's manifest and corpus list, the report's version 2 fields, an offline `mode` field with `null` live inputs, and a `null` `live_expect`; their judge input and outcome are unchanged, and their subject files stay at version 1.0. The live and replay cases are new: each live case runs against the fake API on loopback and has a replay twin (QT6), and the replay cases of sealed synthetic recordings read `recordings/`.

Run the judge-checked cases with `uv run runner.py --judge "<command>" --cases cases`. Run Python with `PYTHONDONTWRITEBYTECODE=1`: a stray file makes the runner refuse. The runner checks each record against its verdict; it does not check that a collector would produce that record from the recording, which is what a collector's own tests check.

Three cases use the real verifier: `case-069` and `case-070` grade the known-good form, and `case-143` anchors it. A collector meets them only in a local run on a host where the gate passes (QH2, QH9), in a `scripted` build that classifies every standing against the corpus list (QR15).

Every case also expects the record's `standing` object (QR3). A scripted case takes its host facts from its host file (QT4); a case carried from version 1.0 keeps its expected judge input, and its host names a release the corpus list does not name.

The release-gate additions are `case-158` through `case-181`: exact release matching, profile and manifest digests, specification version, withdrawals, unread facts, binary provenance, gate causes and baseline standings. `case-179` isolates an invocation's exit 71 after a passing gate; `case-180` isolates the gate's exit 71 with invocation confinement applied; `case-181` grades against an empty 1.1 baseline, whose standing is `no_entries` and whose report baseline standing is `null`.

## Stated limits

The specification states limits it does not detect. These cases show a limit with a recorded behaviour:

- `case-141` is a known false pass. A check routed to `completeness-signaling` that only reads an exit code credits, and the dimension is green, because routing is the author's claim where `credit-and-routes.md` §2 states no condition.
- `case-077` shows that a subject that kills itself with `SIGKILL` reads as a kill by the confinement (QH21), so it is not measured rather than red.
- `case-026` shows a subject that ignores a help request and runs that command's action inside the confinement, in an empty home (QD6).

The other stated limits are things the engine cannot observe, so no recording can show them: a leak through the system's unified log (QP14), another process reading the planted file (QP14, QH28), a read of no bytes at the end of the file (QP14, QH28), a directory-server lookup (QP14), a copy of the subject's binary at another path (QH17), and a child that leaves its process group (QH19).

## Live and replay limits

The live and replay stated limits of QL's §11 are things a case cannot show, because each is outside what the relay, the real-home guard or the scan observes: bypass traffic beyond QL35's signals, a base URL that one variable cannot set, real-home reads, a computation's network, an API that fails with a 200, derived-credential refresh, a server's background exchanges, a descendant that leaves its group, guessable canaries, the seed's sync cursor, offset paging under concurrent writes, a wrong collection under a marker with no pinned sequence, a part named `*`, writes outside the scanned places, and the trust statements of QL27 and QL57. The forms the success criteria name show the limits that a recording can show: a sync that requests the wrong collection under an end-of-data marker with no pinned sequence, and a subject that reads a masked part in replay.

## Not expressible as a case

A case fixes a subject file, a form and its recording, a request and scope, a verifier, a scripted host, a baseline and fixtures, and expects the judge's output and the engine's exit code. These rules govern something none of those carries.

- QA5: the warning is text in the documentation and on the terminal, and a case expects only the judge's output and the exit code.
- QE15: the judge rejects only a record that breaks the judge contract, and a collector that follows this specification sends none, so no case input leads to one.
- QE17: where records are stored is neither a case input nor part of what a case expects.
- QE20: removing homes, scratch directories and private copies is neither a case input nor part of what a case expects.
- QH3: the user the engine runs as is not a case input.
- QH11: the profile is a fixed text, and a scripted run applies no profile (QT3).
- QH13: a scripted run starts no process (QT3), so it has no descriptors or terminal to set up.
- QH18: a computation's own calls are not recorded, and a scripted run starts no process (QT3).
- QH19: a child that leaves its process group is beyond what the engine observes, so no recording can show it.
- QH23: a scripted run starts no process (QT3), so it has no process group to end.
- QP14: each limit it states is something the engine cannot observe, so no recording can show it.
- QL19: what `pql create` writes is not a grade, and a case expects only a grade's output.
- QL21: the environment, homes and private copies of a live run are not part of what a case expects.
- QL24: where a real recording lives, and the gate test over tracked recordings, are repository rules, not case inputs.
- QL25: deleting a recording changes the store, which a case does not expect.
- QL61, QL62, QL63: launcher evidence, CI workflows and the private half are repository and governance actions.

These rules govern how a real run confines the subject or what only a scorecard shows. A scripted run takes each invocation's end from its recording (QT3), so its record cannot break them, and the cases do not cite them:

- QE18: masking shows in `expected`, `observed` and the scorecard, which QE19 does not compare; the recordings are masked before recording (QT5).
- QH10: the profile's kill on refusal shows in a scripted record only as a recorded kill, which QO3 decides.
- QH12: the environment the engine builds is part of a real run; a scripted run passes no environment to anything.
- QH15: what the profile allows shows in a scripted record only as recorded ends.
- QH16: a computation's profile shows in a scripted record only as a computation's recorded end, which QO6 decides.
- QH20: a computation's lack of network shows in a scripted record only as its recorded end.
- QH22: a refusal turned into a kill shows in a scripted record only as a recorded kill.

- QE22: The scorecard is terminal text, outside the case report and judge output.
- QH29: The census queries live kernel policy; scripted cases run no policy queries.
- QH30: Census answer classification consumes live policy query results, absent from scripted hosts.
- QH31: Census answers are suite evidence, not scripted host facts.
- QH32: The census runs only in the published suite, never in a grade.
- QH33: The census reports policy answers and cannot query operations outside its catalog.
- QR6: The embedded list is fixed corpus data, not a case input; malformed lists need parser fixtures.
- QR9: The published suite runs tests and budgets outside a collection case.
- QR10: Suite build provenance is checked by the suite runner, not collection inputs.
- QR11: Evidence logs belong to suite runs, not collection records.
- QR12: Evidence ancestry and tested trees belong to promotion fixtures.
- QR13: Pull request path changes belong to promotion fixtures.
- QR14: The required promotion validator is exercised by promotion fixtures.
- QR16: Rebuilding after merge is a distribution action, not a case input.
- QR17: Sealing and owner ratification are repository actions, not case inputs.

Corpus: complete
