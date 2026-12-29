#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
ROOT="$PWD"
CURRENT_KIT_PATH=$(cat scripts/current-kitpath.txt)
OFFLINE_KIT_PATH=$(cat scripts/offline-kitpath.txt)
BASELINE_SCHEMA_KIT="$CURRENT_KIT_PATH"
STEERING_SCHEMA_KIT=$(cat scripts/steering-kitpath.txt)
STEP=preflight
# Never call fail() inside a subshell.
fail() { if [[ -n "${collection_tmp:-}" ]]; then rm -rf "$collection_tmp"; fi; trap - EXIT; echo "CHECK FAILED at step: $STEP ($1)" >&2; exit 1; }
trap 'status=$?; if (( status != 0 )); then echo "CHECK FAILED at step: $STEP (exit $status)" >&2; fi' EXIT
step() { STEP="$1"; echo "==> [$STEP] $2"; }
need() { command -v "$1" >/dev/null || fail "$1 not found on PATH"; }
PART="${CHECK_PART:-all}"
case "$PART" in all|corpus|kits|kits-1|kits-2|corpus-1|corpus-2|corpus-3) ;; *) echo "CHECK ERROR: unknown part '$PART'" >&2; exit 2 ;; esac
LIST_STEPS=0
if [[ "${1:-}" == --list-steps ]]; then LIST_STEPS=1; shift; fi
run_step() {
 local name="$1"; shift
 case "$name" in
   gate) [[ "$PART" == all && "${CHECK_SKIP_GATE:-0}" != 1 ]] || return 0 ;;
   build|collection-state|uv-deps) ;; # Shared prerequisites for kits and corpus.
   corpus-records) [[ "$PART" == all || "$PART" == corpus* ]] || return 0 ;;
   kit|judge-cases|current-judge-controls|current-judge-kit|current-conformance-kit|current-steering-kit|collection-legacy-kit-*|collection-validation|approved-tests) [[ "$PART" == all || "$PART" == kits || "$PART" == kits-1 ]] || return 0 ;;
   *) [[ "$PART" == all || "$PART" == kits || "$PART" == kits-2 ]] || return 0 ;;
 esac
 if [[ "$LIST_STEPS" == 1 && "$name" == collection-validation ]]; then
   printf '%s\n' collection-kit collection-schemas collection-controls cases
   return 0
 fi
 if [[ "$LIST_STEPS" == 1 ]]; then printf '%s\n' "$name"; return 0; fi
 [[ "${PQL_LIST_ONLY:-0}" != 1 ]] || { echo "list-only run tried to execute $name" >&2; exit 3; }
 "$@"
}

check_gate() {
step gate './gate.sh'
env -u GATE_PART ./gate.sh
}

check_uv_deps() {
step uv-deps 'prepare Python schema dependencies'
need uv
# Only this step may use the network; it fetches the pinned version only.
PYTHONDONTWRITEBYTECODE=1 uv run --with jsonschema==4.23.0 python -I -B -c 'import jsonschema, referencing'
}

check_build() {
step build 'build pql'
need go
GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local go build -o bin/pql ./cmd/pql
}

check_sealed_kit() {
(
 cd "$1"
 PYTHONDONTWRITEBYTECODE=1 python3 -I -B - <<'PY'
from pathlib import Path
import sys
expected = {line.split(None, 1)[1].lstrip('*') for line in Path('KIT.sha256').read_text().splitlines()}
import stat
actual = set()
bad = []
for p in Path('.').rglob('*'):
    name = str(p)
    mode = p.lstat().st_mode
    if stat.S_ISDIR(mode):
        if not any(p.iterdir()):
            actual.add(name)
    else:
        if name != 'KIT.sha256':
            actual.add(name)
        if not stat.S_ISREG(mode):
            bad.append(name)
for name in sorted(bad):
    print(f'not regular: {name}', file=sys.stderr)
for name in sorted(actual - expected):
    print(f'unlisted file: {name}', file=sys.stderr)
for name in sorted(expected - actual):
    print(f'missing file: {name}', file=sys.stderr)
sys.exit(bool(actual ^ expected or bad))
PY
 shasum -a 256 -c --quiet KIT.sha256
)
}

check_kit() {
step kit 'verify sealed kit'
need shasum
need python3
check_sealed_kit docs/specs/judge-1.0
}

check_current_judge_controls() {
step current-judge-controls "test current judge check controls"
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_current_judge.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-judge-switch.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_judge_switch.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_baseline_switch.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-result-switch.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_result_switch.py
}

check_current_judge_kit() {
step current-judge-kit 'verify current judge files, schemas and examples'
need git
need python3
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-current-judge.py "$ROOT/docs/specs/judge"
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with=jsonschema==4.23.0 python -I -B scripts/check-current-judge.py --schemas "$ROOT/docs/specs/judge"
}

check_judge_cases() {
step judge-cases 'run the judge cases with the normal binary'
GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local go test -run '^TestJudgeSelectedVersion$' -count=1 ./cmd/pql
GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local go build -o bin/pql ./cmd/pql
(
 current_judge_tmp=$(mktemp -d "${TMPDIR:-/tmp}/pql-current-judge.XXXXXX")
 [[ -n "$current_judge_tmp" ]] || exit 1
 trap 'rm -rf "$current_judge_tmp"' EXIT
 source scripts/kit-state.sh
 kit_state "$ROOT/docs/specs/judge" "$current_judge_tmp"
 check_sealed_kit "$COLLECTION_KIT"
 cd "$COLLECTION_KIT"
 JUDGE=$(python3 -I -B -c 'import shlex, sys; print(shlex.quote(sys.argv[1]))' "$ROOT/bin/pql")
 PYTHONDONTWRITEBYTECODE=1 uv run --offline --with=jsonschema==4.23.0 runner.py --judge "$JUDGE judge" --cases cases
)
}

check_current_conformance_kit() {
step current-conformance-kit 'verify current conformance tracked files'
need git
need python3
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-current-judge.py "$ROOT/$CURRENT_KIT_PATH"
}

check_current_steering_kit() {
step current-steering-kit 'verify current steering tracked files'
need git
need python3
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-current-judge.py "$ROOT/docs/specs/steering"
}

# Preserve sealed predecessors independently of the active kits.
check_legacy_kit() {
 local kit="$1"
 if [[ "$kit" == "$BASELINE_SCHEMA_KIT" || "$kit" == "$STEERING_SCHEMA_KIT" ]]; then return 0; fi
 step collection-legacy-kit-"${kit##*/}" "verify sealed kit $kit"
 check_sealed_kit "$kit"
}

check_collection_state() {
step collection-state 'prepare active collection kits'
collection_tmp=$(mktemp -d "${TMPDIR:-/tmp}/pql-active-kit.XXXXXX")
[[ -n "$collection_tmp" ]] || fail 'empty temporary path'
trap 'status=$?; rm -rf "$collection_tmp"; if (( status != 0 )); then echo "CHECK FAILED at step: $STEP (exit $status)" >&2; fi' EXIT
kit_families=()
kit_paths=()
kit_roots=()
kit_drafts=()
source scripts/kit-state.sh
# Read the list first: a process substitution would hide a missing kit.
active_kits "$ROOT" > "$collection_tmp/active-kits"
while read -r family kit_path <&3; do
if [[ "$PART" == corpus* && "$family" != conformance ]]; then continue; fi
mkdir "$collection_tmp/$family"
kit_state "$ROOT/$kit_path" "$collection_tmp/$family"
kit_families+=("$family")
kit_paths+=("$kit_path")
kit_roots+=("$COLLECTION_KIT")
kit_drafts+=("$COLLECTION_DRAFT")
if [[ "$family" == conformance ]]; then CONFORMANCE_KIT="$COLLECTION_KIT"; fi
done 3< "$collection_tmp/active-kits"
COLLECTION_KIT="$CONFORMANCE_KIT"
}

check_collection_validation() {
for ((kit_index=0; kit_index<${#kit_families[@]}; kit_index++)); do
family="${kit_families[$kit_index]}"
kit_path="${kit_paths[$kit_index]}"
COLLECTION_KIT="${kit_roots[$kit_index]}"
COLLECTION_DRAFT="${kit_drafts[$kit_index]}"
step collection-kit 'verify sealed collection kit'
(
 cd "$COLLECTION_KIT"
 PYTHONDONTWRITEBYTECODE=1 python3 -I -B - <<'PY'
from pathlib import Path
import sys
expected = {line.split(None, 1)[1].lstrip('*') for line in Path('KIT.sha256').read_text().splitlines()}
import stat
actual = set()
bad = []
for p in Path('.').rglob('*'):
    name = str(p)
    mode = p.lstat().st_mode
    if stat.S_ISDIR(mode):
        if not any(p.iterdir()):
            actual.add(name)
    else:
        if name != 'KIT.sha256':
            actual.add(name)
        if not stat.S_ISREG(mode):
            bad.append(name)
for name in sorted(bad):
    print(f'not regular: {name}', file=sys.stderr)
for name in sorted(actual - expected):
    print(f'unlisted file: {name}', file=sys.stderr)
for name in sorted(expected - actual):
    print(f'missing file: {name}', file=sys.stderr)
sys.exit(bool(actual ^ expected or bad))
PY
 shasum -a 256 -c --quiet KIT.sha256
 if [[ "${COLLECTION_DRAFT:-0}" != 1 ]]; then
 PYTHONDONTWRITEBYTECODE=1 python3 -I -B - <<'PYCODE'
from pathlib import Path
import sys
if 'Corpus: complete' not in Path('CASES.md').read_text().splitlines():
    sys.exit('collection corpus is not complete: missing Corpus: complete')
PYCODE
 fi
)
offline_schema_args=()
if [[ "$family" == conformance ]]; then offline_schema_args=(--offline-root "$ROOT/$OFFLINE_KIT_PATH"); fi
step collection-schemas "validate $family schemas and examples"
if [[ "$COLLECTION_DRAFT" == 1 ]]; then
 (
 cd "$ROOT/$kit_path"
 PYTHONDONTWRITEBYTECODE=1 uv run --offline --with=jsonschema==4.23.0 python -I -B runner.py --draft ${offline_schema_args[@]+"${offline_schema_args[@]}"}
 )
else
 (
 cd "$COLLECTION_KIT"
 PYTHONDONTWRITEBYTECODE=1 uv run --offline --with=jsonschema==4.23.0 python -I -B - <<'PYCODE'
from pathlib import Path
import sys
sys.path.insert(0, str(Path.cwd()))
from common import draft
sys.exit(draft(Path.cwd()))
PYCODE
 )
fi
step collection-controls "verify $family integrity and runner controls"
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-draft.py "$kit_path"
step cases "run $family judge-checked cases"
if [[ "$family" == steering ]]; then
 # The steering runner checks every case against its oracle and the real judge; a draft kit's run did so above.
 if [[ "$COLLECTION_DRAFT" == 1 ]]; then
  echo 'steering cases checked by the draft run'
 else
  (
  cd "$COLLECTION_KIT"
  PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B runner.py
  )
 fi
elif [[ -d "$COLLECTION_KIT/cases" ]]; then
 (
 cd "$COLLECTION_KIT"
 JUDGE="${ROOT//\'/\'\\\'\'}"
 PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B runner.py --cases cases --judge "'$JUDGE/bin/pql' judge"
 )
else
 fail "$family cases directory missing"
fi
done
step cases 'run sealed offline judge-checked cases'
GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local go test -count=1 -tags scripted ./internal/corpusrunner -run '^TestOfflineDifferenceInventory$'
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_complete_offline_judge_cases.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_offline_case_match.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/complete-offline-judge-cases.py --cases "$ROOT/$OFFLINE_KIT_PATH/cases" --out "$collection_tmp/offline-judge-cases" --differences "$ROOT/testdata/offline-legacy-differences.json"
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with=jsonschema==4.23.0 python -I -B "$ROOT/$CURRENT_KIT_PATH/runner.py" --schema-root "$CONFORMANCE_KIT" --cases "$collection_tmp/offline-judge-cases" --mode offline --judge "'$ROOT/bin/pql' judge"
COLLECTION_KIT="$CONFORMANCE_KIT"
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-draft.py docs/specs/conformance-collection-1.1
}

check_collection_draft() {
step collection-draft 'check active conformance draft'
if [[ "${kit_drafts[0]}" == 1 ]]; then
 (
 cd "$ROOT/${kit_paths[0]}"
 PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B runner.py --draft --offline-root "$ROOT/$OFFLINE_KIT_PATH"
 )
fi
}

check_live_coverage() {
step live-coverage 'report live corpus coverage and enforce complete marker'
coverage_flag=
if PYTHONDONTWRITEBYTECODE=1 python3 -I -B -c 'from pathlib import Path; import sys; sys.exit("Corpus: complete" not in Path(sys.argv[1]).read_text().splitlines())' "$COLLECTION_KIT/CASES.md"; then
 coverage_flag=--strict
fi
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/live-coverage.py ${coverage_flag:+"$coverage_flag"}
}

check_promotion_tests() {
step promotion-tests 'test promotion validation and conformance fixtures'
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_check_promotion.py
}

check_approved_tests() {
step approved-tests 'check approved rules and test approval validation'
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/check-approved.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_check_approved.py
# These Go tests skip in the gate, whose jobs have no jsonschema; here they must run.
PQL_REQUIRE_RECORDING_SCHEMA=1 GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local uv run --offline --with jsonschema==4.23.0 -- go test ./internal/ruleset ./internal/subject -run '^(TestVersionsAndPythonDigest|TestApprovalLifecycle|TestVersion15Declarations)$' -count=1 -timeout=10m
}

check_migration_tests() {
step migration-tests 'test collection migration and gate controls'
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_migrate_collection.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_collection_gate.py
}

check_recording_tests() {
step recording-tests 'test synthetic recording generator and checker'
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_check_inventory.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_current_collection_schemas.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_convert_offline_cases.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_record_offline.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/check-recordings.py --offline-recordings docs/specs/conformance/recordings
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_validate_corpus_records.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_generate_offline_differences.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_live_coverage.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_make_recordings.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_check_recordings.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_record.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_expected_outcomes.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_compare_recordings.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/check-recordings.py --tracked
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_masking_recordings.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_check_behaviour.py
}

check_steering_captures() {
step steering-captures 'check steering captures and test their guard'
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-steering-captures.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_check_steering_captures.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_compare_steering_smoke.py
}

check_steering_grade_scripts() {
step steering-grade-scripts 'test the steering grade comparison, extract and private scan scripts'
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_private_text_scan.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_compare_steering_grade.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_steering_extract.py
}

check_steering_oracle() {
step steering-oracle 'test the steering oracle against its vectors'
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_steering_oracle.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_steering_kit.py
}

check_engine_recording_schemas() {
step engine-recording-schemas 'validate engine-written recording sets and plans'
PQL_REQUIRE_RECORDING_SCHEMA=1 GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local uv run --offline --with jsonschema==4.23.0 -- go test -tags scripted ./cmd/pql -run '^(TestLiveWalkingScorecard|TestLiveWalkingScorecardEchoBaseURL|TestLiveSourceRealRelay)$' -count=1 -timeout=30m
PQL_REQUIRE_RECORDING_SCHEMA=1 GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local uv run --offline --with jsonschema==4.23.0 -- go test -tags scripted,necessity_test ./cmd/pql -run '^(TestLiveWalkingScorecard|TestLiveWalkingScorecardEchoBaseURL|TestLiveSourceRealRelay)$' -count=1 -timeout=30m
}

check_jcs_vectors() {
step jcs-vectors 'verify generated JCS vectors'
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_generate_jcs_vectors.py
}

check_ids_tests() {
step ids-tests 'test canonical JSON and collection check ids'
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_collection_ids.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_live_required.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_build_live_case.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_build_offline_15_cases.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_stated_plan.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_blind_derive.py
}

check_ratchet_prediction() {
step ratchet-prediction 'test the ratchet-set prediction script'
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_predict_ratchet.py
}

check_ratchet_prediction_file() {
step ratchet-prediction-file 'verify committed ratchet prediction'
(
 prediction_tmp=$(mktemp "${TMPDIR:-/tmp}/pql-prediction.XXXXXX")
 trap 'rm -f "$prediction_tmp"' EXIT
 PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/predict-ratchet.py --built scripts/ratchet/pr17.json --out "$prediction_tmp" >/dev/null
 cmp scripts/ratchet/pr17-prediction.json "$prediction_tmp"
)
}

check_behaviour() {
step behaviour 'validate behaviour schemas and agreement'
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/check-behaviour.py "$ROOT/$OFFLINE_KIT_PATH"
}

check_ids_cross_check() {
step ids-cross-check 'cross-check collection case ids and recordings'
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-case-ids.py --offline-only "$ROOT/$OFFLINE_KIT_PATH/cases"
}

check_outcomes() {
step outcomes 'cross-check collection case outcomes against recordings'
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_check_offline_probes.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-case-outcomes.py "$ROOT/$OFFLINE_KIT_PATH" "$ROOT/$OFFLINE_KIT_PATH/cases"
}

check_engine_baselines() {
step engine-baselines 'export and independently validate engine baselines'
(
 baseline_copies=$(mktemp -d "${TMPDIR:-/tmp}/pql-engine-baselines.XXXXXX")
 trap 'rm -rf "$baseline_copies"' EXIT
 PQL_BASELINE_EXPORTS="$baseline_copies" go test -tags scripted ./internal/grade -run '^(TestPR17Anchor|TestPR17AE19|TestPR17AE31|TestPR17AE33Lifecycle|TestPR17OutsideScopeList|TestPR17AnchorFaultOutput)$' -count=1
 PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/validate-engine-baselines.py --kit "$ROOT/$BASELINE_SCHEMA_KIT" --copies "$baseline_copies"
)
}

check_corpus_schema_controls() {
step corpus-schema-controls 'exercise schema validation with sealed examples'
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_corpus_schema.py
}

check_ratchet_audit_schema() {
step ratchet-audit-schema 'cross-check derivation audit labels'
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_ratchet_audit_schema.py
}

check_corpus_records() {
step corpus-records 'run scripted corpus and validate stored copies'
 [[ -s testdata/offline-legacy-differences.json ]] || fail 'offline difference inventory missing'
 GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local go test -count=1 -tags scripted ./internal/corpusrunner -run '^TestOfflineDifferenceInventory$'
for pending_file in internal/corpusrunner/pending.txt internal/corpusrunner/steering-pending.txt; do
 pending_count=$(awk 'NF && $1 !~ /^#/ {n++} END {print n+0}' "$pending_file")
 echo "$pending_file: $pending_count pending cases"
done
(
 corpus_copies=$(mktemp -d "${TMPDIR:-/tmp}/pql-corpus-records.XXXXXX")
 trap 'rm -rf "$corpus_copies"' EXIT
 mkdir -p "$corpus_copies/conformance" "$corpus_copies/steering"
 selection=()
 shard=()
 case "$PART" in
  corpus-1) selection=(-run '^TestLiveReplayCorpus$/^case_[0-9]*[024]$'); shard=(--shard live-a) ;;
  corpus-2) selection=(-run '^TestLiveReplayCorpus$/^case_[0-9]*[1356789]$'); shard=(--shard live-b) ;;
  corpus-3) selection=(-skip '^TestLiveReplayCorpus$'); shard=(--shard rest) ;;
 esac
 PQL_LIVE_CORPUS=1 PQL_CORPUS_COPIES="$corpus_copies/conformance" PQL_STEERING_CORPUS_COPIES="$corpus_copies/steering" GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local uv run --offline --with jsonschema==4.23.0 -- go test -count=1 -tags scripted ./internal/corpusrunner -timeout=45m ${selection[@]+"${selection[@]}"}
 PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/validate-corpus-records.py --kit "$COLLECTION_KIT" --offline-kit "$ROOT/$OFFLINE_KIT_PATH" --offline-differences "$ROOT/testdata/offline-legacy-differences.json" --pending internal/corpusrunner/pending.txt --copies "$corpus_copies/conformance" ${shard[@]+"${shard[@]}"}
 if [[ "$PART" == all || "$PART" == corpus || "$PART" == corpus-3 ]]; then
 PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B -m unittest discover -s scripts -p test_validate_steering_records.py
 PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/validate-steering-records.py --kit "$STEERING_SCHEMA_KIT" --pending internal/corpusrunner/steering-pending.txt --copies "$corpus_copies/steering"
 fi
)
}

check_export() {
step export 'export blind collection inputs and check for leaks'
(
 export_tmp=$(mktemp -d "${TMPDIR:-/tmp}/pql-export.XXXXXX")
 trap 'rm -rf "$export_tmp"' EXIT
 kit="$COLLECTION_KIT"
 PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/collection-export.py --kit "$kit" --offline-kit "$ROOT/$OFFLINE_KIT_PATH" --cases "$kit/cases" --cases "$ROOT/$OFFLINE_KIT_PATH/cases" --out "$export_tmp/out" --map "$export_tmp/map.json"
 PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/collection-export.py --check "$export_tmp/out" --cases "$kit/cases" --cases "$ROOT/$OFFLINE_KIT_PATH/cases" --kit "$kit" --offline-kit "$ROOT/$OFFLINE_KIT_PATH"
)
}

check_rule_growth() {
step rule-growth 'check rule and pending-case ratchets'
need python3
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-rule-growth.py
}

run_step gate check_gate
run_step build check_build
run_step uv-deps check_uv_deps
run_step current-judge-controls check_current_judge_controls
run_step kit check_kit
run_step judge-cases check_judge_cases
run_step current-judge-kit check_current_judge_kit
run_step collection-legacy-kit-1.0 check_legacy_kit docs/specs/conformance-collection-1.0
run_step collection-legacy-kit-1.1 check_legacy_kit docs/specs/conformance-collection-1.1
run_step collection-legacy-kit-1.2 check_legacy_kit docs/specs/conformance-collection-1.2
for legacy_kit in docs/specs/conformance-collection-1.3 docs/specs/conformance-collection-1.4 docs/specs/conformance-collection-1.5 docs/specs/steering-collection-1.0 docs/specs/steering-collection-1.1 docs/specs/steering-collection-1.2; do
 if [[ "$legacy_kit" == "$BASELINE_SCHEMA_KIT" || "$legacy_kit" == "$STEERING_SCHEMA_KIT" ]]; then continue; fi
 run_step collection-legacy-kit-"${legacy_kit##*/}" check_legacy_kit "$legacy_kit"
done
run_step current-conformance-kit check_current_conformance_kit
run_step current-steering-kit check_current_steering_kit
run_step collection-state check_collection_state
run_step collection-validation check_collection_validation
run_step collection-draft check_collection_draft
run_step live-coverage check_live_coverage
run_step promotion-tests check_promotion_tests
run_step approved-tests check_approved_tests
run_step migration-tests check_migration_tests
run_step recording-tests check_recording_tests
run_step steering-captures check_steering_captures
run_step steering-oracle check_steering_oracle
run_step steering-grade-scripts check_steering_grade_scripts
run_step engine-recording-schemas check_engine_recording_schemas
run_step jcs-vectors check_jcs_vectors
run_step ids-tests check_ids_tests
run_step ratchet-prediction check_ratchet_prediction
run_step ratchet-prediction-file check_ratchet_prediction_file
run_step behaviour check_behaviour
run_step ids-cross-check check_ids_cross_check
run_step outcomes check_outcomes
run_step engine-baselines check_engine_baselines
run_step corpus-schema-controls check_corpus_schema_controls
run_step ratchet-audit-schema check_ratchet_audit_schema
run_step corpus-records check_corpus_records
run_step export check_export
run_step rule-growth check_rule_growth
if [[ "$LIST_STEPS" == 0 ]]; then echo 'CHECK PASSED'; fi
