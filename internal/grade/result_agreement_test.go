package grade

import (
	"bytes"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/ruleset"
	"github.com/vinnyp/press-quality-lab/internal/scorecard"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestResultFactsAgree(t *testing.T) {
	// QE22, QE27, QE28: a real judge's green with one excluded check.
	input := strictjson.Object{"request": "grade", "scope": strictjson.Array{"conformance"}, "claimed_tier": "live", "subject_facts": strictjson.Object{"read_only": false, "has_destructive_ops": true, "store_backed": true, "has_cli": true, "bounding": "declared"}, "required": strictjson.Array{}, "evidence": strictjson.Array{}, "trials": strictjson.Array{}, "markers": strictjson.Array{}, "baseline": nil, "retired": strictjson.Array{}, "accepted_regressions": strictjson.Array{}}
	checks := []collect.Check{}
	for _, dim := range []string{"availability", "execution", "graceful-failure", "robustness", "response-correctness", "determinism", "provenance-honesty", "completeness-signaling", "output-conformance", "flag-conformance", "bounding", "discoverability", "error-message-quality", "token-economy", "side-effect-integrity", "idempotency", "pii-secret-hygiene"} {
		req := strictjson.Object{"id": dim, "kind": "plain", "dimension": dim, "record": dim, "crediting": true, "empty_satisfiable": false, "asserts_emptiness": false, "precondition": nil, "declared_count": nil, "condition": nil, "condition_a": nil}
		ch := collect.Check{Plan: plan.Check{ID: dim, Required: req, Preimage: plan.Object{}}, Result: decide.Result{Outcome: "held"}}
		if dim == "execution" {
			req["not_run"] = "remote"
			ch.Plan.Preimage["runbook"], ch.Plan.Preimage["step"] = "book", "send"
			ch.Plan.Remote = plan.CallMark{LeftOut: true, Reasons: []subject.CallStatement{{Statement: subject.Remote, Command: strictjson.Array{"send"}}}}
		} else {
			input["evidence"] = append(subjectArray(input["evidence"]), strictjson.Object{"check_id": dim, "outcome": "held", "reason": nil, "failure_kind": nil, "target_size": strictjson.Number("1"), "precondition_observed": true, "tier": "offline", "expected": nil, "observed": nil, "targets": strictjson.Array{strictjson.Object{"kind": "invocation", "id": dim, "tier": "offline"}}, "evaluator": strictjson.Object{"kind": "deterministic", "model": nil}})
		}
		if dim == "pii-secret-hygiene" {
			ch.Plan.Preimage["probe"] = "planted_secret"
		}
		checks = append(checks, ch)
		input["required"] = append(subjectArray(input["required"]), req)
	}
	raw, code := judge.Judge(strictjson.Write(input))
	value, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	output := subjectObject(value)
	if !ok || code != 0 || subjectObject(output["verdict"])["plain"] != "green" {
		t.Fatalf("judge: %d %v %s", code, ok, raw)
	}
	identity, err := ruleset.Describe(debug.BuildInfo{})
	if err != nil {
		t.Fatal(err)
	}
	offline := emptyOffline()
	offline["statements"] = offlineStatements(OfflineHomeFacts{Compared: []string{"state", "config"}, LiveConfigPathsUnused: true}, checks)
	offline["compared"] = strictjson.Array{"state", "config"}
	s := subject.File{"subject_file_version": "1.5", "commands": strictjson.Array{strictjson.Object{"words": strictjson.Array{"send"}, "changes_remote": true}, strictjson.Object{"words": strictjson.Array{"missing"}}}}
	fillOffline(offline, s, summaryPlans(checks), checks, output, record.NewMasker(nil, nil))
	result := Result{Mode: "offline", Rules: &identity, Offline: offline}
	saved := store.Record{Mode: "offline", Rules: identity.Document(), Offline: offline, JudgeInput: input, JudgeOutput: output, Request: "grade", ExitCode: code}
	doc, report := saved.Document(), result.Report()
	for _, key := range []string{"statements", "left_out", "unstated", "unstated_calls"} {
		if !bytes.Equal(strictjson.Write(doc[key]), strictjson.Write(offline[key])) || !bytes.Equal(strictjson.Write(subjectObject(report["offline"])[key]), strictjson.Write(offline[key])) {
			t.Fatalf("%s differs between result surfaces", key)
		}
	}
	if !strictjson.EqualJSON(doc["rules"], report["rules"]) || !strictjson.EqualJSON(subjectObject(report["offline"])["compared"], strictjson.Array{"state", "config"}) {
		t.Fatal("identity or compared paths lost")
	}
	var card bytes.Buffer
	if err := scorecard.Render(&card, doc, nil, func(s string) string { return s }, nil); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(card.String(), "\n")
	want := "Not checked, because a command is declared remote: 1 check. Passed: availability, graceful-failure, robustness, response-correctness, determinism, provenance-honesty, completeness-signaling, output-conformance, flag-conformance, bounding, discoverability, error-message-quality, token-economy, side-effect-integrity, idempotency, pii-secret-hygiene. Not checked: execution."
	if lines[1] != want {
		t.Fatalf("omission line: %s", card.String())
	}
	for i, statement := range subjectArray(offline["statements"]) {
		if lines[i+2] != statement {
			t.Fatalf("statement %d missing or out of order", i)
		}
	}
	literalStatements := strictjson.Array{
		"This grade ran without confinement. The subject and its computations ran with your privileges, in temporary homes set by environment only.",
		"Network use was not checked, and a result may depend on the network.",
		"Files outside the temporary homes and the compared places were not watched.",
		"Compared in your real home: state, config.",
		"The list live.config_paths was not used. To compare those paths offline, list them in config_paths at the root of the file.",
		"Every command was asked for help. A command that ignores the request runs.",
		"The planted secret was judged by its file's access time, which the subject or another program can change. Sending the secret over the network was not checked.",
		"This record may hold anything the subject printed.",
	}
	if !strictjson.EqualJSON(offline["statements"], literalStatements) {
		t.Fatal("QE27 statement omitted or changed")
	}
	if len(subjectArray(offline["statements"])) != 8 {
		t.Fatal("applicable statements missing")
	}
	for _, want := range []string{"These rules are not approved: the build's commit is unknown.", "Judge rules digest: " + identity.Judge.Digest, "Conformance rules digest: " + identity.Conformance.Digest, "Steering rules digest: " + identity.Steering.Digest, `left out check: execution dimension=execution runbook=book step=send commands=[["send"]]`, `unstated command: ["missing"] source=declared`} {
		if !strings.Contains(card.String(), want) {
			t.Fatalf("scorecard lost %q", want)
		}
	}
	left := subjectObject(doc["left_out"])
	if left["count"] != 1 || !strictjson.EqualJSON(left["not_checked"], strictjson.Array{"execution"}) || len(subjectArray(left["passed"])) != 16 || len(subjectArray(left["checks"])) != 1 {
		t.Fatal("QE28 facts missing", left)
	}
}

// QO5
func TestCrashSignalNamedBesideCheck(t *testing.T) {
	// QE28 QO5: the predicate's failed check keeps the signal in its display copy.
	display := record.EvidenceCopy{}
	checks := []collect.Check{{Plan: plan.Check{ID: "crash"}, Result: decide.Result{Outcome: "not_held", FailureKind: "crashed"}, Invocations: []observe.Invocation{{Run: observe.Run{End: observe.End{Signal: 9, SignalName: "SIGKILL"}}}}}}
	addScorecardDetails(display, checks, record.NewMasker(nil, nil))
	if len(display["crash"].Scorecard) != 1 || display["crash"].Scorecard[0] != "signal SIGKILL" {
		t.Fatal(display)
	}
}

func TestOfflineSummaryCallDetails(t *testing.T) {
	// QE28: file/discovery order, id order, QS15 steps 2/6, help state and dedup.
	s := subject.File{"subject_file_version": "1.5", "commands": strictjson.Array{strictjson.Object{"words": strictjson.Array{"declared"}}, strictjson.Object{"words": strictjson.Array{"remote"}, "changes_remote": true}}}
	second := subject.CallStatement{Statement: subject.Unstated, Command: strictjson.Array{"call"}, Call: strictjson.Array{"call", "sub"}, Step: 2, Matched: "sub", Help: "read"}
	sixth := subject.CallStatement{Statement: subject.Unstated, Command: strictjson.Array{"argument"}, Step: 6, Help: "cut"}
	never := subject.CallStatement{Statement: subject.Unstated, Command: strictjson.Array{"never"}, Step: 6}
	checks := []collect.Check{
		{Plan: plan.Check{ID: "z", Remote: plan.CallMark{Unstated: true, Reasons: []subject.CallStatement{sixth, second}}}},
		{Plan: plan.Check{ID: "a", Remote: plan.CallMark{Unstated: true, Reasons: []subject.CallStatement{second, never}}}, Discovery: &decide.Discovery{UndeclaredNames: []plan.Array{{"found"}, {"later"}}}},
	}
	dst := emptyOffline()
	fillOffline(dst, s, summaryPlans(checks), checks, strictjson.Object{}, record.NewMasker(nil, nil))
	want := strictjson.Array{strictjson.Object{"command": strictjson.Array{"declared"}, "source": "declared"}, strictjson.Object{"command": strictjson.Array{"found"}, "source": "help"}, strictjson.Object{"command": strictjson.Array{"later"}, "source": "help"}}
	if !strictjson.EqualJSON(dst["unstated"], want) {
		t.Fatal("unstated order", dst)
	}
	want = strictjson.Array{strictjson.Object{"command": strictjson.Array{"call"}, "matched": "sub", "help": "read"}, strictjson.Object{"command": strictjson.Array{"never"}, "matched": nil, "help": "not_asked"}, strictjson.Object{"command": strictjson.Array{"argument"}, "matched": nil, "help": "not_read"}}
	if !strictjson.EqualJSON(dst["unstated_calls"], want) {
		t.Fatal("call details", dst)
	}
	saved := store.Record{Mode: "offline", Offline: dst}
	report := Result{Mode: "offline", Offline: dst}
	for _, key := range []string{"unstated", "unstated_calls"} {
		if !strictjson.EqualJSON(saved.Document()[key], dst[key]) || !strictjson.EqualJSON(subjectObject(report.Report()["offline"])[key], dst[key]) {
			t.Fatal("surface lost", key)
		}
	}
	var card bytes.Buffer
	doc := saved.Document()
	doc["judge_output"] = strictjson.Object{}
	if err := scorecard.Render(&card, doc, nil, func(s string) string { return s }, nil); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{`unstated command: ["declared"] source=declared`, `unstated command: ["found"] source=help`, `unstated call: ["call"] matched=sub help=read`, `unstated call: ["never"] matched=missing help=not_asked`, `unstated call: ["argument"] matched=missing help=not_read`} {
		if !strings.Contains(card.String(), line) {
			t.Fatal("scorecard lost", line)
		}
	}
}

func summaryPlans(checks []collect.Check) []plan.Check {
	out := []plan.Check{}
	for _, ch := range checks {
		out = append(out, ch.Plan)
	}
	return out
}
