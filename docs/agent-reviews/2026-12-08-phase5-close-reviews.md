# Phase 5 close: review log

The pull request that closes phase 5 (the phase plan's PR2) is documentation only: the engine plan's phase 5 status, the 1.2 errata note, the 1.2 findings note, an amendment line in the phase plan, the specs README and one learning. It changes no tested path.

## Round 1 (build, different model)

- **Reviewer:** `peer-standards-reviewer` on agy, briefed with paths (`review-gate brief --for cross-model`), range `origin/main..d66982e3`, with the sealed `live-and-replay.md` and the 1.1 findings note as sources.
- **Lenses:** standards (the notes sit beside a sealed specification and must not edit, rule on or add to a clause), plus the public-repository rule. No other Tier 2 or Tier 3 lens applies to a documentation-only change with no code.
- **Confirmed by the reviewer:** no sealed folder changed and every `KIT.sha256` verifies; no entry names the subject, its API, commands or data, or quotes a recorded value; `scan.sh` passed on the range; the documentation-reference test passed; every clause quote in FL-1 to FL-6 matches the sealed text except the ones below; counts agree with the seal note.

| # | Severity | Finding | Verified | Disposition |
|---|---|---|---|---|
| 1 | Major | E-2 left unclear whether sending both `_meta` sets is required of every 1.2 collector or only permitted, and FL-6's verdict line described this engine's change rather than the specification. | Yes: QE1 lets an erratum correct only text the corpus or a worked example fixes, and no case tests the published members. | Fixed. The errata note cites QE1; E-2 says 1.2 neither requires nor forbids either set, gives the wire values, and says `server/discover` carries them; FL-6 states what a collector that sends only the bare members gets, and what sending both does not cover. |
| 2 | Major | The notes say the engine sends both sets, but `main` does not yet. | Yes. | Fixed by order: the engine pull request (#55) merges first, and E-2 names it. |
| 3 | Minor | The marker-refusal note cited QE22; the message rule is QE23. | Yes: QE22 is the standing sentences, QE23 the report and the rejection message. | Fixed. |
| 4 | Minor | E-2 said the synthetic server sends the bare members; it requires them on requests. | Yes: `testdata/live-subject/mcp.go`. | Fixed. |
| 5 | Minor | E-1's "42 cases and their 18 replay twins" read as 60 cases. | Yes: the 18 twins are among the 42. | Fixed. |
| 6 | Minor | FL-1 attributed the 8-byte floor to QL11 alone; §12 extends it to values at credential locations. | Yes: the §12 rows on where a masked value is masked and on a shared `Authorization: Basic` location. | Fixed; the point about an undeclared `Set-Cookie` value stands. |
| 7 | Minor | FL-4 let "it" shift from the `completeness` check to the `enumeration` check, and missed that `completeness` credits when an enumeration is declared. | Yes: QL52's crediting bullet and QL43's table. | Fixed, with the §12 row "Completeness with no page" added to the clauses. |
| 8 | Nit | The engine plan's schedule did not mark phase 5 reached or the halfway check met. | Yes. | Fixed. |
| 9 | Nit | The phase plan's amendment line reported the `_meta` names but not the `server/discover` shape. | Yes. | Fixed: the method and its parameters matched. |

No Blocker or Major remains open.
