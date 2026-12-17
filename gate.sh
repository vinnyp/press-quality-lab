#!/usr/bin/env bash
# Go quality gate. Copy this file and staticcheck.conf into the Go project root
# (next to go.mod) and run:  ./gate.sh [--timeout SECONDS]
# Exit 0 = every step passed. Any other exit = the gate failed; the failing step
# is printed as "GATE FAILED at step: <name>".
#
# Network: none while running. Needed ONCE, to install the pinned tools:
#   GOBIN="$HOME/.gate-tools/go/bin" go install honnef.co/go/tools/cmd/staticcheck@v0.8.2
#   GOBIN="$HOME/.gate-tools/go/bin" go install github.com/kisielk/errcheck@v1.30.0
#   GOBIN="$HOME/.gate-tools/go/bin" go install github.com/nishanths/exhaustive/cmd/exhaustive@v0.17.1
# and (if the project has dependencies) `go mod download` once. The gate itself
# runs with GOPROXY=off and GOFLAGS=-mod=readonly, so a missing dependency fails
# loudly instead of reaching for the network.
unset PQL_CLAUDE_COMPAT || true
if [[ "${PQL_CLAUDE_COMPAT+x}" == x ]]; then
  echo "GATE ERROR: could not clear Claude compatibility opt in" >&2
  exit 2
fi

set -euo pipefail

PINNED_GO="go$(cat "$(dirname "$0")/.go-version")"
PINNED_STATICCHECK="v0.8.2"
PINNED_ERRCHECK="v1.30.0"
PINNED_EXHAUSTIVE="v0.17.1"

TOOLS_BIN="${GATE_TOOLS_BIN:-$HOME/.gate-tools/go/bin}"
# The limit catches a hung step; it is not a speed target. On the Linux CI
# runners the whole gate took 780 to 1240 s in early December 2026 as phase 5's
# live tests landed, varying by half between runs, so 2400 s leaves room for the
# rest of phase 5 without masking a hang.
LIMIT="${GATE_TIMEOUT_SECS:-2400}"
if [[ "${1:-}" == "--timeout" ]]; then LIMIT="${2:?--timeout needs seconds}"; shift 2; fi
[[ "$LIMIT" =~ ^[0-9]+$ ]] || { echo "GATE ERROR: timeout must be whole seconds, got '$LIMIT'" >&2; exit 2; }

PART="${GATE_PART:-all}"
case "$PART" in
  all|lint|test|test-scripted|test-necessity_test|test-scripted,necessity_test|test-steering-probe) ;;
  *) echo "GATE ERROR: unknown part '$PART'" >&2; exit 2 ;;
esac
LIST_STEPS=0
if [[ "${1:-}" == --list-steps ]]; then LIST_STEPS=1; shift; fi

# ---- whole-script time limit: re-run ourselves under timeout(1) ----
if [[ "$LIST_STEPS" == 0 && -z "${GATE_INNER:-}" ]]; then
  TO="$(command -v timeout || command -v gtimeout || true)"
  [[ -n "$TO" ]] || { echo "GATE ERROR: need timeout(1) or gtimeout(1) on PATH" >&2; exit 2; }
  rc=0
  GATE_INNER=1 GATE_TIMEOUT_SECS="$LIMIT" "$TO" -k 10 "$LIMIT" bash "$0" || rc=$?
  if [[ $rc -eq 124 || $rc -eq 137 ]]; then
    echo "GATE FAILED at step: timeout (whole-script limit ${LIMIT}s exceeded)" >&2
  fi
  exit "$rc"
fi
trap 'pkill -P $$ 2>/dev/null || true; exit 124' TERM

cd "$(dirname "$0")"
export GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local
export PATH="$TOOLS_BIN:$PATH"
[[ -f go.mod ]] || { echo "GATE FAILED at step: preflight (no go.mod next to gate.sh)" >&2; exit 1; }

STEP="preflight"
fail() { echo "GATE FAILED at step: $STEP${1:+ ($1)}" >&2; exit 1; }

step() { # step <name> <cmd...>
  STEP="$1"; shift
  local owner=lint
  case "$STEP" in test|test-*) owner="$STEP" ;; esac
  [[ "$PART" == all || "$PART" == "$owner" ]] || return 0
  if [[ "$LIST_STEPS" == 1 ]]; then printf '%s\n' "$STEP"; return 0; fi
  [[ "${PQL_LIST_ONLY:-0}" != 1 ]] || { echo "list-only run tried to execute $STEP" >&2; exit 3; }
  echo "==> [$STEP] $*"
  "$@" || fail "exit $?"
}

# ---- preflight: pinned versions (shared by every part) ----
if [[ "$LIST_STEPS" == 0 ]]; then
[[ "$(go env GOVERSION)" == "$PINNED_GO" ]] || fail "go is $(go env GOVERSION), need $PINNED_GO"
check_tool() { # check_tool <binary> <module path> <version>
  local bin path got
  bin="$(command -v "$1" || true)"
  [[ -n "$bin" ]] || fail "$1 not found on PATH or in $TOOLS_BIN; install it (see header)"
  got="$(go version -m "$bin" 2>/dev/null | awk -v m="$2" '$1=="mod" && $2==m {print $3}')"
  [[ "$got" == "$3" ]] || fail "$1 is '${got:-unknown}', need $3"
  echo "    tool ok: $1 $3"
}
check_tool staticcheck honnef.co/go/tools "$PINNED_STATICCHECK"
check_tool errcheck github.com/kisielk/errcheck "$PINNED_ERRCHECK"
check_tool exhaustive github.com/nishanths/exhaustive "$PINNED_EXHAUSTIVE"

fi

# ---- steps ----
step build go build ./...
step vet go vet ./...
# Checks come from staticcheck.conf (all checks except package-comment style).
step staticcheck staticcheck ./...
# Switches over enum-like constant types must list every constant. A default
# case does NOT count as covering missing constants (no -d flag).
step exhaustive exhaustive -check switch ./...
# Every returned error must be handled: no bare calls, no `_ =` discards,
# no unchecked type assertions.
step errcheck errcheck -blank -asserts ./...
step test go test -count=1 -timeout=20m ./...

# KTD7's one-grant renderer is available only with necessity_test.
# Keep readonly in every variant; never inherit a caller's tags or cgo setting.
export CGO_ENABLED=0
for tags in scripted necessity_test scripted,necessity_test; do
  step "vet-$tags" env GOFLAGS="-mod=readonly -tags=$tags" go vet ./...
  step "staticcheck-$tags" env GOFLAGS="-mod=readonly -tags=$tags" staticcheck ./...
  step "errcheck-$tags" env GOFLAGS="-mod=readonly" errcheck -tags "$tags" -blank -asserts ./...
  step "exhaustive-$tags" env GOFLAGS="-mod=readonly -tags=$tags" exhaustive -check switch ./...
  step "test-$tags" env GOFLAGS="-mod=readonly -tags=$tags" go test -count=1 -timeout=20m ./...
done

step vet-steering-probe go vet -tags=steering_probe ./...
step staticcheck-steering-probe staticcheck -tags=steering_probe ./...
step errcheck-steering-probe errcheck -tags steering_probe -blank -asserts ./...
test_steering_probe() (
  while IFS= read -r name; do
    unset "$name"
  done < <(compgen -e PQL_PROBE_)
  if env | grep '^PQL_PROBE_' > /dev/null; then
    echo "probe variables still set" >&2
    return 1
  fi
  go test -count=1 -tags=steering_probe ./internal/steeringprobe/...
)
# Tests are fake-backed and loopback-only; clear probe variables so the gate
# cannot enable paid trials or pass real credentials to the offline tests.
step test-steering-probe test_steering_probe

compile_evidence() {
  local tags="$1" out packages pkg index=0
  out="$(mktemp -d "${TMPDIR:-/tmp}/pql-evidence-compile.XXXXXX")" || return
  # The directory and every binary in it are created by this invocation.
  packages="$(GOOS=darwin GOARCH=arm64 GOFLAGS="-mod=readonly -tags=$tags" go list ./...)" || { rmdir "$out"; return 1; }
  for pkg in $packages; do
    if ! GOOS=darwin GOARCH=arm64 GOFLAGS="-mod=readonly -tags=$tags" go test -c -o "$out/$index.test" "$pkg"; then
      rm -rf "$out"
      return 1
    fi
    index=$((index + 1))
  done
  rm -rf "$out"
}
for tags in '' scripted necessity_test scripted,necessity_test; do
  label="${tags:-plain}"
  flags="-mod=readonly${tags:+ -tags=$tags}"
  step "darwin-build-$label" env GOOS=darwin GOARCH=arm64 GOFLAGS="$flags" go build ./...
  step "darwin-vet-$label" env GOOS=darwin GOARCH=arm64 GOFLAGS="$flags" go vet ./...
  step "darwin-staticcheck-$label" env GOOS=darwin GOARCH=arm64 GOFLAGS="$flags" staticcheck ./...
  step "darwin-errcheck-$label" env GOOS=darwin GOARCH=arm64 GOFLAGS="-mod=readonly" errcheck ${tags:+-tags=$tags} -blank -asserts ./...
  step "darwin-exhaustive-$label" env GOOS=darwin GOARCH=arm64 GOFLAGS="$flags" exhaustive -check switch ./...
  step "linux-vet-$label" env GOOS=linux GOARCH=amd64 GOFLAGS="$flags" go vet ./...
  step "linux-staticcheck-$label" env GOOS=linux GOARCH=amd64 GOFLAGS="$flags" staticcheck ./...
  step "linux-errcheck-$label" env GOOS=linux GOARCH=amd64 GOFLAGS="-mod=readonly" errcheck ${tags:+-tags=$tags} -blank -asserts ./...
  step "linux-exhaustive-$label" env GOOS=linux GOARCH=amd64 GOFLAGS="$flags" exhaustive -check switch ./...
  step "darwin-evidence-compile-$label" compile_evidence "${tags:+$tags,}macos_evidence"
done

step darwin-amd64-build env GOOS=darwin GOARCH=amd64 GOFLAGS=-mod=readonly go build ./...
step darwin-amd64-vet env GOOS=darwin GOARCH=amd64 GOFLAGS=-mod=readonly go vet ./...

if [[ "$LIST_STEPS" == 0 ]]; then
  if [[ "$PART" == all ]]; then echo "GATE PASSED"; else echo "GATE PASSED (part $PART)"; fi
fi
