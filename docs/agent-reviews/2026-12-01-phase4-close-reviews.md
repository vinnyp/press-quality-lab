# Peer-review gate: phase 4 closing pull request (2026-12-01)

**Mode:** documentation. The change adds the findings note for collection specification 1.1 (`docs/specs/conformance-collection-1.1-findings.md`), lists it in `docs/specs/README.md`, closes phase 4 in `docs/plans/2026-11-21-engine-plan.md`, widens the findings-note entry in `CONCEPTS.md`, and adds one learning (`docs/solutions/best-practices/idempotency-oracle-models-one-application.md`).

**Reviewers:**
- a Claude standards reviewer (peer-standards-reviewer) that did not write the change;
- a different model, gemini-4-neon-high through agy, in read-only review mode. It saw only this public diff and a subject-neutral brief.

**Privacy.** The private term grep ran over the diff, every commit message, the external brief, this log and the pull request body before each was committed, sent or posted. Every run was clean.

Each finding was checked against the sealed text before it was acted on. "Confirmed" means the clause it relies on was read and says what the finding says.

## Round 1, Claude standards reviewer (head 5bcac86)

**Verdict:** publish with changes; four Major findings, no Blocker.

| # | finding | grade | verify | disposition |
|---|---|---|---|---|
| 1 | FN-1 said no verdict can express "a read changed the store". `credit-and-routes.md` §2, Restricted credit, and QA3 let an authored check on `side-effect-integrity` fail, though it never credits. FN-1 also took one reading of QS6 `writes` without naming the other | Major | Confirmed | Rewritten: an authored check can make the dimension red when some command's output shows the change; a change no output shows is unobserved. Both readings of `writes` are stated, and the "declare it `true`" rule is attributed to the phase 4 plan, not to QS6 (845ce56) |
| 2 | FN-2 said the subject file has no field that gives a probe invocation further arguments. QS7 appends offline arguments to every probe and forbids only help and version words and reserved names | Major | Confirmed | Rewritten to name QS7, its cost, and the phase 4 plan's narrower policy for offline settings; the effect now gives `wrong_exit` (QO5) and `network_unverifiable` (QO3) (845ce56) |
| 3 | "Changes a verdict" had no definition, and FN-1's "no" contradicted its own analysis and the README's use of "a finding that changes a verdict" | Major | Confirmed against the README, `CONCEPTS.md` and the phase 4 plan's FKD6 | Defined in the preamble as whether a version resolving the finding would give a different verdict to a truthful subject file; each entry now answers yes and states that it changed no verdict of this grade (845ce56) |
| 4 | The engine plan's line that the CLI's defects were "reported to its generator project" points a reader at that project's issue tracker near the merge date, and may overstate what happened | Major | Confirmed against the text; whether reports were filed was not checked | Sentence ends at "recorded privately, outside this repository" (845ce56) |
| 5 | The engine plan's tallies of green, expected-failure and N/A dimensions are counts, and the N/A one narrows the subject's facts | Minor | Judgment under the phase 4 plan's FR26 | Replaced by a sentence with no counts (845ce56) |
| 6 | FN-1's side-file clause dropped part of the binding 1.0 erratum ruling on QP8, and the argument does not need side files | Minor | Confirmed | FN-1 now rests on QP7 and QP8's "A store whose bytes changed is a change whatever the side files say" (845ce56) |
| 7 | FN-1 did not cite the existing caveat in `credit-and-routes.md` §3 that a green speaks only for the declared invocations | Minor | Confirmed | Cited, with the note that it does not name commands declared `writes: true` (845ce56) |
| 8 | FN-3 attributed the kill to QO6. The computation was a shell script whose `cp` child was killed, so the shell exited non-zero: QA6's case | Minor | Confirmed: the shell printed "Killed: 9", so it survived its child | QA6 named; QO6 kept only for a computation whose executable is `/bin/cp`; title narrowed (845ce56) |
| 9 | FN-3 said the text does not say which ways of reading a seed file are allowed. The template does: `file-read-data` only. The gap is the prose "may read" in QA4 and QH16, which reads two ways | Minor | Confirmed; grep of the sealed folder and the 1.0 errata found no mention of `cp` or of a computation reading attributes | Rewritten to name the prose, the template line and the two readings (845ce56) |
| 10 | FN-3's verdict effect left out D1 to D3 | Minor | Confirmed against rulebook §6 | "HARNESS by D4, unless D1, D2 or D3 decides the dimension first" (845ce56) |
| 11 | FN-3's reproduction did not give the computations' argument lists or budgets | Minor | Confirmed | Argument list, budget and each script's line added (845ce56) |
| 12 | `CONCEPTS.md` "Findings note" did not cover a computation left without a diagnosis | Minor | Confirmed | Entry widened (845ce56) |
| 13 | The engine plan's anchor condition dropped "an unconfirmed baseline" from the phase 4 plan's Success Criteria | Minor | Confirmed | Added (845ce56) |
| 14 | The note may be missing findings from the phase 4 plan's other sources (FR15, FR16a, FR19) | Minor | Not verifiable from public text | The note holds every finding the private work classed as a public specification finding; the pull request body says so |
| 15 | Nits: FN-1's clause list (QP9 for QP1); `file-clone` is not used by default `cp`; "an authored exit-code check" for "an authored check on `execution`"; "what the engine did" for derivations; a run-on README sentence; no phase 4 date | Nit | Confirmed (the `cp` manual: `-c` uses `clonefile(2)`) | All fixed except the date, left out on purpose: the phase 4 plan's FR24 warns against dates that link the subject to this note (845ce56) |

## Round 1, different model (head 5bcac86)

**Verdict:** request changes; five Major findings, no Blocker. Three of the Majors repeat the Claude reviewer's rows 3, 6 and 8 to 11, already fixed when the review returned.

| # | finding | grade | verify | disposition |
|---|---|---|---|---|
| 16 | "Changes a verdict" answers the wrong question | Major | Same as row 3 | Already fixed (845ce56) |
| 17 | FN-1 dropped the 1.0 erratum's condition on side files, and a bookkeeping path named for an unseeded write-ahead or journal file reads two ways between QP7 and QP8 | Major | Confirmed: QP7 rejects only paths at or above the store or a seeded path, and QP8 has its own side-file rule | First half fixed by row 6. The two-way reading is stated in FN-1 and reported to the owner (214dc9a) |
| 18 | FN-2 left out that when no `safe` command declares a list, QP1 enters an `empty_target` check that keeps `execution` at HARNESS by D4, whatever authored checks hold | Major | Confirmed against QP1, `credit-and-routes.md` §1, and D4 before D7 | Added, with QP1, D4 and D7 in the clause list (214dc9a) |
| 19 | FN-3 claimed more than the reproduction showed: only a seed file carrying an extended attribute was tested, and `-X` also drops resource forks. It also attributed the kill to QO6 | Major | Confirmed | Trait and evidence narrowed to a seed file carrying an attribute; the untested case and resource forks stated. QO6 fixed by row 8 (214dc9a) |
| 20 | The engine plan's "Done when" left out the oracle review, the controls, the merged note and the owner's summary and drafts | Major | Confirmed against the phase 4 plan's Success Criteria | Added (214dc9a) |
| 21 | FN-2 said QO5 applies the success rule to "every other check"; QO5 excludes an `exit_code` predicate and an authored check with its own `exit_codes` | Minor | Confirmed | Scope stated exactly (214dc9a) |
| 22 | Engine plan scope item 5 named every offline dimension and every crediting check; the phase 4 plan limits it to dimensions an authored check can credit and adds row-dependence controls | Minor | Confirmed against FR12, FKD22 and FR33 | Item rewritten (214dc9a) |
| 23 | Rows 4, 7 and 12 again: the upstream-report line, the unnamed reading of `writes`, and `CONCEPTS.md` | Minor | Same as those rows | Already fixed (845ce56) |
| 24 | Nits: the "Why the text allows it" label; "them" with no antecedent in the README; no phase marked next | Nit | Confirmed | Label renamed, README reworded, Phase 5 marked next (214dc9a) |

## Round 2, Claude standards reviewer (confirmation)

**Verdict:** no finding at Major or above. Every round-1 fix from both reviewers was confirmed against the sealed text, including the QP1 trap, the QA6 and QO6 split and the new learning's quotes.

| # | finding | grade | verify | disposition |
|---|---|---|---|---|
| 25 | The learning called O3 a judge rule; it sits in rulebook §18, which "explain[s] and record[s]" and does not bind | Minor | Confirmed against the rulebook's "What binds" | Reworded: O3 is an open item, and N5 and QE4 are the binding rules |
| 26 | FN-3's "changes a verdict" counted a version that only stated the limit; that changes the diagnosis, not the verdict | Minor | Confirmed | Narrowed to a version that grants a seed file's attributes |
| 27 | Engine plan scope item 5 was wider than the phase 4 plan's FR12, which keys on the route column of `credit-and-routes.md` §2 | Minor | Confirmed | Item 5 now keys on the route column |
| 28 | The learning says the inverted check was removed and does not say whether a corrected one replaced it, which bears on the engine plan's outcome sentence | Minor | Not verifiable from public text | Left as stated; the lead session holds the private facts and checks the outcome sentence |
| 29 | The learning said the inverted check credited and its dimension was green, which with FN-1 narrows which dimension was N/A | Nit | Judgment under FR26 | That sentence removed; the learning no longer states the grade's result |
| 30 | Nits: FN-2's QO5 scope left out the two probes QO5 sends to QP2 and QP4; "declares a list" was ambiguous; the Done-when's "upstream defect drafts" repeats the merged phase 4 plan | Nit | Confirmed | First two fixed; the third kept, since it claims nothing was filed |

## Readings reported to the owner

These are two-way readings of the sealed text. They change nothing a conforming engine records for this grade, and the note states each one:

- QS6 `writes`: a plain statement of what the command does, or the claim the store-unchanged probe tests (FN-1).
- A bookkeeping path named for an unseeded write-ahead or journal side file: left out by QP7, or decided by QP8 (FN-1).
- "Read" of a seed file in QA4 and QH16: any read, attributes included, or a read of the file's data, as the template grants (FN-3).

## The learnings

- **Seed-file copies (FN-3).** `ce-compound` wrote nothing: FN-3 already holds the lesson, its cause and its remedy in this tree, and a second document would drift from it.
- **Idempotency oracles.** `ce-compound` wrote `docs/solutions/best-practices/idempotency-oracle-models-one-application.md`: an `idempotency` check's computation models the seed plus one application of the writing command, and a check removed on purpose is retired by passing the grade's missing-ids file to `pql anchor --retired` (rulebook N5 and QE4, with the rulebook's open item O3).
