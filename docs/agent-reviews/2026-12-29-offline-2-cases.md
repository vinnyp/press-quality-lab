# Offline 2.0 case validation

The additions exercise remote exclusions, missing statements, stopped runbooks,
baseline provenance and comparison, dormant markers, refusal declarations, root
configuration paths, and both QS15 call-level reasons. Each case directory has
its own derivation, written before execution, with a line for every check that
is not plainly held. The judge text is `docs/specs/judge/rulebook.md`;
`docs/specs/judge/rules.md` does not exist.

The historical match inventory remains unchanged: it accounts for sealed inputs,
whereas these cases were authored directly for the current rules. The harness
discovers their directories independently. The case-count test now compares its
population with a separate enumeration of the current directory.

## Validation

All 309 offline cases pass through both the released executable and the call-noted path, including all 28 additions. The final full run took 299.548 seconds. The head is
`abe5437dd06a3fb85486289b4e321fd5f37547f3`; changes remain uncommitted. The machine
reports macOS 27.3.1, build 26C91. This work ran no gate, live API or model.

- `go test -tags real_cases ./cmd/pql -run '^TestRealCases' -count=1 -timeout=25m`
  evaluates each case through the released executable and the call-noted path.
- `go vet ./...` and the installed pinned `staticcheck ./...`.
- `go test ./internal/formtest`, `go test ./internal/importguard`, and the
  affected command package tests; the final results are recorded below.
- `go test -tags form_remote_boundary ./testdata/offline-subject -timeout=5m`.
- All new case, subject, input, judge-output and baseline documents validate
  against the current JSON Schemas. Digest placeholders are filled only for
  baseline schema validation, as QT6 permits.
- The coverage reporter's 19 Python tests pass. Its new control removes each
  report witness separately and compares the complete missing-field list.

The existing not-executable form gained eight recorded refusal calls. The new
remote-boundary form changes only list help to advertise hidden `purge`; its
actions use the local widget implementation. Its seed and both computations
are synthetic. `scripts/record-offline.py` recorded each addition twice and
checked agreement before publication. The green twin's complete runbook was also
recorded twice. Its first standalone last-call recording did not preserve the
runbook's home history; the full-plan recording corrected only that call's
`home_changes`, without changing any case expectation. The source audit includes the new Go file.

## Mutation evidence

I authored the harness fixes and the cases/control test that verify them.
Each mutant below was applied alone to a scratch copy. The healthy binary
passed the same case before the mutant was built. A build failure did not count.

| Logical mutation | New case that fails | Compared members that fail |
|---|---|---|
| Read a true remote declaration as local, permitting its real synthetic calls | case-1036 | judge output |
| Return Held, crediting for C0 instead of Not run | case-1036 | judge output |
| Default a missing command statement to local | case-1039 | judge output |
| Accept an offline run without approval | case-1042 | exit code and report refusal |
| Accept a baseline with foreign digests | case-1046 | exit code and report refusal |

A sixth mutation made the coverage reporter return no missing witnesses.
`CoverageTests.test_offline_report_fields_need_nonempty_witnesses` failed for
each removed field. These are logical changes, not message-only mutations.

## Harness corrections

- QT6 digest placeholders are resolved from rule files on disk, independently
  of the engine's embedded digests.
- An anchor receives its old baseline through the stored offline lane; the
  anchor command has no `--baseline` flag. The supplied baseline is retained
  and checked unchanged, and excluded from the newly written baseline count.
- QE12 check-id lists are valid JSON arrays stored beside records. The store
  reader now distinguishes those artifacts from record and baseline objects;
  a missing expected object still fails.
- QE24 action expectations now cover QS15 steps 2 and 6 as well as a missing
  `changes_remote` declaration.
- The importguard pin is updated only for the changed pinned test file.

Initial draft errors were corrected from the text: QE9 supplies each evidence
tier, QE23 places foreign-baseline refusal before host facts, and QE25 counts
unobserved probes that are not left out. The invalid bare-call draft violated
QS6 and was replaced with a declared leaf whose own help lists the hidden name.

## Input left out pending a reading of QE25

The excluded draft case-1041 uses the known-good subject with `count`'s
`changes_remote` absent. Its read runbook has two local list steps, then count,
then a local list step. QO8 unambiguously starts the first two steps and none
from count onward, with `remote_effect_unstated`. All those observations agreed
in both real execution paths. The disputed member is `listed.rows`.

QE25 says its rows lists cover commands of which a required QP23 check
"reads a run". Two readings remain:

1. The phrase describes the check's planned dependency. Count remains listed
   although its calls could not start: `read` is 4. This is the engine's result.
2. The phrase describes a run actually read. Count is absent because no call
   was made: `read` is 3, with only bare, account and list unproven.

The draft and its original expectation are preserved outside the repository;
it is not published as a case. The step-6 witness in case-1065 independently
covers `order:QO8>QA7` while the generated calls still exercise every listed
reader, so it does not depend on this disputed count.

## Requests that need host faults or a different shape

- QD1 and QD2 always run discovery. Thus case-1043 leaves every action out but
  still makes help requests. Case-1042, the approval refusal, makes no call.
- QT8 assigns `order:QA7>QH8`, `order:QH8>QA6` and
  `order:QH34>QS5` to engine tests, not cases.
- QP21 rows 2, 5 and 6, and orders `QP21.3>QP21.5`,
  `QP21.4>QP21.5`, `QP21.3>QP21.6`, `QP21.4>QP21.6`, require
  a comparison/inspection/engine-kill fault. CASES.md names the existing raw
  fault tests, including `TestCurrentQP21Pipeline`,
  `TestRefusalLocalPrecedence`, and `TestRefusalAdditionalOrderAndNeighbours`.
- QR19 to QR21 describe build and repository state. Their existing ruleset
  tests supply the evidence; a grade case cannot set those inputs.
- N7 stores no entry for a left-out check. When that check later runs it is
  New; E1 applies to an entry that exists and is now absent or left out.
  Cases 1050 to 1052 distinguish these, including E6 before a kind mismatch.

No confirmed production-engine fault was changed in this task.

## Files changed

Every case listed below contains `case.json`, `subject.json` and
`DERIVATION.md`; judge-checked cases also contain `input.json` and
`preimages.json`. Cases 1046 to 1052 additionally contain `baseline.json`.

| Case directory | Files |
|---|---|
| `docs/specs/conformance/cases/case-1036/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1037/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1038/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1039/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1040/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1042/` | `DERIVATION.md`, `case.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1043/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1044/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1045/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1046/` | `DERIVATION.md`, `baseline.json`, `case.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1047/` | `DERIVATION.md`, `baseline.json`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1048/` | `DERIVATION.md`, `baseline.json`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1049/` | `DERIVATION.md`, `baseline.json`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1050/` | `DERIVATION.md`, `baseline.json`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1051/` | `DERIVATION.md`, `baseline.json`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1052/` | `DERIVATION.md`, `baseline.json`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1053/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1054/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1055/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1056/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1058/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1059/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1060/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1061/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1062/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1063/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1064/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |
| `docs/specs/conformance/cases/case-1065/` | `DERIVATION.md`, `case.json`, `input.json`, `preimages.json`, `subject.json` |

Other changed files:

- `cmd/pql/real_cases_envelope_test.go`
- `cmd/pql/real_cases_test.go`
- `docs/agent-reviews/2026-12-29-offline-2-cases.md`
- `docs/specs/conformance/CASES.md`
- `docs/specs/conformance/recordings/not-executable.json`
- `docs/specs/conformance/recordings/remote-boundary.json`
- `docs/specs/conformance/subjects/remote-boundary/computations/count-after-add.sh`
- `docs/specs/conformance/subjects/remote-boundary/computations/count.sh`
- `docs/specs/conformance/subjects/remote-boundary/seed/.config/widgets/token`
- `docs/specs/conformance/subjects/remote-boundary/seed/data.json`
- `internal/formtest/cases_test.go`
- `internal/importguard/pr16_safety_test.go`
- `scripts/live-coverage.py`
- `scripts/test_live_coverage.py`
- `testdata/offline-subject/audited.json`
- `testdata/offline-subject/form_remote_boundary.go`

## Final check results

| Check | Result |
|---|---|
| Full `TestRealCases` command, with released and noted calls | PASS, all 309 cases evaluated twice; 299.548 seconds |
| `go vet ./...` | PASS |
| `go vet -tags real_cases ./cmd/pql` | PASS |
| Installed pinned `staticcheck ./...` | PASS |
| `go test ./internal/importguard -timeout=10m` | PASS |
| `go test ./internal/formtest -timeout=10m` | PASS, 389.456 seconds |
| Focused command checks: `go test ./cmd/pql -run '^(TestCurrent|TestOffline|TestReleased|TestCreate)' -count=1 -timeout=15m` | PASS, 446.140 seconds |
| New form build/test with `-tags form_remote_boundary` | PASS |
| Coverage reporter tests | PASS, 19 tests |
| New case schemas | PASS, 28 cases, zero errors |
| `scripts/check-recordings.py --offline-recordings docs/specs/conformance/recordings` | PASS, 104 recordings |
| Five requested logical engine mutations | All caught by the new cases |
| Missing-report-witness mutation | Caught by the new coverage control |
| `git diff --check` | PASS |

The broad untagged command-package run exceeded its 20-minute deadline in
`TestLiveSourceRealRelay/sync_counter`. It is not reported as a pass. Its earlier
form-audit failures came from starting it before the new audit entry was written;
the final form tests, focused command tests and full real-case run above pass
with the final files. No long gate was run.

The strict coverage report passes with every category empty. It requires
nonempty witnesses for all three new offline report fields. CASES.md separately
names existing engine tests for command-front warnings, record and persistence
faults, environment/session isolation, build provenance and the host-only
comparison/inspection causes; these are not represented as healthy-host cases.

Log SHA-256 values (logs remain outside the repository):

- `real-final-3.log`: `d9ed0ab59678d0875f58c1b3dc6f55d5301065194fc2d0f7fa799fa1372b1153`
- `cmd-focused.log`: `7249c520f60e4e458b86d1037d00d38761e1ad47e68175fb1071a46bcb78273e`
- `formtest-final.log`: `1fcf9eedc4cbdd0343a12fdc30ad9fe780b9c14b7f4d15a82d20e6cff7656255`
- `importguard-final.log`: `b90d4bfa8dd72808a2ec344e84863e3ba5471d66cd2c07a90a8fc2df99da99ac`
- `vet-last.log`: `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`
- `vet-real.log`: `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`
- `staticcheck-last.log`: `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`
- `schemas-last.log`: `1c4173e4c2b39fee11b336ead88c9a35debe887d8b874d8580344aad9f7b29fa`
- `recordings-check.log`: `7a363458a2e2fd1b6c98eb1fb30c4b5256cb9972b012ec77264df9506f62217c`
- `coverage-final.log`: `06dbd30fccb98b1ff014e4a5cb45b978506d852c0ec6110754920906a62fe74f`
- `mutations.log`: `fef4825d042488ce84d119d95b01ff3960d7a5bf4dd12af46c68e77db3b772c8`
- `coverage-mutation.log`: `8d729fca1cd7193174c3b5be6f6a5b2ad1c5ea4816f5e70c691e12c6fa0ab0dd`
- `package-tests.log`: `63157b859a2b91e53a742dcd4dd1543bae1aa317a7be289312935041147906d8`

- `coverage-strict.log`: `3c01b85f5e8c41ef131b3d7010d1153348eb93a03b41469ac21c1843b3a38544`
