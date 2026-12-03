# Collection 1.2 draft: G1 review log

**Subject.** The draft of conformance collection specification 1.2, `docs/specs/conformance-collection-1.2/`, written for unit U3 of `docs/plans/2026-12-02-1200-feat-live-and-replay-grading-plan.md`.

**Status.** Rounds 1 and 2 have run and their findings are disposed of below; the traces were corrected against the draft as revised after round 2. Round 2 found R9-1 still open on four paths, which the revision closes (see [Round 2](#round-2-2026-12-03)); R9-2 stands resolved. AG2-M4's two readings were decided by the author on 2026-12-03. A round 3 confirms the R9-1 verdict of `docs/agent-reviews/2026-12-02-phase5-live-replay-requirements-peer-reviews.md` before 1.2 is sealed.

## Traces

Each trace follows `docs/solutions/best-practices/verdict-rule-fixes-must-be-checked-against-frozen-rules.md`. For each rule that can end in not-measured, it runs one false-red input (a correct subject whose remote side fails) and one false-green input (a faulty subject whose remote side succeeds), and checks the result against R21 (requiredness comes from declarations), R22 (only the subject's own failure is red) and QA3 (crediting is fixed before collection).

### R9-1: the sync run's order

The finding: the pinned assertion was decided before R66, so a sequence cut short by a remote failure came out red, and R66's answered-4xx rule could not be reached under marker-only paging.

The revised text (after round 2): QL52's run order, steps 1 to 5, after QL42's steps 1 to 16, which include a sync that could not start. A position is a whole request chain, its retries and followed redirects included, compared by its first request; a retry follows a non-answered exchange of its chain, so a match after an answered end starts a new chain (Terms). Step 1 compares the sync's requests only up to and including the first position whose chain holds a covered exchange (Terms); step 2 makes the check not-measured for a covered exchange at a position at or before the pinned sequence's end (an unpinned sync: any covered exchange but an answered 4xx); step 3 is red, in this order, for an early stop or a run past the end, a crash or overrun, then a wrong exit. A position after the end has no counterpart and is never covered, so a run past the end is red whatever its exchanges' class. QL46 uses the same order for every request assertion, with `request_equals` reading a covered exchange at any position, and QL42 steps 17 and 18 place them.

| Input | Path through the text | Result | R21, R22, QA3 |
|---|---|---|---|
| False red: a correct sync, page 2 answered 503, no retry | Step 1: positions 1 and 2 matched. Step 2: QL37 applies (remote-failed, no answered retry) | not observed, `precondition_unmet`, `remote_failed` | Stays required; not red; crediting unchanged |
| False red: a correct sync, page 2 answered 503, and the client then starts over at page 1 | The restart's page 1 starts a new chain, position 3, because position 1's chain ended answered (Terms). Step 1 compares positions 1 and 2 only, since position 2's chain holds the covered 503; position 3 is not compared. Step 2: a covered exchange at or before the end | not observed, `remote_failed` | as above |
| False red: a correct sync, page 2 answered 404 because the account changed | Step 1 matched. Step 2: QL37's answered-4xx rule, since every compared request matched | not observed, `remote_state_differs` | as above |
| False red: a correct sync, page 2 answered 401 with the supplied key, no retry | Step 2: a covered remote-refused exchange | not observed, `remote_refused` | as above |
| Judged by the 2026-12-03 reading: a sync whose page 2 is answered 401, then retried and answered | The answered retry clears the 401, so it is not covered (Terms, R66 as the owner read it); steps 3 to 5 judge the run | held when the sequence completes | Not-measured only for an uncleared failure |
| False red: a correct pinned sync with an in-base-path 308 on page 2, which it follows | The redirect is part of position 2's chain, so position 2 is compared by its first request and position 3 follows the redirected page's link (QL46) | held | as above |
| False red: a correct sync, the relay's exchange count bound reached | QL42 step 12, before QL52 | not observed, `harness_fault`, `recording_bound` | as above |
| False red: a correct sync that cannot start | QL42 step 16, before QL52 | not observed, `could_not_start` (R22's second sentence) | as above |
| False green: a sync that requests page 1 only, all exchanges answered, pinned with cursor paging | Step 1 matched; step 2 does not apply; step 3: stopped before its end with every exchange answered | `not_held`, `predicate` | Red is the subject's own failure |
| False green: page 2 answered 503, retried and answered, then the sync stops before page 3 | Step 2 does not apply (answered retry); step 3: stopped early with each remote-failed exchange followed by an answered retry | `not_held`, `predicate` | as above |
| False green: a sync that requests the wrong collection, answered 200 | Step 1: the first request does not match | `not_held`, `predicate` | as above |
| False green: a sync that requests the wrong collection and gets a 503 | Step 1 compares position 1, whose chain is the first holding a covered exchange, and finds the mismatch before step 2 | `not_held`, `predicate`, unless QL42's ceiling or a not-measured budget outcome (steps 13 and 16) applied first | The wrong request is red unless the run could not be measured at all |
| False green: a pinned sync whose page 3 carries the marker, then requests page 4 and gets a 404 | Position 4 is past the end: step 1 never compares it and it is never covered, so step 2 does not apply; step 3: continued past its end | `not_held`, `predicate` | Red is the subject's own failure |
| False red by design: an unpinned sync whose page 2 is answered 404, so it exits non-success | No request assertion, so the answered 4xx is not covered (QL52 step 2, R66); step 3 | `not_held`, `wrong_exit`; the next action suggests pinning the requests | R66 makes the assertion the price of the 4xx rule |
| False red: a step with `request_equals` at position 1 whose page 2 is answered 503 with no retry, and which exits 1 | Step 1 compares position 1 only (position `n` is its end); step 2: `request_equals` reads a covered exchange at any position | not observed, `remote_failed` | as above |
| Correct by design: an error-path step with `exit_codes` `[1]` whose request is answered 404 | The check does not expect its step to succeed, so the 404 is not covered (Terms) | held | The expected failure is judged |
| False green: an invocation whose exchange frame never reached `pql`, its request carrying the key in an undeclared query parameter | QL42 step 1 finds no leak in what `pql` saw; step 8 applies to the key-leak check for a relay fault in any invocation of the grade (QL36) | not observed, `harness_fault`, `relay_fault` | The key-leak probe is never held over a gap |
| False green: page-1-only sync, not pinned, end-of-data marker declared | Step 4: shortfall only if below the declared minimum; otherwise held. The completeness check's marker predicate (QL42 step 22) reads the last recorded page, which carries no marker | run held; `completeness` red | The run check is not where this subject fails |
| False green: page-1-only sync, not pinned, no marker, an enumeration declared | The enumeration holds the records of page 2, which the store lacks | run held; `enumeration` red | as above |
| False green: page-1-only sync, not pinned, no marker, no enumeration | The expected set is built from the recorded responses, which hold page 1 only, so `list` and `completeness` hold, non-crediting | held, non-crediting: caught by nothing, a stated limit in §11 | Crediting fixed from declarations; no false credit |

**Author's verdict on R9-1:** resolved after round 2. The order judges the wrong request before R66, stops comparing at the first covered exchange so a diverted sequence is not red, and is red for a run past the end whatever its exchanges' class. Round 2's four residual paths (a covered exchange past the end decided three ways, an in-base-path redirect ending a pinned sequence, the `request_equals` window, and step 3's tie-break) are closed by one covered-exchange term, whole-chain positions, the past-the-end sentence in QL46 and QL52, and step 3's stated order. A round 3 confirms.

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
| QL37, answered 4xx | Account data changed so the API answers 404: not-measured only with a matched request assertion; without one, judged, and the next action says to add one | A CLI that sends the wrong path and gets a 404 while its check expects success: its request assertion fails at QL46 step 1, red; without an assertion the check is judged on its own predicate |
| QL38 | A slow API: the deadline is extended by the upstream intervals, up to the ceiling; the ceiling is `remote_slow`, or `calls_exceeded` when the invocation made more requests than its declared maximum | A CLI that sleeps for its whole budget with a fast API: no remote interval extends it, so it is `over_budget`, red, when the known-fast control kept its bound |
| QL39 | Two determinism runs whose API data changed between them: `remote_data_changed`; runs whose requests differ, so a request is left unpaired: `runs_not_comparable` | A CLI whose output varies with the same API answers: the exchanges are equal, the outputs differ, red |
| QL39, size | Everything declared volatile: `empty_target`, never held (LKD25) | The same: a subject cannot pass a comparison by declaring everything volatile |
| QL35 | A correct CLI that pages through a redirect inside the base path: rewritten, not bypass | A CLI that fetches page 2 from a hard-coded host outside the relay: if its record keys reach output, the second signal makes it not-measured, never held; otherwise a stated limit |
| QL45 | A computation's page 3 gets a 503: QL37 makes the reading check not-measured | A paged read that stops early with every exchange answered: the request assertion is red (QL46 step 3), and a `completeness-signaling` check on the step that declares an end-of-data marker is red by its marker predicate (QL42 step 22) |
| QL47 | The supplied key is 6 bytes: `input_missing`, not held | A CLI that writes its key to a log file in the home: red, decided first |
| QL48, forced budget | The unbudgeted result fits the budget: not-measured, `budget_fits`; the check stays required | A tool that ignores the budget and returns the whole list with no signal: both unbudgeted calls are larger and equal, so the check is judged: red |
| QL49, canary bad key | The API answers the bad key with 200 (it ignores auth for this route) and the CLI exits 0: QL49's `stimulus_status` at QL42 step 21 decides before the exit code at step 24, so not-measured | A CLI that exits 0 after a 401: red; no fallback excuses a rejected key |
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
| ST2-M4, SE2-M6, M2-m5, AG2-B4 | Major, Major, Minor, Blocker | The stated plan cannot be built alike: the forced budget double-counted, store-only runs, `recovers`' call, placeholders, server-start price, schema gaps | Yes | Applied: a per-family table; the forced budget and store-only and closed-port runs left out of `invocations`; `recovers`' call defined; a placeholder the plan needs refuses at QL59; server starts priced at 0 with no tool; computation digests only for relative executables; `plan_version` named; schema: `bad_key_calls` 0 or 1, scope order, `calls_per_start` null exactly for commands; both examples re-derived and the draft runner checks each against its subject file | QL26, QL59, stated-plan schema, examples, `common.py` |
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

