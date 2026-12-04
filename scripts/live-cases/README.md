# Live case specifications

`build-live-case.py scaffold cli` (or `mcp`) prints an undecided specification.
Replace every `?` with a judgment. `build <spec>` builds that case and its replay
twin. `build --all` rebuilds the inventory. The builder runs only the sealed
judge; it never runs a collector to obtain an expected result.

A specification contains:

- `profile`: `cli` or `mcp`; optional `patch`: RFC 6902 operations on that profile.
- `form`, `fixture`, `switches`, `seams`: the synthetic subject and upstream inputs.
- `request`, `scope`, `mode`, `approval`, `baseline`: the run's inputs.
- Optional `plan_only: true`: live derivation-only case, exit 6, with a plan
  and plan-only report, no record, judge output or replay twin.
- Optional `unset`: credential variable names left unset for a live grade.
- `switches` accepts names or inline switch objects. `{ACCOUNT_HOME}` in
  patches and seams is preserved for the runner to replace.
- `rules`, `covers`, `named`, `twin`: citations, schema coverage tokens, the selector
  of a non-held check (red or not observed, or null); other non-held checks are allowed, and a one-input green twin's spec name (or null).
- Optional `observations`: overrides the profile's observed help walk and sample.
- `outcomes`: every selector, with no implicit outcome. Use `"held"`,
  `{"held": true, "target_size": n}`, `{"not_held": "predicate"}`, or
  `{"not_observed": "precondition_unmet", "cause": "remote_failed"}`.
  Add `target_size` and `precondition_observed` where QE8 requires them.
- `observed`: `calls` as `{target, calls}` rows; `exchanges` as `{class, count}`
  rows; `refusals` as `{rule, count}` rows; `refusals_not_kept`, `complete`, and
  QL50's settled `behaviours` as a map from selectors to `auth_and_errors`
  for checks with an own 401/403. Use `{}` when no tag overrides apply;
  placement supplies every other tag and the builder counts qualifying checks
  and their judge results.
- `refusal`: null or `{rule, cause}`; `ends_early`: whether the relay ends during collection (QL36). Such a case
  retains every decided outcome, marks every undecided check `not_observed`
  with `harness_fault` and cause `relay_fault`, and sets `observed.complete`
  to false. Its record is judge-checked, its exit code is 70, and it has no
  replay twin. A refusal before collection uses `refusal` instead.
- `replay`: `"same"` or `{exempt, outcomes}`. Exemption names are `timing`,
  `unusable_or_incomplete`, `diverging`, and `masked_part` (QT6).
- Optional `plan_item`: a coverage reporter tag, or an array of tags.
- `notes`: the author's clause-by-clause reasoning, kept outside the case record.

`ids.json` owns the stable allocation. Rebuilds keep those ids. Runner-filled
nonces, artifact digests and report identifiers use zero-filled placeholders;
QT6 replaces them at run time. A plan's subject digest is real.

The proof profiles select help for the local search/count probes because each
probe has a fresh empty home (QP5). The sync family exercises search and count
against its saved six-record set (QL52). Writers are excluded by their declared
remote safety setting (QL12), keeping read comparisons on the fixed fixture.
