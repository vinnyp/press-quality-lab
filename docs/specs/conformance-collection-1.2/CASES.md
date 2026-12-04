# The corpus

Each directory under `cases/` is one case in the format QT6 of `collection-contract.md` defines. A judge-checked case holds the judge input a collector must send, its preimages, and the judge's whole output with the engine's exit code; a live case whose grade a relay's end ended also holds the judge's own exit code, because the engine exits 70 whatever the verdict. A derivation-only case, a plan-only live case included, ends before any record exists and names the rule that decides its exit code.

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
- QL25: deleting a recording changes the store, which a case does not expect. The engine tests of `pql delete-recording`, in `internal/recording` and `internal/store`, cover it, with and without `--with-live`.
- QL61, QL62, QL63: launcher evidence, CI workflows and the private half are repository and governance actions.
- QL27, QL59 (`approval_declined`): declining needs a person at a terminal, and a case runs with no terminal. The engine test of `cmd/pql`'s grade command, which injects the terminal check, covers it.
- QL27, QL59 (`nonce_expired`): a nonce expires after 24 hours, and no seam moves the engine's clock. The engine test of the approval store in `internal/store` covers it.
- QL29, QL59 (`relay_unusable`, `copy_changed`, `relay_bind`): each needs a `pql-relay` that is missing, from another build, changed between its two checks, or unable to bind, and a case builds the engine and its relay unchanged. The engine tests of the relay client in `internal/unconfined` cover them, each with a passing twin.
- QL47 (`key_short`) in a live case: every key a live case supplies begins `pql-synthetic-` and is longer than the floor. A replay case, whose canary follows the declared key form (QL11) and is shorter than the floor when that form is, expresses it instead, and the key-leak family's engine test in `internal/collect` covers the live path.
- QL38 (`calls_exceeded`): the cause needs an invocation to reach its time ceiling after more requests than its declared maximum, which takes minutes of real time per run. The engine tests of plan unit U17, in `internal/decide`, cover it with a controlled clock.
- QL29, QL34 (`unattributed_exchange`): the cause depends on when a background request arrives relative to an invocation's end or between tool calls, which a case cannot time reliably. The engine tests of plan unit U12, in `internal/relay`'s attribution, cover it.
- QL32 (`recording_bound`): reaching the grade's request count or the set's size needs more exchanges than a case can afford to run. The engine tests of `internal/relay`'s bounds and `internal/recording`'s set size cover it.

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

## Migrated offline cases

- `case-001`: QS6, QS7, QS9, QD1, QD2, QD3, QP1, QP2, QP3, QP4, QP5, QP6, QP7, QP9, QP10, QP11, QA2, QA3, QA4, QA7, QA9, QE2, QE3, QE7, QE8, QE9, QE14, QE19, QT2, QT3, QT4, QT5, QT6; judge-checked; exit 0.
- `case-002`: QS6, QS7, QS9, QD1, QD2, QD3, QP1, QP2, QP3, QP4, QP5, QP6, QP7, QP9, QP10, QP11, QA2, QA3, QA4, QA7, QA9, QE2, QE3, QE7, QE8, QE9, QE14, QE19, QT2, QT3, QT4, QT5, QT6, QA8; judge-checked; exit 0.
- `case-003`: QO1, QH6, QT1, QT4; judge-checked; exit 4.
- `case-004`: QO1, QH9, QT4; judge-checked; exit 4.
- `case-005`: QH8, QT4; judge-checked; exit 4.
- `case-006`: QH26, QP11, QT4; judge-checked; exit 4.
- `case-007`: QP9, QT4; judge-checked; exit 4.
- `case-008`: QO7, QH27, QT4; judge-checked; exit 4.
- `case-010`: QA2, QA4, QA9, QO5; judge-checked; exit 1.
- `case-011`: QA9, QA2, QO5; judge-checked; exit 1.
- `case-012`: QP6, QP7; judge-checked; exit 1.
- `case-013`: QP6, QP7; judge-checked; exit 1.
- `case-014`: QP6, QP9, QH25, QP7; judge-checked; exit 1.
- `case-015`: QP8, QP7; judge-checked; exit 1.
- `case-016`: QP6, QP7, QP8; judge-checked; exit 0.
- `case-017`: QP6, QP7, QP8; judge-checked; exit 0.
- `case-018`: QP11, QO7, QH27, QH28; judge-checked; exit 4.
- `case-019`: QP11, QO7, QH27, QH28; judge-checked; exit 4.
- `case-020`: QD3, QD4, QP1; judge-checked; exit 4.
- `case-021`: QD3, QD4, QP1; judge-checked; exit 4.
- `case-022`: QD3, QS5; judge-checked; exit 1.
- `case-023`: QP3, QE10; judge-checked; exit 1.
- `case-024`: QE10, QP3; judge-checked; exit 0.
- `case-025`: QE10, QP3, QP4; judge-checked; exit 0.
- `case-026`: QD2, QD6; judge-checked; exit 0.
- `case-030`: QP12, QO7; judge-checked; exit 1.
- `case-031`: QP12, QO7; judge-checked; exit 1.
- `case-032`: QP12, QO7; judge-checked; exit 1.
- `case-033`: QP12, QO7; judge-checked; exit 1.
- `case-034`: QP12, QO7; judge-checked; exit 1.
- `case-035`: QP12, QO7; judge-checked; exit 1.
- `case-036`: QP12, QO7; judge-checked; exit 1.
- `case-037`: QP12, QO7; judge-checked; exit 1.
- `case-038`: QP12, QO7; judge-checked; exit 1.
- `case-039`: QP12, QO7, QP7; judge-checked; exit 1.
- `case-040`: QP13, QO7, QP7; judge-checked; exit 4.
- `case-041`: QD2, QD3; judge-checked; exit 0.
- `case-042`: QD2, QD3; judge-checked; exit 0.
- `case-043`: QD2, QD3; judge-checked; exit 0.
- `case-044`: QD5, QD2; judge-checked; exit 4.
- `case-045`: QD5, QD2; judge-checked; exit 4.
- `case-046`: QD5, QD2; judge-checked; exit 4.
- `case-047`: QD2; judge-checked; exit 4.
- `case-048`: QD2; judge-checked; exit 4.
- `case-050`: QA4, QA2; judge-checked; exit 0.
- `case-051`: QH17, QO6, QA6; judge-checked; exit 4.
- `case-052`: QA6; judge-checked; exit 4.
- `case-053`: QA6; judge-checked; exit 4.
- `case-054`: QA6; judge-checked; exit 4.
- `case-055`: QO6, QA6; judge-checked; exit 4.
- `case-056`: QA6; judge-checked; exit 4.
- `case-057`: QA7, QO5; judge-checked; exit 1.
- `case-058`: QO5, QA9, QA7; judge-checked; exit 1.
- `case-059`: QA3, QA8; judge-checked; exit 4.
- `case-060`: QS5, QS8; judge-checked; exit 4.
- `case-061`: QS5, QS9; judge-checked; exit 4.
- `case-062`: QS5, QS9; judge-checked; exit 4.
- `case-063`: QS5, QS6, QP10; judge-checked; exit 4.
- `case-064`: QS5, QD1; judge-checked; exit 4.
- `case-065`: QS5, QP10; judge-checked; exit 4.
- `case-066`: QS5, QS4; judge-checked; exit 4.
- `case-067`: QE11; judge-checked; exit 3.
- `case-068`: QE11; judge-checked; exit 0.
- `case-069`: QS6, QS7, QS9, QD1, QD2, QD3, QP1, QP2, QP3, QP4, QP5, QP6, QP7, QP9, QP10, QP11, QA2, QA3, QA4, QA7, QA9, QE2, QE3, QE7, QE8, QE9, QE14, QE19, QT2, QT3, QT4, QT5, QT6, QA1, QH21; judge-checked; exit 0.
- `case-070`: QS6, QS7, QS9, QD1, QD2, QD3, QP1, QP2, QP3, QP4, QP5, QP6, QP7, QP9, QP10, QP11, QA2, QA3, QA4, QA7, QA9, QE2, QE3, QE7, QE8, QE9, QE14, QE19, QT2, QT3, QT4, QT5, QT6, QA8, QA1; judge-checked; exit 0.
- `case-071`: QT2, QE21; judge-checked; exit 5.
- `case-072`: QO4, QH24, QP6; judge-checked; exit 1.
- `case-073`: QO4, QH24, QT4; judge-checked; exit 4.
- `case-074`: QP6, QS6; judge-checked; exit 4.
- `case-075`: QH24, QT4; judge-checked; exit 4.
- `case-076`: QO5, QP6; judge-checked; exit 1.
- `case-077`: QO3, QH21; judge-checked; exit 4.
- `case-078`: QO5, QH21, QT4; judge-checked; exit 1.
- `case-079`: QO5, QT4; judge-checked; exit 4.
- `case-080`: QO3, QE13; judge-checked; exit 4.
- `case-081`: QO3, QE13; judge-checked; exit 4.
- `case-082`: QO3, QE13; judge-checked; exit 4.
- `case-083`: QO3, QH14, QE13; judge-checked; exit 4.
- `case-084`: QO3, QH14, QE13; judge-checked; exit 4.
- `case-085`: QO3, QE13; judge-checked; exit 4.
- `case-086`: QO3, QE13; judge-checked; exit 4.
- `case-087`: QO3, QH27, QP11, QE13; judge-checked; exit 4.
- `case-088`: QP9, QH25, QP6; judge-checked; exit 1.
- `case-089`: QO5, QH21, QT4; judge-checked; exit 1.
- `case-090`: QO1, QS5, QH6; judge-checked; exit 4.
- `case-091`: QS5, QD4; judge-checked; exit 4.
- `case-092`: QH8, QA6; judge-checked; exit 4.
- `case-093`: QA9; judge-checked; exit 4.
- `case-094`: QA9, QA3, QA4, QA7; judge-checked; exit 0.
- `case-095`: QO2, QH4, QH5, QH7, QO7; judge-checked; exit 4.
- `case-096`: QP1, QP2, QP3, QP4; judge-checked; exit 4.
- `case-097`: QO3; judge-checked; exit 4.
- `case-098`: QO3, QS7; judge-checked; exit 4.
- `case-099`: QS7; judge-checked; exit 4.
- `case-100`: QS2, QE5, QE6, QE16; derivation-only; exit 2.
- `case-101`: QS4, QE5, QE6, QE16; derivation-only; exit 2.
- `case-102`: QS3, QE5, QE6, QE16; derivation-only; exit 2.
- `case-103`: QS5, QE5, QE6, QE16; derivation-only; exit 2.
- `case-104`: QS6, QE5, QE6, QE16; derivation-only; exit 2.
- `case-105`: QS6, QE5, QE6, QE16; derivation-only; exit 2.
- `case-106`: QS6, QE5, QE6, QE16; derivation-only; exit 2.
- `case-107`: QS7, QE5, QE6, QE16; derivation-only; exit 2.
- `case-108`: QS7, QE5, QE6, QE16; derivation-only; exit 2.
- `case-109`: QS7, QE5, QE6, QE16; derivation-only; exit 2.
- `case-110`: QS8, QE5, QE6, QE16; derivation-only; exit 2.
- `case-111`: QS9, QE5, QE6, QE16; derivation-only; exit 2.
- `case-112`: QS9, QE5, QE6, QE16; derivation-only; exit 2.
- `case-113`: QS10, QE5, QE6, QE16; derivation-only; exit 2.
- `case-114`: QS11, QE5, QE6, QE16; derivation-only; exit 2.
- `case-115`: QS11, QE5, QE6, QE16; derivation-only; exit 2.
- `case-116`: QS11, QE5, QE6, QE16; derivation-only; exit 2.
- `case-117`: QS12, QE5, QE6, QE16; derivation-only; exit 2.
- `case-118`: QP7, QE5, QE6, QE16; derivation-only; exit 2.
- `case-119`: QP10, QE5, QE6, QE16; derivation-only; exit 2.
- `case-120`: QP10, QE5, QE6, QE16; derivation-only; exit 2.
- `case-121`: QP10, QE5, QE6, QE16; derivation-only; exit 2.
- `case-122`: QP10, QE5, QE6, QE16; derivation-only; exit 2.
- `case-123`: QA4, QE5, QE6, QE16; derivation-only; exit 2.
- `case-124`: QA4, QE5, QE6, QE16; derivation-only; exit 2.
- `case-125`: QA9, QE5, QE6, QE16; derivation-only; exit 2.
- `case-126`: QA9, QE5, QE6, QE16; derivation-only; exit 2.
- `case-127`: QA9, QE5, QE6, QE16; derivation-only; exit 2.
- `case-128`: QA9, QE5, QE6, QE16; derivation-only; exit 2.
- `case-129`: QS1, QE5, QE6, QE16; derivation-only; exit 2.
- `case-130`: QE4, QT2; judge-checked; exit 1.
- `case-131`: QE4, QT2, QE11; judge-checked; exit 1.
- `case-132`: QE4, QT2; judge-checked; exit 4.
- `case-133`: QE4, QT2; judge-checked; exit 0.
- `case-134`: QE4, QT2, QE1; judge-checked; exit 4.
- `case-135`: QA9, QA2; judge-checked; exit 0.
- `case-136`: QE6, QE11, QE5, QE16; derivation-only; exit 2.
- `case-137`: QE4, QE2, QT2; judge-checked; exit 4.
- `case-138`: QP9, QP1; judge-checked; exit 4.
- `case-139`: QA3, QA4; judge-checked; exit 4.
- `case-140`: QA3, QA4, QA9; judge-checked; exit 1.
- `case-141`: QA3; judge-checked; exit 0.
- `case-142`: QP7, QP12; judge-checked; exit 0.
- `case-143`: QT2, QE21, QE9; judge-checked; exit 0.
- `case-144`: QP11, QE8, QP10; judge-checked; exit 4.
- `case-145`: QP2, QS6, QP6; judge-checked; exit 0.
- `case-146`: QD2, QD3; judge-checked; exit 0.
- `case-147`: QD2; judge-checked; exit 0.
- `case-148`: QS7, QE2, QE9; judge-checked; exit 4.
- `case-149`: QO7, QP11, QE8; judge-checked; exit 0.
- `case-150`: QO7, QO3; judge-checked; exit 4.
- `case-151`: QO7, QP11; judge-checked; exit 4.
- `case-152`: QA9, QE10, QA7; judge-checked; exit 4.
- `case-153`: QA4, QE10; judge-checked; exit 4.
- `case-154`: QA9, QA4; judge-checked; exit 4.
- `case-155`: QA9, QA4; judge-checked; exit 4.
- `case-156`: QA9, QE10; judge-checked; exit 1.
- `case-157`: QA9; judge-checked; exit 1.
- `case-158`: QR1, QR2, QR3, QR7, QR15, QR18; judge-checked; exit 0.
- `case-159`: QR2, QR7, QR15, QR18; judge-checked; exit 0.
- `case-160`: QR2, QR7, QR15, QR18; judge-checked; exit 0.
- `case-161`: QR2, QR7, QR15, QR18; judge-checked; exit 0.
- `case-162`: QR2, QR7, QR15, QR18; judge-checked; exit 0.
- `case-163`: QR2, QR7, QR15, QR18; judge-checked; exit 0.
- `case-164`: QR2, QR7, QR15, QR18; judge-checked; exit 0.
- `case-165`: QR2, QR7, QR15, QR18; judge-checked; exit 0.
- `case-166`: QR1, QR3; judge-checked; exit 0.
- `case-167`: QR4; judge-checked; exit 0.
- `case-168`: QO1, QE12; judge-checked; exit 4.
- `case-169`: QH2, QE12; judge-checked; exit 4.
- `case-170`: QH2, QH6, QE12; judge-checked; exit 4.
- `case-171`: QH9, QE12; judge-checked; exit 4.
- `case-172`: QR5, QR7, QR15, QR18; judge-checked; exit 1.
- `case-173`: QR5, QR7, QR15, QR18; judge-checked; exit 1.
- `case-174`: QR8, QR7, QR15, QR18; judge-checked; exit 1.
- `case-175`: QR3, QE12; judge-checked; exit 4.
- `case-176`: QR3, QE12; judge-checked; exit 4.
- `case-177`: QE23; derivation-only; exit 2.
- `case-178`: QR5, QR8, QR7, QR15, QR18; judge-checked; exit 1.
- `case-179`: QO1, QH6, QE12, QT4; judge-checked; exit 4.
- `case-180`: QO1, QH2, QE12, QT4; judge-checked; exit 4.
- `case-181`: QR5, QE23, QT6, QR7, QR15, QR18; judge-checked; exit 1.

## Live and replay cases

Generated by `scripts/build-live-case.py`; edit the specs in `scripts/live-cases/`.

| Case | Mode | Rules |
|---|---|---|
| case-182 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6 |
| case-183 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6 |
| case-184 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48 |
| case-185 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48 |
