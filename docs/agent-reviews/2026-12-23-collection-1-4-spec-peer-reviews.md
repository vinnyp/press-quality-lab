# Peer reviews: conformance collection 1.4 and steering 1.1, draft text

**Target:** the draft folders `docs/specs/conformance-collection-1.4/` and `docs/specs/steering-collection-1.1/`.
**Reviewed at:** commit 52184334 (round 1), 9de84732 (round 2), 828136ef (blind derivation).
**Design round:** the change list `docs/plans/2026-12-24-conformance-1.4-change-list.md`, reviewed before the text was written.

## Reviewers

| Round | Lens | Runtime |
|---|---|---|
| 1 | measurement | Claude |
| 1 | testability | Claude |
| 1 | standards | Claude |
| 1 | staff engineer | Claude |
| 1 | standards, different model | agy, rc 0 |
| 2 | standards, the changes only | Claude |
| 3 | blind derivation from the text alone | Claude |

The measurement lens ran because the change adds checks that decide verdicts. The standards lens ran on two models because the text is published and sealed.

## Round 1

Every Blocker and Major was checked against the text and the schemas before it was accepted. The change list holds each resulting change as A6 to A21.

| Finding | Verified | Disposition |
|---|---|---|
| `may_be_empty` changed authored checks, a false pass (QE7) | yes | fixed, A10 |
| the schemas refused five new causes and the family `exclusion` | yes | fixed; the draft check now compares the tables with the enums |
| no offline case could state a cause | yes | fixed, A14 |
| an excluded entry without `calls` left what it removed open | yes | fixed, A11 |
| an enumeration was sent for a check not in the required set | yes | fixed, A12 |
| QL12, QL15 and QL67 had no order | yes | fixed, A11 |
| any changed file let the confirmed control pass | yes | fixed, A6; the six trial holds on changed data also show in the read command |
| recorded behaviour dropped the bytes of a cut stream the rules read | yes | fixed in QT5 and its schema |
| a home the engine could not read had no outcome | yes | fixed, A8 |
| QL66 and QL42 gave one server start two outcomes | yes | fixed, A17 |
| Node.js prints its stack before its version line | yes | fixed, A18 |
| QL58 still named report version 3 | yes | fixed |
| errata outside the seal bind a sealed version | yes | bound entries are named, A19; the text is not copied in |
| `plan_version` `2` was said to be read | yes | fixed, A16 |

## Round 2

| Finding | Verified | Disposition |
|---|---|---|
| QO7 contradicted QP21's first row | yes | fixed, A22 |
| the bounds on inspecting a home were never stated | yes, against the engine's constants | fixed, A23 |
| the credit table held old row numbers | yes | fixed |
| the confirmed call's control needs its own row | rejected | both controls use one seed and one comparison, so the case has no separate cause to report |
| ten other Minors and four Nits | read | the wording points were fixed; `next_actions[].cause` stays a pattern in the schema, and the draft check compares the tables |

## Round 3

The reader saw the rules, the schemas and the errata, and no example, case, plan or code. Every row of QP16 to QP18, QP21 and QP23 came out as intended, and both worked check ids were recomputed. Nine places allowed a second reading. All nine were settled (A24).

## Not covered

No review read the cases, which are not written yet. The fixes of round 3 were not reviewed again by another reader.
