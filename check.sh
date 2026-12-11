#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
ROOT="$PWD"
BASELINE_SCHEMA_KIT=docs/specs/conformance-collection-1.2
STEP=preflight
# Never call fail() inside a subshell.
fail() { if [[ -n "${collection_tmp:-}" ]]; then rm -rf "$collection_tmp"; fi; trap - EXIT; echo "CHECK FAILED at step: $STEP ($1)" >&2; exit 1; }
trap 'status=$?; if (( status != 0 )); then echo "CHECK FAILED at step: $STEP (exit $status)" >&2; fi' EXIT
step() { STEP="$1"; echo "==> [$STEP] $2"; }
need() { command -v "$1" >/dev/null || fail "$1 not found on PATH"; }
step gate './gate.sh'
./gate.sh
step build 'build pql'
need go
GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local go build -o bin/pql ./cmd/pql
step kit 'verify sealed kit'
need shasum
need python3
(
 cd docs/specs/judge-1.0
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
step judge-cases 'run published judge cases'
need uv
(
 cd docs/specs/judge-1.0
JUDGE="${ROOT//\'/\'\\\'\'}"
PYTHONDONTWRITEBYTECODE=1 uv run runner.py --judge "'$JUDGE/bin/pql' judge" --cases cases
)
# Preserve the sealed predecessor independently of the active kit.
step collection-legacy-kit 'verify sealed collection 1.0 digest'
(cd docs/specs/conformance-collection-1.0 && shasum -a 256 -c --quiet KIT.sha256)
step collection-legacy-kit 'verify sealed collection 1.1 digest'
(cd docs/specs/conformance-collection-1.1 && shasum -a 256 -c --quiet KIT.sha256)
collection_tmp=$(mktemp -d "${TMPDIR:-/tmp}/pql-active-kit.XXXXXX")
[[ -n "$collection_tmp" ]] || fail 'empty temporary path'
trap 'status=$?; rm -rf "$collection_tmp"; if (( status != 0 )); then echo "CHECK FAILED at step: $STEP (exit $status)" >&2; fi' EXIT
source scripts/kit-state.sh
while read -r family kit_path <&3; do
mkdir "$collection_tmp/$family"
kit_state "$ROOT/$kit_path" "$collection_tmp/$family"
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
step collection-schemas "validate $family schemas and examples"
if [[ "$COLLECTION_DRAFT" == 1 ]]; then
 (
 cd "$ROOT/$kit_path"
 PYTHONDONTWRITEBYTECODE=1 uv run --with jsonschema==4.23.0 python -I -B runner.py --draft
 )
else
 (
 cd "$COLLECTION_KIT"
 PYTHONDONTWRITEBYTECODE=1 uv run --with jsonschema==4.23.0 python -I -B - <<'PYCODE'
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
if [[ -d "$COLLECTION_KIT/cases" ]]; then
 (
 cd "$COLLECTION_KIT"
 JUDGE="${ROOT//\'/\'\\\'\'}"
 PYTHONDONTWRITEBYTECODE=1 uv run --with jsonschema==4.23.0 python -I -B runner.py --cases cases --judge "'$JUDGE/bin/pql' judge"
 )
else
 echo 'no cases yet'
fi
if [[ "$family" == conformance ]]; then CONFORMANCE_KIT="$COLLECTION_KIT"; fi
done 3< <(active_kits "$ROOT")
COLLECTION_KIT="$CONFORMANCE_KIT"
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-draft.py docs/specs/conformance-collection-1.1
step live-coverage 'report live corpus coverage and enforce complete marker'
coverage_flag=
if PYTHONDONTWRITEBYTECODE=1 python3 -I -B -c 'from pathlib import Path; import sys; sys.exit("Corpus: complete" not in Path("docs/specs/conformance-collection-1.2/CASES.md").read_text().splitlines())'; then
 coverage_flag=--strict
fi
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/live-coverage.py ${coverage_flag:+"$coverage_flag"}
step promotion-tests 'test promotion validation and conformance fixtures'
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_check_promotion.py
step migration-tests 'test collection migration and gate controls'
PYTHONDONTWRITEBYTECODE=1 uv run --with jsonschema==4.23.0 python -I -B scripts/test_migrate_collection.py
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_collection_gate.py
step recording-tests 'test synthetic recording generator and checker'
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_make_recordings.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_check_recordings.py
step engine-recording-schemas 'validate engine-written recording sets and plans'
PQL_REQUIRE_RECORDING_SCHEMA=1 GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local uv run --offline --with jsonschema==4.23.0 -- go test -tags scripted ./cmd/pql -run '^(TestLiveWalkingScorecard|TestLiveWalkingScorecardEchoBaseURL|TestLiveSourceRealRelay)$' -count=1 -timeout=30m
step jcs-vectors 'verify generated JCS vectors'
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_generate_jcs_vectors.py
step ids-tests 'test canonical JSON and collection check ids'
PYTHONDONTWRITEBYTECODE=1 uv run --with jsonschema==4.23.0 python -I -B scripts/test_collection_ids.py
PYTHONDONTWRITEBYTECODE=1 uv run --with jsonschema==4.23.0 python -I -B scripts/test_live_required.py
PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_build_live_case.py
PYTHONDONTWRITEBYTECODE=1 uv run --with jsonschema==4.23.0 python -I -B scripts/test_stated_plan.py
step ratchet-prediction 'test the ratchet-set prediction script'
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_predict_ratchet.py
step ratchet-prediction-file 'verify committed ratchet prediction'
(
 prediction_tmp=$(mktemp "${TMPDIR:-/tmp}/pql-prediction.XXXXXX")
 trap 'rm -f "$prediction_tmp"' EXIT
 PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/predict-ratchet.py --built scripts/ratchet/pr17.json --out "$prediction_tmp" >/dev/null
 cmp scripts/ratchet/pr17-prediction.json "$prediction_tmp"
)
step behaviour 'validate behaviour schemas and agreement'
PYTHONDONTWRITEBYTECODE=1 uv run --with jsonschema==4.23.0 python -I -B scripts/check-behaviour.py "$COLLECTION_KIT"
step ids-cross-check 'cross-check collection case ids and recordings'
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-case-ids.py "$COLLECTION_KIT/cases"
step outcomes 'cross-check collection case outcomes against recordings'
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-case-outcomes.py "$COLLECTION_KIT" "$COLLECTION_KIT/cases"
step engine-baselines 'export and independently validate engine baselines'
(
 baseline_copies=$(mktemp -d "${TMPDIR:-/tmp}/pql-engine-baselines.XXXXXX")
 trap 'rm -rf "$baseline_copies"' EXIT
 PQL_BASELINE_EXPORTS="$baseline_copies" go test -tags scripted ./internal/grade -run '^(TestPR17Anchor|TestPR17AE19|TestPR17AE31|TestPR17AE33Lifecycle|TestPR17OutsideScopeList|TestPR17AnchorFaultOutput)$' -count=1
 PYTHONDONTWRITEBYTECODE=1 uv run --with jsonschema==4.23.0 python -I -B scripts/validate-engine-baselines.py --kit "$ROOT/$BASELINE_SCHEMA_KIT" --copies "$baseline_copies"
)
step corpus-schema-controls 'exercise schema validation with sealed examples'
PYTHONDONTWRITEBYTECODE=1 uv run --with jsonschema==4.23.0 python -I -B scripts/test_corpus_schema.py
step ratchet-audit-schema 'cross-check derivation audit labels'
PYTHONDONTWRITEBYTECODE=1 uv run --with jsonschema==4.23.0 python -I -B scripts/test_ratchet_audit_schema.py
step corpus-records 'run scripted corpus and validate stored copies'
(
 corpus_copies=$(mktemp -d "${TMPDIR:-/tmp}/pql-corpus-records.XXXXXX")
 trap 'rm -rf "$corpus_copies"' EXIT
 PQL_LIVE_CORPUS=1 PQL_CORPUS_COPIES="$corpus_copies" GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local uv run --offline --with jsonschema==4.23.0 -- go test -count=1 -tags scripted ./internal/corpusrunner -timeout=45m
 PYTHONDONTWRITEBYTECODE=1 uv run --with jsonschema==4.23.0 python -I -B scripts/validate-corpus-records.py --kit "$COLLECTION_KIT" --pending internal/corpusrunner/pending.txt --copies "$corpus_copies"
)
step export 'export blind collection inputs and check for leaks'
(
 export_tmp=$(mktemp -d "${TMPDIR:-/tmp}/pql-export.XXXXXX")
 trap 'rm -rf "$export_tmp"' EXIT
 kit="$COLLECTION_KIT"
 PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/collection-export.py --kit "$kit" --cases "$kit/cases" --out "$export_tmp/out" --map "$export_tmp/map.json"
 PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/collection-export.py --check "$export_tmp/out" --cases "$kit/cases" --kit "$kit"
)
step rule-growth 'check rule and pending-case ratchets'
need python3
PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-rule-growth.py
echo 'CHECK PASSED'
