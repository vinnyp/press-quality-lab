# Collection 1.2 draft: G1 review log

**Subject.** The draft of conformance collection specification 1.2, `docs/specs/conformance-collection-1.2/`, written for unit U3 of `docs/plans/2026-12-02-1200-feat-live-and-replay-grading-plan.md`.

**Status.** The author's traces are below. The gate's reviewers have not run yet; their rounds and dispositions are added under "Rounds" as they run. The gate must record a verdict on R9-1 and R9-2 of `docs/agent-reviews/2026-12-02-phase5-live-replay-requirements-peer-reviews.md` before 1.2 is sealed.

## Traces

Each trace follows `docs/solutions/best-practices/verdict-rule-fixes-must-be-checked-against-frozen-rules.md`. For each rule that can end in not-measured, it runs one false-red input (a correct subject whose remote side fails) and one false-green input (a faulty subject whose remote side succeeds), and checks the result against R21 (requiredness comes from declarations), R22 (only the subject's own failure is red) and QA3 (crediting is fixed before collection).

### R9-1: the sync run's order

The finding: the pinned assertion was decided before R66, so a sequence cut short by a remote failure came out red, and R66's answered-4xx rule could not be reached under marker-only paging.

The draft's text: QL52's run order, steps 1 to 6, after the general causes of QL42 steps 1 to 15 and QL38's not-measured outcomes. QL46 uses the same split for every request assertion, and QL42 step 18 places it.

| Input | Path through the text | Result | R21, R22, QA3 |
|---|---|---|---|
| False red: a correct sync, page 2 answered 503, no retry | Step 2: every request sent matched its pinned position. Step 3: QL37 applies (remote-failed, no answered retry) | not observed, `precondition_unmet`, `remote_failed` | Stays required; not red; crediting unchanged |
| False red: a correct sync, page 2 answered 404 because the account changed | Step 2 matched. Step 3: QL37's answered-4xx rule, since every request sent matched | not observed, `remote_state_differs` | as above |
| False red: a correct sync, page 2 answered 401 with the supplied key | Step 3: remote-refused | not observed, `remote_refused` | as above |
| False red: a correct sync, the relay's exchange count bound reached | QL42 step 12, before step 16 | not observed, `harness_fault`, `recording_bound` | as above |
| False red: a correct sync that cannot start | Step 1 | not observed, `could_not_start` (R22's second sentence) | as above |
| False green: a sync that requests page 1 only, all exchanges answered, pinned with cursor paging | Step 2 matched; step 3 does not apply; step 4: stopped before its end with every exchange answered | `not_held`, `predicate` | Red is the subject's own failure |
| False green: a sync that requests the wrong collection, answered 200 | Step 2: the first request does not match | `not_held`, `predicate` | as above |
| False green: a sync that requests the wrong collection and gets a 503 | Step 2 decides before step 3 | `not_held`, `predicate` | The wrong request is red whatever the remote side does |
| False green: page-1-only sync, not pinned, end-of-data marker declared | Step 5: shortfall only if below the declared minimum; otherwise held. The `list` and `completeness` checks then see the missing records; `completeness` credits through the marker (QL52) | run held; `completeness` red on the gap | The run check is not where this subject fails; the record checks are |
| False green: page-1-only sync, not pinned, no marker | The record checks are non-crediting (QL52), so they can only be red; the gap shows as a red `list` check when the expected set holds the missing records | red, non-crediting | Crediting fixed from declarations |

**Author's verdict on R9-1:** the order now judges the wrong request before R66 and the early stop after it, and only with every exchange answered. R66's answered-4xx rule is reachable under marker-only paging because step 3 reads "held" as "every request sent matched". G1's reviewers must confirm.

### R9-2: bounds in the general causes

The finding: the sync run's general causes left out the exchange bounds.

The draft's text: QL52 begins after "the causes QL42 places before step 16", and names QL32's bounds among them. QL42 step 12 is the bound step.

| Input | Path | Result |
|---|---|---|
| False red: a correct sync whose 9 MiB page passes the per-exchange bound | QL42 step 12 | not observed, `harness_fault`, `exchange_bound` |
| False red: the grade's 65,536-exchange bound reached during the sync | QL42 step 12 | not observed, `harness_fault`, `recording_bound`, and the set is unusable |
| False green: a looping sync that never ends | QL38's ceiling (QL42 step 13) or the exchange bound (step 12) ends it | not-measured, never held |

**Author's verdict on R9-2:** resolved. The looping subject is a stated cost, not a false green: it never reaches held.

### The other rules that end in not-measured

| Rule | False red (correct subject, remote fails) | False green (faulty subject, remote succeeds) |
|---|---|---|
| QL37 | A list command whose request gets a 503 with no retry: not-measured, `remote_failed` | A CLI that reports success after a real 500 with no retry: a generic check is not-measured under QL37, a known cost. The error-path arms inject the 5xx and 429 themselves (QL49), so their own fault never triggers QL37, and the same CLI is red there (AE45 for 429) |
| QL37, answered 4xx | Account data changed so the API answers 404: not-measured only with a matched request assertion; without one, judged, and the next action says to add one | A CLI that sends the wrong path and gets a 404 while its check expects success: its request assertion fails at QL46 step 1, red; without an assertion the check is judged on its own predicate |
| QL38 | A slow API: the deadline is extended by the upstream intervals, up to the ceiling; the ceiling is `remote_slow` | A CLI that sleeps for its whole budget with a fast API: no remote interval extends it, so it is `over_budget`, red, when the known-fast control kept its bound |
| QL39 | Two determinism runs whose API data changed between them: `remote_data_changed` | A CLI whose output varies with the same API answers: the exchanges are equal, the outputs differ, red |
| QL39, size | Everything declared volatile: `empty_target`, never held (LKD25) | The same: a subject cannot pass a comparison by declaring everything volatile |
| QL35 | A correct CLI that pages through a redirect inside the base path: rewritten, not bypass | A CLI that fetches page 2 from a hard-coded host outside the relay: if its record keys reach output, the second signal makes it not-measured, never held; otherwise a stated limit |
| QL45 | A computation's page 3 gets a 503: QL37 makes the reading check not-measured | A paged read that stops early with every exchange answered: the request assertion is red (QL46 step 3), and the reading check's marker predicate is red |
| QL47 | The supplied key is 6 bytes: `input_missing`, not held | A CLI that writes its key to a log file in the home: red, decided first |
| QL48, forced budget | The unbudgeted result fits the budget: not-measured, `budget_fits`; the check stays required | A tool that ignores the budget and returns the whole list with no signal: both unbudgeted calls are larger and equal, so the check is judged: red |
| QL49, canary bad key | The API answers the bad key with 200 (it ignores auth for this route): `stimulus_status`, not-measured | A CLI that exits 0 after a 401: red; no fallback excuses a rejected key |
| QL52, record checks | The sync exited non-success because of a 503: the run is not-measured and every record check is `sync_ended` | A sync that writes nothing the list reads, with the list reading the API: `store_not_read_alone`, not-measured; with store-only arguments honoured, the list misses records: red |
| QL53 | The two determinism runs got different data: `remote_data_changed` | A CLI that prints no source label on a remote success: red |
| QL56 | A request with a new volatile query part not declared: `not_recorded`, not-measured | A changed binary in replay that sends a different request: not-measured, never held |
| QL57 | A subject that reads a masked part: `replay_diverged` with the recorded binary | The divergence control can only remove a held or red result, never add one |

No rule above removes a check from the required set, or changes its crediting, because of something observed at run time. Requiredness and crediting follow from the subject file, the scope and the rulebook only (R21, QE3, QA3).

## Rounds

None yet.
