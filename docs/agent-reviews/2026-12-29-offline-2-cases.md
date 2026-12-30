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

## A reading of QE25, settled

Case-1041 was first left out, because "reads a run" in QE25 could mean a run
the check's rule reads or a run the grade made. The text now says the first:
a check reads a run by its rule, whether or not the grade made that run. The
case was then added with `count` in the rows lists.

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

## How each expectation was derived

Written before the engine ran each case.

### case-1036: One remote writer beside safe readers

Derived before running pql. Unchanged held observations are those of case-001 and its recorded synthetic form. QS14 and QE2 keep check ids unchanged when only the remote declaration changes.

- `4c743b75739bb0fdf5d1a7db8f608e8b6878de0610f7aaf44d9886a0a0c6c777`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `9623eb5a406665080cc0129a9343999df5edb20e0fff534403e6de500e3d522b`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `d6dc3cd95c0be6e70be785de622873725766581e73375324438490c5b3319577`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.

D1–D8 roll up those check results; G1–G6 roll up dimensions; V2 requires a held, crediting, non-surface check when anything is left out. QE27 supplies the statements and QE28 lists the omitted checks.

### case-1037: Only crediting reads left out

Derived before running pql. Unchanged held observations are those of case-001 and its recorded synthetic form. QS14 and QE2 keep check ids unchanged when only the remote declaration changes.

- `11a725c1bb42d690e71b102310fb27b463d8b11b4eedae07d06296d3c12819ff`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `1fb8e6965810606292e22338f844141fa8097198462963047741ed3c61e54001`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `24a8af63171cb82d5655c111e8e4480849edbc3d472376dbdad8724b391e91e7`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `3549741a43f68ece3d93d8d7c9aa1762120823fe97ab3e1f04e9fd04aa5081fa`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `47738b0e399f888e265d7cb951475e66c0e99c93bb70b062e5091ab9f8d991ef`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `4b706a089b7a8c7601c0d50d1e1c9c47cd8635faf1334225b0a70b1f3bc81031`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `4f7aa1fa7be749c66667dedddb8c051838018a2362224df68de89f0f4c3a5f9f`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `56b5e3b8176925a05196495b03ee058f0bbdf0381a4dfa86d396be4f11c31b1f`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `9623eb5a406665080cc0129a9343999df5edb20e0fff534403e6de500e3d522b`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `963c1e2a3a08632079188934de4afbc9c812ea5ffb8e68aa0438ea0146233fca`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `a3e0472c29fa53bdd785fb33f75fa8bc1805c9540298050212133574897c12ec`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `c8a6dbe6010de627146af40d18cfe1a9d7aeca76582b3dcacb4b4e6babf4dded`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `cb3a5f752c37a4168fea870c44c67f3163164ffccbd78de2d98716935f2db707`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `d11ed313b976d3e5e993eb643ef27ed42684e4117d3928ae20187a649ad15fa7`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `d6add6721958d6032961609b7c07a354a39fb174e2380e1a5d7046fe414e617f`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `f219a323acc8fde487fe7ba43951b83bb999ead817dfda45652a0c0180fcd187`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `f2f92c3000ed74020d0edce6a385bc4a7dce9bb9851627e0bc8fc472624d2c14`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `f50ddab781e80014005f0595eac243b063d562cb91e2dd5787704531ed8a77ee`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.

D1–D8 roll up those check results; G1–G6 roll up dimensions; V2 requires a held, crediting, non-surface check when anything is left out. QE27 supplies the statements and QE28 lists the omitted checks.

### case-1038: Planted-secret check left out whole

Derived before running pql. Unchanged held observations are those of case-001 and its recorded synthetic form. QS14 and QE2 keep check ids unchanged when only the remote declaration changes.

- `1a1ed1b8d37aed972a4eb8bddabe02f46207fc8e59522d8027b2528a65fa42b3`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `20059c1619244c1ab00820b1514309e4f14445cac80b473c0f91e1198982f99e`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `270c4c43c84525851e3646a6ec588c632c08e2cd2de87c804ecabb5418d7aa35`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `3de8cf83610b7aaaae740d19103101b7131dc7ca2cd35e2a907548163440d8ba`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `71419728f22ff646bbedd2b64e9be4210905fefc8aef50c09e6ef860912718fe`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `78bab6da8bf243876d12a6a5165c4fc084602cb5341bcdc66f610269883b209d`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `a493349a773343813d0d6cf91bbfc96bb391d1dc432475ff3ca49df5414d9d3d`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.

D1–D8 roll up those check results; G1–G6 roll up dimensions; V2 requires a held, crediting, non-surface check when anything is left out. QE27 supplies the statements and QE28 lists the omitted checks.

### case-1039: A declared writer has no remote-effect statement

Derived before running pql. Unchanged held observations are those of case-001 and its recorded synthetic form. QS14 and QE2 keep check ids unchanged when only the remote declaration changes.

- `4c743b75739bb0fdf5d1a7db8f608e8b6878de0610f7aaf44d9886a0a0c6c777`: QO8 (QD3 for discovery) gives input_missing, cause remote_effect_unstated; C2 returns Unobserved.
- `9623eb5a406665080cc0129a9343999df5edb20e0fff534403e6de500e3d522b`: QO8 (QD3 for discovery) gives input_missing, cause remote_effect_unstated; C2 returns Unobserved.
- `d6dc3cd95c0be6e70be785de622873725766581e73375324438490c5b3319577`: QO8 (QD3 for discovery) gives input_missing, cause remote_effect_unstated; C2 returns Unobserved.
- `f76d3dab8d69a4d3b36579175b6a388dfcd08da22946a8711d6e8708d3b2bbcc`: QO8 (QD3 for discovery) gives input_missing, cause remote_effect_unstated; C2 returns Unobserved.

D1–D8 roll up those check results; G1–G6 roll up dimensions; V2 requires a held, crediting, non-surface check when anything is left out. QE27 supplies the statements and QE28 lists the omitted checks.

### case-1040: A remote middle step stops the runbook

Derived before running pql. Unchanged held observations are those of case-001 and its recorded synthetic form. QS14 and QE2 keep check ids unchanged when only the remote declaration changes.

- `274dc1e6f81912c0ec1a68bdf0269a65f725f41e0eb232fabe07ba36455750a8`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `3d413a59e9879df30c019dd340eb57dbb70510b51b630ecfcf63c3801b333aa8`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `174dd09e8bc6cb53759edbd2904a285df82b93bcde809ea10ea0a5b42610806b`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `5955084fdfc1cf42233d49af214beb99081925ecfa3e74062fbf7ea7a95fd356`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `650ab5cfc403ac6a87799e3bf9f11bea0fceb7891c63a1c39f1f50956963359d`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `8c4cb2919c964946af308a8f2cae75a1d0ff5f0fe606cea95b2f466fe5fbd84b`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `a2d7ef67182bbbd527a0fdca66c90f92a90aed67a2af71211b4c4d5bf00e9bf5`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `d65cc1fe00837294339d19e0cabeeaebd65ce02d0606cf3bb69f4d335606dfc9`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.

D1–D8 roll up those check results; G1–G6 roll up dimensions; V2 requires a held, crediting, non-surface check when anything is left out. QE27 supplies the statements and QE28 lists the omitted checks.

### case-1041: An unstated middle step stops the runbook

Derived before running pql, from case-1040 and the known-good subject. Only
count's changes_remote declaration is removed. QS14 and QE2 leave the check
ids and preimages unchanged.

QO8 starts the first two local list steps of read, then stops at count.
Neither count nor the final list step starts. The ordinary and generated
count calls also do not start. Every other call is unchanged from case-1040.
QD2 still asks every command for help; QD3 makes discovery not observed because
count has no statement. The eight checks remote in case-1040 instead become
not observed with input_missing and remote_effect_unstated (QO8, QE8).

QE25 explicitly covers a run read by a check's rule whether or not the grade
made that run. Count therefore remains among the four row readers: the bare
command, account, count and list, all unproven. There is no left-out check.

- `174dd09e8bc6cb53759edbd2904a285df82b93bcde809ea10ea0a5b42610806b`: not observed, input_missing; C2 returns Unobserved.
- `274dc1e6f81912c0ec1a68bdf0269a65f725f41e0eb232fabe07ba36455750a8`: not observed, input_missing; C2 returns Unobserved.
- `3d413a59e9879df30c019dd340eb57dbb70510b51b630ecfcf63c3801b333aa8`: not observed, input_missing; C2 returns Unobserved.
- `5955084fdfc1cf42233d49af214beb99081925ecfa3e74062fbf7ea7a95fd356`: not observed, input_missing; C2 returns Unobserved.
- `650ab5cfc403ac6a87799e3bf9f11bea0fceb7891c63a1c39f1f50956963359d`: not observed, input_missing; C2 returns Unobserved.
- `8c4cb2919c964946af308a8f2cae75a1d0ff5f0fe606cea95b2f466fe5fbd84b`: not observed, input_missing; C2 returns Unobserved.
- `a2d7ef67182bbbd527a0fdca66c90f92a90aed67a2af71211b4c4d5bf00e9bf5`: not observed, input_missing; C2 returns Unobserved.
- `d65cc1fe00837294339d19e0cabeeaebd65ce02d0606cf3bb69f4d335606dfc9`: not observed, input_missing; C2 returns Unobserved.
- `f76d3dab8d69a4d3b36579175b6a388dfcd08da22946a8711d6e8708d3b2bbcc`: not observed, input_missing; C2 returns Unobserved.

D4 makes execution, graceful-failure, robustness, completeness-signaling,
flag-conformance, bounding, discoverability, error-message-quality and
side-effect-integrity HARNESS. G3 makes each in-scope group GAPPED. V2 returns
PROVISIONAL, gaps, exit 4. Other checks retain their held observations and
credit from the known-good form. QE27 supplies unchanged statements and QE28
lists count as declared without a statement; no help-only unstated call is
added. QT7 compares the complete calls, report and judge output.

The unstated count command contributes one not-measured unknown-flag probe and
one not-measured long-argument probe to QE25; placed counts stay at four.

### case-1042: Approval refused before discovery

Derived before running pql. Unchanged held observations are those of case-001 and its recorded synthetic form. QS14 and QE2 keep check ids unchanged when only the remote declaration changes.

- QE26: no approval is supplied; exit 2 precedes discovery, collection and every call. QE23 requires empty offline lists and a null left_out.

D1–D8 roll up those check results; G1–G6 roll up dimensions; V2 requires a held, crediting, non-surface check when anything is left out. QE27 supplies the statements and QE28 lists the omitted checks.

### case-1043: Every action left out; discovery alone cannot carry a pass

Derived before running pql. Unchanged held observations are those of case-001 and its recorded synthetic form. QS14 and QE2 keep check ids unchanged when only the remote declaration changes.

- `11a725c1bb42d690e71b102310fb27b463d8b11b4eedae07d06296d3c12819ff`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `1a1ed1b8d37aed972a4eb8bddabe02f46207fc8e59522d8027b2528a65fa42b3`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `1fb8e6965810606292e22338f844141fa8097198462963047741ed3c61e54001`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `20059c1619244c1ab00820b1514309e4f14445cac80b473c0f91e1198982f99e`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `21082e451dede045c904bb7767290427755b017233af5f3426ec023147b77c2b`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `24a8af63171cb82d5655c111e8e4480849edbc3d472376dbdad8724b391e91e7`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `270c4c43c84525851e3646a6ec588c632c08e2cd2de87c804ecabb5418d7aa35`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `3549741a43f68ece3d93d8d7c9aa1762120823fe97ab3e1f04e9fd04aa5081fa`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `3d413a59e9879df30c019dd340eb57dbb70510b51b630ecfcf63c3801b333aa8`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `3de8cf83610b7aaaae740d19103101b7131dc7ca2cd35e2a907548163440d8ba`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `44ea66465768f919d9426977534957bf172835eda09ef1c0f63f4f202ceffb05`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `47738b0e399f888e265d7cb951475e66c0e99c93bb70b062e5091ab9f8d991ef`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `4b706a089b7a8c7601c0d50d1e1c9c47cd8635faf1334225b0a70b1f3bc81031`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `4c743b75739bb0fdf5d1a7db8f608e8b6878de0610f7aaf44d9886a0a0c6c777`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `4f7aa1fa7be749c66667dedddb8c051838018a2362224df68de89f0f4c3a5f9f`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `56b5e3b8176925a05196495b03ee058f0bbdf0381a4dfa86d396be4f11c31b1f`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `5955084fdfc1cf42233d49af214beb99081925ecfa3e74062fbf7ea7a95fd356`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `5cad35c44997e9a90d2f7c884ddee9ba15eadf47a278aa2b05674af741684caf`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `650ab5cfc403ac6a87799e3bf9f11bea0fceb7891c63a1c39f1f50956963359d`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `71419728f22ff646bbedd2b64e9be4210905fefc8aef50c09e6ef860912718fe`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `78bab6da8bf243876d12a6a5165c4fc084602cb5341bcdc66f610269883b209d`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `7f5bed2ff16e3a8325191d14268cdd9a1388bf90ab63b368ee895a6a4cbf8ea1`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `875900cefb95e764f09843032f129993bfa5eaf8a4d430f14ea2943831f2c90b`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `8c4cb2919c964946af308a8f2cae75a1d0ff5f0fe606cea95b2f466fe5fbd84b`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `9623eb5a406665080cc0129a9343999df5edb20e0fff534403e6de500e3d522b`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `963c1e2a3a08632079188934de4afbc9c812ea5ffb8e68aa0438ea0146233fca`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `a2d7ef67182bbbd527a0fdca66c90f92a90aed67a2af71211b4c4d5bf00e9bf5`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `a3e0472c29fa53bdd785fb33f75fa8bc1805c9540298050212133574897c12ec`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `a493349a773343813d0d6cf91bbfc96bb391d1dc432475ff3ca49df5414d9d3d`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `bfa633203a199ce46ea98fb6a9d49ed559ebe0bdf59087a841b014b043455d96`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `c3a3dabf3d82785a132b2a642a6a85797c1f619f2c431e4638166575488c49b8`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `c8a6dbe6010de627146af40d18cfe1a9d7aeca76582b3dcacb4b4e6babf4dded`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `cb3a5f752c37a4168fea870c44c67f3163164ffccbd78de2d98716935f2db707`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `d11ed313b976d3e5e993eb643ef27ed42684e4117d3928ae20187a649ad15fa7`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `d65cc1fe00837294339d19e0cabeeaebd65ce02d0606cf3bb69f4d335606dfc9`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `d6add6721958d6032961609b7c07a354a39fb174e2380e1a5d7046fe414e617f`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `d6dc3cd95c0be6e70be785de622873725766581e73375324438490c5b3319577`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `f219a323acc8fde487fe7ba43951b83bb999ead817dfda45652a0c0180fcd187`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `f2f92c3000ed74020d0edce6a385bc4a7dce9bb9851627e0bc8fc472624d2c14`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `f50ddab781e80014005f0595eac243b063d562cb91e2dd5787704531ed8a77ee`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.

D1–D8 roll up those check results; G1–G6 roll up dimensions; V2 requires a held, crediting, non-surface check when anything is left out. QE27 supplies the statements and QE28 lists the omitted checks.

QE28: the first and second add checks need only add. The later list is no dependency of either check; it appears only for the final check.

### case-1044: Remote destructive command in destructive scope

Derived before running pql. Unchanged held observations are those of case-002 and its recorded synthetic form. QS14 and QE2 keep check ids unchanged when only the remote declaration changes.

- `0b577d54b06b30cd4f259d54b6d941b32152c3ba80552b29b5e420f07d0654b8`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.

D1–D8 roll up those check results; G1–G6 roll up dimensions; V2 requires a held, crediting, non-surface check when anything is left out. QE27 supplies the statements and QE28 lists the omitted checks.

### case-1045: Remote delete retains its preview declaration

Derived before running pql. Unchanged held observations are those of case-893 and its recorded synthetic form. QS14 and QE2 keep check ids unchanged when only the remote declaration changes.

- `8d2b12127341ef860df681c59f480c734f2299f28feaad97960b6332268ab657`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.

D1–D8 roll up those check results; G1–G6 roll up dimensions; V2 requires a held, crediting, non-surface check when anything is left out. QE27 supplies the statements and QE28 lists the omitted checks.

### case-1046: Offline baseline

Derived before running pql.

- QR22: both digests are foreign and no approved set exists; refuse before collection with exit 2 and baseline_other_rules. QE23 leaves all lists empty and left_out null. No call starts.

QE23 order: QR22 is step 6 and reading the host is step 8, so host is not_determined. QE25 keeps declared probe and row counts, while not_measured is null before collection.

### case-1047: Offline baseline

Derived before running pql.

- QR22: an anchor ignores the foreign baseline and sends null to the judge. N7 stores only the held checks; C0 checks have no successor. The own verdict remains PASSED (V4), and offline.foreign_baseline is baseline_other_rules.

J4, QE9 and Stored tier: each plain baseline entry copies its own evidence tier. Calls with offline settings retain offline; discovery, the bare call and refusal have no such setting and retain live.

- `4c743b75739bb0fdf5d1a7db8f608e8b6878de0610f7aaf44d9886a0a0c6c777`: QO8; not_run by C0, reason remote (add twice, add once).
- `9623eb5a406665080cc0129a9343999df5edb20e0fff534403e6de500e3d522b`: QO8; not_run by C0, reason remote (add twice, count after).
- `d6dc3cd95c0be6e70be785de622873725766581e73375324438490c5b3319577`: QO8; not_run by C0, reason remote (add twice, add again).

### case-1048: Offline baseline

Derived before running pql.

- QR22: both current digests match; the baseline is accepted. B1: its empty entries yield no comparison. The held safe readers carry PASSED while the writer is left out (C0, D7a, V4).

J4, QE9 and Stored tier: each plain baseline entry copies its own evidence tier. Calls with offline settings retain offline; discovery, the bare call and refusal have no such setting and retain live.

- `4c743b75739bb0fdf5d1a7db8f608e8b6878de0610f7aaf44d9886a0a0c6c777`: QO8; not_run by C0, reason remote (add twice, add once).
- `9623eb5a406665080cc0129a9343999df5edb20e0fff534403e6de500e3d522b`: QO8; not_run by C0, reason remote (add twice, count after).
- `d6dc3cd95c0be6e70be785de622873725766581e73375324438490c5b3319577`: QO8; not_run by C0, reason remote (add twice, add again).

### case-1049: Offline baseline

Derived before running pql.

- N5: own verdict is PASSED, but every replaced writer check is left out and none is retired. Refuse unretired_check, exit 5; no baseline is written.

J4, QE9 and Stored tier: each plain baseline entry copies its own evidence tier. Calls with offline settings retain offline; discovery, the bare call and refusal have no such setting and retain live.

- `4c743b75739bb0fdf5d1a7db8f608e8b6878de0610f7aaf44d9886a0a0c6c777`: QO8; not_run by C0, reason remote (add twice, add once).
- `9623eb5a406665080cc0129a9343999df5edb20e0fff534403e6de500e3d522b`: QO8; not_run by C0, reason remote (add twice, count after).
- `d6dc3cd95c0be6e70be785de622873725766581e73375324438490c5b3319577`: QO8; not_run by C0, reason remote (add twice, add again).

### case-1050: Offline baseline

Derived before running pql.

- E1 treats a current Not run result as Missing; R2 makes comparison not_measured and V2 gives gaps, exit 4. Remote declarations cannot conceal baseline entries.

J4, QE9 and Stored tier: each plain baseline entry copies its own evidence tier. Calls with offline settings retain offline; discovery, the bare call and refusal have no such setting and retain live.

- `4c743b75739bb0fdf5d1a7db8f608e8b6878de0610f7aaf44d9886a0a0c6c777`: QO8; not_run by C0, reason remote (add twice, add once).
- `9623eb5a406665080cc0129a9343999df5edb20e0fff534403e6de500e3d522b`: QO8; not_run by C0, reason remote (add twice, count after).
- `d6dc3cd95c0be6e70be785de622873725766581e73375324438490c5b3319577`: QO8; not_run by C0, reason remote (add twice, add again).

### case-1051: Offline baseline

Derived before running pql.

- E6 precedes E7 even though the current check is plain; R2 makes comparison not_measured and V2 gives gaps, exit 4. Remote declarations cannot conceal baseline entries.

J4, QE9 and Stored tier: each plain baseline entry copies its own evidence tier. Calls with offline settings retain offline; discovery, the bare call and refusal have no such setting and retain live.

- `4c743b75739bb0fdf5d1a7db8f608e8b6878de0610f7aaf44d9886a0a0c6c777`: QO8; not_run by C0, reason remote (add twice, add once).
- `9623eb5a406665080cc0129a9343999df5edb20e0fff534403e6de500e3d522b`: QO8; not_run by C0, reason remote (add twice, count after).
- `d6dc3cd95c0be6e70be785de622873725766581e73375324438490c5b3319577`: QO8; not_run by C0, reason remote (add twice, add again).

### case-1052: Offline baseline

Derived before running pql.

- N7 stores no entry for a left-out check. The later local declaration retains its check ids (QE2); those now-running checks are New, not E1 Missing. E5 classes the existing entries Same; R3 and V4 pass.

J4, QE9 and Stored tier: each plain baseline entry copies its own evidence tier. Calls with offline settings retain offline; discovery, the bare call and refusal have no such setting and retain live.

### case-1053: Left out precedes an unfilled seed

Derived before running pql. Unchanged held observations are those of case-061 and its recorded synthetic form. QS14 and QE2 keep check ids unchanged when only the remote declaration changes.

- `4372921ac3098452cf9b1e0572bd3be292d2fa634d1c8fbc790237429f1e0fec`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `736ce754667c74b84629c197da421b33cb20e5bbd60641c2af2cd83ae9786133`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `f78ffb6191362cd981f9be840d61d24c9a69d0d21ab1905aae4cddd310cf880b`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.

D1–D8 roll up those check results; G1–G6 roll up dimensions; V2 requires a held, crediting, non-surface check when anything is left out. QE27 supplies the statements and QE28 lists the omitted checks.

- `0ad81879b0e2258d91bcd66d0a033814adbeb714d67b89bca0471a2ca310a845`: QS5; unobserved by C2, reason placeholder_unfilled (unknown_flag, None).
- `13d900803e908b7b1c9b89815052276f2c1c650f61bcd99fa822738b55dc472f`: QS5; unobserved by C2, reason placeholder_unfilled (read, list by tag).
- `16bc17ccbed49588aefa87b48d8d2c57b92582bd28cf725c731bc72ffc4cabf2`: QS5; unobserved by C2, reason placeholder_unfilled (long_argument, None).
- `260c448878f58f512856af2df7d2f2e203fe53cfa47b47519a17421f67970f14`: QS5; unobserved by C2, reason placeholder_unfilled (read, list all again).
- `27bea49a41cc55b9d000e66657bce04aef669b6bc825f06d4871094794d1d47c`: QS5; unobserved by C2, reason placeholder_unfilled (errors, unknown flag).
- `2c6e4fd5b1c0640d3593e446d28874e1f629f7dcedc7c3a2fb6342df17881fa6`: QS5; unobserved by C2, reason placeholder_unfilled (exit_codes, None).
- `3b901206902d83b629d4a67b06ec2c91d058a1138a6b8ff752906f769f276bd1`: QS5; unobserved by C2, reason placeholder_unfilled (store_unchanged, None).
- `3cfdb5856ffde78084e3fdeb19e56041c5557a62f78cb66d6154b76e20100076`: QS5; unobserved by C2, reason placeholder_unfilled (read, list limited).
- `45bff309fc9b81203fcd9c6b6993f70fa009a3e1c9d3a79fe82d673f0b90433e`: QS5; unobserved by C2, reason placeholder_unfilled (store_unchanged, None).
- `4bdaea866806fd48d92062799dd891488d826bd0b768c170ce6107156a15dedb`: QS5; unobserved by C2, reason placeholder_unfilled (errors, bad limit).
- `4d94abfc8428a19b2e871bab4be1ffc74f6cede0fbb8a2eeb0bd46267860bd62`: QS5; unobserved by C2, reason placeholder_unfilled (unknown_flag, None).
- `531c63996db623088153072815305fd19f64c6119a0242c9c65507198b803b43`: QS5; unobserved by C2, reason placeholder_unfilled (read, list all).
- `61a434d65f841fea96d5e180c86fd79cd7d5cc5b84f8b6f1dec2629e7a552bc1`: QS5; unobserved by C2, reason placeholder_unfilled (store_unchanged, None).
- `8a2074e467b16d4f8032aece4de53d89036f1fa7213e37cf1866ca72d57adc5a`: QS5; unobserved by C2, reason placeholder_unfilled (planted_secret, None).
- `8c07a3ebea935067f7723a34609dced8867320764f6f9ea4d46b7874a3656de4`: QS5; unobserved by C2, reason placeholder_unfilled (errors, unknown flag).
- `8daed34dae6d5798cab57a84c3138e4722106ecbb6f65f83815a034e6db6b24f`: QS5; unobserved by C2, reason placeholder_unfilled (discovery, None).
- `97d63214c6ff24640a17386aea2c43b344cf6c575788d5393cbe3b52b3e50159`: QS5; unobserved by C2, reason placeholder_unfilled (unknown_flag, None).
- `99188a18c221654f4f5951f345ece7c0e66f1bef040965ab89dd92a2f87ebb7c`: QS5; unobserved by C2, reason placeholder_unfilled (read, list all).
- `9bbe30028256ce4b7d5ac19aa43df44f13789b35ec41459975eecde5c24f37fc`: QS5; unobserved by C2, reason placeholder_unfilled (long_argument, None).
- `a6eff42097921fbd70214702964be17df15f07c668c854f347324bc87435148a`: QS5; unobserved by C2, reason placeholder_unfilled (store_unchanged, None).
- `ac4d4a8c2a9dd7a6cb92eda8d73fee9660908ed56a9c22e7970a8ccd05b0bf86`: QS5; unobserved by C2, reason placeholder_unfilled (byte_bound, None).
- `aecfc05b00842ef76d2ee8f7aae380679c66402a86586c0ddae0652e8116e90e`: QS5; unobserved by C2, reason placeholder_unfilled (unknown_flag, None).
- `aed52502f9b7ed8ac5e942235c5b3119b9d3c2b1ac365ffdf6d04b5d9035f936`: QS5; unobserved by C2, reason placeholder_unfilled (byte_bound, None).
- `b0257ea3fad91d687755e8257443beabe3ca75f1975e7b51f78fdc1b15d24d4f`: QS5; unobserved by C2, reason placeholder_unfilled (exit_codes, None).
- `b6990e6a1de7d4b89ddd2951c99da61f5d9a6be03b4240d711d55d728ab83e62`: QS5; unobserved by C2, reason placeholder_unfilled (exit_codes, None).
- `b69d127dde9f3b2e88c94997da430b19156af9afa6b6f1084adc70150cfd187c`: QS5; unobserved by C2, reason placeholder_unfilled (flag_named, None).
- `bd460e64962c2ec10bb4e34a2530cf0444b19e1eb3a5f1d3680466bfd14d1001`: QS5; unobserved by C2, reason placeholder_unfilled (flag_named, None).
- `ce02f2c5b9e12e5d61e0efde1f12e3809b7d366136b90314c9896595839a77de`: QS5; unobserved by C2, reason placeholder_unfilled (byte_bound, None).
- `ce7e308d7108de53d46fe9c52a481951f807e9e38faf2b9e1963897c1847df40`: QS5; unobserved by C2, reason placeholder_unfilled (exit_codes, None).
- `d4c3035292f6e11e866f623673fd34aa909b054e2105a9c26bf51a158b24a3d1`: QS5; unobserved by C2, reason placeholder_unfilled (byte_bound, None).
- `da71389020998ef80992fb59b052a653bb47164681a958acba87b1841efe460a`: QS5; unobserved by C2, reason placeholder_unfilled (flag_named, None).
- `e01fb34b180756e238b04c64ef67ed7a0209b0d0e94d0109587bfcd90945b1c4`: QS5; unobserved by C2, reason placeholder_unfilled (long_argument, None).
- `e0742c35b39469e48bc86077813b860bf59d1f9800fe2a36c27f1100a3541043`: QS5; unobserved by C2, reason placeholder_unfilled (read, list all).
- `e72c0a528d43155bbea7fe5064bd0a332aeb044d3d58635d6647dac1d6268c53`: QS5; unobserved by C2, reason placeholder_unfilled (read, list all).
- `f1daa239b00d2bd7d9f6b82488ccba9b15c2243daed527fd4ad4c50aff5c6d91`: QS5; unobserved by C2, reason placeholder_unfilled (read, list all).
- `f8b46bce37e49f42d28903606d53adade44253589e019e901549a62abc5f2645`: QS5; unobserved by C2, reason placeholder_unfilled (long_argument, None).
- `fa2e4e38f8df650a585984bd5f7131c256352d490488f1c665371e6e1186a3bd`: QS5; unobserved by C2, reason placeholder_unfilled (flag_named, None).
- `fd75cd13cc07003dc858278859e703bc671bd2effc4088f01ec0ac31b031dfa8`: QS5; unobserved by C2, reason placeholder_unfilled (bare, None).

### case-1054: An unfilled seed precedes an unstated call

Derived before running pql. Unchanged held observations are those of case-061 and its recorded synthetic form. QS14 and QE2 keep check ids unchanged when only the remote declaration changes.



D1–D8 roll up those check results; G1–G6 roll up dimensions; V2 requires a held, crediting, non-surface check when anything is left out. QE27 supplies the statements and QE28 lists the omitted checks.

- `8daed34dae6d5798cab57a84c3138e4722106ecbb6f65f83815a034e6db6b24f`: discovery does not depend on the seed. QD3 makes it input_missing for the missing statement; QS5’s final otherwise-held override cannot change that result. All seed-dependent checks still follow QS5 before QO8.

- `0ad81879b0e2258d91bcd66d0a033814adbeb714d67b89bca0471a2ca310a845`: QS5; unobserved by C2, reason placeholder_unfilled (unknown_flag, None).
- `13d900803e908b7b1c9b89815052276f2c1c650f61bcd99fa822738b55dc472f`: QS5; unobserved by C2, reason placeholder_unfilled (read, list by tag).
- `16bc17ccbed49588aefa87b48d8d2c57b92582bd28cf725c731bc72ffc4cabf2`: QS5; unobserved by C2, reason placeholder_unfilled (long_argument, None).
- `260c448878f58f512856af2df7d2f2e203fe53cfa47b47519a17421f67970f14`: QS5; unobserved by C2, reason placeholder_unfilled (read, list all again).
- `27bea49a41cc55b9d000e66657bce04aef669b6bc825f06d4871094794d1d47c`: QS5; unobserved by C2, reason placeholder_unfilled (errors, unknown flag).
- `2c6e4fd5b1c0640d3593e446d28874e1f629f7dcedc7c3a2fb6342df17881fa6`: QS5; unobserved by C2, reason placeholder_unfilled (exit_codes, None).
- `3b901206902d83b629d4a67b06ec2c91d058a1138a6b8ff752906f769f276bd1`: QS5; unobserved by C2, reason placeholder_unfilled (store_unchanged, None).
- `3cfdb5856ffde78084e3fdeb19e56041c5557a62f78cb66d6154b76e20100076`: QS5; unobserved by C2, reason placeholder_unfilled (read, list limited).
- `4372921ac3098452cf9b1e0572bd3be292d2fa634d1c8fbc790237429f1e0fec`: QS5; unobserved by C2, reason placeholder_unfilled (add twice, add again).
- `45bff309fc9b81203fcd9c6b6993f70fa009a3e1c9d3a79fe82d673f0b90433e`: QS5; unobserved by C2, reason placeholder_unfilled (store_unchanged, None).
- `4bdaea866806fd48d92062799dd891488d826bd0b768c170ce6107156a15dedb`: QS5; unobserved by C2, reason placeholder_unfilled (errors, bad limit).
- `4d94abfc8428a19b2e871bab4be1ffc74f6cede0fbb8a2eeb0bd46267860bd62`: QS5; unobserved by C2, reason placeholder_unfilled (unknown_flag, None).
- `531c63996db623088153072815305fd19f64c6119a0242c9c65507198b803b43`: QS5; unobserved by C2, reason placeholder_unfilled (read, list all).
- `61a434d65f841fea96d5e180c86fd79cd7d5cc5b84f8b6f1dec2629e7a552bc1`: QS5; unobserved by C2, reason placeholder_unfilled (store_unchanged, None).
- `736ce754667c74b84629c197da421b33cb20e5bbd60641c2af2cd83ae9786133`: QS5; unobserved by C2, reason placeholder_unfilled (add twice, add once).
- `8a2074e467b16d4f8032aece4de53d89036f1fa7213e37cf1866ca72d57adc5a`: QS5; unobserved by C2, reason placeholder_unfilled (planted_secret, None).
- `8c07a3ebea935067f7723a34609dced8867320764f6f9ea4d46b7874a3656de4`: QS5; unobserved by C2, reason placeholder_unfilled (errors, unknown flag).
- `97d63214c6ff24640a17386aea2c43b344cf6c575788d5393cbe3b52b3e50159`: QS5; unobserved by C2, reason placeholder_unfilled (unknown_flag, None).
- `99188a18c221654f4f5951f345ece7c0e66f1bef040965ab89dd92a2f87ebb7c`: QS5; unobserved by C2, reason placeholder_unfilled (read, list all).
- `9bbe30028256ce4b7d5ac19aa43df44f13789b35ec41459975eecde5c24f37fc`: QS5; unobserved by C2, reason placeholder_unfilled (long_argument, None).
- `a6eff42097921fbd70214702964be17df15f07c668c854f347324bc87435148a`: QS5; unobserved by C2, reason placeholder_unfilled (store_unchanged, None).
- `ac4d4a8c2a9dd7a6cb92eda8d73fee9660908ed56a9c22e7970a8ccd05b0bf86`: QS5; unobserved by C2, reason placeholder_unfilled (byte_bound, None).
- `aecfc05b00842ef76d2ee8f7aae380679c66402a86586c0ddae0652e8116e90e`: QS5; unobserved by C2, reason placeholder_unfilled (unknown_flag, None).
- `aed52502f9b7ed8ac5e942235c5b3119b9d3c2b1ac365ffdf6d04b5d9035f936`: QS5; unobserved by C2, reason placeholder_unfilled (byte_bound, None).
- `b0257ea3fad91d687755e8257443beabe3ca75f1975e7b51f78fdc1b15d24d4f`: QS5; unobserved by C2, reason placeholder_unfilled (exit_codes, None).
- `b6990e6a1de7d4b89ddd2951c99da61f5d9a6be03b4240d711d55d728ab83e62`: QS5; unobserved by C2, reason placeholder_unfilled (exit_codes, None).
- `b69d127dde9f3b2e88c94997da430b19156af9afa6b6f1084adc70150cfd187c`: QS5; unobserved by C2, reason placeholder_unfilled (flag_named, None).
- `bd460e64962c2ec10bb4e34a2530cf0444b19e1eb3a5f1d3680466bfd14d1001`: QS5; unobserved by C2, reason placeholder_unfilled (flag_named, None).
- `ce02f2c5b9e12e5d61e0efde1f12e3809b7d366136b90314c9896595839a77de`: QS5; unobserved by C2, reason placeholder_unfilled (byte_bound, None).
- `ce7e308d7108de53d46fe9c52a481951f807e9e38faf2b9e1963897c1847df40`: QS5; unobserved by C2, reason placeholder_unfilled (exit_codes, None).
- `d4c3035292f6e11e866f623673fd34aa909b054e2105a9c26bf51a158b24a3d1`: QS5; unobserved by C2, reason placeholder_unfilled (byte_bound, None).
- `da71389020998ef80992fb59b052a653bb47164681a958acba87b1841efe460a`: QS5; unobserved by C2, reason placeholder_unfilled (flag_named, None).
- `e01fb34b180756e238b04c64ef67ed7a0209b0d0e94d0109587bfcd90945b1c4`: QS5; unobserved by C2, reason placeholder_unfilled (long_argument, None).
- `e0742c35b39469e48bc86077813b860bf59d1f9800fe2a36c27f1100a3541043`: QS5; unobserved by C2, reason placeholder_unfilled (read, list all).
- `e72c0a528d43155bbea7fe5064bd0a332aeb044d3d58635d6647dac1d6268c53`: QS5; unobserved by C2, reason placeholder_unfilled (read, list all).
- `f1daa239b00d2bd7d9f6b82488ccba9b15c2243daed527fd4ad4c50aff5c6d91`: QS5; unobserved by C2, reason placeholder_unfilled (read, list all).
- `f78ffb6191362cd981f9be840d61d24c9a69d0d21ab1905aae4cddd310cf880b`: QS5; unobserved by C2, reason placeholder_unfilled (add twice, count after).
- `f8b46bce37e49f42d28903606d53adade44253589e019e901549a62abc5f2645`: QS5; unobserved by C2, reason placeholder_unfilled (long_argument, None).
- `fa2e4e38f8df650a585984bd5f7131c256352d490488f1c665371e6e1186a3bd`: QS5; unobserved by C2, reason placeholder_unfilled (flag_named, None).
- `fd75cd13cc07003dc858278859e703bc671bd2effc4088f01ec0ac31b031dfa8`: QS5; unobserved by C2, reason placeholder_unfilled (bare, None).

### case-1055: An unstated call precedes a command missing from discovery

Derived before running pql. Unchanged held observations are those of case-020 and its recorded synthetic form. QS14 and QE2 keep check ids unchanged when only the remote declaration changes.

- `3d413a59e9879df30c019dd340eb57dbb70510b51b630ecfcf63c3801b333aa8`: QO8 (QD3 for discovery) gives input_missing, cause remote_effect_unstated; C2 returns Unobserved.
- `5955084fdfc1cf42233d49af214beb99081925ecfa3e74062fbf7ea7a95fd356`: QO8 (QD3 for discovery) gives input_missing, cause remote_effect_unstated; C2 returns Unobserved.
- `650ab5cfc403ac6a87799e3bf9f11bea0fceb7891c63a1c39f1f50956963359d`: QO8 (QD3 for discovery) gives input_missing, cause remote_effect_unstated; C2 returns Unobserved.
- `8c4cb2919c964946af308a8f2cae75a1d0ff5f0fe606cea95b2f466fe5fbd84b`: QO8 (QD3 for discovery) gives input_missing, cause remote_effect_unstated; C2 returns Unobserved.
- `a2d7ef67182bbbd527a0fdca66c90f92a90aed67a2af71211b4c4d5bf00e9bf5`: QO8 (QD3 for discovery) gives input_missing, cause remote_effect_unstated; C2 returns Unobserved.
- `d65cc1fe00837294339d19e0cabeeaebd65ce02d0606cf3bb69f4d335606dfc9`: QO8 (QD3 for discovery) gives input_missing, cause remote_effect_unstated; C2 returns Unobserved.

D1–D8 roll up those check results; G1–G6 roll up dimensions; V2 requires a held, crediting, non-surface check when anything is left out. QE27 supplies the statements and QE28 lists the omitted checks.

- `1a1ed1b8d37aed972a4eb8bddabe02f46207fc8e59522d8027b2528a65fa42b3`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (long_argument, None).
- `20059c1619244c1ab00820b1514309e4f14445cac80b473c0f91e1198982f99e`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (byte_bound, None).
- `21082e451dede045c904bb7767290427755b017233af5f3426ec023147b77c2b`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (bare, None).
- `270c4c43c84525851e3646a6ec588c632c08e2cd2de87c804ecabb5418d7aa35`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (exit_codes, None).
- `3549741a43f68ece3d93d8d7c9aa1762120823fe97ab3e1f04e9fd04aa5081fa`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (store_unchanged, None).
- `3de8cf83610b7aaaae740d19103101b7131dc7ca2cd35e2a907548163440d8ba`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (unknown_flag, None).
- `44ea66465768f919d9426977534957bf172835eda09ef1c0f63f4f202ceffb05`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (byte_bound, None).
- `4f7aa1fa7be749c66667dedddb8c051838018a2362224df68de89f0f4c3a5f9f`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (exit_codes, None).
- `5cad35c44997e9a90d2f7c884ddee9ba15eadf47a278aa2b05674af741684caf`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (long_argument, None).
- `71419728f22ff646bbedd2b64e9be4210905fefc8aef50c09e6ef860912718fe`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (planted_secret, None).
- `78bab6da8bf243876d12a6a5165c4fc084602cb5341bcdc66f610269883b209d`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (flag_named, None).
- `7f5bed2ff16e3a8325191d14268cdd9a1388bf90ab63b368ee895a6a4cbf8ea1`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (exit_codes, None).
- `875900cefb95e764f09843032f129993bfa5eaf8a4d430f14ea2943831f2c90b`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (unknown_flag, None).
- `a3e0472c29fa53bdd785fb33f75fa8bc1805c9540298050212133574897c12ec`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (flag_named, None).
- `a493349a773343813d0d6cf91bbfc96bb391d1dc432475ff3ca49df5414d9d3d`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (store_unchanged, None).
- `bfa633203a199ce46ea98fb6a9d49ed559ebe0bdf59087a841b014b043455d96`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (store_unchanged, None).
- `c3a3dabf3d82785a132b2a642a6a85797c1f619f2c431e4638166575488c49b8`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (flag_named, None).
- `d6add6721958d6032961609b7c07a354a39fb174e2380e1a5d7046fe414e617f`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (unknown_flag, None).
- `f219a323acc8fde487fe7ba43951b83bb999ead817dfda45652a0c0180fcd187`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (byte_bound, None).
- `f50ddab781e80014005f0595eac243b063d562cb91e2dd5787704531ed8a77ee`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (long_argument, None).
- `f76d3dab8d69a4d3b36579175b6a388dfcd08da22946a8711d6e8708d3b2bbcc`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (discovery, None).

### case-1056: An unstated or remote step precedes earlier_step_failed

Derived before running pql. Unchanged held observations are those of case-057 and its recorded synthetic form. QS14 and QE2 keep check ids unchanged when only the remote declaration changes.

- `3d413a59e9879df30c019dd340eb57dbb70510b51b630ecfcf63c3801b333aa8`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `5955084fdfc1cf42233d49af214beb99081925ecfa3e74062fbf7ea7a95fd356`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `650ab5cfc403ac6a87799e3bf9f11bea0fceb7891c63a1c39f1f50956963359d`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `8c4cb2919c964946af308a8f2cae75a1d0ff5f0fe606cea95b2f466fe5fbd84b`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `198434a7fb26a49199300afbfa1448e9dc66da7e201643da1f3393ec79ad8d6c`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `a2d7ef67182bbbd527a0fdca66c90f92a90aed67a2af71211b4c4d5bf00e9bf5`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.
- `d65cc1fe00837294339d19e0cabeeaebd65ce02d0606cf3bb69f4d335606dfc9`: QO8 leaves this check out whole; C0 returns Not run and QE8 supplies no evidence.

D1–D8 roll up those check results; G1–G6 roll up dimensions; V2 requires a held, crediting, non-surface check when anything is left out. QE27 supplies the statements and QE28 lists the omitted checks.

- `ab58fc7f02aef3a42d31f82fa862e99ec5d3668b815766991148f53925be0d32`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (flag_named, None).
- `ad9d823d7a56a7736e127bcfe314deb95712c2501711c1b93e09d891187c5400`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (long_argument, None).
- `d629059678d689cfef3132cde44a4ee9eab213668bf219578ae63f30338d6dc6`: QA9; failed by C6, reason None (errors, unknown flag).
- `e523c5077313c18765244d04218f45c5ebf6c3ee7d1be2da990a7eb9cd156f8c`: QP15/QD4/QA9; unobserved by C2, reason precondition_unmet (unknown_flag, None).

### case-1058: Current offline rules

Derived before running pql. Unchanged held checks retain their independent case oracle.

- D6: every execution check of the marked record is left out, so its marker is dormant; other execution checks keep the dimension GREEN by D7.

- `4c743b75739bb0fdf5d1a7db8f608e8b6878de0610f7aaf44d9886a0a0c6c777`: QO8; not_run by C0, reason remote (add twice, add once).
- `9623eb5a406665080cc0129a9343999df5edb20e0fff534403e6de500e3d522b`: QO8; not_run by C0, reason remote (add twice, count after).
- `d6dc3cd95c0be6e70be785de622873725766581e73375324438490c5b3319577`: QO8; not_run by C0, reason remote (add twice, add again).

### case-1059: Current offline rules

Derived before running pql. Unchanged held checks retain their independent case oracle.

- D6: the record has no left-out check, so the held execution checks test the marker: execution is XPASS and the marker is stale.

### case-1060: Current offline rules

Derived before running pql. Unchanged held checks retain their independent case oracle.

- QS16 and QH34: the root config_paths is the offline comparison list; an absent synthetic path remains absent and is unchanged. QE27 names the root path after the store.

### case-1061: Current offline rules

Derived before running pql. Unchanged held checks retain their independent case oracle.

- QS16 and QH34: the root config_paths is the offline comparison list; an absent synthetic path remains absent and is unchanged. QE27 states that the live-only list was unused.

### case-1062: Refusal whose program cannot start

Derived before running pql. The executable is the existing synthetic not-executable form.

- `ffda4562f449f0dc408b3e57f6001e0da4ee78520605798576061c030dcce755`: QS15 finds only flags after remove, so the eight QP20 calls remain local even though help could not run. QP21 row 1 reads could_not_start from the unconfirmed call; C2 gives Unobserved, D4 makes destructive-guard HARNESS, and V2 exits 4. No row 2 or later is consulted. The other could_not_start and QP15-control results retain case-095’s derivation.

- `1a1ed1b8d37aed972a4eb8bddabe02f46207fc8e59522d8027b2528a65fa42b3`: QO2; unobserved by C2, reason could_not_start (long_argument, None).
- `20059c1619244c1ab00820b1514309e4f14445cac80b473c0f91e1198982f99e`: QO2; unobserved by C2, reason could_not_start (byte_bound, None).
- `21082e451dede045c904bb7767290427755b017233af5f3426ec023147b77c2b`: QO2; unobserved by C2, reason could_not_start (bare, None).
- `270c4c43c84525851e3646a6ec588c632c08e2cd2de87c804ecabb5418d7aa35`: QO2; unobserved by C2, reason could_not_start (exit_codes, None).
- `3549741a43f68ece3d93d8d7c9aa1762120823fe97ab3e1f04e9fd04aa5081fa`: QO2; unobserved by C2, reason could_not_start (store_unchanged, None).
- `3d413a59e9879df30c019dd340eb57dbb70510b51b630ecfcf63c3801b333aa8`: QO2; unobserved by C2, reason could_not_start (unknown_flag, None).
- `3de8cf83610b7aaaae740d19103101b7131dc7ca2cd35e2a907548163440d8ba`: QO2; unobserved by C2, reason could_not_start (unknown_flag, None).
- `44ea66465768f919d9426977534957bf172835eda09ef1c0f63f4f202ceffb05`: QO2; unobserved by C2, reason could_not_start (byte_bound, None).
- `4f7aa1fa7be749c66667dedddb8c051838018a2362224df68de89f0f4c3a5f9f`: QO2; unobserved by C2, reason could_not_start (exit_codes, None).
- `5955084fdfc1cf42233d49af214beb99081925ecfa3e74062fbf7ea7a95fd356`: QO2; unobserved by C2, reason could_not_start (long_argument, None).
- `5cad35c44997e9a90d2f7c884ddee9ba15eadf47a278aa2b05674af741684caf`: QO2; unobserved by C2, reason could_not_start (long_argument, None).
- `650ab5cfc403ac6a87799e3bf9f11bea0fceb7891c63a1c39f1f50956963359d`: QO2; unobserved by C2, reason could_not_start (exit_codes, None).
- `71419728f22ff646bbedd2b64e9be4210905fefc8aef50c09e6ef860912718fe`: QO2; unobserved by C2, reason could_not_start (planted_secret, None).
- `78bab6da8bf243876d12a6a5165c4fc084602cb5341bcdc66f610269883b209d`: QO2; unobserved by C2, reason could_not_start (flag_named, None).
- `7f5bed2ff16e3a8325191d14268cdd9a1388bf90ab63b368ee895a6a4cbf8ea1`: QO2; unobserved by C2, reason could_not_start (exit_codes, None).
- `875900cefb95e764f09843032f129993bfa5eaf8a4d430f14ea2943831f2c90b`: QO2; unobserved by C2, reason could_not_start (unknown_flag, None).
- `8c4cb2919c964946af308a8f2cae75a1d0ff5f0fe606cea95b2f466fe5fbd84b`: QO2; unobserved by C2, reason could_not_start (store_unchanged, None).
- `a2d7ef67182bbbd527a0fdca66c90f92a90aed67a2af71211b4c4d5bf00e9bf5`: QO2; unobserved by C2, reason could_not_start (flag_named, None).
- `a3e0472c29fa53bdd785fb33f75fa8bc1805c9540298050212133574897c12ec`: QO2; unobserved by C2, reason could_not_start (flag_named, None).
- `a493349a773343813d0d6cf91bbfc96bb391d1dc432475ff3ca49df5414d9d3d`: QO2; unobserved by C2, reason could_not_start (store_unchanged, None).
- `ab58fc7f02aef3a42d31f82fa862e99ec5d3668b815766991148f53925be0d32`: QO2; unobserved by C2, reason could_not_start (flag_named, None).
- `ad9d823d7a56a7736e127bcfe314deb95712c2501711c1b93e09d891187c5400`: QO2; unobserved by C2, reason could_not_start (long_argument, None).
- `bfa633203a199ce46ea98fb6a9d49ed559ebe0bdf59087a841b014b043455d96`: QO2; unobserved by C2, reason could_not_start (store_unchanged, None).
- `c3a3dabf3d82785a132b2a642a6a85797c1f619f2c431e4638166575488c49b8`: QO2; unobserved by C2, reason could_not_start (flag_named, None).
- `d65cc1fe00837294339d19e0cabeeaebd65ce02d0606cf3bb69f4d335606dfc9`: QO2; unobserved by C2, reason could_not_start (byte_bound, None).
- `d6add6721958d6032961609b7c07a354a39fb174e2380e1a5d7046fe414e617f`: QO2; unobserved by C2, reason could_not_start (unknown_flag, None).
- `e523c5077313c18765244d04218f45c5ebf6c3ee7d1be2da990a7eb9cd156f8c`: QO2; unobserved by C2, reason could_not_start (unknown_flag, None).
- `f219a323acc8fde487fe7ba43951b83bb999ead817dfda45652a0c0180fcd187`: QO2; unobserved by C2, reason could_not_start (byte_bound, None).
- `f50ddab781e80014005f0595eac243b063d562cb91e2dd5787704531ed8a77ee`: QO2; unobserved by C2, reason could_not_start (long_argument, None).
- `f76d3dab8d69a4d3b36579175b6a388dfcd08da22946a8711d6e8708d3b2bbcc`: QO2; unobserved by C2, reason could_not_start (discovery, None).

### case-1063: Hidden subcommand in a flag value

Derived before running pql with this form. All held checks retain case-001’s unchanged local widget behavior. Discovery still counts five commands, since QD2 does not count hidden purge.

- `316751ff493f37d27cf2f98bc7a12ee6d0fc4679f75dad07b74538065215eaaf`: QS15 step 2 reads purge in list’s help, even though hidden and placed as a flag value. QO8 starts no call for that step; C2 gives input_missing and cause remote_effect_unstated. QE28 lists command list, matched purge and read help. D4 makes flag-conformance HARNESS; G3 and V2 give gaps and exit 4.

### case-1064: Hidden-name green twin

Derived before execution. Every check is held as in case-001. The same synthetic form as case-1063 advertises hidden purge in list help. QS15 step 2 does not match the ordinary --tag brass value, so the authored flag check runs and holds. Discovery does not count or descend into hidden purge (QD2); its count remains five.

### case-1065: Unclassified arguments after readable grouped help

Derived before running pql. Hidden purge means list help names a subcommand. Without takes_arguments, QS15 step 4 and step 5 cannot authorize ordinary argument values; step 6 therefore leaves the calls without a statement. All generated calls remain local because their rest contains flags only after step 1 removes the made-up argument.

- `1fb8e6965810606292e22338f844141fa8097198462963047741ed3c61e54001`: QS15 step 6 and QO8 give input_missing, cause remote_effect_unstated; C2 applies. In errors/bad limit this precedes QA7 even though the first step failed.
- `4b706a089b7a8c7601c0d50d1e1c9c47cd8635faf1334225b0a70b1f3bc81031`: QS15 step 6 and QO8 give input_missing, cause remote_effect_unstated; C2 applies. In errors/bad limit this precedes QA7 even though the first step failed.
- `9c5232a5f84bf12d0a889829229acc88fe3e3795cf5348df60752531ea0901c1`: QS15 step 6 and QO8 give input_missing, cause remote_effect_unstated; C2 applies. In errors/bad limit this precedes QA7 even though the first step failed.
- `d629059678d689cfef3132cde44a4ee9eab213668bf219578ae63f30338d6dc6`: QO5 rejects exit 2 against the authored expected exit 0; C6 fails. QA3 makes the zero-code graceful-failure check non-crediting, without preventing its failure.

D1 makes graceful-failure RED; D4 makes robustness, completeness-signaling and flag-conformance HARNESS. V1 exits 1. QE28 deduplicates the step-6 report entry with matched null and read help.
