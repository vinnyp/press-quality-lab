//go:build scripted

package corpusrunner

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

func TestPlaceholderClassifiers(t *testing.T) {
	// QS5: the runner agrees with the sealed 1.0 prediction oracle.
	// Keep both inputs at 1.0; the active kit adds argument-probe checks.
	var document struct {
		Dependencies map[string]map[string]bool `json:"placeholder_dependencies"`
	}
	read(t, "../../scripts/ratchet/pr17-prediction.json", &document)
	predicted := document.Dependencies
	cases, checks := 0, 0
	for name, predictions := range predicted {
		c, _, s, pres := fixtureAt(t, kitpath.Resolve(".", kitpath.Collection10), name)
		if len(pres) != len(predictions) {
			t.Fatal("preimage coverage", name)
		}
		for id := range pres {
			if _, ok := predictions[id]; !ok {
				t.Fatal("missing prediction", name, id)
			}
		}
		cases++
		for id, want := range predictions {
			pre := object(pres[id])
			if pre == nil {
				t.Fatalf("%s missing preimage %s", name, id)
			}
			scopes := []any{}
			for _, scope := range c.Input.Scope {
				scopes = append(scopes, scope)
			}
			runner := levelTwoPlaceholder(s, pre, scopes...)
			if runner != want {
				t.Fatalf("%s %s: runner=%v predictor=%v", name, id, runner, want)
			}
			checks++
		}
	}
	if cases != 121 || checks == 0 {
		t.Fatalf("coverage cases=%d checks=%d", cases, checks)
	}
}

func TestCreateThenGrade(t *testing.T) {
	// QS5, QT6, QE16: create's placeholders decide every check at level 2;
	// QD2, QO7: discovery still walks; no other invocation or home is served.
	binary := filepath.Join(t.TempDir(), "pql")
	suitebuild.Build(t, "cmd/pql", "scripted", binary)
	legacy := kitpath.Resolve(".", kitpath.Certified)
	c, _, _, _ := fixtureAt(t, legacy, "case-004")
	c.Input.Host["self_test"] = "passed"
	layout := caseassembly.Assemble(t, legacy, filepath.Join(legacy, "cases", "case-004"), c)
	command := exec.Command(binary, "create", "bin/subject")
	var diagnostic bytes.Buffer
	command.Stderr = &diagnostic
	data, err := command.Output()
	if err != nil {
		t.Fatalf("create %v %s", err, diagnostic.String())
	}
	if err := os.WriteFile(filepath.Join(layout.Subject, c.Input.SubjectFile), data, 0600); err != nil {
		t.Fatal(err)
	}
	r, err := runGradeAt(legacy, binary, c, layout)
	if err != nil {
		t.Fatal(err)
	}
	if r.Record == nil {
		t.Fatalf("no record: %+v", r)
	}
	input := object(r.Record["judge_input"])
	if len(list(input["required"])) != 6 || len(list(input["evidence"])) != 6 {
		t.Fatalf("check set: %v", input)
	}
	for _, v := range list(input["evidence"]) {
		e := object(v)
		if e["outcome"] != "not_observed" || e["reason"] != "placeholder_unfilled" {
			t.Fatal(e)
		}
	}
	for _, v := range object(input["subject_facts"]) {
		if v != nil {
			t.Fatalf("fact not unstated: %v", v)
		}
	}
	if r.Exit != 4 || len(r.Trace.Served) != 6 || len(r.Trace.Homes) != 0 {
		t.Fatalf("exit=%d trace=%+v", r.Exit, r.Trace)
	}
	for _, key := range r.Trace.Served {
		if !discovery(object(key)) {
			t.Fatal("unexpected non-discovery key", key)
		}
	}
	if err := checkRequired(r.Trace, input); err != nil {
		t.Fatal(err)
	}
	if err := rejudge(binary, r.Record); err != nil {
		t.Fatal(err)
	}
}

func TestCapturePlaceholderClassifier(t *testing.T) {
	// QS5, E-51: both forms of capture inherit the earlier command's placeholder.
	for _, required := range []bool{false, true} {
		checks := []any{}
		if required {
			checks = append(checks, map[string]any{"dimension": "availability"})
		}
		s := map[string]any{"commands": []any{map[string]any{"words": []any{"blocked"}, "class": map[string]any{"placeholder": "supply class"}, "writes": false}}, "runbooks": []any{map[string]any{"name": "book", "steps": []any{map[string]any{"name": "first", "words": []any{"blocked"}, "checks": checks}}}}}
		pre := map[string]any{"runbook": "book", "words": []any{}, "expected": map[string]any{"computation": map[string]any{"captures": []any{"first"}}}}
		if !levelTwoPlaceholder(s, pre) {
			t.Fatal("capture dependency lost", required)
		}
		object(list(s["commands"])[0])["class"] = "safe"
		if levelTwoPlaceholder(s, pre) {
			t.Fatal("positive control blocked", required)
		}
	}
}

func TestPlaceholderRunbookClassifier(t *testing.T) {
	// QS5, E-54: class placeholders block the whole book only outside destructive.
	for _, name := range []string{"Outside", "Inside", "Writes"} {
		t.Run(name, func(t *testing.T) {
			pending := map[string]any{"words": []any{"pending"}, "class": map[string]any{"placeholder": "class"}, "writes": false}
			s := map[string]any{"commands": []any{map[string]any{"words": []any{"read"}, "class": "safe", "writes": false}, pending}, "runbooks": []any{map[string]any{"name": "book", "steps": []any{map[string]any{"words": []any{"read"}}, map[string]any{"words": []any{"pending"}}}}}}
			pre := map[string]any{"runbook": "book", "words": []any{"read"}}
			scopes := []any{"conformance"}
			if name == "Inside" {
				scopes = append(scopes, "destructive")
			}
			if name == "Writes" {
				pending["class"] = "safe"
				pending["writes"] = map[string]any{"placeholder": "writes"}
			}
			if got := levelTwoPlaceholder(s, pre, scopes...); got != (name == "Outside") {
				t.Fatal(got)
			}
		})
	}
}
