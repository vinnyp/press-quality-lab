# Live case specifications

`build-live-case.py scaffold cli` (or `mcp`) prints an undecided specification.
Replace every `?` with a judgment. `build <spec>` builds that case and its replay
twin. `build --all` rebuilds the inventory. The builder runs only the sealed
judge; it never runs a collector to obtain an expected result.

A specification contains:

- `profile`: `cli` or `mcp`; optional `patch`: RFC 6902 operations on that profile.
- `form`, `fixture`, `switches`, `seams`: the synthetic subject and upstream inputs. `form` must be
  a key in `subjects/live-forms.json`; `netform_` belongs only in the build tag.
- `request`, `scope`, `mode`, `approval`, `baseline`: the run's inputs.
- Optional `plan_only: true`: live derivation-only case, exit 6, with a plan
  and plan-only report, no record, judge output or replay twin.
- Optional `unset`: credential variable names left unset for a live grade.
- Optional `rejected_subject_file: "<clause>"`: a rejected subject file,
  derivation-only with exit 2 and that clause in `rules` and `expect.rule`.
  It has no record, plan, refusal, baseline or twin; the report has `live`
  and `refusal` null. The invalid subject is written without enumerating checks.
- `switches` accepts names or inline switch objects. `{ACCOUNT_HOME}` in
  the `account-home` seam is preserved for the runner to replace. Never put
  `LIVE_SUBJECT_ACCOUNT_HOME` in `live.env`: the engine supplies it from that seam.
  Replay twins retain only `account-home` and `known-fast`, with live values.
- `rules`, `covers`, `named`, `twin`: citations, schema coverage tokens, the selector
  of a non-held check (red or not observed, or null); other non-held checks are allowed, and a one-input green twin's spec name (or null).
- The builder derives `refusal:<cause>[:<n>]` (including `refusal:plan_only`)
  and the covered-exchange `remote` and `4xx` term tags from expected outcomes.
  Supply `term:retry`, `term:followed_redirect`, `term:position`,
  `term:outstanding` and `term:covered_exchange:3xx` in `covers` when those
  definitions decide the outcome; they require chain or timing facts outside
  the outcome row. Every tag is checked against the case schema.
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
  An MCP case also gives `hints`, a map from each tool the listing named to its entries, each
  `{read_only, destructive}` with `true`, `false`, `missing` or `malformed` (QL48 Hints), taken from
  the synthetic server's form; without it the server listed no hint. A case with `rows` declared
  gives `rows`, a map from a check's selector to the rows each run it reads counted: a number,
  `cut` or `unreadable` (QE25). A case whose outcomes include QL66 or QL68 checks needs nothing
  more: the hint check and the gap check are placed from the subject file.
- `refusal`: null or `{rule, cause}`. The pair selects QL59's row. When the
  pair occurs in several rows, add `occurrence`, its 1-based position among
  those rows in table order; otherwise omit it. Missing, invalid or unnecessary
  occurrences and unknown rows are refused. A refusal is derivation-only:
  its expectation contains only the row's exit code, rule and report. Before
  host facts, host and standing are `not_determined`; after them standing is
  `none` and host has three null fields for the runner to fill. Before the
  plan, no `plan.json` is written and report `live` is null. After the plan,
  the report has QL60's plan summary, including the identity-check cost when
  that call was sent. Replay refusals have no plan. No refusal has a replay twin.
- `baseline`: null or one of these pairings:
  - `{"kind": "offline"}` supplies a synthetic offline measurement, with a
    scripted tier and flagged standing. Its different id scheme gives Missing.
  - `{"kind": "live", "from": "<spec name>"}` uses the named spec's built live
    record. Include that spec in the build; dependencies build before users,
    and missing sources and cycles are refused. Only measured plain checks
    become entries; their tiers, results and live identifiers are preserved.
  - `{"kind": "replay_same"}` supplies replay entries for the set named by
    `recording`, a set under `recordings/`, never `twin`.
  - `{"kind": "replay_other", "set": "<name>"}` names a different set under
    `recordings/` and builds the QL4 `baseline_other_set` refusal, exit 2.

  Each pairing writes schema-validated `baseline.json` and names it in
  `input.baseline`. Judge-checked cases pass its `baseline` object unchanged
  to the judge. Expected baseline entries keep the file's standings, with
  QR5's overall and QR8's withdrawal note; the report shows that overall
  unless comparison is `none`. A live case's replay twin receives the same
  baseline file, so its comparison can differ from the live case's.
- `ends_early`: whether the relay ends during collection (QL36). Such a case
  retains every decided outcome, marks every undecided check `not_observed`
  with `harness_fault` and cause `relay_fault`, and sets `observed.complete`
  to false. Its record is judge-checked, its exit code is 70, and it has no
  replay twin. A refusal before collection uses `refusal` instead.
- `replay`: `"same"` or `{exempt, outcomes}`. Exemption names are `timing`,
  `unusable`, `diverging`, and `masked_part` (QT6). For `unusable`, the builder
  derives a null recording digest and `complete: false` for both modes. Its
  replay runs no invocation: discovery has only its first help target, and
  the summary has no exchanges, refusals or cost report (QL55, QL57, QE8).
- Optional `plan_item`: a coverage reporter tag, or an array of tags.
- `notes`: the author's clause-by-clause reasoning, kept outside the case record.

`ids.json` owns the stable allocation. Rebuilds keep those ids. Runner-filled
nonces, artifact digests and report identifiers use zero-filled placeholders;
QT6 replaces them at run time. A plan's subject digest is real.

The proof profiles select help for the local search/count probes because each
probe has a fresh empty home (QP5). The sync family exercises search and count
against its saved six-record set (QL52). Writers are excluded by their declared
remote safety setting (QL12), keeping read comparisons on the fixed fixture.

The runner supplies declared credentials from the fixture’s `credential` object,
using `key` or `basic.user` and `basic.secret`, except variables named by `unset`.
It never reads their values from its own environment. QT6 requires scanning the
in-run recording set, stored record and report for supplied and received values
in every QL23 encoding.

## Blind derivation

Run `scripts/blind-derive.py packets --out <external-directory>` with Python to
prepare KTD3 inputs for a reader on a different model. Optional `--from 182
--to 200` bounds the packet set. The destination must be outside the repository;
existing packets are never overwritten. Give the reader the specification text
and packets, without the case expectations or author notes.

Packets include resolved fixture switches, check ids and preimages. A missing
form README row is represented by null; the shared README description is also
included. Sealed recording files are base64 encoded by relative filename;
`outcomes.json` is excluded because it contains committed answers. A replay
twin instead names its live run's recording. Baseline measurements remain inputs.

The reader writes one JSON object per line with `case`, `exit_code`, `refusal`
(null or `{rule, cause}`), `observed_calls` (integer or null), and `checks`.
Each check id maps to `{outcome, reason, cause}`, with null reason for held and
null cause when absent. Outcomes are `held`, `not_held`, or `not_observed`.
Run `scripts/blind-derive.py compare <answers.jsonl>` with Python to compare all
new cases. Missing cases are reported as not derived and fail comparison, even
when packets were bounded. Each differing field prints its committed and
derived values, with the check's preimage. Exit 0 means complete agreement.
