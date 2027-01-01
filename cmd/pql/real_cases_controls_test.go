//go:build real_cases && !scripted

package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
)

// The fixture is assembled from the case's independent expected artifacts,
// without invoking the engine or the comparison to produce the expected side.
func TestRealCasesComparisonControls(t *testing.T) {
	// QE19: independent artifacts expose changes to each compared member.
	kit := filepath.Join(kitpath.Resolve(".", "."), "docs/specs/conformance")
	var c realCaseDocument
	if err := realCaseRead(filepath.Join(kit, "cases/case-143/case.json"), &c); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "subject")
	realCaseWrite(t, binary, []byte("synthetic executable bytes"), 0700)
	l := realCaseAssemble(t, kit, filepath.Join(kit, "subjects"), c, binary)
	var declaration, input, preimages map[string]any
	subject := filepath.Join(l.Subject, c.Input.Subject)
	for path, dst := range map[string]*map[string]any{subject: &declaration, filepath.Join(kit, "cases", c.ID, "input.json"): &input, filepath.Join(kit, "cases", c.ID, "preimages.json"): &preimages} {
		if err := realCaseRead(path, dst); err != nil {
			t.Fatal(err)
		}
	}
	canonical, err := filepath.EvalSymlinks(subject)
	if err != nil {
		t.Fatal(err)
	}
	host := map[string]any{"os_version": nil, "os_build": nil, "arch": nil}
	rules := map[string]any{"approved": nil, "judge": map[string]any{"digest": "judge"}, "conformance": map[string]any{"digest": "conformance"}}
	report := realCaseObject(realCaseNormalize(c.Expect["report"]))
	report["host"] = host
	report["rules"] = rules
	record := map[string]any{"record_version": "2.0", "spec_version": "2.0", "mode": "offline", "host": host, "rules": rules, "exit_code": c.Expect["exit_code"], "judge_rejected": false, "subject_file_path": canonical, "subject_file_digest": realCaseFileDigest(t, subject), "request": c.Input.Request, "scope": realCaseNormalize(c.Input.Scope), "live": nil, "judge_input": input, "judge_output": c.Expect["judge_output"], "binary_digest": nil, "seed_digest": nil}
	if name, ok := declaration["binary"].(string); ok {
		record["binary_digest"] = realCaseFileDigest(t, filepath.Join(l.Subject, name))
	}
	if name, ok := declaration["seed"].(string); ok {
		record["seed_digest"] = realCaseSeedDigest(t, filepath.Join(l.Subject, name))
	}
	for _, field := range []string{"statements", "left_out", "unstated", "unstated_calls"} {
		record[field] = c.Expect[field]
	}
	record["next_actions"], record["offline_settings"], record["bookkeeping_excluded"] = realCaseEnvelope(t, c, kit, declaration)
	record["listed"] = report["listed"]
	anchor := realCaseObject(realCaseObject(c.Expect["judge_output"])["anchor"])
	wantedPreimages := map[string]any{}
	for _, v := range realCaseArray(realCaseObject(anchor["baseline"])["entries"]) {
		key := fmt.Sprint(realCaseObject(v)["check_id"])
		wantedPreimages[key] = preimages[key]
	}
	baseline := map[string]any{"baseline_version": "2.0", "spec_version": "2.0", "lane": "offline", "baseline": anchor["baseline"], "rules": map[string]any{"judge": "judge", "conformance": "conformance", "approved": nil}, "subject_file_path": canonical, "subject_file_digest": realCaseFileDigest(t, subject), "rulebook_version": "1.1", "preimages": wantedPreimages, "live_preimages": map[string]any{}}
	base := l.Config
	if runtime.GOOS == "darwin" {
		base = filepath.Join(l.Home, "Library/Application Support")
	}
	recordPath, baselinePath := filepath.Join(base, "pql/record.json"), filepath.Join(base, "pql/baseline.json")
	for _, member := range []string{"positive", "free_text", "record", "report", "exit_code", "baseline", "causes", "calls", "statements", "judge_input", "judge_output", "listed", "next_actions", "offline_settings", "bookkeeping_excluded", "stderr_tail", "stderr_blank", "supplied_baseline"} {
		t.Run(member, func(t *testing.T) {
			r := realCaseObject(realCaseNormalize(record))
			b := realCaseObject(realCaseNormalize(baseline))
			rp := realCaseObject(realCaseNormalize(report))
			calls := realCaseArray(c.Expect["calls"])
			code := 0
			output := realCaseJSON(c.Expect["judge_output"])
			layout := l
			diagnostic := realCaseJSON(rp)
			switch member {
			case "free_text":
				diagnostic = "earlier free text\n{}\n" + diagnostic
			case "supplied_baseline":
				layout.Baseline = filepath.Join(t.TempDir(), "supplied.json")
				realCaseWrite(t, layout.Baseline, []byte("changed"), 0600)
				layout.BaselineDigest = fmt.Sprintf("%x", sha256.Sum256([]byte("original")))
			case "listed":
				realCaseObject(realCaseObject(r["listed"])["probes"])["safe_commands"] = json.Number("999")
			case "next_actions":
				realCaseObject(realCaseArray(r["next_actions"])[0])["action"] = "Wrong next action."
			case "offline_settings":
				realCaseObject(realCaseArray(r["offline_settings"])[0])["args"] = []any{"--wrong"}
			case "bookkeeping_excluded":
				r["bookkeeping_excluded"] = []any{"wrong/path"}
			case "stderr_tail":
				diagnostic += " {}"
			case "stderr_blank":
				diagnostic += "\n\n"
			case "record":
				r["request"] = "wrong"
			case "report":
				rp["mutated"] = true
			case "exit_code":
				code = 1
			case "baseline":
				b["lane"] = "wrong"
			case "causes":
				r["next_actions"] = []any{map[string]any{"check_id": "extra", "cause": "ordinary_run_failed"}}
			case "calls":
				calls = nil
			case "statements":
				r["statements"] = nil
			case "judge_input":
				realCaseObject(r["judge_input"])["required"] = nil
			case "judge_output":
				output = "null"
			}
			if member != "stderr_tail" && member != "stderr_blank" && member != "free_text" {
				diagnostic = realCaseJSON(rp)
			}
			realCaseWrite(t, recordPath, []byte(realCaseJSON(r)), 0600)
			realCaseWrite(t, baselinePath, []byte(realCaseJSON(b)), 0600)
			problems := realCaseCompare(t, c, kit, layout, host, rules, code, output, diagnostic, calls)
			if member == "positive" || member == "free_text" {
				if len(problems) > 0 {
					t.Fatal(problems)
				}
				return
			}
			if len(problems) == 0 {
				t.Fatalf("%s mutant survived realCaseCompare", member)
			}
			expectedMember := map[string]string{"record": "record/request", "report": "report", "exit_code": "exit_code", "baseline": "baseline/lane", "causes": "causes", "calls": "expect.calls", "statements": "record/statements", "judge_input": "record/judge_input", "judge_output": "judge_output", "listed": "record/listed", "next_actions": "record/next_actions", "offline_settings": "record/offline_settings", "bookkeeping_excluded": "record/bookkeeping_excluded", "stderr_tail": "QE23", "stderr_blank": "report", "supplied_baseline": "supplied baseline"}[member]
			if !strings.Contains(strings.Join(problems, "\n"), expectedMember) {
				t.Fatalf("diagnostic lacks changed member %s: %v", expectedMember, problems)
			}
			if !strings.Contains(strings.Join(problems, "\n"), c.ID) {
				t.Fatal(problems)
			}
		})
	}
}

func TestRealCasesSerializerControls(t *testing.T) {
	raw := []byte("hello")
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	empty := fmt.Sprintf("%x", sha256.Sum256(nil))
	r := observe.Run{Stdout: raw, StdoutSeen: 5, Details: observe.RunDetails{Stdout: observe.StreamDetails{Digest: digest, Head: "hello", Kept: true}, Stderr: observe.StreamDetails{Digest: empty, Kept: true}}}
	want := map[string]any{"end": map[string]any{"kind": "exit", "code": json.Number("0")}, "stdout": map[string]any{"bytes": json.Number("5"), "cut": false, "sha256": digest, "head": "hello", "kept": "aGVsbG8="}, "stderr": map[string]any{"bytes": json.Number("0"), "cut": false, "sha256": empty, "head": "", "kept": ""}, "home_changes": []any{}, "planted": nil, "leak_scan": map[string]any{"bound_reached": false, "leaks": []any{}}, "printed_value": nil}
	if p := realCaseDiff("serializer", "run", want, realCaseRun(r, observe.Spec{})); len(p) > 0 {
		t.Fatal(p)
	}
	for member := range want {
		t.Run("drop_"+member, func(t *testing.T) {
			got := realCaseRun(r, observe.Spec{})
			delete(got, member)
			if p := realCaseDiff("serializer", "run", want, got); len(p) == 0 {
				t.Fatal("dropped member survived", member)
			}
		})
	}
	for _, member := range []string{"digest", "head", "kept", "kept_presence"} {
		t.Run(member, func(t *testing.T) {
			bad := r
			switch member {
			case "digest":
				bad.Details.Stdout.Digest = empty
			case "head":
				bad.Details.Stdout.Head = "wrong"
			case "kept_presence":
				bad.Details.Stdout.Kept = false
			case "kept":
				v := base64.StdEncoding.EncodeToString([]byte("wrong"))
				bad.Details.Stdout.KeptBase64 = &v
			}
			if p := realCaseDiff("serializer", "run", want, realCaseRun(bad, observe.Spec{})); len(p) == 0 {
				t.Fatal("wrong engine member survived", member)
			}
		})
	}
	canary := "pqlcanary" + strings.Repeat("1", 32)
	home := t.TempDir()
	realCaseWrite(t, filepath.Join(home, "leak"), []byte(canary), 0600)
	wrong := "wrong"
	r.Details.Home.Changes = []observe.HomeChange{{Path: "leak", Kind: "file", Change: "created", Digest: &wrong}}
	got := realCaseRun(r, observe.Spec{Canary: canary, HomePath: home})
	if realCaseObject(realCaseArray(got["home_changes"])[0])["sha256"] == fmt.Sprintf("%x", sha256.Sum256([]byte("pqlcanary"+strings.Repeat("0", 32)))) {
		t.Fatal("wrong engine planted digest was hidden")
	}
}

func TestRealCasesBudgetControls(t *testing.T) {
	for _, seconds := range []float64{1.9, 5, 6} {
		if p := realCaseBudget("short-budget-case", realCaseCall{BudgetSeconds: 2, Seconds: seconds, Budget: true}); len(p) == 0 {
			t.Fatalf("short budget mutant survived: %g", seconds)
		}
	}
	if p := realCaseBudget("short-budget-case", realCaseCall{BudgetSeconds: 2, Seconds: 4.9, Budget: true}); len(p) > 0 {
		t.Fatal(p)
	}
	for _, tc := range []struct {
		name          string
		seconds       float64
		budget, valid bool
	}{{"lower", 12, true, true}, {"margin", 21.9, true, true}, {"early", 11.9, true, false}, {"upper", 22, true, false}, {"tripled", 36, true, false}, {"ordinary", 3600, false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			p := realCaseBudget("budget-case", realCaseCall{BudgetSeconds: 12, Seconds: tc.seconds, Budget: tc.budget})
			if (len(p) == 0) != tc.valid {
				t.Fatal(p, tc)
			}
		})
	}
}

// An already-expired deadline must prevent even a fast program from starting.
func TestRealCasesCommandDeadline(t *testing.T) {
	cmd, cancel := realCaseCommandWithin(0, "/bin/sh", "-c", "exit 0")
	defer cancel()
	err := cmd.Run()
	if !errors.Is(err, context.DeadlineExceeded) || cmd.Process != nil {
		t.Fatalf("expired command started or lost its deadline: process %v error %v", cmd.Process, err)
	}
}
