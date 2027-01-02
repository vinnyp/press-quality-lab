package main

// job is one required go-test invocation. Selection and output-directory
// variables are deliberately absent: a worker supplies its own output paths.
type job struct {
	ID, Source, Command, Tags, Pattern string
	Packages                           []string
	Environment                        map[string]string
	UV                                 bool
}

var jobs = []job{
	{ID: "gate", Source: "gate.sh", Command: "step test go test -count=1 -timeout=30m ./...", Packages: []string{"./..."}},
	{ID: "gate_scripted", Source: "gate.sh", Command: `step "test-$tags" env GOFLAGS="-mod=readonly -tags=$tags" go test -count=1 -timeout=30m ./...`, Tags: "scripted", Packages: []string{"./..."}},
	{ID: "real_cases", Source: ".github/workflows/ci.yml", Command: "go test -tags real_cases ./cmd/pql -run '^TestRealCases' -count=1 -timeout=25m -v", Tags: "real_cases", Pattern: "^TestRealCases", Packages: []string{"./cmd/pql"}, Environment: map[string]string{"PQL_REAL_CASE_SUMMARY": "{work}/real-cases.json"}},
	{ID: "judge_version", Source: "check.sh", Command: "GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local go test -run '^TestJudgeSelectedVersion$' -count=1 ./cmd/pql", Pattern: "^TestJudgeSelectedVersion$", Packages: []string{"./cmd/pql"}},
	{ID: "recording_schema", Source: "check.sh", Command: "PQL_REQUIRE_RECORDING_SCHEMA=1 GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local uv run --offline --with jsonschema==4.23.0 -- go test ./internal/ruleset ./internal/subject -run '^(TestVersionsAndPythonDigest|TestApprovalLifecycle|TestVersion15Declarations)$' -count=1 -timeout=10m", Pattern: "^(TestVersionsAndPythonDigest|TestApprovalLifecycle|TestVersion15Declarations)$", Packages: []string{"./internal/ruleset", "./internal/subject"}, Environment: map[string]string{"PQL_REQUIRE_RECORDING_SCHEMA": "1"}, UV: true},
	{ID: "live_walking", Source: "check.sh", Command: "PQL_REQUIRE_RECORDING_SCHEMA=1 GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local uv run --offline --with jsonschema==4.23.0 -- go test -tags scripted ./cmd/pql -run '^(TestLiveWalkingScorecard|TestLiveWalkingScorecardEchoBaseURL|TestLiveSourceRealRelay)$' -count=1 -timeout=30m", Tags: "scripted", Pattern: "^(TestLiveWalkingScorecard|TestLiveWalkingScorecardEchoBaseURL|TestLiveSourceRealRelay)$", Packages: []string{"./cmd/pql"}, Environment: map[string]string{"PQL_REQUIRE_RECORDING_SCHEMA": "1"}, UV: true},
	{ID: "baselines", Source: "check.sh", Command: `PQL_BASELINE_EXPORTS="$baseline_copies" go test ./internal/grade -run '^(TestPR17Anchor|TestPR17AE19|TestPR17AE31|TestPR17AE33Lifecycle|TestPR17OutsideScopeList|TestPR17AnchorFaultOutput)$' -count=1`, Pattern: "^(TestPR17Anchor|TestPR17AE19|TestPR17AE31|TestPR17AE33Lifecycle|TestPR17OutsideScopeList|TestPR17AnchorFaultOutput)$", Packages: []string{"./internal/grade"}, Environment: map[string]string{"PQL_BASELINE_EXPORTS": "{work}/baselines"}},
	{ID: "corpus", Source: "check.sh", Command: `PQL_LIVE_CORPUS=1 PQL_CORPUS_COPIES="$corpus_copies/conformance" PQL_STEERING_CORPUS_COPIES="$corpus_copies/steering" GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local uv run --offline --with jsonschema==4.23.0 -- go test -count=1 -tags scripted ./internal/corpusrunner -timeout=45m ${selection[@]+"${selection[@]}"}`, Tags: "scripted", Packages: []string{"./internal/corpusrunner"}, Environment: map[string]string{"PQL_LIVE_CORPUS": "1", "PQL_CORPUS_COPIES": "{work}/corpus/conformance", "PQL_STEERING_CORPUS_COPIES": "{work}/corpus/steering"}, UV: true},
}
