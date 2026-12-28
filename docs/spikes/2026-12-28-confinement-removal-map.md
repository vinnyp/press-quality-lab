# What depends on the confinement and certification

Research for `docs/plans/2026-12-28-1441-refactor-simplify-grading-and-specs-plan.md`, read from commit 32e83d2c on 2026-12-28. Nothing was built or run for it. Check a line number before relying on it. Where the plan and this note differ, the plan is right.

## Specs, CI and certification facts (read-only; nothing built or run)
Tree 32e83d2c. origin/main is 5af669d4 (#100, touches only cmd/pql/launcher_evidence_test.go).

### 0. Things that break a required check, or a settled decision
1. **Folder move before certification removal breaks `cases`.** scripts/check-promotion.py:16 reads KIT from scripts/kitpath.txt; :318-343 finds versions only by regex `docs/specs/conformance-collection-(\d+)\.(\d+)/KIT.sha256` (none after move: exit 2). scripts/test_check_promotion.py:222-256,616 and scripts/migrate-promotion-fixtures.py build trees at `docs/specs/conformance-collection-X.Y/`; fixtures inside the kit (trees/base/docs/specs/conformance-collection-1.5/...) keep the old path. Step `promotion-tests` (check.sh:245) runs them. Sealed text also names the path: suite/manifest.json:14-19 (tested_paths), release-gate.md:10,80,113. Editing manifest.json changes ActiveManifestSHA256 (internal/standing/standing.go:23; digests_test.go:17). Fix: do certification removal before the move, or delete promotion-tests in the move PR.
2. **"Owner must review a change to the approved list" cannot work as required code-owner review.** Ruleset 27808791 "main": bypass_actors [] , current_user_can_bypass never, required_approving_review_count 0, require_code_owner_review false; no CODEOWNERS; only collaborator is one admin user. GitHub does not let a PR author approve their own PR, so an owner-as-sole-code-owner rule blocks every owner-authored (and agent-under-owner-credentials) PR touching the file. Needs a bypass actor, a different PR author (bot/App), or a non-review mechanism.
3. **Removal PR fails `promotion`** (deleting named/ gives QR13:other_path, check-promotion.py, run from base under pull_request_target). Expected: WR35 removes it from required first. After that it shows red on that PR.
4. **Removal cannot be delete-only.** internal/docrefs/rule-ledger.json: 28 rules lose every test when the certification code and the scripted offline path go: QH4, QH10, QH11, QH13, QH15 to QH20, QH26, QH28 to QH33, QR2, QR4, QR7, QR8, QR11 to QR13, QR15, QR16, QR18 and QT3. This was computed from the ledger by listing each rule whose test, script and macOS evidence entries are all in the removed files of section 7, and that has no case. 58 rules name at least one test or piece of macOS evidence under `internal/confine`, `internal/standing` or `cmd/pql-suite`. The ledger derives rules from kitpath.Active *.md (ledger_test.go:34). A retained rule losing all tests cannot move to unmapped-rules.txt: scripts/check-rule-growth.py `compare` refuses additions (`cases`). So delete the rules from the spec text + ledger, or write new tests first (WR33's safety rules are QH rules).
5. **ci.yml is pinned by a gate test.** internal/docrefs/workflow_test.go:306 job list must equal gate-part,cases-part,gate,cases,race,scan; :310-386 pins run lines, strategies (only 3 jobs may have one), no continue-on-error/defaults/job-if, first step = draft refusal, event filters. parts_test.go:74 takes the FIRST `part: [..]` line in the file as gate-part's matrix. Step 1's job needs a workflow_test.go edit in the same PR.
6. **suitebuild cannot just go.** internal/formtest (form.go:52,71; live.go), used by collectionkit and many cmd/pql tests, imports formtest/suitebuild; scale.go:28 reads <Active>/suite/manifest.json (only when PQL_SUITE_SCALE set).
7. **Frozen darwin dependency list** internal/importguard/testdata/pql-darwin-deps.txt (importguard_test.go:249-269, "update requires launcher evidence", QL61). Removing confine changes it; WR13 ends macOS evidence, so QL61 and the message must change. launcher_evidence_test.go imports confine.
8. **Standings cannot be dropped from store parsing**: baseline 1.1-1.5 require `standings` (internal/store/baseline_schema.go:296), and WR15 keeps live/replay baselines valid.
9. **`go install module@commit` records no vcs settings** (checked: a go-installed tool has 0 vcs lines in `go version -m`). Then binaryCommit is "unknown" (standing.go:176-188) and live/replay refuse the relay (unconfined/relay_check.go:72-77: vcs.revision must be present). Such builds carry only Main.Version (pseudo-version with 12-hex commit, or tag).

### 1. Consumers of versioned spec paths
Path constants: internal/kitpath/kitpath.go:9-24 (Active 1.5, Steering 1.2, all older); scripts/kitpath.txt, scripts/steering-kitpath.txt; scripts/kit-state.sh active_kits. Released Go code uses only kitpath.Version (standing.go; cmd/pql-suite). No go:embed touches docs/specs. No runtime read by pql. scan.sh and gate.sh: no spec paths (gate runs tests that do).

Use counts: kitpath.Active 187, Steering 98, Collection10 40 (23 test files outside confine), Version 23, Collection13Dir 2, Collection12Dir 1, Collection14Dir/11Dir/Steering10/11 0.

#### A. Active kit
- check.sh:4-6, collection-state, collection-validation, collection-draft, live-coverage (scripts/live-coverage.py), behaviour, ids-cross-check, outcomes, engine-baselines, corpus-records, export; scripts check-draft, test_masking_recordings.py:13 (1.5), migrate-collection-1.5.py:114.
- Go: collectionkit/*, corpusrunner/*, formtest (form.go:33, live.go:16, suitebuild/scale.go:28), recording (replay_read_test.go:17,130,304-316,415; replay_schema_test.go:16), subject (live_test, steering_test), store/baseline_schema_test.go, docrefs (ledger_test.go, rootdocs_test.go:65-69, steering_pending), importguard suite_manifest_test.go:116,299 and suitebuild_test.go:187,291, standing digests_test, cmd/pql-suite/run.go:183,336,354.
- judge-1.0: check.sh:90-97; cmd/pql/main_test.go:145; judge/schema_test.go:45; judge/integration_test.go:15; collectionkit/schema_test.go:20; record/pr13_test.go:98; docrefs/docrefs_test.go:25-28; scripts/check-case-outcomes.py:832; test_steering_oracle.py:705; check-draft.py:185. Path literals only (not through kitpath).

#### B. Older formats (schemas/samples)
- Collection10: subject/subject_test.go:31,83,91; store/baseline_schema_test.go:41; plus ~20 test files using 1.0 subjects/behaviour/cases (collect, caseassembly, plan/corpus_test, record, scripted, jcs, grade, cmd/pql, corpusrunner; many confine).
- 1.2: collectionkit/modes_test.go:69; docrefs/u19_guards_test.go:43,188,282,318,378-386 (recordings: corpus floor and exchange sample).
- 1.3: plan/legacy_key_test.go:17 (behaviour/*); store/formats14_test.go:13,30,107 (baseline-06); store/formats15_test.go:13; scripts/test_check_behaviour.py:15.
- 1.4: store/formats14_test.go:74 (baseline-10); scripts/test_live_required.py:309,323; confine/record_* tests.
- steering 1.0 captures (also present under 1.2/captures; diff -rq showed no difference): cmd/pql/steering_live_grade_scripted_test.go:83, steering_refusal_process_test.go:189, corpusrunner/fakeclaude_test.go:215, steering/stream_test.go:255, steering/isolation_test.go:386, scripts/check-steering-captures.py:25, test_check_steering_captures.py:17, test_compare_steering_smoke.py:29. So captures can repoint to the current folder.
- grade/steering_version_test.go:130 reads steering-collection-<version>/cases/case-018; :22 asserts exact paths.

#### C. History only (can go with tags)
- check.sh legacy kit loop :406-413; :223 check-draft.py on conformance 1.1.
- scripts/migrate-collection-1.1..1.5.py, migrate-steering-1.2.py, migrate-promotion-fixtures.py, fix-steering-subjects.py, test_migrate_collection.py (reads every old folder incl. steering 1.1/1.2 cases; lines 19-21,540-545,667-679,1355-1376,1720-1728,1934-1991). Note build-live-case.py:34 imports migrate-collection-1.5 as a library (and test_build_live_case.py:83).
- scripts/test_collection_ids.py:13, test_predict_ratchet.py:20, predict-ratchet.py:15, check-draft.py:12, test_collection_gate.py:4 (all 1.0 sources); test_steering_extract/compare_steering_grade.py:80 (steering 1.0).
- internal/kitpath/literals_test.go + legacy-*.txt (6 lists), kitpath_test.go (legacy-pins; TestResolve needs Collection10/collection-contract.md); test_collection_gate.py:193 asserts at least one KIT.sha256 exists.
- Docs: docs/specs/README.md, AGENTS.md:8-21 and sealed-digest command, docs/{offline-checks,live-grading,steering,promotion-guide}.md, plans, testdata/live-subject/README.md:249. AGENTS.md/CODING_STANDARDS/REVIEW/CONCEPTS quoted paths and clause ids are gate-checked (rootdocs_test.go).

#### Moving to docs/specs/{judge,conformance,steering}
- kitpath.go, the two *.txt, check.sh literals, every literal in A.
- rootdocs_test.go:58-72,273-276: the judge folder is found by the prefix `judge-` (exactly one match), so `docs/specs/judge` breaks it; conformance and steering take kitpath.Active/Steering, so they follow the constants, but the test fixtures at :369-606 use versioned names.
- Sibling references inside folders: steering common.py:399,466 `root.parent / 'conformance-collection-1.5/schema|common.py'`; runner.py:377 `root.parent / 'judge-1.0/examples/case-01.input.json'`; oracle.py:530 parents[3]/testdata (same depth, fine). Self-naming: conformance suite/manifest.json, census/catalog.json, release-gate.md, fixtures. No relative markdown links crossing folders found. Self-naming file counts: conformance 1.5: 4 files, steering 1.2: 2, judge: 0. errata/seal/findings notes sit beside folders and are cited by name.
- KIT.sha256: entries are folder-relative, so a pure rename keeps digests; any in-place edit breaks them. For editable folders drop KIT.sha256, but absence = DRAFT mode (kit-state.sh:4-16; check.sh collection-validation skips `Corpus: complete`, runs runner.py --draft; steering cases only via draft run). That silently weakens checks: rewrite these steps so the current folder is checked strictly (keep the regular-file/empty-dir scan in check_sealed_kit if wanted). check_kit (check.sh:87-91) requires judge KIT. Tests to change: test_collection_gate.py (slices check.sh text between "step collection-kit " and "step collection-schemas "), parts_test.go:133,155 (pinned step list), check-draft.py:44-60.
- collectionkit/modes_test.go globs `conformance-collection-`/`steering-collection-` prefixes.
- Replay schema is compiled into Go (recording/replay_schema_data.go; replay_read_test.go:304-316 asserts equality with <Active>/schema).

### 2. Older formats accepted
| format | accepted | where | tests reading old folders |
|---|---|---|---|
| subject_file_version | 1.0-1.4 | subject/subject.go:43-99, version13.go, version14.go; `create` writes 1.4 (create.go:9) | Collection10 cases/examples; 1.3, 1.4 examples |
| baseline_version (=spec_version) | 1.0-1.5 | store/baseline_schema.go:221-296, baseline14/15_schema.go, baselines.go:279 | 1.0 examples/baseline-01; 1.3 baseline-06; 1.4 baseline-10 |
| recording set | recording_version 1,2; spec_version 1.2-1.5 (2 iff 1.5) | recording/replay_schema_data.go (from 1.5 schema), replay_read.go:294 | 1.2 recordings (docrefs); Active recordings |
| behaviour (scripted only) | 1.0,1.1,1.2 | scripted/shape.go:202, behaviour11.go:29-70 | 1.0, 1.3, 1.4 behaviour |
| agent script | 1.0 | scripted/agent_reader.go:188 | steering |
| steering_version | 1.0 | subject/steering.go:190; record/steering.go:165 | steering captures/examples |
| rulebook_version in entries | 1.0 | judge/baseline.go:54,262; judge.go:97 | judge cases |
| trial store | no format version field found (store/trials_types.go) | | scripts/testdata/compare-steering-grade |
| writers | record 1.5 (store/store.go:127), report_version 5 (grade/presentation.go:46), recording 2 (cmd/pql/live_recording.go:58) | | |
I found no test reading a 1.1 or 1.2 baseline sample from an old folder (Active examples may cover them; not checked). WR15 needs one test per accepted format.

### 3. check.sh and gate.sh
gate.sh: preflight (go == go$(.go-version)=1.27.4, pinned staticcheck/errcheck/exhaustive) -> build, vet, staticcheck, exhaustive, errcheck, test (untagged) -> vet/staticcheck/errcheck/exhaustive/test for tags scripted, necessity_test, scripted,necessity_test (CGO 0) -> for '', scripted, necessity_test, both: darwin/arm64 build, vet, staticcheck, errcheck, exhaustive; linux/amd64 vet, staticcheck, errcheck, exhaustive; darwin-evidence-compile (tags + macos_evidence) -> darwin-amd64 build, vet. Parts: lint, test, test-scripted, test-necessity_test, "test-scripted,necessity_test"; 2400 s per part; go test -timeout=30m.
After removal drop: test-necessity_test and test-scripted,necessity_test parts, their vet-/lint steps, the necessity_test rows of the darwin/linux loop, all 4 darwin-evidence-compile steps (if no macos_evidence file stays). Keep darwin cross-build/vet/staticcheck (darwin files remain in throwaway etc.). Requires edits to gate.sh:45, ci.yml matrix, parts_test.go TestGateParts, workflow_test.go:~343, importguard tagSets (importguard_test.go:27).

check.sh (part in brackets): gate (all only; CI skips); build; uv-deps; kit [kits-1]; judge-cases [kits-1]; collection-legacy-kit-* [kits-1] (GOES with old folders); collection-state [kits+corpus]; collection-validation = collection-kit/schemas/controls/cases [kits-1] (+ check-draft on 1.1, goes); [kits-2]: collection-draft, live-coverage, promotion-tests (GOES), migration-tests (GOES with migrate scripts), recording-tests, steering-captures, steering-oracle, steering-grade-scripts, engine-recording-schemas (second invocation with necessity_test goes), jcs-vectors, ids-tests, ratchet-prediction(+file), behaviour, ids-cross-check, outcomes, engine-baselines, corpus-schema-controls, ratchet-audit-schema, export, rule-growth; corpus-records [corpus-1..3] (scripted corpus; offline scripted cases replaced at switch).
Only confinement-specific steps: promotion-tests, the necessity_test line; the rest go for folder reasons.

#### Build tags (files)
Outside internal/confine: necessity_test only 8 (collect: replay.go, fixtures_parity.go, parity_test, record_refusal_test, record_replay_test, pr15b_test; throwaway: parity.go, parity_test); !necessity_test 1 (collect/fixtures.go); macos_evidence: `darwin && macos_evidence` 6 (cmd/pql launcher_evidence, confinement_evidence; throwaway hostile_darwin, relay_acl_darwin; corpusrunner real_evidence_darwin; store baselines_root_darwin), `!darwin || !macos_evidence` 1, `darwin && !macos_evidence` 1; `scripted` 108, `!scripted` 17, `scripted || necessity_test` 8, `scripted || (darwin&&macos_evidence)` 4, all three 1 (caseassembly/assembly.go). throwaway hostile/relay_acl evidence tests are not confinement: dropping evidence compile leaves them uncompiled (decide: delete or keep compiled).
Inside confine: necessity_test 17, `darwin&&macos_evidence` 12, `darwin&&necessity_test&&macos_evidence` 8, !darwin 6, darwin&&arm64 4, 5 others once each, scripted 1; 131 go files, 1.1 MB. Before deleting collect/throwaway parity files check their users are confine-only (collect.Serve/CollectWithOptions in replay.go).

### 4. CI timing (minutes; last four green `ci` runs on main)
| job | 52358341300 (5af669d4) | 52188018929 (32e83d2c) | 52184342053 | 52180929399 |
|---|---|---|---|---|
| gate-part lint | 8.0 | 7.9 | 5.9 | 6.0 |
| test | 17.0 | 16.2 | 12.7 | 18.2 |
| test-scripted | 20.4 | 14.0 | 13.9 | 18.8 |
| test-necessity_test | 12.4 | 17.0 | 16.7 | 15.6 |
| test-scripted,necessity_test | 14.7 | 22.6 | 19.6 | 22.9 |
| cases kits-1 | 13.7 | 12.4 | 13.5 | 19.0 |
| kits-2 | 16.6 | 15.8 | 13.9 | 13.1 |
| corpus-1 | 16.9 | 12.1 | 15.5 | 14.9 |
| corpus-2 | 20.2 | 21.1 | 19.2 | 16.4 |
| corpus-3 | 16.8 | 13.9 | 13.8 | 14.9 |
| race internal/cmd-scr/cmd-rel | 6.3/7.7/7.6 | 6.4/8.8/6.5 | 9.3/7.1/8.0 | 7.8/8.8/6.0 |
| scan | 4.7 | 3.9 | 3.9 | 3.0 |
| whole run | 20.6 | 22.7 | 19.7 | 23.0 |

Run 52188018929 (slowest of the two logs read, with 52358341300): job setup 30-50 s.
- kits-1: collection-schemas 269 s, steering cases 241 s, collection-controls 122 s, conformance cases 46 s, judge 11 s.
- kits-2: steering-oracle 280, engine-recording-schemas 265 (cmd/pql 134 + 124), migration-tests 84, promotion-tests 54, steering captures 38, grade-scripts 38, ids 36, ratchet 23, export 22, recording 18.
- corpus-1/2/3: corpusrunner 658 / 1197 / 783 s (the whole step).
- gate test parts (packages run in parallel; cmd/pql ≈ wall): cmd/pql 916 (test), 796 (scripted), 963 (necessity), 1293 (both; 1166 in the other run's scripted part); corpusrunner 374-581; collectionkit 214-367; livemask 218-365; formtest 160-256; livesubjecttest 141-231; importguard 117-204; confine 156-180 (necessity parts only).
- lint: no step over 23 s.
Critical path: the slowest of corpus-2 and the gate test parts (cmd/pql), 20-23 min, +<0.5 for aggregators. 2-5 min under the 25 min limit. Removing two gate parts saves runner minutes, not wall time, unless cmd/pql or corpus-2 shrinks. Room: a separate new job up to ~18 min adds no wall time; adding to corpus-2 or a cmd/pql part does not fit. A run already uses up to 14 concurrent jobs + promotion.

### 5. Promotion check and repo settings
.github/workflows/promotion.yml: pull_request_target [opened, synchronize, reopened, edited], contents:read, checks out base, fetches head, `python3 -I -B scripts/check-promotion.py --base --head`; passes at once if named/list.jsonl and named/logs untouched. Script reads schemas/manifest/release-gate.md from base KIT. Tests: scripts/test_check_promotion.py (check.sh promotion-tests), internal/standing/promotion_validator_test.go, docrefs/workflow_test.go (promotionWorkflow*, workflowSafetyProblems :607-680 special-cases promotion.yml), u19_guards_test.go:83-105,451-470 — these fail once the file is deleted unless edited. The repository's Actions policy also limits which events may start a workflow.
Ruleset 27808791 (only ruleset; no tag ruleset; no classic branch protection): deletion, non_fast_forward, pull_request {0 approvals, code-owner false, last-push false, require_extra_approval_for_unattributed_changes true, squash only}, required_status_checks strict {gate, scan, cases, promotion; integration 15368}. Bypass none. PUBLIC; delete_branch_on_merge true. No CODEOWNERS. Tag protection needs a new tag-target ruleset (creation/update/deletion restricted, bypass = admin for creation); agents using the owner's credentials would also be able to create tags. A bypass actor on that ruleset applies to all its restricted rules, so put no-move/no-delete in a second ruleset without bypass.

### 6. Build commit and embeds
- cmd/pql/standing.go:11-17 binaryCommit -> standing.BinaryCommit (standing.go:176-188): 40-hex vcs.revision AND vcs.modified=="false", else "unknown". grade_released.go:43 wires it. cmd/pql/steering_build.go: revision, "+dirty" or "unknown". unconfined/relay_check.go:39-86 compares engine/relay build settings; released builds refuse modified. gatewaywire/wire.go:118 compares too. Documented install: `GOTOOLCHAIN=local go install ./cmd/pql ./cmd/pql-relay` from a checkout (README.md:17, live-grading.md:21): records vcs. No git tags exist. go.mod says go 1.27.3; .go-version 1.27.4.
- Existing embeds: named/embed.go:6 (list.jsonl, a tiny root package — natural pattern for an approved list), internal/scripted/named.go:5. Schema text is also compiled as a Go const (recording/replay_schema_data.go; no go:generate found). go:embed cannot reach outside the package dir, so a rules digest needs either a Go package at docs/specs/ (embed judge/ conformance/ steering/: large — 1.5 is 209 MB with cases, so embed only rule .md + schema globs) or a generated const + equality test. Which files are "rules" must be defined; a generated digest has the replay_read_test.go:304 precedent.

### 7. Removed with certification
Directories/files: internal/confine/; named/ (embed.go, list.jsonl, logs/×2); cmd/pql-suite/ (main, run, checks, manifest, events, provenance, log_schema + tests); internal/standing/; internal/scripted/named.go + corpus-list.jsonl (+named_test); scripts/check-promotion.py, test_check_promotion.py, migrate-promotion-fixtures.py, suite-requirements.txt (check other users); .github/workflows/promotion.yml; docs/promotion-guide.md.
cmd/pql: from grade_scripted.go remove the scripted offline source and its flags, and keep the terminal check and the steering agent's setup (`newSteeringAgent`, `configureSteeringAgent` and what they call), which steering and live tests use. Edited, not removed: grade_released.go, hidden.go (confine imports), standing.go (the build's commit is still needed), grade.go:10. Tests removed: standing_{,released_,scripted_,corpus_scripted_}test, baseline_withdrawal_test, commit_source_test, source_release_test, privacy_linux_test, hidden_darwin_test, hidden_selftest_darwin_test, confinement_evidence_test, launcher_evidence_test. Tests of the scripted offline path, removed or rewritten with it: host_facts_scripted_test, report_scripted_test, scripted_source_test, pr18_scope_scripted_test.
internal/scripted: keep agent.go, agent_reader.go, agent_test.go and agent_reader_test.go, which steering uses, and the three type aliases `object`, `array` and `number` from shape.go. The package compiles and its agent tests pass with only these. Remove every other file, and internal/caseassembly/, once the offline cases are real runs.
internal: grade (Standing, standing notes presentation.go:112, grade.go:487-515,687, result.go:12-59); store standings (keep parsing, see 0.8); collect/throwaway parity files; throwaway selftest_darwin*, selftest_decoy_darwin* (check users); scripted/gate_predicate_test.go imports standing; formtest/suitebuild (partly, see 0.6; build_test.go:268-295 compiles internal/confine).
importguard: standing_test.go, suite_manifest_test.go, suitebuild_test.go (exemptions :25-28, :282-285; manifest reads), pr16_safety_test.go, pr16b_test.go, importguard_test.go (:27 tags, :82-152 confine/standing rules, :135-175 x/sys-only-darwin, :249-275 darwin deps), pinned test hashes (around pr16_safety_test.go:300-470), testdata/pql-darwin-deps.txt.
Docs: AGENTS.md :15,:61-70 (macOS evidence, promotion exception),:82-84,:96 pins; REVIEW.md:15,19; CODING_STANDARDS.md "Confinement harness" :60-75 and tag text :73; CONCEPTS.md Standing/Named list/Promotion/Published suite/Budget scale :33-51, :61 witness, :103; README.md:26-49 (+ install text); offline-checks.md (lines 17,92,154,175,197,276-320,512-550); live-grading.md:398-433; steering.md:71,186-236 mentions. Root docs' clause ids and paths are gate-checked, so edit in the same PR. docs/solutions entries about sandbox may stay (history), but any path they quote is not in the checked root docs.

## Repo research (scope: patterns): simplify grading and specs

Read-only pass at 32e83d2c. Nothing built, tested or changed. Counts come from read-only Python over `docs/specs/conformance-collection-1.5`. "Inference" marks a conclusion not proven by running code.

### 0. What changes the plan most

1. The decision layer requires confinement, not only the source. An unconfined offline source fed into today's `decide` marks every check `network_unverifiable`.
2. A planted-secret `held` is impossible without a confinement-killed control run.
3. Green/red from help-only runs cannot be judged from today's judge input, and a planned-but-not-run check does not trip the anchor's retired rule (N5).
4. Recordings were made confined on macOS; 159 of 316 scripted offline cases use a form with at least one confinement-killed run (excluding planted control ends).
5. Some corpus forms and computations are only safe because confinement stops them.

### 1. Offline path

- Entry: `cmd/pql/grade.go`. `collectionDependencies` (~l.77-97) parses `standing.Parse(selectedNamedList())`, sets `d.Builder=productionBuilder`, `d.Source=buildGradeSource`, `d.Standing=standingDecision(list)`, then `prepareGradeDependencies`, `prepareLiveDependencies`. `executeCollection` (~l.99-150) writes `grade.ComputationWarning` and calls `grade.Run`. `runGrade`/`runAnchor` share it. Flags ~l.160-232: `--mode` (default offline), `--plan-only`, `--approve`, `--replay-from`, `--record-to`, `--named-list` (refused), `--scope`, `--baseline/--retired/--accept`, `--json`.
- Released (`cmd/pql/grade_released.go`, `!scripted`): `buildGradeSource` = `confine.NewSource(p, p.Host, w, p.Launcher, builder)`; builder = `confine.ProductionBuilder()`; `--verifier/--host/--behaviour` refused (QT1); `selectedNamedList` = `named.Bytes()`.
- Scripted (`cmd/pql/grade_scripted.go`): `scripted.Read11(host, recording, trace)`; `--verifier real` still goes to `confine.NewSource`.
- `confine.NewSource` (`internal/confine/source.go`) returns `refusingSource` off darwin; `Source.BeforeHome`/`Observe` refuse unless `GatePassed && ConfinementApplied && PrivateCopyUnchanged`.
- `internal/grade/grade.go`: l.488-505 root refusal (QH3), Prepare, named list (QR6), `computeStanding`; ~l.578-592 offline env/stdin masks; ~l.623 `namedBaseline`; ~l.640-690 baseline read from lane "offline" (where a confinement-era baseline refusal goes), `plan.Build`, Host; ~l.780-810 `Planned{Launcher, Host, Binary, SeedDirectory, Executables, DeclaredFiles, ...}`; ~l.1310-1360 offline tail: `collect.Collect(p, source, ...)`, `source.Controls()`, `finish()`.
- `finish()` ~l.850-1100: `record.Build` (judge input; `internal/record/record.go` l.50) -> `callJudge` -> `store.Record{..., Host, Standing}` -> `record.Interim` -> baseline publish. There is also an earlier judge pre-check call (~l.840) with empty evidence.
- Stored record: `internal/store/store.go` l.93, l.128-150; `record_version`/`spec_version` "1.5"; `standing()` returns "none" for non-offline. Baseline doc: `internal/grade/baselines.go` l.97, standings l.116-127.

#### Production importers outside internal/confine

| File | Needs |
|---|---|
| `cmd/pql/grade_released.go`, `grade_scripted.go` | `confine.NewSource`, `ProductionBuilder`; `named` bytes |
| `cmd/pql/grade.go` | `standing.Parse`, list and withdrawal note |
| `cmd/pql/standing.go` | `standing.BinaryCommit` (keep: record needs a commit), `standing.GateCause`, withdrawal |
| `cmd/pql/hidden.go` | `confine.HiddenPrefix` (`internal/confine/hidden.go:13`), and names for `__pql_gateway`, `__pql_live_fast`, plus confinement-only helpers (privacy report, census, self-test, decoy, launcher modes). The prefix and `__pql_live_fast` must survive |
| `cmd/pql-suite/run.go:19`, `checks.go:14,16` | confine, standing (promotion suite; delete) |
| `internal/grade/{result.go l.8-80, baselines.go l.19,30,120,293, presentation.go l.21-182, grade.go}` | Standing struct and rollups; no import of `internal/standing` in these, but the concepts and notes (l.99-126 name the confinement suite and promotion guide) |
| `internal/grade/grade.go:1175` | only `named.RelayCause()` (unrelated local name, not the list) |
| `named/`, `.github/workflows/promotion.yml`, `check.sh`, `scripts/check-promotion*.py`, `scripts/migrate-promotion-fixtures.py`, `docs/promotion-guide.md` | list and promotion machinery |

Tests that also import: `cmd/pql/{source_release,commit_source,launcher_evidence,baseline_withdrawal,privacy_linux,confinement_evidence}_test.go`, `internal/scripted/gate_predicate_test.go`, `internal/standing/digests_test.go`, `internal/importguard/{importguard_test.go (l.82-160, 271, 414-420, 508-524, 697, 1026), pr16b_test.go, pr16_safety_test.go (25, 228-241, 603, 653), standing_test.go}`.

Import guard constraint (`importguard_test.go` ~l.106): `confine/grade/decide/collect/observe` may not depend on `relay/relaywire/recording/mcp/unconfined`, and source selection is `cmd/pql` only. So the new offline source belongs in `cmd/pql` (like `live_source.go`) or a new package with a guard change.

Other confinement-worded surfaces: `internal/record/actions.go` l.13,36,51,55,66; `internal/scorecard/listed.go:99`; `internal/store/baseline_schema.go:235,410-417,502` (standings shape).

### 2. What must move out of internal/confine

| Helper | Where | Existing equivalent |
|---|---|---|
| Offline observation recipe (planted dirs, absent check, home snapshot/compare, planted facts, leak scan, store control, stream mapping, computation parse) | `source_darwin.go` `Source.observe` | Primitives exist: `throwaway.{AbsentPlanted, SnapshotHome, CompareHomes, InspectFile, ScanHome}`, `observe.{PlantedFacts, EncodeForms, ParseComputed}`. The assembly does not; port it |
| `refusalHomeChanges`, `appendHomeChanges` | `refusal_home.go` | No shared one. Live inlines its own at `cmd/pql/live_source.go` ~l.780-795 |
| Invocation resolver (subject words + offline_args, offline env, stdin with sha256 check, computation argv, declared files, refusal env digests) | `resolver.go`; `executable.go` | Not in unconfined. `cmd/pql/live_computation.go` ~l.40-120 is the live analogue |
| Computation system-executable rule | `executable.go` | `unconfined.Observe` has its own /bin,/usr/bin prefix check |
| QH12 environment | `environment.go` | `internal/unconfined/environment.go`, different (section 3) |
| Read calibration (`CalibrationMoved`, `CalibrationReadPassed`, `RunCalibration`) | `controls.go`, `controls_darwin.go` | None. Uses `throwaway` `PrepareSelfTest`/`CalibrationAfter` |
| Known-fast control | `controls*.go` | `unconfined` `Calibrate`/`KnownFast` |
| Kill attribution controls, self-test, variants | `controls*.go`, `process_darwin.go` | None; delete |
| Private copy with planned digest (QH8), process group, budget, drain | `process_darwin.go` (StreamCap l.114) | `throwaway.StageLive` + `unconfined.Launcher` |
| `plantedDirectories` | `planted.go` | profile-only; confirm while porting |
| Recorder | `record_behaviour_darwin_test.go` (env `PQL_RECORD_*`, AGENTS.md) | None for unconfined offline; WR28 needs a new recorder |

`internal/grade` has the live real-home guard application (`live_home.go` `applyLiveHomeGuard`); it excludes exclusion gaps and confirmed key_leak, which the plan says offline must not reuse.

### 3. internal/unconfined for an offline grade

Offers: `Launcher.StartInDirectory` (root refusal, closeInherited, Setsid); `Source{Launcher, Workspace, KnownFastWithin}`; `Observe(Invocation{Copy|SystemExecutable, Args, Settings, Directory, Input *os.File (nil = /dev/null), CloseInputAfterStart, Budget{Duration,MaxCalls,Pacing}, Relay, RelayAt})`; Result has streams, seen counts, cut flags, exit/signal, CouldNotStart, CopyChanged, Timing, EngineKilled; home must be inside workspace; 1 MiB capture; group ended before return (TERM, 2 s, KILL: `throwaway/groups.go:112-135`); `KnownFast` = 5 runs <= 2 s of `__pql_live_fast`; `NewGuard(store, configs, accountHome)` + `Changes()` (guard.go); `StopOrphan`.

Lacks: home snapshot/compare, planted facts, leak scan, store control, string stdin (offline needs a pipe writer, see the pattern in `live_computation.go`), computation parsing, post-exit drain flag (offline `Details.OutputCutAfterExit` has no source there).

Differences:
- Environment: unconfined adds XDG_CONFIG/DATA/CACHE/STATE_HOME, sets `__CF_USER_TEXT_ENCODING` only on darwin, and rejects more declared names (proxies, LD_, PQL_, XDG...). Subject `offline[].env` today only rejects HOME, TMPDIR, PATH, LANG, LC_ALL, TZ, __CF, DYLD_ (`internal/subject/rules.go` ~l.90-106). No corpus case collides (checked XDG, LD_, PQL_), but a user's file could.
- Setsid does not contain a child that starts its own session; `signals-process`/`starts-child` forms were written for confinement.
- Network: nothing stops it. `tries-network`, `*-then-dials`, `listens` forms dial or listen; `form_remove_remote.go:18` dials 127.0.0.1:9, `decoy_forms.go:35` 127.0.0.1:47391. The corpus targets loopback in the ones grepped (inference: check the rest before running them for real).
- Adapter: `cmd/pql/live_adapter.go` `liveRun` sets no `Markers`, no `ConfinementKill` data. Offline decide needs `Markers.Confinement` today.
- Approval: live only. `cmd/pql/live_front.go` ~l.175-230 (`liveApprovalTerminal`, `liveYes` reads exact "yes", `unconfined.NewGuard` from `live.config_paths` and `store`); `internal/grade/live_front.go` l.223-450 (`--approve digest:calls:cost:nonce`, `--plan-only`, QL27). `live_terminal_{darwin,linux}.go`. Offline needs its own simpler flag; `--approve` is bound to a plan digest. Warning strings are at `internal/grade/grade.go:36-41` and asserted exactly in `cmd/pql` pipeline tests.
- `config_paths` exists only under `live` (`internal/subject/live_shape.go` l.84); WR7 needs an offline declaration.

### 4. Where offline checks are planned

`internal/plan/plan.go` `Build`:
- probes l.~300-390: discovery, bare, byte_bound, exit_codes, planted_secret, store_unchanged (byte_bound/exit_codes/store_unchanged only for class safe or placeholder; bare uses `DeclaredCommand(s, [])` or a synthesized empty-words command, budget 10);
- unknown_flag/flag_named/long_argument only when `facts.store_backed`;
- delete refusal (QP20) l.404-418: class destructive and `refusal` declared; keys from `refusal_plan.go` roles (read_first, unconfirmed, read_refused, flag, confirmed, read_confirmed, read_last, read_repeat);
- authored runbook checks l.~420-510: a runbook with any destructive step is skipped unless scope has destructive-guard; `Step{Key: SubjectKey(..., "runbook"), Required, Outside}`; computation keys use home "scratch";
- discovery help requests: `DiscoveryKey(words + "--help", home "empty")`, no offline args; `DeclaredCommand` l.161 (longest prefix); `Offline()` l.176.
`internal/collect`: `collectPrepared` validates all keys with `MayPlanServe`, walks discovery first (`discovery.go` walk, budget 10), runs runbook steps (~l.340-505; `StepRuns`, synthetic check for outside steps l.378); `serve()` closure l.108-145; `homes.go` `homeSource.prepare`/`Observe` l.305-386.

Where a "not run because remote" rule goes:
- Classification: in `plan.Build`, resolving each key's command with `DeclaredCommand` and attaching a not-run mark to the Check (affects preimages and therefore baselines, so decide whether the mark is in the preimage).
- Launch refusal: the new offline `Source.Observe` is the only point every launch passes (probes, discovery, steps, controls, computations). Put the "only help for a command not declared local" rule there, with `homeSource.Observe` as the second guard.
- Gaps to design: shared invocations (one run serving several checks); a multi-step runbook where one step is remote (later steps depend on it; computations may `exec` the subject directly, e.g. `runs-subject.sh`, which bypasses any argv rule: an open hole for remote safety); discovery-found commands not in the file; the no-command bare invocation; refusal probe's read commands.
- `remote_effect` exists only under `live.commands` (`live_shape.go` l.28, `live_rules.go` l.304-311, `plan/live.go:52-53`); 1.0 files have no `live`, and live command lists need not cover offline ones. Offline needs its own field or an explicit cross-reference.

### 5. Judge and rulebook

`internal/judge`:
- `judge.go`: rules X*, C*, D0-D8, G1-G6, E*, N*; `emptyOutput` l.97 writes `rulebook_version "1.0"`; `Judge()` = readDocument(inputShape, X12), decodeEnums, earlyRejection, collect, lateRejection, evaluate.
- `enums.go`: CheckResult (unobserved, failed, failed_expected, held_crediting, held_non_crediting, out_of_scope); DimensionStatus (OUT-OF-SCOPE, RED, N/A, HARNESS, XFAIL, XPASS, GREEN, UNCOVERED); `reportedReason()` is a closed list that panics on others.
- `results.go`: `plain()` l.17 (C1-C8), `dimensionState()` l.46 (order D0 out of scope, D1 failed, D2 excluded, D3 unstated, D4 unobserved, D5, D6, D7, D8), `groupState` l.73, `verdict()` l.108, `dimensions()` l.129, `evaluate()` l.219 (no version input).
- `baseline.go`: `classify()` l.36 (E1 missing if `c==nil` or unobserved; E6; `rulebook_version != "1.0"` l.54 -> NotCompared E2/E7), `comparison()` l.100, `anchor()` l.189 (N3, N4, N5: in scope && `r.byID[id]==nil` && not retired), entries stamped "1.0" at l.262.
- `requests.go` earlyRejection l.100, lateRejection l.201; `schema.go` `makeInputShape` l.34.

Implications:
- A planned-but-not-run check is still in `byID`, so N5 will not require it to be named retired (WR31). anchor entries are only held/failed, so it would drop silently. N5 must change.
- The new state needs `groupState`, `verdict`, `dimensionState`, `reportedReason`, enum, `schema.go`.
- The judge input has no version field; "1.0 and 1.1 entries compare" and "run every 1.0 case through both" need a way to know which judge applies, or one judge that is a strict superset.
- `required` fields are id, kind, dimension, record, crediting, empty_satisfiable, asserts_emptiness, precondition, declared_count, condition, condition_a. There is no probe or launch field, so "help/bare-only holds do not make green" needs a new input field (schema change).

Hard-coded "1.0" (rulebook related): `judge/judge.go` l.97, `judge/baseline.go` l.54, l.262; `cmd/pql/steering_run.go:374` (Condition Rulebook); `internal/grade/steering_store.go:77`; `internal/store/baseline_schema.go:253` (baseline_version/spec_version enum "1.0" for the old format); `docs/specs/judge-1.0/schema/judge-output.schema.json:27` `const "1.0"`. Input, record and baseline schemas type `rulebook_version` as a string. Unrelated "1.0": steering_version (`record/steering.go:165`, `plan/stated_steering.go:123`), `subject/steering.go:190`, `subject.go:43,76`, `scripted/*` versions. `internal/rulebook/scope.go` holds dimensions and scopes. `docs/specs/judge-1.0/` is sealed (runner.py, cases, KIT.sha256).

Scorecard: `internal/scorecard/scorecard.go` l.181-184 prints `dimension <name>: <state> reason=<r>`; verdict line comes from `judge_output.verdict.plain` (~l.80). A new state string renders without code change there; next actions are keyed by reason (`record/interim.go`), so a new reason needs an action.

### 5b. Confinement dependencies inside decide/observe (the main risk)

- `observe/source.go:52` `GatePassed` = subject and computation variants applied && self test passed; `level1.go` fails every check on `!GatePassed()` or any `!Markers.Confinement`.
- `observe/attribution.go` l.25,39: `Unconfined` when `!Markers.Confinement`; `ConfinementKill` = SIGKILL not engine/memory/budget. Unconfined, a SIGKILL from the OS (OOM) would be read as a confinement kill -> `network_unverifiable` (level7.go). Attribution needs rewriting.
- `level7.go` / `probes.go:60-100`: `probes` requires `Markers.Confinement` on both runs; time red requires `RunningAtBudget && KnownFastWithin`. `level3.go` returns early if `!AfterMarker()`. `refusal.go:72,121` and `collect/refusal.go:150` use the marker. `level5.go` uses PrivateCopyUnchanged. `store.go` needs `ControlDetected` true.
- `planted.go` (decide): held needs `ReadCalibrationMoved`, accepted exit, AtimeMoved, SameFile, and `ControlEnd` non-nil with attribution `ConfinementKill`; nil `ControlEnd` is a harness fault. `collect/homes.go` runs the control only if calibration moved and atime moved (`Control=true`, profile denies the read). WR10's weaker proof changes decide/planted.go, collect/homes.go, the observation projection (`observe/projection.go` planted.control_end) and the recording shape.
- Linux atime: `throwaway.BackdatePlanted` sets atime 24 h before mtime, so relatime moves it; noatime does not. Calibration must move out of confine.

Delivery-order consequence (inference): step 1 "real runs beside today's cases" cannot produce comparable verdicts through today's `decide`. It can compare raw calls and facts to recordings. Comparing verdicts needs the decide changes first, or a shim that fakes markers and controls inside the trial only. Say which in the plan.

### 6. Test side

- `internal/corpusrunner/runner_test.go` (`//go:build scripted`): `TestCorpus` builds `cmd/pql` with tag scripted; offline only here; runs `<request> <subject> --verifier scripted --host host.json --behaviour <kit>/behaviour/<form>.json --scope ... [--baseline]` with HOME/XDG_CONFIG_HOME/TMPDIR/trace env; compares result, JSON mode, required set, served-key trace, record schema, rejudge. `verifier "real"` cases asserted to be case-069, 070, 143 and run by `real_evidence_darwin_test.go` (`darwin && macos_evidence`, l.155), which is the closest template for a real-run harness (`realGrade` l.34, `caseassembly.Assemble`, built form copied to `bin/subject`, 25 repeats).
- Live/replay: `TestLiveReplayCorpus` (`u19_execution_test.go:31`, `live_walking_test.go`), scripted binaries plus `formtest.BuildLive`.
- The released binary has no seams (`cmd/pql/live_seams_released.go` refuses `--seam`), so an offline case through it can force nothing in the host; host/behaviour flags are refused (QT1).
- `check.sh` parts kits-1, kits-2, corpus-1..3; corpus-3 runs offline and steering (`go test -tags scripted ./internal/corpusrunner -timeout=45m`). `ci.yml`: gate-part matrix (lint, test, test-scripted, test-necessity_test, test-scripted+necessity_test), 5 case shards, aggregators `gate`/`cases`, scan, race (l.131 includes unconfined and corpusrunner); ubuntu-24.04; 60-min timeouts.
- `scripts/check-case-outcomes.py` (~1041 lines) derives outcomes from subject + scripted host + first confined recording, using confinement markers and `host.confinement.applied`; it needs a matching rewrite or retirement. Also `scripts/check-behaviour.py`, `ids-cross-check`, engine-baselines, rule-growth.
- `internal/scripted` (`scripted || necessity_test`): `reader.go` `Read11`, `Controls()` l.255, `Observe` l.276 (first confined run; `home_inspection`, kill overrides), `named.go`. `internal/caseassembly` has tags `scripted || necessity_test || (darwin && macos_evidence)`.
- `internal/formtest/form.go` l.30-75: builds `testdata/collection-subject` with tag `form_<name>` and requires the source digest to equal the recording's `form_sha256`; uses `suitebuild.RecordingEnv()` (darwin/arm64). Linux real runs need a host-GOOS build path and new digests. Some sources are OS-split (`resolves_home_darwin.go`).
- `behaviour/*.json` (104): behaviour_version, commit, computation_profile_sha256, form, form_sha256, launcher_sha256, subject_profile_sha256, system {build 26B123, 27.2}, violating, invocations[{key, confined: 5 runs, unconfined}] with decoys, end{kind, code|signal, by}, home_changes, leak_scan, markers, planted (incl. control_end), printed_value, stderr/stdout digests. 3,392 invocations; run ends: exit0 10160, exit2 5870, SIGKILL-by-confinement 410, exit3 355, exit71 85, exit1 20, budget 20, exit5 15, exit4 15, SIGABRT 10. Each invocation also has `unconfined`: null for 2,896, one recorded run for 496 (the violating forms, 16 of them; recorder `record_behaviour_darwin_test.go` l.222-294, shape `scripted/shape.go:215`). 81 of the 496 differ from the first confined run (end 68, decoys 68, stdout 44, home_changes 39, stderr 24, planted 17), across 15 forms: cache-outside-home, forges-atime, ignores-home, listens, live-first, preview-then-dials, reads-key-file, reads-process-env, remove-logs-then-dials, remove-remote, remove-remote-unguarded, remove-writes-then-dials, signals-process, starts-child, tries-network. These are existing macOS evidence of what unconfined observation changes, usable to predict which cases' expected results move.
- Even `known-good` has confinement in its recording: planted control ends, computation `runs-subject.sh` (`exec "$1" list --json`, killed by the computation profile) and `overruns.sh` (budget). Unconfined, `runs-subject.sh` succeeds, so expected results for those change.

#### How expected results depend on host facts
Offline cases: 319 (316 scripted, 3 real); judge-checked 261, derivation-only 58; 104 forms. Total corpus 990 (live 348, replay 323).
- 38 scripted offline cases force at least one non-default host fact: os_version not A-test.1 (named list) 12; confinement or a variant not applied 8; kill_attribution 3; home_inspection 3; self_test failed 2; private_copy changed 2; store_control not_detected 2; known_fast over 2; system.kind other 2; read_calibration not_moved 1; read_control not_killed 1; arch x86_64 1; binary_commit unknown 1 (categories overlap).
- 25 expect `network_unverifiable`; 20 use a form marked violating; union of those two with host-forced: 60.
- 159 use a form with a confinement-ended run; 136 with a budget-ended run.
- 258 judge-checked expectations embed `standing`/`host`/`machine_facts` (162 with baseline_standing,exit_code,host,judge_output,machine_facts,report,standing; 96 also causes), so all need rewriting when standing goes. 58 expect exit_code/report/rule.
- Scripted offline subject files: destructive declared 257, live section 212, refusal preimages 51, runbooks 124, computations 120, offline env/stdin 17, baseline/anchor 12. (Declared-remote defaults will hit most cases that have a destructive command.)

### 7. Subject file versions

- `internal/subject/subject.go` l.43-86 accepts 1.0-1.4 by repeated string comparisons (also l.46,52,58,69,72,76,81); steering needs >=1.2, live >=1.1.
- `version13.go`: `version13Shape` l.12 adds command `probe_opt_outs`, `refusal`, `rows`; live `must_not_run`, `destructive` (tools only); `version13Semantic` gates on "1.3"||"1.4" (l.59,135,173). `version14.go`: `version14Shape`, availability ~l.36, semantic l.69 (gates l.38,69). `declarations.go`. A "1.5" must touch each equality gate. Pattern for adding a field: `fields["offline"].item.fields["stdin"] = absent(named("QS7", str(1,4096)))`.
- Command shape `subject.go` ~l.442: {words, class safe|destructive|placeholder, writes bool|placeholder, exit_codes, byte_bound, budget_seconds}.
- `create.go` l.9 emits "1.4" with placeholders for facts, declared_count, seed, store, secret and live fields; `commands` is an empty array and create does not inspect the binary, so "a placeholder for each missing statement" (WR34) can only be a file-level placeholder or needs create to take commands.
- Existing destructive handling: offline `class: destructive` (plan.go l.404-418 and runbook skip); live `destructive` tool list and `must_not_run`, `remote_effect` none|writes, `remote_safe`.
- Spec folders are sealed; a 1.5 subject version and judge 1.1 need new folders. `internal/kitpath/kitpath.go` and `scripts/kitpath.txt` point at collection 1.5 / steering 1.2.

### Not checked
The steering path's use of standing beyond the rulebook literal; CODING_STANDARDS.md was only partly reviewed; CI timing.
