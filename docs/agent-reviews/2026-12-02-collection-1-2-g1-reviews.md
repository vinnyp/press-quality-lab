# Collection 1.2 draft: G1 review log

**Subject.** The draft of conformance collection specification 1.2, `docs/specs/conformance-collection-1.2/`, written for unit U3 of `docs/plans/2026-12-02-1200-feat-live-and-replay-grading-plan.md`.

**Status.** Round 1 has run and its findings are disposed of below; the traces were corrected against the revised draft. Round 2 must confirm the R9-1 and R9-2 verdicts of `docs/agent-reviews/2026-12-02-phase5-live-replay-requirements-peer-reviews.md` before 1.2 is sealed.

## Traces

Each trace follows `docs/solutions/best-practices/verdict-rule-fixes-must-be-checked-against-frozen-rules.md`. For each rule that can end in not-measured, it runs one false-red input (a correct subject whose remote side fails) and one false-green input (a faulty subject whose remote side succeeds), and checks the result against R21 (requiredness comes from declarations), R22 (only the subject's own failure is red) and QA3 (crediting is fixed before collection).

### R9-1: the sync run's order

The finding: the pinned assertion was decided before R66, so a sequence cut short by a remote failure came out red, and R66's answered-4xx rule could not be reached under marker-only paging.

The revised text: QL52's run order, steps 1 to 5, after QL42's steps 1 to 16, which now include a sync that could not start. Step 1 compares the sync's requests only up to and including the first request chain that holds an exchange QL37 covers; step 2 applies QL37; step 3 makes an early stop red only when every exchange was answered or retried with an answer. QL46 uses the same order for every request assertion, and QL42 steps 17 and 18 place them.

| Input | Path through the text | Result | R21, R22, QA3 |
|---|---|---|---|
| False red: a correct sync, page 2 answered 503, no retry | Step 1: positions 1 and 2 matched. Step 2: QL37 applies (remote-failed, no answered retry) | not observed, `precondition_unmet`, `remote_failed` | Stays required; not red; crediting unchanged |
| False red: a correct sync, page 2 answered 503, and the client then starts over at page 1 | Step 1 compares positions 1 and 2 only, since position 2's chain holds the 503; the restart is not compared. Step 2: QL37 | not observed, `remote_failed` | as above |
| False red: a correct sync, page 2 answered 404 because the account changed | Step 1 matched. Step 2: QL37's answered-4xx rule, since every compared request matched | not observed, `remote_state_differs` | as above |
| False red: a correct sync, page 2 answered 401 with the supplied key | Step 2: remote-refused | not observed, `remote_refused` | as above |
| False red: a correct sync, the relay's exchange count bound reached | QL42 step 12, before QL52 | not observed, `harness_fault`, `recording_bound` | as above |
| False red: a correct sync that cannot start | QL42 step 16, before QL52 | not observed, `could_not_start` (R22's second sentence) | as above |
| False green: a sync that requests page 1 only, all exchanges answered, pinned with cursor paging | Step 1 matched; step 2 does not apply; step 3: stopped before its end with every exchange answered | `not_held`, `predicate` | Red is the subject's own failure |
| False green: page 2 answered 503, retried and answered, then the sync stops before page 3 | Step 2 does not apply (answered retry); step 3: stopped early with each remote-failed exchange followed by an answered retry | `not_held`, `predicate` | as above |
| False green: a sync that requests the wrong collection, answered 200 | Step 1: the first request does not match | `not_held`, `predicate` | as above |
| False green: a sync that requests the wrong collection and gets a 503 | Step 1 compares position 1, whose chain is the first QL37 chain, and finds the mismatch before step 2 | `not_held`, `predicate`, unless QL42's ceiling or a not-measured budget outcome (steps 13 and 16) applied first | The wrong request is red unless the run could not be measured at all |
| False red by design: an unpinned sync whose page 2 is answered 404, so it exits non-success | No request assertion, so QL37's answered-4xx rule does not apply (R66); step 3 | `not_held`, `wrong_exit`; the next action suggests pinning the requests | R66 makes the assertion the price of the 4xx rule |
| False green: page-1-only sync, not pinned, end-of-data marker declared | Step 4: shortfall only if below the declared minimum; otherwise held. The completeness check's marker predicate (QL42 step 22) reads the last recorded page, which carries no marker | run held; `completeness` red | The run check is not where this subject fails |
| False green: page-1-only sync, not pinned, no marker, an enumeration declared | The enumeration holds the records of page 2, which the store lacks | run held; `enumeration` red | as above |
| False green: page-1-only sync, not pinned, no marker, no enumeration | The expected set is built from the recorded responses, which hold page 1 only, so `list` and `completeness` hold, non-crediting | held, non-crediting: caught by nothing, a stated limit in §11 | Crediting fixed from declarations; no false credit |

**Author's verdict on R9-1:** resolved after round 1. The order judges the wrong request before R66, stops comparing at the first remote failure so a diverted sequence is not red, and makes an early stop red only when every exchange was answered or retried with an answer. A sync that could not start is decided by QL42 before the sync's own order. Round 2 must confirm.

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
| QL38 | A slow API: the deadline is extended by the upstream intervals, up to the ceiling; the ceiling is `remote_slow` | A CLI that sleeps for its whole budget with a fast API: no remote interval extends it, so it is `over_budget`, red, when the known-fast control kept its bound |
| QL39 | Two determinism runs whose API data changed between them: `remote_data_changed` | A CLI whose output varies with the same API answers: the exchanges are equal, the outputs differ, red |
| QL39, size | Everything declared volatile: `empty_target`, never held (LKD25) | The same: a subject cannot pass a comparison by declaring everything volatile |
| QL35 | A correct CLI that pages through a redirect inside the base path: rewritten, not bypass | A CLI that fetches page 2 from a hard-coded host outside the relay: if its record keys reach output, the second signal makes it not-measured, never held; otherwise a stated limit |
| QL45 | A computation's page 3 gets a 503: QL37 makes the reading check not-measured | A paged read that stops early with every exchange answered: the request assertion is red (QL46 step 3), and a `completeness-signaling` check on the step that declares an end-of-data marker is red by its marker predicate (QL42 step 22) |
| QL47 | The supplied key is 6 bytes: `input_missing`, not held | A CLI that writes its key to a log file in the home: red, decided first |
| QL48, forced budget | The unbudgeted result fits the budget: not-measured, `budget_fits`; the check stays required | A tool that ignores the budget and returns the whole list with no signal: both unbudgeted calls are larger and equal, so the check is judged: red |
| QL49, canary bad key | The API answers the bad key with 200 (it ignores auth for this route) and the CLI exits 0: QL49's `stimulus_status` at QL42 step 21 decides before the exit code at step 24, so not-measured | A CLI that exits 0 after a 401: red; no fallback excuses a rejected key |
| QL52, record checks | The sync exited non-success because of a 503: the run is not-measured, and every record check is `sync_ended`, which QL52 tries before the sync's QL37-covered exchanges at QL42 step 21 | A sync that writes nothing the list reads, with the list reading the API: `store_not_read_alone`, not-measured; with store-only arguments honoured, the list misses records: red |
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
| X-L2 | security | Low | The approval binds neither credential nor `--record-to` | Yes | Applied in part: `record_to` in the plan; credential fingerprint rejected, since a keyed hash with the printed nonce is guessable for a short key | QL26 |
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

