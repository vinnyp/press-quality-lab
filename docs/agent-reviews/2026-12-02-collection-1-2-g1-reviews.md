# Collection 1.2 draft: G1 review log

**Subject.** The draft of conformance collection specification 1.2, `docs/specs/conformance-collection-1.2/`, written for unit U3 of `docs/plans/2026-12-02-1200-feat-live-and-replay-grading-plan.md`.

**Status.** Rounds 1, 2 and 3 have run and their findings are disposed of below; the traces were corrected against the draft as revised after round 3 and after its verify pass. Round 3 found R9-1 open on one more path, a restart whose repeated request joined a failed chain as its retry, and the revision closes it by defining a retry by adjacency (see [Round 3](#round-3-2026-12-03)); R9-2 stands resolved. AG2-M4's two readings were decided by the author on 2026-12-03, and so were round 3's two author decisions, D1 and D16. A verify-only pass over round 3's dispositions then ran on c86a730; its findings are disposed of in [Verify pass](#verify-pass), which corrects D1's rationale. After the seal check, round 4 reviewed the draft and the first corpus at 7626ba1; its findings are disposed of in [Round 4](#round-4-2026-12-03), and the corpus is marked incomplete until the cases it calls for exist.

## Traces

Each trace follows `docs/solutions/best-practices/verdict-rule-fixes-must-be-checked-against-frozen-rules.md`. For each rule that can end in not-measured, it runs one false-red input (a correct subject whose remote side fails) and one false-green input (a faulty subject whose remote side succeeds), and checks the result against R21 (requiredness comes from declarations), R22 (only the subject's own failure is red) and QA3 (crediting is fixed before collection).

### R9-1: the sync run's order

The finding: the pinned assertion was decided before R66, so a sequence cut short by a remote failure came out red, and R66's answered-4xx rule could not be reached under marker-only paging.

The revised text (after round 3 and its verify pass): QL52's run order, steps 1 to 5, after QL42's steps 1 to 16, which include a sync that could not start. A position is a whole request chain, its retries and followed redirects included, compared by its first request. A retry of an exchange is the request that arrived next after it, when that exchange was not answered, the request arrived at or after the exchange ended, and it matches the exchange's request; a followed redirect is the request that arrived next after an answered 3xx, at or after it ended, to its location; any other request starts a new chain, so a repeat that arrived after some other request, or before the failure ended, is not a retry (Terms). Step 1 compares the sync's requests only up to and including the first position whose chain holds a covered exchange (Terms); step 2 makes the check not-measured for a covered exchange at a position that is not after the pinned sequence's end, a position being after the end only when an earlier one ended the sequence (an unpinned sync: any covered exchange, which then holds no answered 4xx and no off-origin 3xx); only an answered 2xx ends a paged sequence; step 3 is red, in this order, for an early stop or a run past the end, a crash or overrun, then a wrong exit. A position after the end has no counterpart and is not covered for that assertion, so a run past the end is red whatever its exchanges' class. QL46 uses the same order for every request assertion, with `request_equals` reading a remote-failed or remote-refused exchange at any position, and QL42 steps 17 and 18 place them. An answered 4xx at position k is covered when a request assertion of its step compares a position at or before k and matched at each such position (Terms, F2, restoring R66's "at least one request assertion that held"); the term reads only positions at or before k, so it no longer reads QL46's step 1.

| Input | Path through the text | Result | R21, R22, QA3 |
|---|---|---|---|
| False red: a correct sync, page 2 answered 503, no retry | Step 1: positions 1 and 2 matched. Step 2: QL37 applies (remote-failed, no answered retry) | not observed, `precondition_unmet`, `remote_failed` | Stays required; not red; crediting unchanged |
| False red: a correct sync, page 2 answered 503, and the client then starts over at page 1 | The restart's page 1 is not page 2's retry, since it does not match it, and position 1's chain has ended, so it starts a new chain, position 3 (Terms). Step 1 compares positions 1 and 2 only, since position 2's chain holds the covered 503; position 3 is not compared. Step 2: a covered exchange not after the end | not observed, `remote_failed` | as above |
| False red: the restart goes on, p1, p2 (503), p1, p2, p3, all after the 503 answered | Round 3's path (ST3-B1). The second p2 matches the 503's request but did not arrive next after it, so it is no retry: it starts position 4, and the 503 has no answered retry, so it is covered. Step 1 compares positions 1 and 2 only; step 2 applies | not observed, `remote_failed` | as above |
| False red: page 2 answered 401 for a derived credential, then `POST /token`, then page 2 again, answered | SE3-M1's path. `POST /token` is a new chain, position 3, and the repeated page 2 follows it, so it is no retry: the 401 is covered with the cause `derived_credential_refused`. Step 1 compares positions 1 and 2 only; step 2 applies | not observed, `derived_credential_refused`; refresh handling is a stated limit (§11) | as above |
| False red: page 2 answered 503, a health probe, then page 2 again, answered | The probe is a new chain, so the repeat is no retry and the 503 is covered; steps 1 and 2 as above | not observed, `remote_failed` | as above |
| Judged: page 2 answered 308 to L, L answered 503, L requested again and answered | The first L is a followed redirect in position 2's chain; the second L arrived next after the 503 ended and matches it, so it is its retry and clears it (Terms, ST3-M2, AG3-5). Steps 3 to 5 judge the run | held when the sequence completes | Not-measured only for an uncleared failure |
| False red: a correct sync, page 2 answered 404 because the account changed | Step 1 matched. Step 2: QL37's answered-4xx rule, since every compared request matched | not observed, `remote_state_differs` | as above |
| False red: a pinned sync, p1 answered 200, p2 answered 404, and the client then starts over at p1 | Agy's verify-pass path (V-AG-B2). The 404 is at position 2, which the pinned sequence compares and which is not after its end; positions 1 and 2 matched and position 1 holds no covered exchange, so the 404 is covered (Terms, E14 as F2 restated it). The restart is position 3; step 1 compares positions 1 and 2 only; step 2 applies | not observed, `remote_state_differs` | as above |
| False red: a step with `request_equals` at position 1 and a `stdout_json_equals` check that expects success; position 1 answered 200, then a request answered 404 at position 2 | Agy's second verify-pass path (V-AG-B2), as the final clause check decided it (F-SE-M2, F2). The `request_equals` assertion compares position 1, at or before 2, and matched, as R66's "at least one request assertion … that held" asks, so the 404 is covered for the stdout check. The `request_equals` check itself holds on position 1 | stdout check not observed, `remote_state_differs` | R66 as written; E14 had made this judged |
| False red: a correct sync, page 2 answered 401 with the supplied key, no retry | Step 2: a covered remote-refused exchange | not observed, `remote_refused` | as above |
| Judged by the 2026-12-03 reading: a sync whose page 2 is answered 401, then retried and answered | The answered retry clears the 401, so it is not covered (Terms, R66 as the owner read it); steps 3 to 5 judge the run | held when the sequence completes | Not-measured only for an uncleared failure |
| False red: a correct pinned sync with an in-base-path 308 on page 2, which it follows | The redirect is part of position 2's chain, so position 2 is compared by its first request and position 3 follows the redirected page's link (QL46) | held | as above |
| False red: a correct sync, the relay's exchange count bound reached | QL42 step 12, before QL52 | not observed, `harness_fault`, `recording_bound` | as above |
| False red: a correct sync that cannot start | QL42 step 16, before QL52 | not observed, `could_not_start` (R22's second sentence) | as above |
| False green: a sync that requests page 1 only, all exchanges answered, pinned with cursor paging | Step 1 matched; step 2 does not apply; step 3: stopped before its end with every exchange answered | `not_held`, `predicate` | Red is the subject's own failure |
| False green: page 2 answered 503, retried and answered, then the sync stops before page 3 | Step 2 does not apply (answered retry); step 3: stopped early with each remote-failed exchange followed by an answered retry | `not_held`, `predicate` | as above |
| False green: a link-paged sync whose page 2 is answered 410 with no link part, on a check that does not expect success | Only an answered 2xx ends a sequence (QL46, M3-m6), and the 410 is not covered, so the sequence stopped before its end (step 3) | `not_held`, `predicate` | Red is the subject's own failure |
| False green: an enumeration whose page 2 is answered 410, so it holds page 1 only | A page not answered 2xx means the enumeration did not complete (QL52, M3-M2); an engine enumeration carries no request assertion, so the 410 is not covered | `enumeration` not observed, `listing_truncated` | The check is never judged on a partial enumeration |
| False green: a sync that requests the wrong collection, answered 200 | Step 1: the first request does not match | `not_held`, `predicate` | as above |
| False green: a sync that requests the wrong collection and gets a 503 | Step 1 compares position 1, whose chain is the first holding a covered exchange, and finds the mismatch before step 2 | `not_held`, `predicate`, unless QL42's ceiling or a not-measured budget outcome (steps 13 and 16) applied first | The wrong request is red unless the run could not be measured at all |
| False green: a pinned sync whose page 3 carries the marker, then requests page 4 and gets a 404 | Position 4 is past the end: step 1 never compares it and it is never covered, so step 2 does not apply; step 3: continued past its end | `not_held`, `predicate` | Red is the subject's own failure |
| False green: a runbook step whose `request_sequence` pins one request, `GET widgets`, with a sibling check that accepts exit 0; position 1 answered 200, then an extra `GET widgets/7` answered 404, and the CLI exits 1 | The closing check's path (C-SE-M1, C-AG-B2). The sequence lists one request, so position 2 is after its end and the sequence does not qualify at 2: the 404 is not covered (Terms, G1). QL46 step 3 makes the assertion red for going past its end; the sibling is judged, and no unasserted-4xx next action is shown, since the sequence compares position 1 (QL40) | assertion `not_held`, `predicate`; sibling `not_held`, `wrong_exit` | R66: an assertion that did not hold never excuses a 4xx |
| False red by design: an unpinned sync whose page 2 is answered 404, so it exits non-success | No request assertion, so the answered 4xx is not covered (QL52 step 2, R66); step 3 | `not_held`, `wrong_exit`; the scorecard's next action beside it suggests pinning the requests (QL37, QL40) | R66 makes the assertion the price of the 4xx rule |
| False red: a step with `request_equals` at position 1 whose page 2 is answered 503 with no retry, and which exits 1 | Step 1 compares position 1 only (position `n` is its end); step 2: `request_equals` reads a covered exchange at any position | not observed, `remote_failed` | as above |
| Correct by design: an error-path step with `exit_codes` `[1]` whose request is answered 404 | The check does not expect its step to succeed, so the 404 is not covered (Terms) | held | The expected failure is judged |
| False green: an invocation whose exchange frame never reached `pql`, its request carrying the key in an undeclared query parameter | QL42 step 1 finds no leak in what `pql` saw; step 8 applies to the key-leak check for a relay fault in any invocation of the grade (QL36) | not observed, `harness_fault`, `relay_fault` | The key-leak probe is never held over a gap |
| False green: page-1-only sync, not pinned, end-of-data marker declared | Step 4: shortfall only if below the declared minimum; otherwise held. The completeness check's marker predicate (QL42 step 22) reads the last recorded page, which carries no marker | run held; `completeness` red | The run check is not where this subject fails |
| False green: page-1-only sync, not pinned, no marker, an enumeration declared | The enumeration holds the records of page 2, which the store lacks | run held; `enumeration` red | as above |
| False green: page-1-only sync, not pinned, no marker, no enumeration | The expected set is built from the recorded responses, which hold page 1 only, so `list` and `completeness` hold, non-crediting | held, non-crediting: caught by nothing, a stated limit in §11 | Crediting fixed from declarations; no false credit |

**Author's verdict on R9-1:** resolved after round 3. The order judges the wrong request before R66, stops comparing at the first covered exchange so a diverted sequence is not red, and is red for a run past the end whatever its exchanges' class. Round 2's four residual paths (a covered exchange past the end decided three ways, an in-base-path redirect ending a pinned sequence, the `request_equals` window, and step 3's tie-break) are closed by one covered-exchange term, whole-chain positions, the past-the-end sentence in QL46 and QL52, and step 3's stated order. Round 3 found one more path, a repeat that joined a failed chain across other requests (ST3-B1, SE3-M1), which a retry defined by adjacency closes (D1). The verify pass corrected D1's rationale: adjacency decides only request chains and covered exchanges, where it can turn a cleared failure into not-measured and clears a repeated redirect leg as R66's answered retry does, and it never otherwise makes a check red or held. QL49's excuse for a success under an injected fault, which had read the same term, now reads any later matching answered request (V-SE-B1, E1), and a retry must arrive after the failure ended, so a hedge is never one (E15). The verify pass also made the 4xx term non-circular (V-AG-B2, E14); the final clause check kept that and restored R66's existential reading (F-SE-M2, F2), and the two rows the verify pass added above follow it.

### R9-2: bounds in the general causes

The finding: the sync run's general causes left out the exchange bounds.

The revised text: QL52 begins after QL42's steps 1 to 16 and names QL32's bounds among them. QL42 step 12 is the bound step.

| Input | Path | Result |
|---|---|---|
| False red: a correct sync whose 9 MiB page passes the per-exchange bound | QL42 step 12 | not observed, `harness_fault`, `exchange_bound` |
| False red: the grade's 65,536-exchange bound reached during the sync | QL42 step 12 | not observed, `harness_fault`, `recording_bound`, and the set is unusable |
| False green: a looping sync that never ends | QL38's ceiling (QL42 step 13) or the exchange bound (step 12) ends it | not-measured, never held |

**Author's verdict on R9-2:** resolved, and no round-1 reviewer disputed it. The looping subject is a stated cost, not a false green: it never reaches held.

### The other rules that end in not-measured

| Rule | False red (correct subject, remote fails) | False green (faulty subject, remote succeeds) |
|---|---|---|
| QL37 | A list command whose request gets a 503 with no retry: not-measured, `remote_failed` | A CLI that reports success after a real 500 with no retry: a generic check is not-measured under QL37, a known cost. The error-path arms inject the 5xx and 429 themselves (QL49), so their own fault never triggers QL37, and the same CLI is red there (AE45 for 429) |
| QL37, answered 4xx | Account data changed so the API answers 404: not-measured only with a matched request assertion; without one that compares a position at or before it, judged, and the scorecard's next action beside it says to add one (QL40) | A CLI that sends the wrong path and gets a 404 while its check expects success: its request assertion fails at QL46 step 1, red; without an assertion the check is judged on its own predicate |
| QL37, hedged or concurrent requests | A CLI that repeats a request before the first copy's 503 ended, or after another request: the 503 has no retry, so it is covered and the check is not-measured, never red (Terms, E15) | A CLI that hedges and reports success though both copies failed: covered, not-measured, never held |
| QL38 | A slow API: the deadline is extended by the upstream intervals, up to the ceiling; the ceiling is `remote_slow`, or `calls_exceeded` when the invocation made more requests than its declared maximum | A CLI that sleeps for its whole budget with a fast API: no remote interval extends it, so it is `over_budget`, red, when the known-fast control kept its bound |
| QL39 | Two determinism runs whose API data changed between them: `remote_data_changed`; runs whose requests differ, so a request is left unpaired: `runs_not_comparable` | A CLI whose output varies with the same API answers: the exchanges are equal, the outputs differ, red |
| QL39, size | Everything declared volatile, a JSON output whose leaves are all `{VOLATILE}` included: `empty_target`, never held (LKD25, D6) | The same: a subject cannot pass a comparison by declaring everything volatile; a red with size 0 stays red |
| QL35 | A correct CLI that pages through a redirect inside the base path: rewritten, not bypass | A CLI that fetches page 2 from a hard-coded host outside the relay: if its record keys reach output, the second signal makes it not-measured, never held; otherwise a stated limit |
| QL45 | A computation's page 3 gets a 503: QL37 makes the reading check not-measured | A paged read that stops early with every exchange answered: the request assertion is red (QL46 step 3), and a `completeness-signaling` check on the step that declares an end-of-data marker is red by its marker predicate (QL42 step 22) |
| QL47 | The supplied key is 6 bytes: `input_missing`, not held | A CLI that writes its key to a log file in the home: red, decided first |
| QL48, forced budget | The unbudgeted result fits the budget: not-measured, `budget_fits`; the check stays required | A tool that ignores the budget and returns the whole list with no signal: both unbudgeted calls are larger and equal, so the check is judged: red |
| QL49, canary bad key | The API answers the bad key with 200 (it ignores auth for this route) and the CLI exits 0: QL49's `stimulus_status` at QL42 step 21 decides before the exit code at step 24, so not-measured | A CLI that exits 0 after a 401: red; no fallback excuses a rejected key |
| QL49, injected 429 or 5xx | A correct CLI that, after the injected 429, checks its rate limit or refreshes a token, then repeats the request, answered, and exits 0: the later matching answered request excuses the success, so it is judged and held (V-SE-B1, E1) | A CLI that exits 0 after the injected 429 with no later matching answered request and no declared fallback: red (AE45) |
| QL52, record checks | The sync exited non-success because of a 503: the run is not-measured, and every record check is `sync_ended`, which QL52 tries before the sync's covered exchanges at QL42 step 21 | A sync that writes nothing the list reads, with the list reading the API: `store_not_read_alone`, not-measured; with store-only arguments honoured, the list misses records: red |
| QL53 | The two determinism runs got different data: `remote_data_changed` | A CLI that prints no source label on a remote success: red |
| QL56 | A request with a new volatile query part not declared: `not_recorded`, not-measured | A changed binary in replay that sends a different request: not-measured, never held |
| QL57 | A subject that reads a masked part: `replay_diverged` with the recorded binary | The divergence control can only remove a held or red result, never add one |

No rule above removes a check from the required set, or changes its crediting, because of something observed at run time. Requiredness and crediting follow from the subject file, the scope and the rulebook only (R21, QE3, QA3).

## Rounds

### Round 1, 2026-12-02

**Reviewers and tiers.** Five Claude reviewers read the draft, each through one lens: standards (a spec that two collectors must build alike), staff engineering (fit to the requirements and the plan), measurement (whether each outcome measures what it claims), security, and privacy. One agy reviewer then read it through the standards lens, as the different-model pass AGENTS.md requires. Standards ran on both models because it is the lens that decides whether the text can be sealed. Every brief was passed to its reviewer by file path, never pasted, so each reviewer read the same files the author did.

**Owner rulings taken during the round** (recorded in `docs/requirements.md` with a dated note on 2026-12-02):
1. The relay is a separate executable, `pql-relay`, whose digest the stated plan and the approval cover (R64, R95; QL29, QL61).
2. Refusal records sit outside the six exchange classes, and discovery's 503 is a refusal record (R64; QL33, QL44).
3. The R74 seed exemption: a known-shape match the pristine seed also holds is listed on the scorecard, not red; a match only in the subject's binary or output stays red (R74; QL47).

After the round, the owner ruled on the four findings listed for them (also recorded in `docs/requirements.md` on 2026-12-02):

4. X-M2, P-L5: R59 is amended. Masking and its scan also read text with whitespace and ANSI escapes removed, base64 with line breaks ignored, and any run of a secret value of at least 16 characters and 64 random bits (QL23).
5. X-L10: R59 is amended. Whole-value masking stays at any length; the byte-offset base64 forms apply only to values of 8 bytes or more; mask text is left out of the rescan (QL23).
6. X-L1: R76 is amended. When the key form's random part holds fewer than 64 bits, the canary arm is not placed and is listed as not measured with `input_missing` and the cause `canary_form_short`; the plan's lockout notice stays either way (QL26, QL40, QL49).
7. X-L3: R92 stays as written. A request outside the prefix is a refusal record, counted, and still voids the checks running at the time; §11 states the interference limit (QL34).

**How the findings were handled.** Each claim was checked against the draft's text and schemas before acting. Verified Blockers and Majors were applied, and so were Minors and Nits whose fix was cheap and correct. A finding whose fix would change a requirement beyond the three rulings was first held for the owner; the owner's later rulings 4 to 7 settled all four. Ids are the reviewer's own, prefixed: P privacy, ME measurement, SF staff, X security, ST Claude standards, AG agy standards. "Applied" means the fix is in this revision.

| Id | Reviewer | Severity | Claim | Verified? | Disposition | Where fixed |
|---|---|---|---|---|---|---|
| P-M1 | privacy | Medium | An interrupted grade's set and live records cannot be deleted | Yes | Applied | QL25 `--grade-id`; QL55 `facts.json` first; incomplete-set listing |
| P-M2 | privacy | Medium | "Digests only" for sync values is false: stream heads hold values | Yes | Applied: digests stated as not a privacy control | QL52 |
| P-M3 | privacy | Medium | `--record-to` is mandatory though no requirement asks for it | Yes | Applied: optional, and in the plan | QL24, QL26, QL58 |
| P-M4 | privacy | Medium | `personal_args` has no matching rule or action | Yes | Applied | QL18 |
| P-M5 | privacy | Medium | A hand-copied real set is caught only after push | Yes | Applied: `.gitignore` rule | QL62 |
| P-L1 | privacy | Low | No final rescan before `COMPLETE`; header-issued credentials undeclarable | Yes | Applied | QL55; QL11 `response_credentials` header |
| P-L2 | privacy | Low | `live.env` values are not masked | Yes | Applied (8 bytes or more, as QE18) | QL23 |
| P-L3 | privacy | Low | CI wording lets a workflow replay or keep a real set | Yes | Applied | QL62 |
| P-L4 | privacy | Low | Enumerations record full bodies twice | Yes | Rejected: the two enumerations are distinct exchanges; the before/after comparison and replay need both | — |
| P-L5 | privacy | Low | Only whole values are masked | Yes | Applied after owner ruling 4 (R59 amended) | QL23, §11 |
| P-L6 | privacy | Low | `live.env` digests in baselines are unsalted | Yes | Rejected: the same as 1.1's QE2 `env`, and no credential may sit in `live.env` | — |
| P-I1 | privacy | Info | Backups and `pql-` records on the account are unstated | Yes | Applied | §11 |
| P-I2 | privacy | Info | Location check runs before the identity check | Yes | Applied: reordered | QL59 |
| P-I3 | privacy | Info | Line 3 cites §13 | Yes | Applied | line 3 |
| ME-B1 | measurement | Blocker | The exit-code step precedes the families' judging conditions, so correct subjects go red | Yes | Applied: new step 21; accepted codes per arm | QL42, QL43 |
| ME-M1 | measurement | Major | `request_equals` after an earlier remote failure is red | Yes | Applied: position `n` is its end | QL46 |
| ME-M2 | measurement | Major | Reading 2 classes an abandoned exchange as answered | Yes | Applied: outstanding means remote-failed | QL34, §12 row 2 |
| ME-M3 | measurement | Major | The forced budget is one-sided | Yes | Applied: two-sided, `unbudgeted_truncated` | QL48, QL40 |
| ME-M4 | measurement | Major | The known-shape scan reds the subject's own strings | Yes | Applied per ruling 3 | QL47 |
| ME-M5 | measurement | Major | The reason for a sample of 5 is overstated | Yes | Applied: (1 − p)⁵ stated | QL52 |
| ME-M6 | measurement | Major | The record floor's reason is false for a real subject | Yes | Applied: vacuity floor; pages spanned on the scorecard | QL52, §11 |
| ME-M7 | measurement | Major | Trace rows for the page-1-only unpinned sync are wrong | Yes | Applied | traces, §11 |
| ME-m1 | measurement | Minor | QL52 omits "continued past its end" | Yes | Applied | QL52 step 3 |
| ME-m2 | measurement | Minor | Discovery's 503 has no class | Yes | Applied per ruling 2 | QL33, QL44 |
| ME-m3 | measurement | Minor | Reading 4's `limit` is a free number | Yes | Applied: `limit_arg` | QL46, §12 |
| ME-m4 | measurement | Minor | The key floor counts bytes, not entropy | Yes | Applied as a limit; changing the floor would change R74 | §11 |
| ME-m5 | measurement | Minor | `calls` allows 0 and 100,000 | Yes | Applied: split def, at most 65,536 | QL12, QL13, schema |
| ME-m6 | measurement | Minor | "About 2 KiB" is not a bound | Yes | Applied in part: stated as an estimate, as QE10's is; bounding pointer lengths rejected, since the judge enforces its own cap | QL20 |
| ME-m7 | measurement | Minor | The unpinned sync's 4xx false red is undocumented | Yes | Applied | traces |
| ME-N1 | measurement | Nit | §13 | Yes | Applied | line 3 |
| ME-N2 | measurement | Nit | "Report success" is vague | Yes | Applied | QL49 |
| SF-B1 | staff | Blocker | No accepted codes for the new probes; step 20 contradicts the families | Yes | Applied (as ME-B1) | QL42, QL43 |
| SF-M1 | staff | Major | The `refused` class changes a requirement | Yes | Applied per ruling 2 | QL33, §12 |
| SF-M2 | staff | Major | A sequence diverted by a remote failure is red (R9-1) | Yes | Applied: compare up to the first QL37 chain | QL46, QL52 |
| SF-M3 | staff | Major | Basic auth cannot be declared | Yes | Applied | QL11, QL33, QL56 |
| SF-M4 | staff | Major | The per-grade argument cannot be implemented | Yes | Applied | QL3, QL12, QL14, QL55, QL56 |
| SF-M5 | staff | Major | Binary bodies have no recorded form | Yes | Applied: `body_encoding` | QL55, schema |
| SF-m1 | staff | Minor | Line 3 cites §13 | Yes | Applied | line 3 |
| SF-m2 | staff | Minor | Trace at line 28 is wrong | Yes | Applied | traces |
| SF-m3 | staff | Minor | The ceiling leaves out pacing and `Retry-After` | Yes | Applied | QL32, QL38 |
| SF-m4 | staff | Minor | A computation's failure masks QL37 | Yes | Applied | QL42 step 9 |
| SF-m5 | staff | Minor | `key_missing` does not exempt the plan-only run | Yes | Applied | QL11, QL59 |
| SF-m6 | staff | Minor | Schema and prose disagree | Yes | Applied | QL12, QL26, QL55, schemas |
| SF-m7 | staff | Minor | Values with no reason | Yes | Applied | QL21, QL27, QL29, QL47, QL48 |
| SF-m8 | staff | Minor | Cause table gaps | Yes | Applied | QL40 |
| SF-m9 | staff | Minor | Reading 4 | Yes | Applied (as ME-m3) | QL46 |
| SF-m10 | staff | Minor | Cookie jars make a subject ungradable | Yes | Applied as a limit | §11 |
| SF-m11 | staff | Minor | QL15 counts every arm as a repeat | Yes | Applied: per arm | QL15 |
| SF-N1 | staff | Nit | Decimal `5.` | Yes | Applied | Terms, schemas |
| SF-N2 | staff | Nit | `volatile` keys collide | Yes | Applied: an array | QL3, schema |
| SF-N3 | staff | Nit | MCP probe parameters carry `calls` | Yes | Rejected: harmless; the values come from declarations, so ids stay stable | — |
| X-M1 | security | Medium | Undeclared credential headers are recorded | Yes | Applied: header allowlist; header response credentials | QL11, QL23 |
| X-M2 | security | Medium | Split or partial keys pass masking and the scan | Yes | Applied after owner ruling 4 (R59 amended): normalized text and partial runs | QL23, §11 |
| X-M3 | security | Medium | Basic composites cannot be declared | Yes | Applied (as SF-M3) | QL11, QL33 |
| X-L1 | security | Low | The canary is a failed login; a short form can match another account | Yes | Applied after owner ruling 6 (R76 amended): the arm is not placed under 64 random bits, cause `canary_form_short`; the plan's lockout notice stays either way | QL11, QL26, QL40, QL42, QL49, §11 |
| X-L2 | security | Low | The approval binds neither credential nor `--record-to` | Yes | Applied in part: `record_to` in the plan; credential fingerprint rejected, since a keyed hash with the printed nonce is guessable for a short key. Revised in round 2 (S2-L4): the binding is an HMAC under a random salt kept in the 0600 pending file and never printed, which that reason does not reach | QL26, QL27 |
| X-L3 | security | Low | Any local process can void running checks; the schema cannot hold such a request | Yes | Applied in part: refusal records with a nullable key, counted; owner ruling 7 keeps R92, so they still void running checks, a stated limit | QL33, QL34, §11, schema |
| X-L4 | security | Low | A double-encoded dot escapes the path check | Yes | Applied | QL29 |
| X-L5 | security | Low | `GODEBUG` can bring back weak suites; macOS admin roots | Yes | Applied: fixed suites and curves; limit | QL30, §11 |
| X-L6 | security | Low | The key stays readable in `pql`'s environment | Yes | Applied as a limit | §11 |
| X-L7 | security | Low | Argument-vector exposure is unstated | Yes | Applied as a limit | §11 |
| X-L8 | security | Low | `delete-recording` trusts the grade id in `facts.json` | Yes | Applied | QL25 |
| X-L9 | security | Low | Record-key digests are unsalted | Yes | Rejected the HMAC: a store-held secret would make replay's digests differ across machines; the digests are now stated as no privacy control | QL52 |
| X-L10 | security | Low | Masking short values makes every set unusable | Yes | Applied after owner ruling 5 (R59 amended): whole values at any length, byte-offset base64 forms only for 8 bytes or more, mask text left out of the rescan | QL23 |
| X-L11 | security | Low | Off-origin redirects are never shown | Yes | Applied | QL31 |
| X-I1 | security | Info | The plan's worst case reads `unbounded` | Yes | Applied | QL26 |
| X-I2 | security | Info | §13 | Yes | Applied | line 3 |
| X-I3 | security | Info | `refused` needs the owner | Yes | Applied per ruling 2 | QL33 |
| ST-B1 | standards | Blocker | A comparison cannot name its exchanges | Yes | Applied: `compares` | QL16, QL39, QE7, schemas |
| ST-B2 | standards | Blocker | `could_not_start` becomes red under an assertion | Yes | Applied | QL42 step 16 |
| ST-B3 | standards | Blocker | A retried failure then an early stop is held | Yes | Applied | QL46, QL52 step 3 |
| ST-B4 | standards | Blocker | The arms have no accepted codes | Yes | Applied (as ME-B1) | QL43 |
| ST-B5 | standards | Blocker | The stated plan cannot be built identically | Yes | Applied: formulas, order, shortest decimals, closed notices | QL26, Terms, schema |
| ST-M1 | standards | Major | Readings 4 and 8 are wrong; a reading is missing | Yes | Applied | §12 |
| ST-M2 | standards | Major | The per-grade argument has no position | Yes | Applied | QL3, QL12, QL56 |
| ST-M3 | standards | Major | Discovery's 503 has no class | Yes | Applied per ruling 2 | QL33, QL44 |
| ST-M4 | standards | Major | "MCP family occurrence" is undefined | Yes | Applied | QL43, QL34 |
| ST-M5 | standards | Major | Non-UTF-8 bodies | Yes | Applied | QL55 |
| ST-M6 | standards | Major | Prose and schema disagree | Yes | Applied, with invalid examples | QL5, QL12, QL46, QL52, QL55, examples |
| ST-m1 | standards | Minor | Values without a reason | Yes | Applied | QL11, QL18, QL27, QL29, QL38, QL47, QL48 |
| ST-m2 | standards | Minor | §13, and §10 binds the repository | Yes | Applied | line 3 |
| ST-m3 | standards | Minor | QL6 says "is the offline grade of 1.1" | Yes | Applied | QL6 |
| ST-m4 | standards | Minor | QL46's retry wording differs from QL37's | Yes | Applied | QL37, QL46 |
| ST-m5 | standards | Minor | Whether the MCP start gets the credential | Yes | Applied | QL21 |
| ST-m6 | standards | Minor | The enumeration may use any method | Yes | Applied: `GET` only | QL52, schema |
| ST-m7 | standards | Minor | `reads` may name later steps | Yes | Applied | QL16 |
| ST-m8 | standards | Minor | Location before identity check | Yes | Applied | QL59 |
| ST-m9 | standards | Minor | `key_missing` and plan-only | Yes | Applied | QL59 |
| ST-m10 | standards | Minor | A trace overclaims; "outstanding" undefined | Yes | Applied | traces, Terms |
| ST-n1 | standards | Nit | "Three additions" lists four | Yes | Applied | QL16 |
| ST-n2 | standards | Nit | `volatile` keys collide | Yes | Applied | QL3 |
| ST-n3 | standards | Nit | Mask ordinal order | Yes | Applied | QL23 |
| AG-B1 | agy standards | Blocker | Exchange-equality checks cannot be represented | Yes | Applied (as ST-B1) | QL39, schemas |
| AG-B2 | agy standards | Blocker | No recorded per-grade value | Yes | Applied: `facts.per_grade` | QL55, schema |
| AG-B3 | agy standards | Blocker | QL3 and the baseline schema disagree, so ids differ | Yes | Applied: `expected`, parameters, `volatile`, `invocation`; worked live ids deferred to the corpus cases (U5), which the runner checks | QL3, QL43, baseline schema |
| AG-B4 | agy standards | Blocker | `could_not_start` and `host_slow` go red; steps 17 and 18 contradict | Yes | Applied | QL42 |
| AG-B5 | agy standards | Blocker | Subject-file and case schemas reject valid files | Yes | Applied | schemas |
| AG-B6 | agy standards | Blocker | Basic auth | Yes | Applied | QL11, QL33 |
| AG-B7 | agy standards | Blocker | The plan digest is under-specified | Yes | Applied | QL26 |
| AG-B8 | agy standards | Blocker | QL16 lets `live.modes` turn off an offline runbook | Yes | Applied: offline always runs | QL6, QL16, schema |
| AG-M1 | agy standards | Major | `refused` departs from R64 | Yes | Applied per ruling 2 | QL33 |
| AG-M2 | agy standards | Major | A cut at the budget hides hangs; a null response is undefined | Yes | Applied | Terms, QL34, QL39, QL46, QL57 |
| AG-M3 | agy standards | Major | No cause for data that fit; `sync_ended` against `remote_failed` | Yes | Applied | QL40, QL42, QL52, traces |
| AG-M4 | agy standards | Major | QE7 and QE8 are incomplete for live | Yes | Applied | QE7, QE8, QL43 |
| AG-M5 | agy standards | Major | QL59 puts checks before plan-only | Yes | Applied | QL59 |
| AG-M6 | agy standards | Major | QL29 contradicts itself on `%5C` | Yes | Applied | QL29 |
| AG-M7 | agy standards | Major | Path form, volatile segments and paging edges | Yes | Applied | Terms, QL14, QL46 |
| AG-M8 | agy standards | Major | MCP wire contracts | Yes | Applied | QL48 |
| AG-M9 | agy standards | Major | An empty search sample is held | Yes | Applied | QL52, QL40 |
| AG-M10 | agy standards | Major | Masking edge cases | Yes | Applied in part: empty forms, failed `gzip`, scheme words; a new exit code rejected, since an unusable set still lets the grade finish and the scorecard says why | QL23, QL33 |
| AG-m1 | agy standards | Minor | §13 | Yes | Applied | line 3 |
| AG-m2 | agy standards | Minor | QR5, QE22 and QE23 miss `none` | Yes | Applied | release-gate, collection-contract |
| AG-m3 | agy standards | Minor | `.partial` files are refused | Yes | Applied | QL25 |
| AG-m4 | agy standards | Minor | The rebuild's nonce | Yes | Applied | QL27 |
| AG-m5 | agy standards | Minor | Root base path; IPv6 `https` origin | Yes | Applied | QL30, schemas |
| AG-m6 | agy standards | Minor | QL5 order, cause name, wording, approval enum, trace line 56 | Yes | Applied | QL5, QL9, QL39, case schema, traces |
| AG-n1 | agy standards | Nit | Duplicate sentence | Yes | Applied | collection-rules |
| AG-n2 | agy standards | Nit | `case-10` mode | Yes | Applied | examples |

**Counts.** Privacy: 12 applied, 2 rejected. Measurement: 17 applied (one in part). Staff: 19 applied, 1 rejected. Security: 14 applied, 2 applied in part, 1 rejected (X-L9, with the digests restated). Claude standards: 24 applied. Agy standards: 26 applied (two in part).

**For the owner:** none left. The four findings first listed here were ruled on as items 4 to 7 above and are applied.

**Verdicts.** R9-2: resolved; no reviewer disputed it. R9-1: the reviewers found three residual paths (a diverted sequence, a retried failure followed by an early stop, and `could_not_start` under an assertion) and a wrong trace; all four are fixed above, and the author's verdict is resolved. Round 2 must confirm both.

### Round 2, 2026-12-03

**Reviewers and tiers.** The same five Claude lenses as round 1 (privacy, security, measurement, standards, staff engineering) read the revised draft, and an agy standards reviewer gave the different-model pass. Round 2 is a delta round: each reviewer read the whole draft but was asked first whether round 1's fixes hold and what they broke. The tier is unchanged because the delta touched the same outcome order, masking, the stated plan and the relay's lifetime that round 1 reviewed.

**Owner rulings taken during the round** (recorded in `docs/requirements.md` on 2026-12-03):

1. R66: a remote-failed or remote-refused exchange makes the check not-measured unless an answered retry of the same request follows it. R66's wording is unchanged; a dated note under it records the reading, and 1.2 carries it as the covered-exchange term (Terms, QL37, §12).
2. R62 is followed as written: the approval is checked and the nonce consumed before `pql-relay` starts, so a refusal at the identity check or the recording location comes after consumption and needs a fresh approval (QL27, QL29, QL59, §12).

**How the findings were handled.** As in round 1, each claim was checked against the draft's text, schemas and examples before acting, and the orchestrator's dispositions were followed where they chose between fixes. Where several reviewers reported one defect, one fix was made and every id is in its row. The staff reviewer's unnumbered nit is SE2-n1 here, and its questions 13 and 14 are SE2-Q13 and SE2-Q14; agy's items are numbered in file order.

| Ids | Severity | Claim | Verified? | Disposition | Where fixed |
|---|---|---|---|---|---|
| ST2-B2, AG2-m4 | Blocker, Minor | "An exchange QL37 covers" has three definitions; QL46 drops the expects-to-succeed guard | Yes | Applied: one Covered exchange term, with ruling 1; QL37, QL46, QL52 and QL57 cite it | Terms, QL37, QL46, QL52, QL57 |
| ST2-B1, M2-B1, SE2-M1 | Blocker, Blocker, Major | A covered exchange past a pinned sequence's end is decided three ways; QL46's window reads two ways | Yes | Applied: a position after the end has no counterpart, is never covered, and step 3 alone decides it; step 2 covers only positions at or before the end; the vacuous "before the point where the requests stopped" removed | QL46, QL52 |
| M2-M1, ST2-M3 | Major, Major | An in-base-path redirect ends a pinned sequence; "previous response" is undefined with retries and redirects | Yes | Applied: positions are whole chains, compared by their first request; the previous response is the last answered exchange of the previous chain, after any redirect | Terms, QL46 |
| AG2-m6, SE2-Q13 | Minor, question | A later identical request after an answered one collapses into an earlier position | Yes | Applied: a retry follows a non-answered exchange of its chain; a match after an answered end starts a new chain | Terms |
| AG2-M1, ST2-n1 | Major, Nit | QL52 step 3's three failure kinds have no tie-break | Yes | Applied: first match, early stop or run past the end, then crash or overrun, then wrong exit | QL52 |
| S2-M1, AG2-B3 | Medium, Blocker | QL47's whole order at QL42 step 1 lets the key-leak check pass over a relay fault or a changed real home | Yes | Applied: step 1 is a found leak only; steps 2 to 5, step 8 over every invocation of the grade, step 25 for the rest of QL47's order, and step 26 | QL22, QL36, QL42, QL47 |
| S2-L6 | Low | Refused requests are read two ways for proof of a read and for a leak | Yes | Applied: a refused request outside its location is a leak; proof of a read needs a forwarded request | QL47 |
| ST2-M1, AG2-B5, S2-L2, P2-L3, SE2-m1, ST2-m6, AG2-n1 (in part) | Major, Blocker, Low, Low, Minor, Minor, Nit | Refusal records: `incomplete` undefined, status required, full bodies kept, no count bound; recording-set-08 and -09 contradict the rules | Yes | Applied: `incomplete` defined; status and request nullable; a closed refusal request without its body, its length and SHA-256 kept; a null key keeps only the target's digest; the first 1,000 kept and the rest counted outside the size bound; the examples corrected and a third added | QL32, QL33, QL55, recording-set schema, record schema, examples |
| ST2-M2, SE2-M2 | Major, Major | QL34's "It" lost its antecedent, so a request after its invocation ended voids nothing | Yes | Applied: the three kinds that void are named, each voiding the checks of every invocation running when it arrived | QL34, QL42 step 10 |
| ST2-M4, SE2-M6, M2-m5, AG2-B4 | Major, Major, Minor, Blocker | The stated plan cannot be built alike: the forced budget double-counted, store-only runs, `recovers`' call, placeholders, server-start price, schema gaps | Yes | Applied: a per-family table; the forced budget and store-only and closed-port runs left out of `invocations`; `recovers`' call defined; a placeholder the plan needs refuses at QL59; server starts priced at 0 with no tool; computation digests only for relative executables; `plan_version` named; schema: `bad_key_calls` 0 or 1, scope order, `calls_per_start` null exactly for commands; both examples re-derived; the draft runner then rechecked each one's origin, base path, credentials, subject-file digest, digest counts, entry targets, per-call figures and arithmetic against its subject file, but took each entry's `invocations` and the other planned counts as written. Round 3 derives them (ST3-m8) | QL26, QL59, stated-plan schema, examples, `common.py` |
| ST2-M6, SE2-m3, AG2-M6 | Major, Minor, Major | Overlapping partial runs and normalized matches have no mask rule | Yes | Applied: leftmost-longest, non-overlapping; a partial run takes the whole value's mask; a normalized match takes the plain form's mask; stars equal the span outside a set | QL23 |
| S2-M3 | Medium | Nothing checks that a supplied key follows its declared form | Yes | Applied: a placeholder form refuses as `live_declarations_missing`; a value off its form refuses before the nonce as `credential_form_mismatch`, never printed | QL11, QL59, json-report schema |
| AG2-M2 | Major | The 64-bit canary threshold is ambiguous with several credentials | Yes | Applied: placed when every secret credential's form holds 64 bits; each secret credential has its own canary bad key; a not-secret part keeps its value in live | QL11, QL49 |
| S2-L5 | Low | A Basic pair's canary meets the owner's user name once per command | Yes | Applied: forwarded at most once per grade; later arms served the first rejection as injected | QL26, QL49 |
| SE2-m6 | Minor | A short not-secret part masked at any length never matches in replay | Yes | Applied: replay replaces each canary with its live value's mask before matching; §11 states the coincidental-match limit | QL56, §11 |
| SE2-M3 | Major | Replay serves `pqlheader` for headers a subject reads | Yes | Applied: `live.kept_headers`, masked and scanned as bodies; always-masked headers take their mask; QL57's scorecard states the rest are `pqlheader` | QL18, QL23, QL55, QL57, subject-file schema |
| SE2-M4, AG2-M5 | Major, Major | The relay starts and sends the identity check before the approval is checked; QL59's rows and paragraph disagree | Yes | Applied per ruling 2: approval, nonce, copies and real home checked, then consumption, then the relay, the identity check and the recording location | QL29, QL59, plan KTD18 |
| S2-M2, SE2-M5 | Medium, Major | The frame limit is below one exchange frame's size | Yes | Applied in the plan: bodies base64 on the pipe, limit twice the base64 per-exchange bound plus 64 KiB; the code fix lands separately and 1.2 does not carry the wire protocol | plan KTD23 |
| SE2-m5, M2-m7, P2-L2, S2-I1, S2-L3, ST2-M5, P2-I3 | Minor, Minor, Low, Info, Low, Major, Info | The relay's death, ready deadline, clock, stderr and held values are unstated; "outstanding" leaves out dial and TLS | Yes | Applied: a relay exit or unreadable frame ends the grade (exit 70, no `COMPLETE`); 10 s ready deadline; offsets from `pql`'s epoch; a barrier before an invocation ends; stderr a masked bounded pipe; upstream error text stripped of queries and masked; values over the pipe stated, with the same-user limit; outstanding from acceptance, dial and TLS included | Terms, QL23, QL29, QL36, §11, plan KTD23 |
| S2-L1, ST2-m1, SE2-m4 | Low, Minor, Minor | The relay file is not ownership-checked; the build check misses settings | Yes | Applied in part: owner and mode checked; module path, version, `vcs.revision`, `vcs.modified`, `-tags`, `CGO_ENABLED`, `GOOS`, `GOARCH` compared, absent matching absent; a release needs `vcs.modified=false`. `-ldflags` and `vcs.time` are not compared, per the orchestrator's list | QL29, plan KTD23 |
| S2-L4 | Low | X-L2's rejection reason is wrong | Yes | Applied: a 32-byte salt and HMAC-SHA256 per credential in the 0600 pending file; a mismatch is `approval_mismatch`; X-L2's row revised | QL27, QL59 |
| P2-M1 | Medium | A grade with no set has no erasure handle; the report lacks the grade id | Yes | Applied: the grade id on every live scorecard and in the report's live object; `delete-recording --grade-id <id> --with-live` for a grade that wrote no set | QL5, QL25, QL60, json-report schema |
| P2-M2, S2-L7 | Medium, Low | Off-origin redirects and kept `Location` and `Link` values can carry signatures | Yes | Applied: the listing shows method, key, position and the `Location` origin only; §11 states the kept query strings | QL31, §11 |
| P2-L1 | Low | `personal_args` misses the output budget's arguments and nested names | Yes | Applied | QL18 |
| P2-L4 | Low | A response credential's issued value is masked only in its part | Yes | Applied: masked everywhere; §11 states the key-leak probe does not look for derived credentials | QL11, QL23, §11 |
| P2-I1 | Info | `live.env` holds no secret is unstated | Yes | Applied | QL18 |
| P2-I2 | Info | The started-sets list could be swept by QE20 | Yes | Applied: it lasts until the set is deleted | QL55 |
| AG2-B1 | Blocker | QL3 and QL43 contradict on the key-leak preimage | Yes | Applied: R45 excludes credential values and their digests, not names, so QL3 carves out the key-leak probe's parameters | QL3 |
| AG2-B2 | Blocker | The `covers` pattern lacks QL42's later step pairs | Yes | Applied: every adjacent pair to 25 > 26, and `cause:calls_exceeded` | case schema |
| AG2-B6 | Blocker | The target size after volatile removal reads two ways | Yes | Applied: the smaller side; outputs for predicates that read standard output and determinism, bodies otherwise; a JSON value with no primitive leaf is 0, else its canonical bytes; `{VOLATILE}` not counted | QL39 |
| AG2-M3 | Major | QL42 steps 20 and 24 turn a failing help request red, against QO7 and QD5 | Yes | Applied as QO7 and QD5 read: discovery is exempt from step 20's crash and step 24, and decided at step 21; the author confirmed this on 2026-12-03 | QL42, QL43 |
| AG2-M4 | Major | Multi-invocation generated checks under-specify `invocation`, `parameters`, `budget_seconds` and `volatile` | Yes | Applied: `budget_seconds` is `null` for several invocations; `volatile` reads the invocations the check's targets name. The arguments were decided by the author on 2026-12-03 on one principle, that a check's `invocation` records what was actually sent, in order: `recovers` takes reading B (the invalid arguments, then the valid ones, as an array of two), and the forced budget takes reading A (`output_budget.arguments`) | QL3, QL43, baseline schema, baseline-10 |
| M2-m1, ST2-m4, SE2-m2 | Minor, Minor, Minor | Step 21 lacks QL53's `sync_ended`; its order does not bind; the enumeration check's cause | Yes | Applied: the written order binds; `store_not_read_alone` at step 10; the enumeration's own covered exchanges at step 19 | QL42, QL52, QL53 |
| M2-m2 | Minor | Unpaired requests blame the API | Yes | Applied: `runs_not_comparable`, naming that the requests differed | QL39, QL40, QL53 |
| M2-m3 | Minor | "Smaller" has no unit | Yes | Applied: in the declared unit | QL48 |
| AG2-m2 | Minor | The forced budget's conditions appear in two orders | Yes | Applied: QL48 follows step 21's order | QL48 |
| M2-m4, AG2-m1 | Minor, Minor | The record floor hides reds; floor and sample are ordered two ways | Yes | Applied: empty sample, truncation, predicate, then the floor, only on an outcome that would otherwise hold, for record checks only | QL42 step 25, QL52 |
| M2-m6 | Minor | A looping subject is reported as slow | Yes | Applied: `calls_exceeded` | QL38, QL40, schemas |
| AG2-m3 | Minor | QL42 step 9's "step 19 decides first" skips steps 10 to 18 | Yes | Applied: step 9 does not apply, so steps 10 to 19 decide | QL42 |
| AG2-m5 | Minor | `report.live` on a refusal and a changed relay copy's cause are unstated | Yes | Applied: `live` is `null` before the plan is stated; a changed copy is `copy_changed` | QL29, QL59, QL60 |
| ST2-m2, S2-I2 | Minor, Info | Name the suites; add X25519MLKEM768 | Yes | Applied in the text; the relay's code lacks X25519MLKEM768, a code follow-up | QL30 |
| ST2-m3 | Minor | QL26 and QL32 count the bound differently | Yes | Applied: every upstream request, the engine's own included | QL26, QL32 |
| ST2-m5 | Minor | A volatile paging parameter collapses pages into one position | Yes | Applied: such a declaration is rejected | QL46 |
| M2-n1 | Nit | The sample is fixed per account | Yes | Applied | QL52 |
| M2-n2, SE2-n1 | Nit, Nit | The "starts over at page 1" trace is wrong | Yes | Applied: the restart is a new chain | traces |
| AG2-n1 | Nit | Examples contradict the rules | Yes | Applied: recording-set-08 and -09, json-report-04's class order, and baseline-10's preimages, each by QL3 for its kind | examples |
| SE2-Q14 | question | An absolute next URL sent straight to the origin | Yes | No change: QL35 and §11 already make it bypass, never held | — |

**Counts.** Privacy: 9 applied. Security: 11 applied, 1 applied in part (S2-L1). Measurement: 11 applied. Claude standards: 14 applied, 1 applied in part (ST2-m1). Staff: 13 applied (question 13 among them), 1 applied in part (SE2-m4), 1 question with no change (SE2-Q14). Agy standards: 19 applied, AG2-M4's two readings decided by the author. None rejected.

**AG2-M4's two readings, decided by the author on 2026-12-03.** The principle: a check's `invocation` records what was actually sent, in order.
- `recovers` makes an invalid call, then a second valid call. Reading A: its `invocation.arguments` and `parameters.arguments` hold the valid arguments, the call it judges. Reading B: they hold both, the invalid arguments then the valid ones, since both calls decide it. Decided: B, as an array of two.
- The forced budget calls its tool with `output_budget.arguments`. Reading A: its `invocation.arguments` is `output_budget.arguments`, the arguments it passes. Reading B: it is the tool's declared `arguments`, the tool's identity across checks, with the budget's arguments in `parameters.output_budget`. Decided: A.

**Verdicts.** R9-2: resolved; no round-2 reviewer disputed it. R9-1: round 2 found four residual paths (M2-B1, ST2-B1, SE2-M1 on a covered exchange past the end; M2-M1 on redirects; M2-B1 on the `request_equals` window; AG2-M1 on step 3's tie-break), and the author's verdict after the revision is resolved; the trace rows above include the new cases. A round 3 confirms.


### Round 3, 2026-12-03

**Reviewers and tiers.** The same five Claude lenses (privacy, security, measurement, standards, staff engineering) read the draft as revised after round 2, at 8fa1cd3, and an agy standards reviewer gave the different-model pass. Round 3 was asked first whether round 2's fixes hold, and to confirm or refute the R9-1 and R9-2 verdicts.

**Owner rulings.** None were taken in round 3. No disposition changes `docs/requirements.md`.

**Author decisions, 2026-12-03.** Two dispositions settle a reading without an owner ruling, because each only moves outcomes toward not-measured or returns to a requirement as written. The owner is told of both.
- **D1, a retry by adjacency.** R66 defines a request chain, "a request with its retries and the redirects the subject followed", but not a retry. 1.2 now defines a retry of an exchange as the request that arrived next after it, when that exchange was not answered, the request arrived at or after the exchange ended, and it matches the exchange's request as replay matching does. A followed redirect is the request that arrived next after an answered 3xx, at or after it ended, to its location. Any other request starts a new chain. (The arrival-after-the-end condition was added by the verify pass, E15.) Reason: round 2's definition let a repeat join a failed chain across other requests, so a restart (ST3-B1), a token refresh (SE3-M1) or a health probe cleared a failure and turned a correct subject red. Adjacency applies to request chains and the covered-exchange term only. There it can turn a cleared failure into not-measured, and it also clears a repeated redirect leg (a 308 to L, L answered 503, then L answered) that round 2 left not-measured, as R66's answered retry does; outside that leg it never makes a check red or held. It keeps the owner's reading of 2026-12-03 that an answered retry clears a remote-refused exchange as it clears a remote-failed one. Concurrent or hedged requests are ordered by arrival, and §11 states that such subjects come out not-measured on the covered-exchange term. *Corrected by the verify pass:* this rationale first said that adjacency only narrows clearing and only turns outcomes into not-measured. Both were untrue: it widened clearing on the redirect leg, and QL49's success excuse read the same term, so a CLI that checked its rate limit before retrying turned red (V-SE-B1). QL49 now reads any later matching answered request (E1).
- **D16, R52 restored.** R52 says the plan-only run and a replay grade need no value. Round 1's SF-m5 and ST-m9 made the plan-only run refuse a missing value, and round 2's S2-L4 then bound each value into the pending approval; together they reversed R52 without a ruling (AG3-3). 1.2 now follows R52 as written: the plan-only run binds by salted HMAC each value that is set when it runs and refuses nothing for an unset one; the grade refuses a value whose HMAC differs from a bound one, and binds nothing for a variable unset at plan time, which §11 states. SF-m5's and ST-m9's round-1 dispositions are superseded by this one.

**R66, R59 and R76.** Round 2's ruling on R66 is a reading recorded as a dated note under R66, because it interprets text that already covered the case; round 1's rulings 4 to 6 amended R59 and R76, because those changed what the requirement says (ST3-n2).

**How the findings were handled.** Each claim was checked against the draft at 8fa1cd3, its schemas and its examples before acting, and the orchestrator's dispositions D1 to D16 governed where they chose a fix. One row per finding id; a duplicate names the disposition its fix shares. "Applied, modified" names how the fix differs from the reviewer's.

| Id | Severity | Claim | Verified? | Disposition | Where fixed |
|---|---|---|---|---|---|
| P3-M1 | Medium | Refusal digests have no stated preimage; a raw digest of a target or body holding the key is recoverable | Yes | Applied (D9): `body_sha256` dropped; `target_sha256` is over the masked raw request-target | QL33, recording-set schema, recording-set-08, -09 |
| P3-L1 | Low | Consumed approvals keep the salt and every credential's HMAC with no retention | Yes | Applied (D10): the consumed file is rewritten without them; engine start removes consumed files older than 24 hours | QL27, plan KTD11, KTD18 |
| P3-L2 | Low | The null-key minimisation is not in the schema; bystander header values are kept | Yes | Applied (D9): a null key forces a null target and header values `pqlheader` or a mask, with invalid examples | QL33, recording-set schema, recording-set-08, invalid QL33-04, -05 |
| P3-L3 | Low | The leak scan of refused requests has no stated input | Yes | Applied (D7): the relay hands every refused request whole and unmasked; `pql` scans it before reducing it | QL29, QL33, QL47 |
| P3-L4 | Low | An author can keep token-bearing headers; the schema accepts always-masked names and case variants | Yes | Applied, modified (D11): such names are rejected outright, since a declared response-credential header is kept with its mask anyway; names are lower case, so unique without regard to case | QL18, QL23, subject-file schema, invalid QL18-02, -03 |
| P3-I1 | Info | The started-sets list is not cleared by `delete-recording` | Yes | Applied (D15): each form clears the entries it covers | QL25 |
| P3-I2 | Info | `["Accept","pqlheader"]` contradicts QL23's keep-list | Yes | Applied (D9): the value is kept | recording-set-09, invalid QL33-02 |
| S3-M1 | Medium | A refused request's body is never scanned, so a background leak after an invocation ended is missed | Yes | Applied (D7): every refused request is scanned whole; one not read in full within a bound is `scan_bound` | QL32, QL33, QL47, QL40, plan KTD23 |
| S3-M2 | Medium | QL24 puts the git-tree refusal before consumption, QL59 after | Yes | Applied (D2) | QL24, QL59, plan KTD18 |
| S3-L1 | Low | Refusal digests over raw bytes | Yes | Applied (D9), as P3-M1 | QL33 |
| S3-L2 | Low | No bound on a refused request's body | Yes | Applied (D7): 8 MiB and the 30-second idle bound; past either, `body_bytes` is a lower bound with `truncated` | QL32, QL33, recording-set schema |
| S3-L3 | Low | `kept_headers` can write undeclared tokens; QL23's closing sentence is no longer true | Yes | Applied, modified (D11), as P3-L4; the sentence restated truthfully | QL18, QL23 |
| S3-L4 | Low | Consumed approvals keep salt and HMACs | Yes | Applied (D10), as P3-L1 | QL27 |
| S3-L5 | Low | Canary-arm requests without the canary are unstated | Yes | Applied (D13): only the first canary-bearing request is forwarded; every other request is answered with an injected 401 | QL49 |
| S3-L6 | Low | The covered-exchange cause list misses `derived_credential_refused` | Yes | Applied (D15) | Terms, QL40, QL52 |
| S3-I1 | Info | A re-request of a followed redirect's target is not a retry | Yes | Applied (D1): the request that arrives next after a failed exchange ended and matches it is its retry, a redirect's target included (as the verify pass refined it, E15) | Terms |
| S3-I2 | Info | `relay_fault`'s next action overstates the build-information check | Yes | Applied (D15): the build check catches accidents; the copy's digest in the plan is the control | QL29, QL40, plan KTD23 |
| S3-I3 | Info | The derivation check takes the invocation counts as written | Yes | Applied (D15), as ST3-m8 | common.py, stated-plan-03 |
| M3-M1 | Major | Step 9 and QL57 read the broad term, so an unasserted answered 4xx skips step 9 and step 19 does not decide | Yes | Applied (D4): the request-assertion condition is part of the term; step 9 is skipped only for a covered exchange step 19 decides | Terms, QL37, QL42, QL45, QL57 |
| M3-M2 | Major | An enumeration page answered 4xx reads as its last page | Yes | Applied (D12): only a 2xx page continues or ends an enumeration; otherwise `listing_truncated` unless covered; enumerations expect success | QL52, QL40 |
| M3-M3 | Major | The barrier covers only engine-ended invocations; the key-leak check can be decided before the last frame | Yes | Applied (D8) | QL29, QL34, plan KTD23 |
| M3-m1 | Minor | "After the end" has no positive definition | Yes | Applied (D5) | QL46, QL52 |
| M3-m2 | Minor | Key leak and `recording_bound`; refused bodies | Yes | Applied (D7), as ST3-M5 and S3-M1 | QL42, QL47 |
| M3-m3 | Minor | QL53's non-empty test differs from QL39's size; whitespace counts as text | Yes | Applied (D6) | QL39, QL53 |
| M3-m4 | Minor | A red with size 0 reads as `empty_comparison` | Yes | Applied (D6) | QL39 |
| M3-m5 | Minor | The covers vocabulary lacks QL46, QL52, QL42 step 25 and QL47 orders | Yes | Applied (D15) | collection-contract.md, case schema |
| M3-m6 | Minor | Any answered response ends a paged sequence | Yes | Applied (D5): only an answered 2xx ends one | QL46, QL52 |
| M3-n1 | Nit | The stated-plan check claim overstates | Yes | Applied (D15), as ST3-m8 | this log, common.py |
| ST3-B1 | Blocker | A restarted request joins the failed chain as its retry, so a restart is red | Yes | Applied (D1), an author decision above; trace rows added | Terms, §11, §12, traces |
| ST3-B2 | Blocker | QL24 and QL59 place the location refusal on two sides of consumption | Yes | Applied (D2): existence, writability and the git tree checked before consumption, the git tree allowed only for a grade that can be synthetic and checked again after the identity check | QL10, QL24, QL59, plan KTD18 |
| ST3-M1 | Major | Step 9 uses the bare term | Yes | Applied (D4), as M3-M1 | Terms, QL42 |
| ST3-M2 | Major | A retry of a followed redirect is undefined | Yes | Applied (D1) | Terms |
| ST3-M3 | Major | "Never covered" has no scope; "at or before the end" is undefined for a sequence that never ended | Yes | Applied (D5) | QL46, QL52 |
| ST3-M4 | Major | `{VOLATILE}` inside JSON string leaves counts, so wholly volatile JSON passes | Yes | Applied, modified (D6): the example is a worked one in QL39's text, since no example schema carries an output's size | QL39 |
| ST3-M5 | Major | The key-leak check skips step 12 although QL32's `recording_bound` applies to it | Yes | Applied (D7) | QL42, QL47 |
| ST3-M6 | Major | Step 21 and QL52 place the enumeration's covered exchange differently | Yes | Applied (D12) | QL42, QL52 |
| ST3-m1 | Minor | "Expects its step to succeed" is loose | Yes | Applied (D15) | Terms |
| ST3-m2 | Minor | Masking coordinates are unstated for normalized matches | Yes | Applied (D15) | QL23, QL56 |
| ST3-m3 | Minor | The key-leak scan's input is unstated | Yes | Applied (D7) | QL47 |
| ST3-m4 | Minor | Refusal-record fields, line bound and schema invariants | Yes | Applied, modified (D9): a 64 KiB line bound with `headers_truncated`, added beside D9's `truncated`, stands in for a separate target bound | QL32, QL33, QL55, recording-set schema |
| ST3-m5 | Minor | No QL59 row for a copy changed after consumption | Yes | Applied (D15) | QL59 |
| ST3-m6 | Minor | Clock, barrier and "released" are undefined | Yes | Applied (D8) | QL29, QL30, QL55, plan KTD23 |
| ST3-m7 | Minor | Exact forms make some keys ungradeable, unstated | Yes | Applied (D3): wider forms; §11 states what is left | QL11, §11 |
| ST3-m8 | Minor | The derivation check takes counts as written | Yes | Applied (D15): `plan_derivation` derives every count from QL43; stated-plan-03 adds a writer, a run-once writer, a sync with enumerations, a forced budget, runbook steps and a Basic pair; a changed count fails the runner | common.py, subject-file-14, stated-plan-03 |
| ST3-m9 | Minor | R99's "while every exchange was answered" is unread | Yes | Applied (D15) | §12 |
| ST3-n1 | Nit | QL57's scorecard sentence omits QL23's kept list | Yes | Applied (D15) | QL57 |
| ST3-n2 | Nit | The log does not say why R66 is a note and R59 and R76 amendments | Yes | Applied (D15), above | this log |
| SE3-B1 | Blocker | QL24 and QL59 disagree on the location refusal | Yes | Applied (D2), as ST3-B2 | QL24, QL59 |
| SE3-M1 | Major | A token refresh between a 401 and its repeat makes a correct sync red | Yes | Applied, modified (D1): neither of the two fixes offered; the refresh request starts a new chain, so the 401 stays covered and the check is not-measured | Terms, §11, traces |
| SE3-M2 | Major | Required, narrow, exact forms make JWTs, base64 keys, variable lengths and email user names ungradeable | Yes | Applied (D3): `base64` and `printable` alphabets, a length range, a null form on a not-secret part, and the mismatch check on secret parts only | QL11, subject-file schema, subject-file-06, invalid QL11-01, -02 |
| SE3-m1 | Minor | Step 9; an earlier step's 503 that the computation read | Yes | Applied (D4) | QL37, QL42, QL45 |
| SE3-m2 | Minor | Redirect retries, the cause list, chain timing, concurrency, naming | Yes | Applied (D1, D15) | Terms, QL40, §11 |
| SE3-m3 | Minor | An off-origin 3xx ends a link or cursor sequence | Yes | Applied (D5): it never ends one and is covered with `bypass` | Terms, QL46 |
| SE3-m4 | Minor | Refusal file bound, digest preimage, example 08, mask ordinals | Yes | Applied, modified (D9): no separate 8 KiB target bound, as ST3-m4 | QL23, QL32, QL33, QL55, recording-set-08 |
| SE3-m5 | Minor | Non-canary requests in the canary arm; the Basic sentence; `remote_write_runs` for a run-once writer | Yes | Applied (D13) | QL26, QL49 |
| SE3-m6 | Minor | `plan_derivation` is thin | Yes | Applied (D15), as ST3-m8 | common.py, stated-plan-03 |
| SE3-m7 | Minor | Pairing the nth exchange blames the subject for a retried request | Yes | Applied (D14): chains are paired and each chain's last answered exchange compared | QL39, QL48, QL53 |
| SE3-m8 | Minor | Step 10 lacks QL34's MCP between-calls rule | Yes | Applied (D15) | QL42 |
| SE3-m9 | Minor | A relay fault between invocations does not decide the key-leak check | Yes | Applied (D7) | QL36, QL42, QL47 |
| SE3-m10 | Minor | A response-credential header not listed is served as `pqlheader`; `Set-Cookie` loses its name | Yes | Applied (D11) | QL23 |
| SE3-m11 | Minor | KTD23 has no barrier frames; the clock is not monotonic | Yes | Applied (D8): `close` acknowledged by `closed`, and `final` | QL29, plan KTD23 |
| SE3-n1 | Nit | Dead text in step 21 | Yes | Applied (D12) | QL42 |
| SE3-n2 | Nit | KTD23 starts on KTD22's line | Yes | Applied (D8) | plan KTD23 |
| AG3-1 | Blocker | QL24 contradicts QL59 and the R62 ruling | Yes | Applied (D2) | QL24, QL59 |
| AG3-2 | Blocker | Step 9 skips `computation_failed` on an unasserted 4xx step 19 does not cover | Yes | Applied (D4) | Terms, QL42 |
| AG3-3 | Blocker | QL11 and QL59 reverse R52 on the plan-only run | Yes | Applied (D16), an author decision above | QL11, QL27, QL59, §11, §12, plan KTD18 |
| AG3-4 | Blocker | Step 21 and QL52 disagree on an enumeration's covered exchange; an enumeration 4xx is undefined | Yes | Applied (D12) | QL42, QL52 |
| AG3-5 | Major | A retry of a redirected leg breaks; followed redirects are unbounded after a chain ends | Yes | Applied (D1): a followed redirect is the request that arrives next after an answered 3xx ended, to its location; a chain ends at an answered non-3xx | Terms |
| AG3-6 | Major | The cause list omits `derived_credential_refused`; an unasserted 4xx at any position covers `request_equals` | Yes | Applied (D15, D5): a remote-failed or remote-refused exchange at any position covers `request_equals`, an answered 4xx only at position n | Terms, QL46, QL52 |
| AG3-7 | Major | `report.live` is underspecified for the plan-only run, post-plan refusals and replay refusals | Yes | Applied, with the identity-check call reported in `cost_report` | QL58, QL60, json-report schema, json-report-06 |
| AG3-8 | Minor | QL26's table and digest deduplication leave edge cases; seed computations are missed | Yes | Applied: entries that run live only; one digest per distinct path; `seed_records` gathered | QL26, common.py |
| AG3-9 | Minor | Refusal digests' preimage | Yes | Applied (D9) | QL33 |
| AG3-10 | Nit | Example inconsistencies | Yes | Applied: json-report-QL60-01 breaks only `report_version`; the Accept value; record-03 and -04's class order; record-04's evidence tier `replay` | examples |
| AG3-11 | Nit | Wording in QL18, QL23 and QL29 | Yes | Applied: "kept response headers"; ties broken whole value first, then lowest ordinal; offsets on `pql`'s monotonic clock from the relay's ready report | QL18, QL23, QL29 |

**Counts.** Privacy: 7 applied, 1 of them modified. Security: 11 applied, 1 of them modified. Measurement: 10 applied. Claude standards: 19 applied, 2 of them modified. Staff: 16 applied, 2 of them modified. Agy standards: 11 applied. None rejected.

**Verdicts.** R9-2: resolved; no round-3 reviewer disputed it. R9-1: standards found it open on one path (ST3-B1) and staff on one more (SE3-M1); security and measurement found it resolved, and agy partly resolved. Both paths are a repeat joining a failed chain across other requests, and D1 closes them; the trace rows above include them. A verify-only pass over round 3's dispositions comes before 1.2 is sealed.

## Verify pass

**Reviewers.** Three reviewers read the draft at c86a730, as revised after round 3, and were asked only whether round 3's dispositions hold: a Claude staff engineer (V-SE), a Claude standards reviewer (V-ST) and an agy standards reviewer, the different-model pass (V-AG). Their findings overlap; the orchestrator's dispositions E1 to E15 chose each fix, and where a later disposition superseded an earlier one, the later one governs (V-AG-M2's range wording replaces E4's).

**Owner rulings.** None. No disposition changes `docs/requirements.md`. Two readings are new rows in 1.2's §12, because each states how 1.2 reads a requirement's words without changing them: R59's "64 random bits" for a `printable` form (E4), and R66's "its cause's next action" for a judged check, which has no cause (E2). R76's "a later retry" gets a §12 row too (E1).

**How the findings were handled.** Each claim was checked against the text at c86a730, its schemas and examples before acting. One row per finding id; a duplicate names the disposition it shares.

| Id | Severity | Claim | Verified? | Disposition | Where fixed |
|---|---|---|---|---|---|
| V-SE-B1 | Blocker | QL49 reads the adjacency-defined retry, so a CLI that checks its rate limit or refreshes a token before retrying is red; D1's rationale, §11 and §12 say adjacency only narrows clearing, and it also widens it on a redirect leg | Yes | Applied (E1): QL49's success excuse and its unverifiable fallback read any later matching answered request, whatever came between; the terms say what their retry decides; D1's rationale, §11 and §12 corrected; a §12 row reads R76; a QL49 trace row | Terms, QL49, §11, §12, this log (traces, R9-1 verdict, D1) |
| V-SE-M1 | Major | R66's last sentence, the next action that suggests a request assertion, was dropped from QL37 and from `remote_state_differs` | Yes, in part: QL37 dropped it; `remote_state_differs`'s next action is right as it stands, since that cause is the covered case | Applied (E2): QL40 gives an unasserted 4xx its own next action, which the scorecard shows beside the judged check; a judged outcome has no cause, so a §12 row reads R66's "its cause's next action" that way; the trace rows say so | QL37, QL40, §12, this log (traces) |
| V-SE-M2 | Major | A `printable` JWT form counts a fixed issuer header as random, so partial runs mask and flag every same-issuer token | Yes | Applied (E4): a `printable` character counts no random bits, so such a form has no partial runs and no canary arm; its whole value is still masked and scanned; the JWT example stays; §11 and a §12 row on R59 state it | QL11, QL23, §11, §12, subject-file schema, common.py |
| V-SE-m1 | Minor | An off-origin 3xx's reason is `network_unverifiable` in the terms and QL40 but `precondition_unmet` in QL37, QL46 and QL52; QL52's list lacks `bypass`; "ends a position" | Yes | Applied (E3) | Terms, QL37, QL46, QL52 |
| V-SE-m2 | Minor | Examples 08 and 09 hash `widgets?page=1`, not the raw target; a long target does not fit the 64 KiB line; a null-key record keeps `Accept-Encoding`'s value | Yes: both digests were `sha256("widgets?page=1")` | Applied (E8): `target_sha256` is over the masked raw target, prefix and segment included; the examples hash `/0123456789abcdef0123456789abcdef/00000000000000c1/widgets?page=1` (08 and its invalid copies) and `…/00000000000000d0/widgets?page=1` (09 and QL33-02); a target that alone does not fit is `null`; a null-key record's `original` is `pqlheader` or `null`, in the schema, with invalid QL33-06 | QL32, QL33, recording-set schema, recording-set-08, -09, invalid QL33-02, -04, -05, -06 |
| V-SE-m3 | Minor | "Set" in the plan-only rules does not say what an empty value is | Yes | Applied (E9): "set and non-empty" throughout | QL10, QL11, QL27, QL59, §11, §12, plan KTD18 |
| V-SE-m4 | Minor | A refused or incomplete request's read has no whole-time bound, and nothing says what happens to one still being read at `final` | Yes | Applied (E5): QL32's 120-second bound too; one still being read at the grade's end is handed over truncated, and the key-leak probe is `scan_bound` | QL29, QL32, QL47, plan KTD23 |
| V-SE-m5 | Minor | QL60 does not say how the identity-check call is written in `cost_report` | Yes | Applied, modified (E10): a named target, `{"engine": "identity_check"}`, rather than an empty `calls`; QL28 counts it in every live grade; json-report-07 shows the refusal | QL28, QL60, json-report schema, json-report-07 |
| V-SE-n1 | Nit | KTD23 sends `final` after `stop`, QL29 when standard input closes; the lifetime does not read `final` | Yes | Applied (E11) | QL29, plan KTD23 |
| V-SE-u1 | Note | `plan_derivation` gives a Basic pair's canary to the first command in file order, not QL43's order with the bare binary first | Yes | Applied (E13): the code now walks QL43's order; no example declares a bare-binary entry, so no stated plan changed | common.py |
| V-ST-B1 | Blocker | The off-origin 3xx reason, two ways; QL52 lacks `bypass` | Yes | Applied (E3), as V-SE-m1 | Terms, QL37, QL46, QL52 |
| V-ST-M1 | Major | QL49 and adjacency | Yes | Applied (E1), as V-SE-B1 | QL49 |
| V-ST-M2 | Major | The `printable` JWT form | Yes | Applied (E4), as V-SE-M2 | QL11, QL23 |
| V-ST-M3 | Major | The refused read's time bound | Yes | Applied (E5), as V-SE-m4 | QL29, QL32, QL47 |
| V-ST-m1 | Minor | The barrier closes a segment, but a server start or tool call shares the server's segment | Yes | Applied (E6): its window on the server's segment, acknowledged after every report of it, a tool call's in-flight exchange included | QL29, plan KTD23 |
| V-ST-m2 | Minor | QL39's pairing can be read by position or by nth occurrence; QL48 says "in order" | Yes | Applied (E7): paired in order, comparable only when each pair's first requests match | QL39, QL48, QL53 |
| V-ST-m3 | Minor | `target_sha256`'s preimage in the examples | Yes | Applied (E8), as V-SE-m2 | QL33, examples |
| V-ST-m4 | Minor | A target over 64 KiB under the line bound | Yes | Applied (E8), as V-SE-m2 | QL32, QL33 |
| V-ST-m5 | Minor | QL11's "minimum length … for partial runs" means nothing for a run | Yes | Applied (E4 as V-AG-M2 superseded it): the minimum length decides only whether the canary arm is placed; a run counts its own characters | QL11 |
| V-ST-m6 | Minor | `printable` canaries can hold `;`, `,`, `"` or `\`, which a cookie cannot carry | Yes | Applied (E4): a `printable` form's canaries are drawn from `base64url` | QL11, §12, subject-file schema |
| V-ST-m7 | Minor | The identity-check call in `cost_report` | Yes | Applied (E10), as V-SE-m5 | QL28, QL60 |
| V-ST-m8 | Minor | QL59's synthetic-value row does not say what the plan-only run does | Yes | Applied (E9): only a value that is set and non-empty, as the form row says | QL10, QL59, plan KTD18 |
| V-ST-n1 | Nit | QL52 cites the terms for an enumeration's expecting success, which the terms do not cover | Yes | Applied (E12) | Terms |
| V-AG-B1 | Blocker | The off-origin 3xx reason; QL52 lacks `bypass` | Yes | Applied (E3), as V-SE-m1 | Terms, QL37, QL46, QL52 |
| V-AG-B2 | Blocker | The 4xx term and QL46's step 1 refer to each other and admit two readings; a sibling `request_equals` covers an unasserted 4xx | Yes | Applied (E14): the 4xx term is scoped to a position that a request assertion of the step compares, matched up to there, with no earlier covered position, and no longer reads QL46's step 1; QL46's `request_equals` sentence keeps only remote-failed and remote-refused exchanges, since the term now scopes the 4xx; both paths are trace rows | Terms, QL37, QL46, this log (traces) |
| V-AG-M1 | Major | A concurrent or hedged request can be read as a retry by arrival order or by end time | Yes | Applied (E15): a retry, and a followed redirect, is the request that arrived next, at or after the exchange ended; a hedge is never a retry; §11 states the result | Terms, §11, §12 |
| V-AG-M2 | Major | QL11's minimum length conflicts with QL23's partial runs | Yes | Applied as written; it supersedes E4's wording for that sentence | QL11 |
| V-AG-M3 | Major | `cost_report` after the identity check is unspecified; json-report-06's `baseline_standing` contradicts QE23 | Yes: QE23 makes it `null` when the judge's comparison is none, and the plan-only run reads no baseline | Applied (E10) with the reviewer's shape; json-report-06's `baseline_standing` is `null`, and QL60 says so | QL28, QL60, json-report-06, -07 |
| V-AG-m1 | Minor | Empty values in the plan-only run; QL59's synthetic row | Yes | Applied (E9), as V-SE-m3 | QL11, QL27, QL59 |
| V-AG-m2 | Minor | A target over 64 KiB | Yes | Applied (E8), as V-SE-m2 | QL32, QL33 |
| V-AG-m3 | Minor | A null-key record keeps a bystander's `Accept-Encoding` value | Yes | Applied (E8): `pqlheader`, or `null` when absent, enforced in the schema | QL33, recording-set schema, recording-set-08, invalid QL33-06 |

**Counts.** Staff: 10 findings, 10 applied, 1 of them modified (V-SE-m5) and 1 verified in part (V-SE-M1). Claude standards: 13 applied. Agy standards: 8 applied. None rejected.

**Checks after the fix.** The draft case runner reaches every schema location and rejects every invalid example, docrefs and `gate.sh` pass, and `plan_derivation` still derives stated-plan-01 to -03 unchanged.

**Verdicts.** R9-1: resolved. The verify pass found it closed for the sync's order but reopened by D1's own definition in QL49 (V-SE-B1) and left two-way by the circular 4xx term (V-AG-B2) and by hedged requests (V-AG-M1); E1, E14 and E15 close those, and the trace rows above follow them. R9-2: resolved; no reviewer disputed it.

## Final clause check

**Reviewers.** A Claude staff engineer (F-SE) and an agy standards reviewer (F-AG), the different-model pass, read the draft at 202ecde, as revised after the verify pass. Both found R9-1 and R9-2 resolved and no Blocker. The orchestrator's dispositions F1 to F4 chose each fix.

**Owner rulings.** None. No disposition changes `docs/requirements.md`. F2 returns the answered-4xx rule to R66's words, and F3 adds a §12 row reading R76's "random part of the declared form" for a `printable` form.

**How the findings were handled.** Each claim was checked against the text at 202ecde before acting.

| Id | Severity | Claim | Verified? | Disposition | Where fixed |
|---|---|---|---|---|---|
| F-SE-M1 | Major | §11 says a retry is the next request to arrive after a failure ended, while the terms say the request that arrived next after the failed exchange's own request, and only when it arrived after that exchange ended; a request B arriving before A ended, then A′ after, reads two ways | Yes | Applied (F1): §11 uses the terms' words; §12's retry row and this log's trace text already did | §11 |
| F-SE-M2 | Major | E14 scoped the 4xx rule to an assertion that compares the 4xx's own position, against R66's "at least one request assertion … that held": a `request_equals` at position 1 that held no longer covers a 404 at position 2 for a sibling check | Yes | Applied (F2): an answered 4xx at position k is covered when the step carries at least one request assertion that compares a position at or before k and matched at every position it compares up to k, with no covered exchange before k; it reads only positions at or before k and their matching, so it stays non-circular; QL40's next action now applies when no assertion of the step compares a position at or before k; the sibling trace row returns to not-measured, `remote_state_differs`; QL46's `request_equals` rule is unchanged | Terms, QL37, QL40, §12, this log (traces, R9-1 verdict) |
| F-SE-M3 | Major | Counting a `printable` form at 0 bits removes R76's canary arm for every JWT key on a false rationale, since the canary is drawn from `base64url`; `canary_form_short`'s next action cannot be acted on; a JWT signature printed alone is neither masked nor found | Yes | Applied (F3): partial runs count 6 bits a character only after the value's last `.` (or after the prefix when it holds none); the canary arm counts the canaries' `base64url` draw at the minimum length, with a §12 row reading R76; the rationale, the next action, §11, the schema description and common.py follow | QL11, QL23, QL40, QL49, §11, §12, subject-file schema, common.py |
| F-AG-M1 | Major | E7 made QL48's unbudgeted calls need comparable chains without naming or ordering `runs_not_comparable` in QL48, QL42 step 21 or QL40 | Yes | Applied (F4): QL48 names `runs_not_comparable` before `remote_data_changed`; step 21's QL48 list adds it in that place; QL40's row cites QL48 | QL40, QL42, QL48 |

**Counts.** Staff: 3 applied. Agy standards: 1 applied. None rejected.

**Verdicts.** R9-1: resolved; both reviewers agree. R9-2: resolved.

## Closing check

**Reviewers.** A Claude staff engineer (C-SE) and an agy standards reviewer (C-AG) read the draft at fbf992a. Both confirmed F1, F3's canary-arm count and F4. Both found one path that F2 reopened, and agy found one drift in F3. The orchestrator's dispositions G1 and G2 chose the fixes.

**Owner rulings.** None. No disposition changes `docs/requirements.md`.

| Id | Severity | Claim | Verified? | Disposition | Where fixed |
|---|---|---|---|---|---|
| C-SE-M1 | Major | F2 dropped "k not after a `request_sequence`'s end", so a 4xx after a pinned sequence's end is covered for a sibling check although QL46 step 3 makes the assertion red and R66 asks for an assertion that held; a runbook step pinning `GET widgets`, then `GET widgets/7` answered 404 and exit 1, leaves a sibling that accepts exit 0 not-measured instead of red | Yes; the sync is unaffected, since QL52 already leaves a past-the-end position uncovered | Applied (G1), with agy's Terms wording: an assertion qualifies at k when it is a `request_equals` whose position is at or before k, or a `request_sequence` for which k is not after its end; the term still reads only positions at or before k; mirrored in QL37 and §12's R66 row; QL40's next action stays off, since an ended sequence compares an earlier position; the runbook trace row added | Terms, QL37, QL40, §12, this log (traces) |
| C-AG-B1 | Blocker | `printable` partial runs are stated two ways: QL11's middle sentence and §12 count a value with no `.` after its prefix, while QL11's closing sentence, QL23, §11 and the schema count only after the last `.`, so a dotless value, every `printable` canary bad key among them, has partial runs under one reading and none under the other; a `.` inside the prefix is ambiguous too | Yes | Applied (G2): one definition, "the characters after the last `.` in the part of the value after the prefix, or every character after the prefix when that part holds no `.`", repeated in QL11's two sentences, QL23, §11, §12 and the schema description (there with `'.'` for the backticks); common.py counts only the canary arm and the examples state no partial-run count, so neither changed | QL11, QL23, §11, §12, subject-file schema |
| C-AG-B2 | Blocker | The same end-guard path as C-SE-M1 | Yes | Applied (G1), as C-SE-M1 | Terms, QL37, QL40, §12 |

**Counts.** Staff: 1 applied. Agy standards: 2 applied. None rejected.

**Verdicts.** R9-1: resolved again by G1, which closes the runbook path; the sync's order was not affected. R9-2: resolved.

## Seal check

**Reviewer.** An agy standards reviewer (S-AG) read 4763696, the closing check's two fixes. It confirmed G1 (the end guard is restored with one reading and stays non-circular) and confirmed G2 in QL11's middle sentence, QL23, §12 and the schema. It found one remaining drift.

**Owner rulings.** None.

| Id | Severity | Claim | Verified? | Disposition | Where fixed |
|---|---|---|---|---|---|
| S-AG-B1 | Blocker | QL11's closing sentence ("its runs within" the partial-run part) and §11 ("only in" it) read as containment: a run must lie wholly inside the part, while QL11's middle sentence, QL23, §12 and the schema count bits, so a 16-character run starting in the prefix or before the last `.` with 64 random bits in the part is masked and found under one reading and not under the other | Yes | Applied: both sentences now count bits, 6 for each character in the part and none for the others, as QL23 does | QL11, §11 |

**Counts.** 1 applied. None rejected.

**Verdicts.** R9-1: resolved. R9-2: resolved. With S-AG-B1 applied, every finding of every G1 round is applied or rejected with a reason, and 1.2's text is ready for U22's seal, which waits on the final launcher evidence at PR1's head (KTD19) and the kit digest.

## Rounds after the seal check

### Round 4, 2026-12-03

**Reviewers and tiers.** The same five Claude lenses (privacy, security, measurement, standards, staff engineering) read the draft and the first 328 live and replay cases at 7626ba1, and an agy standards reviewer gave the different-model pass. The agy run finished with state warn(1), because other sessions moved the repository while it ran; its body was complete and its findings are AG4-1 to AG4-17, numbered as it numbered them. Round 4 was asked whether the text and the corpus agree, whether any rule is still read two ways, and whether the corpus measures each rule it claims.

**Owner rulings.** None were taken in round 4. No disposition changes `docs/requirements.md`.

**Author decisions, 2026-12-03.** Each is recorded as a row of §12 of `live-and-replay.md`. The account home reaches the subject through the `account-home` seam and enters no id (D1); the real-home guard runs in replay (D1); only a recorded exchange of a class the live relay forwarded proves a read in replay (D2); replay never makes up an exchange (D3, agy's reading B); an exchange cut by a size or time bound is recorded without its body and classed by its status (D4); a relay that ends leaves a check decided when its invocations all passed the barrier (D8, reading A); the corpus runner scans each case's recording, record and report (D5); `live-forms.json` holds source digests (D7); no case approves interactively (D9); completeness is checked by tag (D11); and the smaller readings of D12 and D13.

**How the findings were handled.** Each claim was checked against the draft and the corpus at 7626ba1, and against 5bc6038, the round 3 cases built since, before acting; the orchestrator's dispositions D1 to D16 governed where they chose a fix. Text fixes are in this commit. Fixes that need cases or code are accepted and assigned: "case round 4" is the next round of case authoring (D12, D16), and "code batch" is D14's builder, fake API, synthetic subject, coverage reporter and corpus runner work. One row per finding id; a duplicate names the disposition its fix shares.

| Id | Severity | Claim | Verified? | Disposition | Where fixed |
|---|---|---|---|---|---|
| P4-M1 | Medium | A cut body is recorded, so a response credential in truncated JSON is unmasked on disk; a gzip cut is undecided | Yes | Applied (D4): a bound exchange keeps no body | QL23, QL32, QL55, QL57, recording-set schema, recording-set-12, -13, invalid QL55-02 to -04 |
| P4-M2 | Medium | QL18's `personal_args` has no case and no U8 scenario | Yes | Applied (D12): U8 scenario; the three derivation-only cases in case round 4 | plan U8; case round 4 |
| P4-L1 | Low | The `.gitignore` negation is broader than QL62 | Yes | Accepted (D14): anchor it to the kit's `recordings/` | code batch |
| P4-L2 | Low | A link whose target lies outside the home leaves the probe held | Yes | Applied (D12): such a link is `scan_bound`; one inside is skipped | QL47, §11, §12, plan U15 |
| P4-L3 | Low | The QL24 entry is wrong; `recording_location` rows are engine behaviour | Yes | Applied (D10): QL24's entry names its gate test; both rows listed by tag with U13 and U18 | CASES.md, plan U18 |
| P4-L4 | Low | No case fails if the recording keeps a credential unmasked | Yes | Applied (D5): the corpus runner's scan | QT6, CASES.md, plan U19; code batch |
| P4-L5 | Low | QT6 sets `LIVE_SUBJECT_ACCOUNT_HOME` in `pql`'s environment, against QL18 and QL21 | Yes | Applied (D1): the clause is deleted; the seam adds the variable | QT6, QL21, QL58 |
| P4-L6 | Low | Ids hash the literal `{ACCOUNT_HOME}`, so a substituted run cannot match | Yes (17 preimages) | Applied (D1): the variable leaves `live.env`, so no id holds it; cases 446, 447, 450, 451, 511 and 512 rebuilt in case round 4 | QT6, QL58; case round 4 |
| X4-M1 | Medium | Replay's read proof counts injected and foreign exchanges | Yes | Applied (D2) | QL47, §12, plan U15 |
| X4-M2 | Medium | As P4-L5 and P4-L6, and twins drop the `account-home` seam | Yes | Applied (D1): twins keep `account-home` and `known-fast` | QT6, §12; code batch |
| X4-M3 | Medium | Cases 487 and 488 name the form `netform_prints_response_part` | Yes | Accepted (D6): the form is `prints_response_part`; the builder refuses an unknown form | QT6; code batch, case round 4 |
| X4-M4 | Medium | Recording-side masking is unmeasured | Yes | Applied (D5), as P4-L4 | QT6 |
| X4-M5 | Medium | No case for an MCP result leak, an MCP stderr leak or a key in an undeclared `Authorization` | Yes | Accepted (D12) | case round 4 |
| X4-L1 | Low | A gzip body cut at the bound | Yes | Applied (D4): no cut body is recorded, and a decoder stopped at the bound has not failed | QL23, QL32 |
| X4-L2 | Low | QT6 does not say where a supplied value comes from; the fake API accepts a Basic pair with one synthetic part | Yes | Applied (D13): the fixture's `credential` object; the fake API change in the code batch | QT6, §12, plan U19; code batch |
| X4-L3 | Low | Case 266's link target does not exist, so it does not discriminate | Yes | Accepted (D12): rebuilt against the new link rule | case round 4 |
| X4-L4 | Low | No TLS case, and QL30 is neither cited nor listed | Yes | Accepted (D10): a `tls-verify-fail` case and the root base-path case (D16) | case round 4 |
| X4-L5 | Low | The fake API's redirect switch accepts any absolute host | Yes | Accepted (D14): only `{HOST}` or `{SELF}`; a loopback-only dialer in the synthetic subject | code batch |
| X4-I | Info | The plan names no `key_short` test | Yes | Applied (D10) | plan U15 |
| ST4-B1 | Blocker | The account home contradicts QL18 and QL21, enters ids and the plan digest, and twins lose the seam | Yes | Applied (D1), as P4-L5, P4-L6 and X4-M2 | QT6, QL21, QL22, QL58, §12 |
| ST4-M1 | Major | QL36's "not yet decided" is undefined | Yes | Applied (D8, reading A), with no fail-closed half | QL36, QL28, QE14, QE16, §12, plan U17 |
| ST4-M2 | Major | A size-bound exchange's class, and an over-bound request body, are unstated | Yes | Applied (D4): classed by status; a request body over the bound gets 413, `injected`. QL32 said nothing on forwarding it, so the rule is added. Case 474's `answered: 5` stands, since its cut exchange had a 200 | QL32, QL33 |
| ST4-M3 | Major | Case 348 approves interactively, but the runner has no terminal | Yes | Applied (D9): no case approves interactively; the schema drops `interactive`; case 348 is deleted in case round 4, since 161 cases approve by digest | QT6, case schema, invalid case-QT6-15, CASES.md, §12 |
| ST4-M4 | Major | Not-expressible entries rest on false premises | Yes | Applied (D10): `unattributed_exchange` scoped to its timing paths; pairs 6>7 and 7>8 removed, since a live subject can rename a file over its own private copy in its staging directory and QL21's per-run check then fails it; cost exclusions relabelled | CASES.md; code batch (`netform_replaces_own_copy`), case round 4 |
| ST4-M5 | Major | Exemptions are by rule, the completeness rule lacks order tags, and `Corpus: complete` is unchecked | Yes | Applied (D11): QT6's completeness rule, `refusal:` and `term:` tags, `Corpus: incomplete` | QT6, case schema, CASES.md, plan U19; code batch |
| ST4-M6 | Major | As X4-M1 | Yes | Applied (D2) | QL47 |
| ST4-m1 | Minor | A time bound in replay should record `closed` `bound` too | Yes | Applied (D4) | QL32, QL55, QL57 |
| ST4-m2 | Minor | QL43's "qualifies" before or after QL15 | Yes | Applied (D13): after | QL43, §12 |
| ST4-m3 | Minor | CASES.md says every live case has a twin; the live-cases README's `unusable_or_incomplete` is stale | Yes | Applied (D13) to CASES.md; the README is case tooling | CASES.md; case round 4 |
| ST4-m4 | Minor | QL22's modes are unstated | Yes | Applied (D1) | QL22, QL59 |
| ST4-m5 | Minor | Seams could make the cost exclusions cheap | Yes | Deferred (D15) to a later version; engine tests cover them | — |
| ST4-m6 | Minor | No exact-threshold cases | Yes | Accepted (D12) | case round 4 |
| ST4-m7 | Minor | The schema allows any exit code for an ended grade and any `machine_facts` | Yes | Applied (D13): 70 and `true` | case schema, invalid case-QT6-18, -19 |
| ST4-n1 | Nit | `relay-stop`'s "nth invocation" | Yes | Applied (D13): CLI processes and tool calls; not a server start alone, an enumeration, a computation or a control run; cases 441, 463 and 486 agree | QL58, §12 |
| ST4-n2 | Nit | Special files and links in the scan are asymmetric | Yes | Confirmed as intended: a special file is an entry the scan cannot read, `scan_bound`; a link now follows D12's target rule | — |
| MS4-B1 | Blocker | Zero red cases for many rules; 54 forms unused; the marker is set by hand | Yes | Accepted (D11, D12): the marker is incomplete, the completeness rule is checked, and the red cases are case round 4 | QT6, CASES.md; case round 4 |
| MS4-M1 | Major | The R9-1 trace paths never run | Yes | Accepted (D12): one case per trace row whose form exists | case round 4 |
| MS4-M2 | Major | Order pairs uncovered | Yes | Partly done in round 3's cases; the remaining pairs need D16's forms | code batch, case round 4 |
| MS4-M3 | Major | Writers never run and no destructive scope | Yes (no writer is `remote_safe` true or `once` at 7626ba1) | Accepted (D12, D16) | case round 4 |
| MS4-M4 | Major | No replay with a different binary | Yes | Accepted (D12) | case round 4 |
| MS4-m1 | Minor | `unattributed_exchange` comes from the outside-prefix path, so tag it and scope the entry | Yes | Applied (D10) to the entry; the tag in case round 4 | CASES.md; case round 4 |
| MS4-m2 | Minor | Stale not-expressible reasons for QH13, QH18, QH23 and QL21 | Yes | Applied (D10): no live form yet; U11's tests named, with a QH13 test added | CASES.md, plan U11 |
| MS4-m3 | Minor | The wrong-collection limit has no case | No | Rejected: cases 496 and 497, built in round 3, show it (unpinned, end marker declared) | — |
| MS4-m4 | Minor | As X4-M1 | Yes | Applied (D2) | QL47 |
| MS4-m5 | Minor | QL36 against step 1's found leak | Yes | Applied (D8): steps 1 and 2 decide first | QL36 |
| MS4-m6 | Minor | QL48's bounding is never red on a 2 MiB result | Yes | Applied (D12) as a stated limit: the cut is on the JSON-RPC message, not the content, so the text gives no count of the content past it | §11, §12, plan U15 |
| MS4-m7 | Minor | The coverage tooling inflates coverage | Yes | Applied (D11): exemptions by tag; the reporter follows in the code batch | QT6; code batch |
| MS4-n1 | Nit | Seams for time bounds, the request count and the clock | Yes | Deferred (D15) | — |
| MS4-n2 | Nit | List skipped links on the scorecard | Yes | Deferred (D15) to a later version | — |
| SE4-B1 | Blocker | As ST4-B1 | Yes | Applied (D1) | QT6, QL58 |
| SE4-M1 | Major | As MS4-M1, plus `sync_fails_after_retry` and `follows_next_link`; coverage should read the Terms | Yes | Applied (D11) for the Terms; cases in case round 4 | QT6, case schema; case round 4 |
| SE4-M2 | Major | The sync treatment and seed branches have no case; `assets/` does not exist | Yes | Accepted (D12); QT6 already says `assets/` is created with the first case that needs it | case round 4 |
| SE4-M3 | Major | Every computation ignores its input | Yes | Accepted (D12) | case round 4 |
| SE4-M4 | Major | Completeness; QL59 rows with neither case nor entry; one tagged spec satisfies a plan item | Yes | Applied (D10, D11): each row has a tag; unreachable rows are listed with their tests | QT6, CASES.md, plan U18; code batch |
| SE4-M5 | Major | QT6 says the built binary's digest must match `live-forms.json`, which holds source digests | Yes | Applied (D7) | QT6, §12 |
| SE4-M6 | Major | As ST4-M4's `unattributed_exchange` | Yes | Applied (D10) | CASES.md |
| SE4-m1 | Minor | Pairs 6>7 and 7>8 with a `replaces_own_copy` form | Yes | Applied (D10), as ST4-M4 | CASES.md; code batch, case round 4 |
| SE4-m2 | Minor | Relabel the cost exclusions or add seams | Yes | Applied (D10): relabelled | CASES.md |
| SE4-m3 | Minor | Steps 17 and 18 stand in up to 26 | Yes | Applied (D13): up to 25; step 26 still applies | QL42, §12 |
| SE4-m4 | Minor | As ST4-m1 | Yes | Applied (D4) | QL55 |
| SE4-N | Nit | What `relay-stop` counts | Yes | Applied (D13), as ST4-n1 | QL58 |
| SE4-Q | Question | QL22 in replay; unreadable in replay; step 26 with no live outcome | Yes | Applied (D1, D13) | QL22, QL42, QL59 |
| AG4-1 | Blocker | Replay of an injected arm with no recorded exchange is read two ways; case 489 contradicts 449, 454 and 455 | Yes | Applied (D3, reading B); case 489 rebuilt in case round 4 | QL49, QL57, §12, plan U13; case round 4 |
| AG4-2 | Blocker | As ST4-B1 | Yes | Applied (D1) | QT6, QL58 |
| AG4-3 | Blocker | As X4-M3 | Yes | Accepted (D6) | code batch, case round 4 |
| AG4-4 | Blocker | QL38 leaves `calls: null` undefined; cases 416 and 417 would hit the ceiling | Yes | Applied (D13): 0; cases 416, 417, 234 and 235 declare a calls object in case round 4. They set `null` only to drop the per-command checks, which QL12 does not allow for a command that reaches the API | QL38, §12; case round 4 |
| AG4-5 | Blocker | `Corpus: complete` is refuted | Yes | Applied (D11) | CASES.md, QT6 |
| AG4-6 | Major | As X4-M1 | Yes | Applied (D2) | QL47 |
| AG4-7 | Major | A bound exchange's class, time-bound recording and playback | Yes | Applied (D4) | QL32, QL33, QL55, QL57 |
| AG4-8 | Major | Whether the sync's checks share the list run; what `relay-stop` counts | Yes | Applied (D13) | QL52, QL58, §12 |
| AG4-9 | Major | QL46's end rule with `paging` `null` | Yes | Applied (D13): only an answered 2xx ends any sequence; case 358 holds under it, since its covered 400 lies at a position not after the end | QL46, §12 |
| AG4-10 | Major | The schema does not hold a runbook check's path to no leading `/`; a malformed literal's outcome is unstated | Yes | Applied (D13): it rejects the file, exit 2; §12 names the validator | QL46, §12, plan U8 |
| AG4-11 | Major | Live `key_short` is expressible through TLS; two entries lack plan tests; QL59 rows are neither cased nor listed | Partly | The TLS route is rejected: the fake API accepts only its synthetic keys, each longer than the floor, whatever the origin. The entry's reason is corrected and moved to "Paths no case reaches"; plan tests added; rows listed (D10) | CASES.md, plan U12, U13, U15 |
| AG4-12 | Major | `named_check` names not-observed checks; three twins differ in more than one input | Yes | Applied (D13) to QT6; twins of 388, 506 and 489 in case round 4 | QT6, §12; case round 4 |
| AG4-13 | Major | QT6 omits where credential values come from | Yes | Applied (D13), as X4-L2 | QT6 |
| AG4-14 | Minor | Ended-grade wording drifts; the exit code is not pinned | Yes | Applied (D8, D13) | QE14, QE16, QL28, QL36, case schema |
| AG4-15 | Minor | `baseline-11.json`'s `key_leak` and `mcp/call` preimages break QL3 and QL43 | Yes | Applied (D13): both obey QL3 and QL43; the coverage they carried moved to an authored preimage | baseline-11 |
| AG4-16 | Minor | `mode` is not coupled to `input.live` and `live_expect`; `unset` may be empty | Yes | Applied (D13) | case schema, invalid case-QT6-16, -17, -20 to -22 |
| AG4-17 | Nit | A stale note in `run-replay-not-recorded.json` | Yes | Accepted (D13) | case round 4 |

**Counts.** Privacy: 8; 7 applied, 1 accepted for code. Security: 11; 6 applied, 5 accepted for code or cases. Claude standards: 16; 13 applied, 1 confirmed with no change, 1 deferred, 1 accepted for cases. Measurement: 14; 6 applied, 4 accepted for cases, 1 partly done by round 3's cases with the rest for code and cases, 2 deferred, 1 rejected. Staff: 13; 11 applied, 2 accepted for cases. Agy standards: 17; 14 applied, 2 accepted for code or cases, and AG4-11 applied in part, its TLS route rejected. No finding needed an owner ruling.

**Verdicts.** R9-1 and R9-2: resolved; no round-4 reviewer reopened either (agy confirmed both). The corpus is marked `Corpus: incomplete` until case round 4 and the code batch close the gaps QT6's completeness rule now names.

### Round 5 (delta), 2026-12-04

**Reviewers and tiers.** Four Claude lenses (security, standards, measurement, staff engineering) read the delta `1903576..9f260c3`: the round 4 text fixes and the cases built since. An agy standards reviewer gave the different-model pass (AG5). A blind derivation of the live and replay cases from the text was compared with the committed cases, and each mismatch was ruled; its text findings are BL5 rows here, and its case findings go to the case author. Ids are the reviewers' own, prefixed: X5 security, ST5 standards, MS5 measurement, SE5 staff, AG5 agy, BL5 the blind derivation's rulings.

**Owner rulings.** None. The orchestrator decided two forks under the owner's standing approval to take recommendations: a `CONNECT` is `unattributed_exchange` (BL5-1), and a canary bad key outside its location is forwarded and judged (BL5-5).

**Author decisions, 2026-12-04.** Each is a row of §12 of `live-and-replay.md`: a check has a cause only when the rule that decides it names one, and a check that depends on a QS5 placeholder and a `live` one has none (T1); QL35's second signal reads only the invocation's own answered responses at QL52's `records` parts, and the seed through `seed_records`, which runs before the first subject process, and is decided at the barrier (T2); a call is defined once, in the Terms, and QL38 counts calls (T5); the window of QL21's per-run check starts when the nonce is consumed, a tool call is not a run, and a computation's changed copy is step 7 (T11); a run-once writer's run is keyed by whatever ran it, and each check keeps its own target id (T10, AG5-B1); QS5's override in live and replay exempts only the offline `secret` (AG5-B2); an invalid seam is `mode_usage` (T8); an `https` origin may be an IPv4 literal (T17); and the rulings of BL5-1 to BL5-6.

**A record corrected.** The R9 trace table above says, for QL35, that a CLI fetching page 2 from a hard-coded host is made not measured by the second signal "if its record keys reach output". Under round 4's text that was false: the signal looked for the key in any response of the grade, the engine's enumerations included, so an enumeration holding page 2 hid the bypass (X5-M1). Under round 5's QL35 the row holds as written. The trace table is a record of what was traced, so it is left as it was and corrected here.

**How the findings were handled.** Each claim was checked against the text and the corpus at 9f260c3 before acting. Dispositions T1 to T18 are text; C1 to C8 are case work for the case author, who changes `cases/`, `scripts/` and `testdata/` alongside this round. One row per finding id; a duplicate names the disposition it shares.

| Id | Lens | Severity | Claim | Verified? | Disposition | Where fixed |
|---|---|---|---|---|---|---|
| X5-M1 | security | Medium | QL35's second signal finds keys anywhere in any response of the grade, the engine's enumerations included, so a partial bypass is hidden, and an integer key matches any number | Yes | Applied (T2): the invocation's own answered responses, at `records.part` and `records.key`, and `seed_records`; a case with an enumeration and a partial bypass is C4 | QL35, §11, §12, plan U17; C4 |
| X5-L1 | security | Low | Declared files and the seed are digested once and not checked again | Yes | Applied as a stated limit (T11), the smaller change: they are checked through the plan's digests before consumption only | QL21, §11 |
| X5-L2 | security | Low | After a copy change, the enumerations still run and spend calls | Yes | Not taken as a rule; a stated limit (T12) | §11 |
| X5-L3 | security | Low | QL35's cause must name an output key by digest only | Yes | Applied (T2) | QL35 |
| X5-L4 | security | Low | The 3xx entry and plan say the 3xx "ends its request chain", against the Terms | Yes | Applied (T13), as ST5-M3 | CASES.md, plan U17 |
| X5-I1 | security | Info | QL47's narrowing is safe; its stated reason is wrong | Yes | Applied (T6): the reason is the unsent key, and "with a status" | QL47, §12 |
| X5-I2 | security | Info | QL28's call count is consistent | Yes | Confirmed; the definition moved to the Terms (T5) | Terms |
| ST5-M1 | standards | Major | QL40's no-cause list misses step 25's cut stream and step 4 under QS5 | Yes | Applied (T1): the rule, then every step | QL40, QE12, §12, plan U17 |
| ST5-M2 | standards | Major | The plan's known-good criterion is false for a file that does not declare the bare binary | Yes | Applied (T15) | plan LAE12, success criteria, U18, Definition of Done |
| ST5-M3 | standards | Major | The 3xx entry contradicts the Terms | Yes | Applied (T13): the Terms' condition with a negative control | CASES.md, plan U17 |
| ST5-m1 | standards | Minor | QL15's sentence is broken; the runbook branch's key is unstated | Yes | Applied (T10) | QL15, §12 |
| ST5-m2 | standards | Minor | Step 26's trigger does not name QS5's override | Yes | Applied (T3) | QL42, §11, §12 |
| ST5-m3 | standards | Minor | QT6's observed calls for a refused or plan-only live case | Yes | Applied (T4): `0` | QT6, §12 |
| ST5-m4 | standards | Minor | "Call" is defined inside QL28 and QL38 counts exchanges | Yes | Applied (T5) | Terms, QL28, QL38, §12 |
| ST5-m5 | standards | Minor | QL47's "with a response" is undefined | Yes | Applied (T6) | QL47, §12 |
| ST5-m6 | standards | Minor | QL35: a cut output, a non-JSON body, and keys the CLI makes | Yes | Applied (T2) | QL35, §11 |
| ST5-m7 | standards | Minor | Step 25's "discovery keeps QD2's bounds" | Yes | Applied (T7) | QL42 |
| ST5-m8 | standards | Minor | Other `tls-verify-fail` values, and an `http` origin | Yes | Applied (T8) | QL58, QL59, §12 |
| ST5-m9 | standards | Minor | QL26's bare ruling lives in the plan table and names no next action | Yes | Applied (T9) | QL12, QL26, QL40 |
| ST5-n1 | standards | Nit | QL21's "after its first run" | Yes | Applied (T11) | QL21 |
| ST5-n2 | standards | Nit | CASES.md's 7>8 wording | Yes | Applied (T14), as SE5-m3 | CASES.md |
| ST5-n3 | standards | Nit | QL28's list | Yes | Applied (T5, T18) | Terms, QL28 |
| ST5-n4 | standards | Nit | QL40's grammar | Yes | Applied (T1, T18) | QL40 |
| ST5-n5 | standards | Nit | Record the retired ids `case-348` and `case-349` | Yes | Applied (T16) | CASES.md |
| ST5-o1 | standards | Out of scope | QL10's `https` grammar excludes `https://127.0.0.1:1`, which the TLS cases use | Yes | Applied (T17) | QL10, §12 |
| MS5-B1 | measurement | Blocker | `case-208` and `case-209` hold three checks QS5's override makes not observed | Yes | The text is right (BL5 ruling on case-208): case fix C7 for the case author; the override's scope is stated, as AG5-B2 | QL9; C7 |
| MS5-Mj1 | measurement | Major | Step 25's cut stream has no cause, against QE12 | Yes | Applied (T1): QE12 and QL40 | QE12, QL40 |
| MS5-Mj2 | measurement | Major | No case reads the error-path source field or the record checks under a cut stream | Yes | Accepted for cases (C2) | C2 |
| MS5-Mj3 | measurement | Major | As ST5-M2, and LAE12 | Yes | Applied (T15) | plan |
| MS5-Mj4 | measurement | Major | As X5-M1, and `"42"` against `42` | Yes | Applied (T2): not equal, a stated limit | QL35, §11 |
| MS5-m1 | measurement | Minor | QL21: the tool-call rule | Yes | Applied (T11) | QL21 |
| MS5-m2 | measurement | Minor | As ST5-M3 | Yes | Applied (T13) | plan U17 |
| MS5-m3 | measurement | Minor | The override before step 26 hides a live-red, replay-held divergence | Yes | Applied (T3) as a stated limit | §11 |
| MS5-m4 | measurement | Minor | Record checks over 1 MiB of output are always `harness_fault` | Yes | Applied (T12) as a stated limit | §11 |
| MS5-n1 | measurement | Nit | As ST5-m3 | Yes | Applied (T4) | QT6 |
| MS5-n2 | measurement | Nit | As X5-I1 | Yes | Applied (T6) | QL47 |
| MS5-n3 | measurement | Nit | QL15's noun; `tls-verify-fail` on an `http` origin | Yes | Applied (T10, T8) | QL15, QL58 |
| MS5-x | measurement | Missing | No case or test for QS5's override in live, or before step 26 | Yes | Accepted: case C1; a U17 test | plan U17; C1 |
| SE5-Mj1 | staff | Major | As ST5-M1, plus steps 9, 16 and 21; which cause for both placeholder kinds | Yes | Applied (T1): the QS5 one decides, no cause; the corpus has no case with a cause at those steps | QL40, §12 |
| SE5-Mj2 | staff | Major | QS5's override in live and replay has no case or test; step 26's trigger | Yes | Applied (T3); case C1 | QL42; C1 |
| SE5-Mj3 | staff | Major | The 3xx entry's premise is false: `{HOST}` comes from the fixture's own `host` field | Yes (`internal/fakeapi/api.go`, the `Host` field and the redirect's replacement) | Applied (T13): the premise is corrected and the entry stays until case C3 is built | CASES.md; C3 |
| SE5-Mj4 | staff | Major | As ST5-M2 | Yes | Applied (T15) | plan |
| SE5-m1 | staff | Minor | QL15's runbook branch key; no run-once runbook case | Yes | Applied (T10); case C5 | QL15; C5 |
| SE5-m2 | staff | Minor | QL35 depends on `seed_records`' timing and success | Yes | Applied (T2) | QL35, §11 |
| SE5-m3 | staff | Minor | CASES.md's 7>8 premise is weak: a computation's copy can be rewritten; round 4 removed the pair | Yes | Applied (T14): the premise is corrected, and the entry stays until case C6 is built, reversing round 4's removal for now | CASES.md; C6 |
| SE5-m4 | staff | Minor | QL21 and QL59 wording | Yes | Applied (T11) | QL21, QL59 |
| SE5-m5 | staff | Minor | The schema should tie observed calls to the mode | Yes | Not taken: the 1.2 schema allows a conditional fragment only where the kit runner's allowlist names it (`common.py`), so the `if`/`then` needs a kit-tooling change with it; QT6's text and the corpus agree today (every replay case `null`, every live case an integer) | — |
| SE5-m6 | staff | Minor | As ST5-m9 | Yes | Applied (T9) | QL40 |
| SE5-m7 | staff | Minor | Step 25's error-path arm is read two ways | Yes | Applied (T7); case C2 | QL42 |
| SE5-n | staff | Nit | QL15, QL40, QL28 | Yes | Applied (T10, T1, T5) | — |
| SE5-q | staff | Question | Step 7 for an MCP tool call after a copy change; a computation's copy, step 7 or step 9 | Yes | Applied (T11): a tool call is not a run; a computation's copy is step 7, as QH8 says | QL21, §12 |
| AG5-B1 | agy | Blocker | QL15's shared run gives every check the running probe's target id, against QE8 and the QL48 and QL52 precedent; the `probe` key is wrong for a runbook or tool call | Yes (`case-670` and `case-671` use `byte_bound`'s id for `exit_codes` and `store_unchanged`) | Applied (T10): each check keeps its own id, the key follows what ran; cases 670 and 671 regenerated in C8 | QL15, §12; C8 |
| AG5-B2 | agy | Blocker | QS5's override on `live` placeholders against `case-208`; the `secret` exemption only in the plan | Yes | Applied: QL9 states the override's scope; the case is MS5-B1's | QL9, QL42, §12; C7 |
| AG5-Mj1 | agy | Major | QL40's no-cause list against QE12 and step 25 | Yes | Applied (T1) | QL40, QE12 |
| AG5-Mj2 | agy | Major | QL21's window before the first run; the plan's U18 refuses at the run | Yes | Applied (T11) | QL21, QL59, §12, plan U17, U18 |
| AG5-Mj3 | agy | Major | QL35: timing, member names, exchange classes | Yes | Applied (T2): at the barrier; values only; `answered` only | QL35 |
| AG5-m1 | agy | Minor | Step 25's arm static or dynamic; standard error's scope | Yes | Applied (T7) | QL42 |
| AG5-m2 | agy | Minor | As ST5-M2; QL26's "live" | Yes | Applied (T15, T9) | plan, QL26 |
| AG5-n1 | agy | Nit | Step 26's wording; CASES.md's QL21 entry is stale | Yes | Applied (T3); the QL21 entry names the copy cases | QL42, CASES.md |
| BL5-1 | blind | Ruling | `case-226`: a `CONNECT` names no segment | Yes | Decided: `unattributed_exchange`; QL33 says so and QL40's next actions match; the case is the case author's | QL33, QL40, §12 |
| BL5-2 | blind | Ruling | `case-352`: QD4 does not stop the probes from running | Yes | Applied: QL43 says QL42 never skips an invocation | QL43, §12 |
| BL5-3 | blind | Ruling | `case-418`: an invalid-arguments call with no call is a shortfall as written | Yes | Applied: QL35's exemption names it | QL35, §12 |
| BL5-4 | blind | Ruling | `case-487`: §11 says a derived credential's leak is never found, but a known shape is | Yes | Applied | §11 |
| BL5-5 | blind | Ruling | `case-563`: a canary bad key in an undeclared `Authorization` | Yes | Decided: reading A, forwarded and judged, never foreign | QL33, QL49, §12 |
| BL5-6 | blind | Ruling | `case-569`: which rule a refusal names | Yes | Applied: each condition of QL59 cites its rule, and QL60 says which one a refusal names | QL59, QL60, §12 |
| BL5-7 | blind | Ruling | README wording for `mcp_asks_input`, `sync_extra_call`, `hang_after_failure` and other forms | Yes | Not taken here: the live subject's README is under `testdata/`, the case author's | — |

**Counts.** Security: 7; 4 applied, 1 applied as a limit, 1 a limit in place of a rule, 1 confirmed. Standards: 18; all applied. Measurement: 13; 10 applied or applied as limits, 1 accepted for cases, 1 settled as a case fix with its scope stated in QL9, 1 accepted for a case and a test. Staff: 13; 7 applied, 5 applied with cases to follow, 1 not taken. Agy: 8; all applied, two with case fixes to follow. Blind derivation: 7 text rulings; 6 applied or decided, 1 left to the case author. No finding needed an owner ruling.

**Verdicts.** R9-1 and R9-2: resolved; no round-5 reviewer reopened either. The text has no open Blocker or Major. Cases C1 to C8 are open with the case author, and `Corpus: complete` holds only while `scripts/live-coverage.py --strict` passes after them.

### Round 6 (delta), 2026-12-04

**Reviewers and tiers.** A Claude measurement lens read the delta `9f260c3..95b9be5`, the round 5 text fixes (MS6). An agy standards reviewer gave the different-model pass (AG6). Ids are the reviewers' own, prefixed: MS6 measurement, AG6 agy.

**Owner rulings.** None. The orchestrator decided the forks under the owner's standing approval to take recommendations: the store-only exemption (MS6-M1), the body the second signal reads (MS6-M2), the second signal's own cause (MS6-M3), the order of a QL59 row's conditions and a released build's `--seam` (AG6-F2), a failed server start's tool calls (AG6-F4), the scope of the invalid-arguments exemption (AG6-F5), the causes QL40's list left out (AG6-F6) and a `seed_records` output of the wrong shape (AG6-F7).

**Author decisions, 2026-12-04.** Each is a row of §12 of `live-and-replay.md`: QL35 exempts exactly the sync family's store-only list, search and count invocations, an empty `store_only_args` included, and a command's own `store_only_args` exempts no other invocation (T1); the second signal reads a response's decoded body unmasked in memory in live, whatever `--record-to` says, and the served body in replay, and a body QL32 cut holds no key (T2); the second signal has its own cause, `record_key_unexplained`, with the reason `network_unverifiable`, and the first signal and the shortfall keep `bypass` (T3); a QL59 row's conditions are tried in the order written, and a released build's `--seam` is `mode_usage` under QL58 (T8); every tool call of a server start that failed QL21's copy check fails at step 7 (T9); the invalid-arguments exemption covers the shortfall alone (T10); QP9's and QO5's engine-kill outcomes have no cause, and a command with no `live.commands` entry takes `placeholder_unfilled` (T11); and a `seed_records` output of the wrong shape is `computation_failed` (T12).

**How the findings were handled.** Each claim was checked against the text and the corpus specifications under `scripts/live-cases/` at 95b9be5 before acting. Dispositions T1 to T14 are text; C1 and C2 are case work for the case author, who changes `cases/`, `scripts/` and `testdata/`. MS6-M3's second part, a response record part that `list` and `search` declare for the second signal, is not in this round's text: the subject-file schema can take an optional member only where the kit runner's allowlist in `common.py` names it, and a required one changes every subject file in `examples/` and the corpus, so it waits on a kit-tooling change (K1). One row per finding id; a duplicate names the disposition it shares.

| Id | Lens | Severity | Claim | Verified? | Disposition | Where fixed |
|---|---|---|---|---|---|---|
| MS6-M1 | measurement | Major | QL35's "invocations with store-only arguments (QL52)" reads three ways; under one, a known-good sync family's search declared with `store_only_args` `[]` is `bypass` | Yes | Applied (T1): exactly the invocations QL52 runs under its `store_only_args`, an empty list included; a command's own `[]` exempts nothing else, and §11 states what a store-reading runbook step meets | QL35, §11, §12, plan LR51 |
| MS6-M2 | measurement | Major | QL35's "kept body" may be the masked recorded body, so a key equal to a masked value is held in replay and not in live | Yes | Applied (T2): unmasked in memory in live, as predicates read exchanges (QL23), with or without `--record-to`; the served body in replay; a body QL32 cut holds no key | QL35, §12, plan U16a, U17 |
| MS6-M3 | measurement | Major | The second signal names `bypass` for keys the subject made up, for records at another envelope, and for a list after a create, so its cause overclaims | Yes | Applied in part (T3): its own cause, `record_key_unexplained`, `network_unverifiable`, whose next action names the three explanations; added to every cause enum of `schema/` and to the case schema's `covers` tags. Not taken here: the per-command response record part, which needs a kit-tooling change (K1). Case work C1 and C2 | QL35, QL40, QL42, §11, §12, `schema/case.schema.json`, `schema/record.schema.json`, plan; C1, C2; K1 |
| MS6-m1 | measurement | Minor | The plan's LR51, U16a step 5 and its test still state the grade-wide reading | Yes | Applied (T4) | plan LR51, U16a, U17 |
| MS6-m2 | measurement | Minor | No green-side test: a store-first list printing the seed's keys, a runbook step printing an earlier step's keys, the sync family's search with `store_only_args` `[]` | Yes | Applied (T5), with a red-side control for a command's own `[]` | plan U16a, U17 |
| MS6-n1 | measurement | Nit | §11 does not say the signal is absent with `live.sync` `"none"` or a placeholder, or for output that is not JSON | Yes | Applied (T6) | §11 |
| MS6-n2 | measurement | Nit | QL21 checks no process the subject starts itself, such as a server that runs the CLI's copy for each tool call | Yes | Applied (T7): QL21 says so and §11 states it | QL21, §11 |
| AG6-F1 | agy | Major | As MS6-M1, with a runbook step `list --local` after a sync | Yes | Applied (T1) | QL35, §11, §12 |
| AG6-F2 | agy | Major | QL59's rows with several conditions have no order, and a released build's `--seam` has no row | Yes | Applied (T8): the order written; `in a released build, --seam (QL58)` added to the `mode_usage` row; corpus refusals each hold one condition, so none changes | QL58, QL59, §12, plan U18 |
| AG6-F3 | agy | Major | As MS6-M2 | Yes | Applied (T2) | QL35, §12 |
| AG6-F4 | agy | Major | QL21: the tool calls of a server start that failed the copy check | Yes | Applied (T9) | QL21, §12, plan U17 |
| AG6-F5 | agy | Minor | The invalid-arguments exemption also turns off the first signal, wider than §12's ruling | Yes | Applied (T10): moved into the shortfall bullet; the first signal applies | QL35, §12, plan U17 |
| AG6-F6 | agy | Minor | QL40's no-cause list leaves out QP9 and QO5's engine kill outside the budget; QL12 does not name the cause for a command with no `live.commands` entry | Yes (the corpus: `run-order-placeholder-over-qd4` already expects `placeholder_unfilled` for `ghost`; no live corpus case reaches QP9 or QO5's engine kill) | Applied (T11) | QL12, QL40, §12, plan U17 |
| AG6-F7 | agy | Minor | A `seed_records` output that is JSON of another shape passes QA6 | Yes | Applied (T12) | QL52, §12, plan U17 |
| AG6-F8 | agy | Minor | §11 says a live-red check is `placeholder_unfilled` "in both modes" | Yes | Applied (T13): red live stays red; replay only | §11 |
| AG6-F9 | agy | Nit | QL10's IPv4 wording; QL38's `calls.max` for `calls` `null`; §12's 2026-12-03 QL47 row says "with a response"; QL35's "the checks that read that invocation's exchanges" | Yes | Applied (T14): RFC 3986's `IPv4address`; "declared maximum"; "with a status"; every check that judges the invocation, as `run-bypass-unrecorded-key` expects | QL10, QL38, QL35, §12 |

**Case work.** C1: the corpus specifications whose cause comes from the second signal take `record_key_unexplained`: `run-bypass-unrecorded-key` (its five `list` checks and its `cause:bypass` tag), `run-order-bypass-over-budget` (its `list` checks and tag), the note of `run-order-unmatched-over-bypass`, whose step 15 now names `record_key_unexplained`, and round 8's QL35 cases where the second signal decides. The shortfall and off-origin cases keep `bypass`. C2: until C1 lands, no case carries `cause:record_key_unexplained`, so `scripts/live-coverage.py --strict` fails under `Corpus: complete`.

**Counts.** Measurement: 7; 6 applied, 1 applied in part with the rest waiting on K1. Agy: 9; all applied. No finding needed an owner ruling.

**Verdicts.** The text has no open Blocker or Major except MS6-M3's second part, which waits on K1. Cases C1 and C2 are open with the case author.

**Closed after round 6 (2026-12-04).** K1 and MS6-M3's second part: QL52's `list` and `search` declare `response` (13fc63b), and the schema, examples and every live subject file carry it (d52e22e). C1 and C2: the second-signal specs take `record_key_unexplained` and coverage passes (1b84592).

### Blind derivation, second full run, 2026-12-04

A different model derived every live and replay case (case-182 to case-696, 513 cases) from the text at 1b84592 and the response member of d52e22e. It agreed with 500. A ruling against the text found no collector error among the other 13:

| Cases | Ruling | Disposition |
|---|---|---|
| case-292, case-314, case-344, case-666, case-668 | Reader error: the live subject's README did not say which requests a form makes | README wording for mcp_asks_input, the one-argument tools, mcp_tool_errors and hedges_request_ordered |
| case-334, case-335, case-487, case-488 | Reader error: QL47's scan bound for an MCP result; byte bound of a masked replay output | None |
| case-489, case-575 | Reader error: a batch-wide key form assumed instead of each packet's | Derivation brief: read each packet's key form |
| case-376, case-377 | Two readings of whether a request after the end marker is a page of the sync | QL52 Crediting and a §12 row: it is not; the pinned continuation judges it; committed outcomes stand |
