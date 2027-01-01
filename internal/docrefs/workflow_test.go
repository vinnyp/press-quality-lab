package docrefs

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// ciWorkflowProblems accepts the small, indentation-based YAML dialect used by
// ci.yml. Exact expressions keep push runs outside draft and cancellation rules.
func ciWorkflowProblems(text string) []string {
	var problems []string
	fields := map[string][]string{}
	section, event, job := "", "", ""
	step := 0
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if section == "jobs" && indent >= 6 {
			if indent == 6 && strings.HasPrefix(trimmed, "- ") {
				step++
			}
			fields["job."+job+".body"] = append(fields["job."+job+".body"], line)
			if step == 0 {
				fields["job."+job+".strategy body"] = append(fields["job."+job+".strategy body"], line)
			}
			if step == 1 {
				fields["job."+job+".first step"] = append(fields["job."+job+".first step"], line)
			}
		}
		// A flow-mapping step hides its keys from this line-based check.
		if section == "jobs" && indent == 6 && strings.HasPrefix(trimmed, "- {") {
			problems = append(problems, "step flow mapping "+job)
		}
		key, value, found := strings.Cut(trimmed, ":")
		if !found {
			continue
		}
		value = strings.TrimSpace(value)
		// Compare the key as YAML reads it: without the list dash, spaces or quotes.
		plainKey := strings.Trim(strings.TrimSpace(strings.TrimPrefix(key, "- ")), `"'`)
		if section == "jobs" && (job == "real-cases-part" || job == "real-cases") && plainKey == "uses" && !regexp.MustCompile(`^[^\s@]+@[0-9a-f]{40}\s+# v\S+$`).MatchString(value) {
			problems = append(problems, "action pin "+job)
		}
		if section == "jobs" && step > 0 && indent >= 6 && plainKey == "continue-on-error" {
			problems = append(problems, "step continue-on-error "+job)
		}
		// Only the pinned draft-refusal step (the first) may carry a step-level if,
		// whether it is written "- if:" or as a later key of the step.
		if section == "jobs" && step > 1 && (indent == 6 || indent == 8) && plainKey == "if" {
			problems = append(problems, "step if "+job)
		}
		if indent == 0 {
			switch key {
			case "name", "on", "concurrency", "permissions", "jobs":
			default:
				problems = append(problems, "top-level key "+key)
			}
			section, event, job = key, "", ""
			fields[key] = append(fields[key], value)
			continue
		}
		switch section {
		case "on":
			if indent == 2 {
				event = key
				fields["event"] = append(fields["event"], key)
				fields["event."+key] = append(fields["event."+key], value)
			} else {
				fields["event."+event+"."+key] = append(fields["event."+event+"."+key], value)
			}
		case "concurrency":
			fields["concurrency."+key] = append(fields["concurrency."+key], value)
		case "jobs":
			if indent == 2 {
				job = key
				step = 0
				fields["job"] = append(fields["job"], job)
			} else if indent == 4 {
				switch key {
				case "runs-on", "timeout-minutes", "strategy", "needs", "if", "steps", "concurrency", "continue-on-error", "defaults":
				default:
					problems = append(problems, "job key "+job)
				}
				fields["job."+job+"."+key] = append(fields["job."+job+"."+key], value)
			}
		}
	}
	equal := func(key string, want ...string) bool {
		return reflect.DeepEqual(fields[key], want)
	}
	if !equal("on", "") || !equal("event", "pull_request", "push") ||
		!equal("event.pull_request", "") || !equal("event.push", "") {
		problems = append(problems, "events")
	}
	if !equal("event.push.branches", "[main]") {
		problems = append(problems, "main branch")
	}
	if !equal("event.pull_request.types", "[opened, synchronize, reopened, ready_for_review]") {
		problems = append(problems, "activities")
	}
	// Other event filters could prevent a ready pull request or main push running.
	for key := range fields {
		if strings.HasPrefix(key, "event.push.") && key != "event.push.branches" ||
			strings.HasPrefix(key, "event.pull_request.") && key != "event.pull_request.types" {
			problems = append(problems, "event filters")
			break
		}
	}
	if !equal("jobs", "") || !equal("job", "gate-part", "cases-part", "gate", "cases", "race", "real-cases-part", "real-cases", "scan") {
		problems = append(problems, "jobs")
	}
	for job, run := range map[string]string{
		"gate-part":  `GATE_PART="${{ matrix.part }}" ./gate.sh`,
		"cases-part": `CHECK_SKIP_GATE=1 CHECK_PART="${{ matrix.part }}" ./check.sh`,
	} {
		body := strings.Join(fields["job."+job+".body"], "\n")
		if strings.Count(body+"\n", "      - run: "+run+"\n") != 1 {
			problems = append(problems, "job run "+job)
		}
	}
	if !regexp.MustCompile(`(?m)^(?:      - |        )uses: actions/checkout@[^\n]+\n        with:\n          fetch-depth: 0\n          persist-credentials: false$`).MatchString(strings.Join(fields["job.cases-part.body"], "\n")) {
		problems = append(problems, "cases checkout history")
	}
	// The race job is advisory: nothing requires it, and it must still fail red.
	raceBody := strings.Join(fields["job.race.body"], "\n") + "\n"
	if !equal("job.race.needs") || strings.Count(raceBody, raceSteps) != 1 {
		problems = append(problems, "job race")
	}
	if !equal("job.real-cases-part.needs") || !equal("job.real-cases-part.runs-on", "ubuntu-24.04") || !equal("job.real-cases-part.timeout-minutes", "30") {
		problems = append(problems, "job real-cases-part")
	}
	for job, tail := range map[string]string{"real-cases-part": realCasesPartSteps, "real-cases": realCasesSteps} {
		body := strings.Join(fields["job."+job+".body"], "\n") + "\n"
		if !strings.HasSuffix(body, tail) {
			problems = append(problems, "job steps "+job)
		}
	}
	if !equal("job.real-cases.needs", "[real-cases-part]") || !equal("job.real-cases.if", "always()") || !equal("job.real-cases.runs-on", "ubuntu-24.04") || !equal("job.real-cases.timeout-minutes", "30") {
		problems = append(problems, "job aggregate real-cases")
	}

	// Exact spellings are required on purpose.
	for _, job := range fields["job"] {
		for _, key := range []string{"concurrency", "continue-on-error", "defaults"} {
			if !equal("job." + job + "." + key) {
				problems = append(problems, "job "+key+" "+job)
			}
		}
		if job == "gate-part" || job == "cases-part" || job == "race" || job == "real-cases-part" {
			matrix := []string{
				"      fail-fast: false",
				"      matrix:",
				"        part: [lint, test, test-scripted]",
			}
			if job == "cases-part" {
				matrix[2] = "        part: [kits-1, kits-2, kits-3, corpus-1, corpus-2, corpus-3, corpus-4]"
			}
			if job == "real-cases-part" {
				matrix[2] = "        part: [1, 2, 3, 4]"
			}
			if job == "race" {
				matrix[2] = "        part: [internal, cmd-scripted, cmd-released]"
			}
			body := fields["job."+job+".strategy body"]
			if !equal("job."+job+".strategy", "") || !reflect.DeepEqual(body, matrix) {
				problems = append(problems, "job strategy "+job)
			}
		} else if !equal("job." + job + ".strategy") {
			problems = append(problems, "job strategy "+job)
		}
		aggregate := job == "gate" || job == "cases"
		if aggregate {
			if !equal("job."+job+".if", "always()") {
				problems = append(problems, "job if "+job)
			}
			needs, result := "[gate-part]", "        env:\n          RESULT_0: ${{ needs.gate-part.result }}\n        run: '[[ \"$RESULT_0\" == success ]]'"
			if job == "cases" {
				needs = "[cases-part, real-cases]"
				result = "        env:\n          RESULT_0: ${{ needs.cases-part.result }}\n          RESULT_1: ${{ needs.real-cases.result }}\n        run: '[[ \"$RESULT_0\" == success && \"$RESULT_1\" == success ]]'"
			}
			if !equal("job."+job+".needs", needs) {
				problems = append(problems, "job needs "+job)
			}
			body := strings.Join(fields["job."+job+".body"], "\n")
			if !strings.HasSuffix(body, "      - name: Require every part to succeed\n"+result) {
				problems = append(problems, "job result "+job)
			}
		} else if job != "real-cases" && !equal("job."+job+".if") {
			problems = append(problems, "job if "+job)
		}
		if !equal("job."+job+".first step",
			"      - name: Refuse a draft pull request",
			"        if: github.event_name == 'pull_request' && github.event.pull_request.draft",
			"        run: |",
			"          echo \"draft: not evaluated; mark the pull request ready for review to run CI\"",
			"          exit 1") {
			problems = append(problems, "draft refusal "+job)
		}
	}
	if !equal("concurrency", "") ||
		!equal("concurrency.group", "ci-${{ github.event.pull_request.number || github.sha }}") {
		problems = append(problems, "concurrency group")
	}
	if !equal("concurrency.cancel-in-progress", "${{ github.event_name == 'pull_request' }}") {
		problems = append(problems, "cancellation")
	}
	return problems
}

// raceSteps is the exact text of the race job's steps after the draft refusal,
// checkout and setup-go (the module download and the one race step). It pins
// CGO_ENABLED, the matrix part variable, and the whole run script: every
// go test line with -race, its GOFLAGS and tags, and the end of each line, so
// "|| true", "; true", a dropped -race or a dropped tag fails the check. The
// job's strategy lines are pinned separately, and the generic checks forbid
// needs, continue-on-error and a step-level if on it.
const raceSteps = `      - run: go mod download
      - name: Race detector
        env:
          CGO_ENABLED: "1"
          RACE_PART: ${{ matrix.part }}
        run: |
          case "$RACE_PART" in
            internal)
              GOFLAGS="-mod=readonly -tags=scripted" go test -race -count=1 -timeout=30m ./internal/steering/... ./internal/agent/... ./internal/gateway/... ./internal/gatewaywire/... ./internal/throwaway/... ./internal/mcp/... ./internal/unconfined/... ./internal/corpusrunner/...
              ;;
            cmd-scripted)
              GOFLAGS="-mod=readonly -tags=scripted" go test -race -count=1 -timeout=30m -run 'Steering|Gateway|Trial|Claude|Launch|LiveTranscript|LoweredRelay' ./cmd/pql/
              ;;
            cmd-released)
              GOFLAGS="-mod=readonly" go test -race -count=1 -timeout=30m -run 'Steering|Gateway|Trial|Claude|Launch|LiveTranscript|LoweredRelay' ./cmd/pql/
              ;;
            *)
              echo "unknown race part: $RACE_PART" >&2; exit 1
              ;;
          esac
`

func ciWorkflow(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../.github/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCIWorkflow(t *testing.T) {
	if got := ciWorkflowProblems(ciWorkflow(t)); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestCIWorkflowControls(t *testing.T) {
	text := ciWorkflow(t)
	if got := ciWorkflowProblems(text); len(got) != 0 {
		t.Fatal(got)
	}
	for _, job := range []string{"gate-part", "cases-part", "gate", "cases", "race", "real-cases-part", "real-cases", "scan"} {
		start := strings.Index(text, "  "+job+":\n")
		end := len(text)
		if next := regexp.MustCompile("\n  [^ ]").FindStringIndex(text[start+1:]); next != nil {
			end = start + 1 + next[0]
		}
		body := text[start:end]
		for _, tc := range []struct{ name, old, replacement, problem string }{
			{"step continue-on-error", "          exit 1", "          exit 1\n        continue-on-error: true", "step continue-on-error "},
			{"unknown_job_key", "    steps:", "    unknown: true\n    steps:", "job key "},
			{"job defaults", "    steps:", "    defaults: {run: {shell: \"true {0}\"}}\n    steps:", "job defaults "},
			{"job if", "    steps:", "    if: false\n    steps:", "job if "},
			{"job concurrency", "    steps:", "    concurrency: ci\n    steps:", "job concurrency "},
			{"job continue-on-error", "    steps:", "    continue-on-error: true\n    steps:", "job continue-on-error "},
			{"first step", "    steps:\n", "    steps:\n      - run: echo before refusal\n", "draft refusal "},
			{"name", "Refuse a draft pull request", "Allow a draft pull request", "draft refusal "},
			{"condition", "github.event_name == 'pull_request' && github.event.pull_request.draft", "github.event.pull_request.draft", "draft refusal "},
			{"run", "github.event.pull_request.draft\n        run: |", "github.event.pull_request.draft\n        shell: |", "draft refusal "},
			{"message", "draft: not evaluated;", "draft: evaluated;", "draft refusal "},
			{"exit", "          exit 1", "          exit 0", "draft refusal "},
		} {
			t.Run(strings.NewReplacer("-", "_", " ", "_").Replace(job+"/"+tc.name), func(t *testing.T) {
				if strings.Count(body, tc.old) != 1 {
					t.Fatalf("mutation anchor occurs %d times", strings.Count(body, tc.old))
				}
				mutated := text[:start] + strings.Replace(body, tc.old, tc.replacement, 1) + text[end:]
				want := []string{tc.problem + job}
				if tc.name == "step continue-on-error" {
					want = append(want, "draft refusal "+job)
				}
				if job == "real-cases" && tc.name == "job if" {
					want = []string{"job aggregate real-cases"}
				}
				if tc.name == "first step" {
					// The inserted step becomes the first, so the real refusal step
					// is then a later step carrying an if.
					want = []string{"step if " + job, "draft refusal " + job}
				}
				if got := ciWorkflowProblems(mutated); !reflect.DeepEqual(got, want) {
					t.Fatalf("got %v, want %v", got, want)
				}
			})
		}
	}
	for _, tc := range []struct{ name, old, replacement, problem string }{

		{"gate command", `GATE_PART="${{ matrix.part }}" ./gate.sh`, "true", "job run gate-part"},
		{"cases_command", `CHECK_SKIP_GATE=1 CHECK_PART="${{ matrix.part }}" ./check.sh`, "true", "job run cases-part"},
		{"cases_tags_absent", "          fetch-depth: 0\n          persist-credentials: false\n      - uses: actions/setup-go@", "          fetch-depth: 1\n          persist-credentials: false\n      - uses: actions/setup-go@", "cases checkout history"},
		{"cases_history_depth_missing", "          fetch-depth: 0\n          persist-credentials: false\n      - uses: actions/setup-go@", "          persist-credentials: false\n      - uses: actions/setup-go@", "cases checkout history"},
		{"cases_matrix_kits3_absent", "kits-2, kits-3, corpus-1", "kits-2, corpus-1", "job strategy cases-part"},
		{"cases_matrix_corpus4_absent", "corpus-3, corpus-4]", "corpus-3]", "job strategy cases-part"},
		{"cases_matrix_part_absent", "part: [kits-1, kits-2,", "part: [kits-1,", "job strategy cases-part"},
		{"matrix_part_absent", "part: [lint, test,", "part: [lint,", "job strategy gate-part"},
		{"gate_fail_fast", "  gate-part:\n    timeout-minutes: 60\n    strategy:\n      fail-fast: false", "  gate-part:\n    timeout-minutes: 60\n    strategy:\n      fail-fast: true", "job strategy gate-part"},
		{"cases_fail_fast", "  cases-part:\n    timeout-minutes: 60\n    strategy:\n      fail-fast: false", "  cases-part:\n    timeout-minutes: 60\n    strategy:\n      fail-fast: true", "job strategy cases-part"},
		{"race_cgo_off", "          CGO_ENABLED: \"1\"\n          RACE_PART", "          CGO_ENABLED: \"0\"\n          RACE_PART", "job race"},
		{"race_flag_dropped", "-tags=scripted\" go test -race -count=1 -timeout=30m ./internal/steering/...", "-tags=scripted\" go test -count=1 -timeout=30m ./internal/steering/...", "job race"},
		{"race_or_true", "./internal/corpusrunner/...\n", "./internal/corpusrunner/... || true\n", "job race"},
		{"race_semicolon_true", "LoweredRelay' ./cmd/pql/\n              ;;\n            cmd-released", "LoweredRelay' ./cmd/pql/; true\n              ;;\n            cmd-released", "job race"},
		{"race_tag_dropped", "GOFLAGS=\"-mod=readonly -tags=scripted\" go test -race -count=1 -timeout=30m ./internal/steering/...", "GOFLAGS=\"-mod=readonly\" go test -race -count=1 -timeout=30m ./internal/steering/...", "job race"},
		{"race_step_if", "      - name: Race detector\n", "      - name: Race detector\n        if: false\n", "step if race"},
		{"race_part_dropped", "part: [internal, cmd-scripted, cmd-released]", "part: [internal, cmd-scripted]", "job strategy race"},
		{"race_fail_fast", "  race:\n    timeout-minutes: 60\n    strategy:\n      fail-fast: false", "  race:\n    timeout-minutes: 60\n    strategy:\n      fail-fast: true", "job strategy race"},
		{"race_required_by_gate", "    needs: [gate-part]", "    needs: [gate-part, race]", "job needs gate"},
		{"race_gets_needs", "  race:\n    timeout-minutes: 60\n", "  race:\n    needs: [gate-part]\n    timeout-minutes: 60\n", "job race"},
		{"workflow defaults", "name: ci\n", "name: ci\ndefaults: {run: {shell: \"true {0}\"}}\n", "top-level key defaults"},
		{"unknown top-level key", "name: ci\n", "name: ci\nunknown: true\n", "top-level key unknown"},
		{"extra event", "on:\n", "on:\n  pull_request_target:\n", "events"},
		{"missing push", "  push:\n    branches: [main]\n", "", "events"},
		{"other branch", "branches: [main]", "branches: [other]", "main branch"},
		{"ready absent", ", ready_for_review]", "]", "activities"},
		{"synchronize absent", "opened, synchronize,", "opened,", "activities"},
		{"filter", "  push:\n", "  push:\n    paths: [docs/**]\n", "event filters"},
		{"group per commit", "github.event.pull_request.number || github.sha", "github.sha", "concurrency group"},
		{"cancel push", "cancel-in-progress: ${{ github.event_name == 'pull_request' }}", "cancel-in-progress: true", "cancellation"},
		{"cancel wrong event", "cancel-in-progress: ${{ github.event_name == 'pull_request' }}", "cancel-in-progress: ${{ github.event_name == 'push' }}", "cancellation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if strings.Count(text, tc.old) != 1 {
				t.Fatalf("mutation anchor occurs %d times", strings.Count(text, tc.old))
			}
			mutated := strings.Replace(text, tc.old, tc.replacement, 1)
			want := []string{tc.problem}
			if tc.name == "missing push" {
				want = []string{"events", "main branch"}
			}
			if tc.name == "race_step_if" {
				want = []string{"step if race", "job race"}
			}
			if got := ciWorkflowProblems(mutated); !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v, want %v", got, want)
			}
		})
	}
}

// A step-level if written after the step's other keys must be caught on every
// job, so a required check's real step cannot be skipped.
func TestCIStepIfControls(t *testing.T) {
	text := ciWorkflow(t)
	for _, job := range []string{"gate-part", "cases-part", "race", "scan"} {
		start := strings.Index(text, "  "+job+":\n")
		end := len(text)
		if next := regexp.MustCompile("\n  [^ ]").FindStringIndex(text[start+1:]); next != nil {
			end = start + 1 + next[0]
		}
		body := text[start:end]
		for _, tc := range []struct{ name, old, replacement, problem string }{
			{"after_with", "          persist-credentials: false\n", "          persist-credentials: false\n        if: false\n", "step if "},
			{"leading_key", "      - uses: actions/checkout@", "      - if: false\n        uses: actions/checkout@", "step if "},
			{"double_quoted", "          persist-credentials: false\n", "          persist-credentials: false\n        \"if\": false\n", "step if "},
			{"single_quoted", "          persist-credentials: false\n", "          persist-credentials: false\n        'if': false\n", "step if "},
			{"space_before_colon", "          persist-credentials: false\n", "          persist-credentials: false\n        if : false\n", "step if "},
			{"quoted_continue_on_error", "          persist-credentials: false\n", "          persist-credentials: false\n        \"continue-on-error\": true\n", "step continue-on-error "},
			{"flow_mapping_step", "      - uses: actions/checkout@", "      - {name: x, if: false, run: echo}\n      - uses: actions/checkout@", "step flow mapping "},
		} {
			t.Run(job+"/"+tc.name, func(t *testing.T) {
				if strings.Count(body, tc.old) != 1 {
					t.Fatalf("mutation anchor occurs %d times", strings.Count(body, tc.old))
				}
				mutated := text[:start] + strings.Replace(body, tc.old, tc.replacement, 1) + text[end:]
				if got := ciWorkflowProblems(mutated); !reflect.DeepEqual(got, []string{tc.problem + job}) {
					t.Fatalf("got %v, want %v", got, []string{tc.problem + job})
				}
			})
		}
	}
}

func TestCIStepIfAfterRun(t *testing.T) {
	text := ciWorkflow(t)
	for _, tc := range []struct{ job, anchor string }{
		{"gate-part", "./gate.sh\n"},
		{"cases-part", "./check.sh\n"},
	} {
		t.Run(tc.job, func(t *testing.T) {
			if strings.Count(text, tc.anchor) != 1 {
				t.Fatalf("mutation anchor occurs %d times", strings.Count(text, tc.anchor))
			}
			mutated := strings.Replace(text, tc.anchor, tc.anchor+"        if: false\n", 1)
			if got := ciWorkflowProblems(mutated); !reflect.DeepEqual(got, []string{"step if " + tc.job}) {
				t.Fatalf("got %v", got)
			}
		})
	}
}

func TestCIAggregateControls(t *testing.T) {
	text := ciWorkflow(t)
	if got := ciWorkflowProblems(text); len(got) != 0 {
		t.Fatal(got)
	}
	for _, job := range []string{"gate", "cases"} {
		start := strings.Index(text, "  "+job+":\n")
		end := len(text)
		if next := regexp.MustCompile("\n  [^ ]").FindStringIndex(text[start+1:]); next != nil {
			end = start + 1 + next[0]
		}
		body := text[start:end]
		for _, tc := range []struct{ name, old, replacement, problem string }{
			{"missing_always", "    if: always()\n", "", "job if "},
			{"missing_result", "        run: '[[ ", "        run: 'true # [[ ", "job result "},
			{"missing_needs", "    needs: [", "    needs: [] # [", "job needs "},
		} {
			t.Run(strings.NewReplacer("-", "_", " ", "_").Replace(job+"/"+tc.name), func(t *testing.T) {
				if strings.Count(body, tc.old) != 1 {
					t.Fatal("mutation anchor")
				}
				mutated := text[:start] + strings.Replace(body, tc.old, tc.replacement, 1) + text[end:]
				if got := ciWorkflowProblems(mutated); !reflect.DeepEqual(got, []string{tc.problem + job}) {
					t.Fatalf("got %v, want %v", got, []string{tc.problem + job})
				}
			})
		}
	}
}

func workflowSafetyProblems(_ string, text string) []string {
	var problems []string
	add := func(value string) {
		for _, old := range problems {
			if old == value {
				return
			}
		}
		problems = append(problems, value)
	}
	for _, expression := range regexp.MustCompile(`(?s)\$\{\{(.*?)\}\}`).FindAllStringSubmatch(text, -1) {
		remainder := regexp.MustCompile(`(?i)\bsecrets\.GITHUB_TOKEN\b`).ReplaceAllString(expression[1], "")
		if regexp.MustCompile(`(?i)\bsecrets\b`).MatchString(remainder) {
			add("secret expression")
		}
	}
	if !regexp.MustCompile(`(?m)^on:`).MatchString(text) {
		add("trigger")
	}
	inOn := false
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if !strings.HasPrefix(line, " ") {
			inOn = strings.HasPrefix(trimmed, "on:")
			if inOn {
				value := strings.TrimSpace(strings.TrimPrefix(trimmed, "on:"))
				if value != "" {
					for _, event := range strings.Split(strings.Trim(value, "[]"), ",") {
						event = strings.Trim(strings.TrimSpace(event), "\"'")
						switch event {
						case "pull_request", "push":
						case "pull_request_target":
							add("target workflow")
						default:
							add("trigger")
						}
					}
				}
			}
		} else if inOn && len(line)-len(strings.TrimLeft(line, " ")) == 2 {
			event, _, ok := strings.Cut(trimmed, ":")
			if !ok {
				add("trigger")
				continue
			}
			switch event {
			case "pull_request", "push":
			case "pull_request_target":
				add("target workflow")
			default:
				add("trigger")
			}
		}
	}
	return problems
}

const realCasesPartSteps = `      - run: go mod download
      - run: go test -tags real_cases ./cmd/pql -run '^TestRealCases' -count=1 -timeout=25m -v
        env:
          PQL_REAL_CASE_PART: ${{ matrix.part }}/4
          PQL_REAL_CASE_SUMMARY: ${{ runner.temp }}/real-cases-${{ matrix.part }}.json
      - uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2
        with:
          name: real-cases-${{ matrix.part }}
          path: ${{ runner.temp }}/real-cases-${{ matrix.part }}.json
          if-no-files-found: error
`

const realCasesSteps = `      - name: Require every part to succeed
        env:
          RESULT_0: ${{ needs.real-cases-part.result }}
        run: '[[ "$RESULT_0" == success ]]'
      - uses: actions/download-artifact@9000827ccba6bdab643e8b6fd33ac0654aef8333 # v8.0.2
        with:
          pattern: real-cases-*
          path: real-case-summaries
          merge-multiple: true
      - run: python3 -I -B scripts/check-inventory.py --root . real-case-summaries/*.json
`

func TestCIRealCasesControls(t *testing.T) {
	text := ciWorkflow(t)
	for _, tc := range []struct{ name, old, replacement, problem string }{
		{"missing part", "part: [1, 2, 3, 4]", "part: [1, 2, 3]", "job strategy real-cases-part"},
		{"wrong count", "PQL_REAL_CASE_PART: ${{ matrix.part }}/4", "PQL_REAL_CASE_PART: ${{ matrix.part }}/3", "job steps real-cases-part"},
		{"test command", "go test -tags real_cases ./cmd/pql -run '^TestRealCases' -count=1 -timeout=25m -v", "true", "job steps real-cases-part"},
		{"test if", "      - run: go test -tags real_cases", "      - if: false\n        run: go test -tags real_cases", "step if real-cases-part"},
		{"inventory removed", "      - run: python3 -I -B scripts/check-inventory.py --root . real-case-summaries/*.json\n", "", "job steps real-cases"},
		{"inventory masked", "scripts/check-inventory.py --root . real-case-summaries/*.json", "scripts/check-inventory.py --root . real-case-summaries/*.json || true", "job steps real-cases"},
		{"missing dependency", "needs: [real-cases-part]", "needs: []", "job aggregate real-cases"},
		{"cases missing real-cases dependency", "needs: [cases-part, real-cases]", "needs: [cases-part]", "job needs cases"},
		{"cases unchecked real-cases result", `run: '[[ "$RESULT_0" == success && "$RESULT_1" == success ]]'`, `run: '[[ "$RESULT_0" == success ]]'`, "job result cases"},
		{"cases either result", `run: '[[ "$RESULT_0" == success && "$RESULT_1" == success ]]'`, `run: '[[ "$RESULT_0" == success || "$RESULT_1" == success ]]'`, "job result cases"},
		{"cases skipped accepted", `run: '[[ "$RESULT_0" == success && "$RESULT_1" == success ]]'`, `run: '[[ "$RESULT_0" == success && ( "$RESULT_1" == success || "$RESULT_1" == skipped ) ]]'`, "job result cases"},
		{"unpinned upload", "cf430e030ddbb5b0abf93d22962f4752f3646cd9", "v7", "job steps real-cases-part"},
		{"unpinned download", "9000827ccba6bdab643e8b6fd33ac0654aef8333", "v8", "job steps real-cases"},
		{"masked part result", "needs.real-cases-part.result", "needs.cases-part.result", "job steps real-cases"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if strings.Count(text, tc.old) != 1 {
				t.Fatal("mutation anchor")
			}
			got := ciWorkflowProblems(strings.Replace(text, tc.old, tc.replacement, 1))
			for _, problem := range got {
				if problem == tc.problem {
					return
				}
			}
			t.Fatalf("got %v, want %s", got, tc.problem)
		})
	}
}
