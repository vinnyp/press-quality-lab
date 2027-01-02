package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWantLinesAreNotEvidence(t *testing.T) {
	for _, kind := range []string{"error", "error-continue"} {
		var stream strings.Builder
		for _, output := range []string{" got different result\n  want wrong result\n", "\twant wrong result\n", "wrong result\n"} {
			data, err := json.Marshal(testEvent{Action: "output", Package: "p", Test: "TestA", Output: output, OutputType: kind})
			if err != nil {
				t.Fatal(err)
			}
			stream.Write(data)
		}
		got, err := observe(strings.NewReader(stream.String()), "p", "TestA")
		if err != nil || got.Assertion != " got different result\nwrong result\n" {
			t.Fatalf("%s assertion=%q error=%v", kind, got.Assertion, err)
		}
		if !strings.Contains(got.Output, "want wrong result") {
			t.Fatal("raw output lost")
		}
	}
}

func TestWhitespaceWrongRefused(t *testing.T) {
	base := `{"id":"sample","rules":["X1"],"fault":"wrong value","status":"runnable","edits":[{"file":"engine.go","find":"one","replace":"two"}],"test":{"job":"fixture","package":"./","name":"TestProbe"},"expect":"wrong value 2","wrong":%s}`
	for _, wrong := range []string{" ", "\t\n", "\u2003"} {
		wire, err := json.Marshal(wrong)
		if err != nil {
			t.Fatal(err)
		}
		_, err = decodeMistake([]byte(fmt.Sprintf(base, wire)), "sample.json", map[string]bool{"X1": true})
		if err == nil || !strings.Contains(err.Error(), "wrong must not be empty") {
			t.Fatalf("wrong=%q error=%v", wrong, err)
		}
	}
}

func TestRuleColumnByHeading(t *testing.T) {
	for _, row := range []struct{ name, text, problem string }{
		{"middle", "| Notes | Rule | Seeded mistake |\n| --- | --- | --- |\n| X2 | X1 | sample |\n", ""},
		{"last", "| Seeded mistake | Notes | Rule |\n| --- | --- | --- |\n| sample | X2 | X1 |\n", ""},
		{"mismatch", "| Notes | Rule | Seeded mistake |\n| --- | --- | --- |\n| X1 | X2 | sample |\n", "lists no rule from this row"},
		{"missing_heading", "| Notes | Seeded mistake |\n| --- | --- |\n| X1 | sample |\n", "missing Rule column"},
		{"missing_cell", "| Seeded mistake | Notes | Rule |\n| --- | --- | --- |\n| sample | X1 |\n", "missing Rule cell"},
	} {
		t.Run(row.name, func(t *testing.T) {
			root := scratch(t)
			for _, spec := range specifications {
				put(t, root, "docs/specs/"+spec+"/CHANGES.md", row.text)
			}
			err := checkChanges(root, []mistake{{ID: "sample", Rules: []string{"X1"}}})
			if row.problem == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), row.problem) {
				t.Fatalf("error=%v", err)
			}
		})
	}
}

func TestNoTableRequiresCurrentApprovedVersion(t *testing.T) {
	for _, scenario := range []string{"empty", "older", "other_spec", "current", "current_earlier_set", "malformed", "invalid_set"} {
		t.Run(scenario, func(t *testing.T) {
			root := scratch(t)
			paths := map[string]string{"judge": "rulebook.md", "conformance": "collection-rules.md", "steering": "steering-rules.md"}
			for _, spec := range specifications {
				put(t, root, "docs/specs/"+spec+"/CHANGES.md", "No changes.\n")
				label := "Specification"
				if spec == "judge" {
					label = "Rulebook"
				}
				put(t, root, "docs/specs/"+spec+"/"+paths[spec], "**"+label+" version:** `2.0`\n")
			}
			rows := []any{}
			row := func(version string) map[string]any {
				value := map[string]any{"name": "rules-1"}
				for _, spec := range specifications {
					value[spec] = approvalSpec{Version: version, Digest: strings.Repeat("a", 64)}
				}
				return value
			}
			switch scenario {
			case "older":
				rows = append(rows, row("1.0"))
			case "other_spec":
				value := row("2.0")
				value["judge"] = approvalSpec{Version: "1.0", Digest: strings.Repeat("a", 64)}
				rows = append(rows, value)
			case "current":
				rows = append(rows, row("2.0"))
			case "invalid_set":
				value := row("2.0")
				delete(value, "name")
				rows = append(rows, value)
			case "current_earlier_set":
				rows = append(rows, row("2.0"))
				value := row("3.0")
				value["name"] = "rules-2"
				rows = append(rows, value)
			}
			data, err := json.Marshal(map[string]any{"approved": rows})
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "malformed" {
				data = []byte(`{"approved":true}`)
			}
			put(t, root, "docs/specs/approved.json", string(data))
			err = checkChanges(root, nil)
			accepted := scenario == "current" || scenario == "current_earlier_set"
			if (err == nil) != accepted {
				t.Fatalf("accepted=%v error=%v", accepted, err)
			}
		})
	}
}

func TestRunFoldersAndGroupsAreIndependent(t *testing.T) {
	t.Parallel()
	e, ms := fixture(t)
	e.Workers = 1
	e.Jobs[0].Environment = map[string]string{"PQL_FIXTURE_WORK": "{work}"}
	put(t, e.Root, "state.txt", "clean")
	source := readControl(t, filepath.Join(e.Root, "engine_test.go"))
	source += `
func isolation(t *testing.T) {
 data,err:=os.ReadFile("state.txt");if err!=nil || string(data)!="clean"{t.Fatalf("tracked contamination %q %v",data,err)}
 if err:=os.WriteFile("state.txt",[]byte("changed"),0600);err!=nil{t.Fatal(err)}
 work:=os.Getenv("PQL_FIXTURE_WORK")
 for _,dir:=range []string{".",os.Getenv("HOME"),os.Getenv("TMPDIR"),work+"/baselines",work+"/corpus/conformance",work+"/corpus/steering"} {
  path:=dir+"/witness"
  if _,err:=os.Stat(path);!os.IsNotExist(err){t.Fatalf("run contamination %s %v",path,err)}
  if err:=os.WriteFile(path,[]byte("witness"),0600);err!=nil{t.Fatal(err)}
 }
 if Dead{t.Fatal("dead engine output")}
 if Read()==2{t.Error("wrong value 2")}
}
func TestIsolationA(t *testing.T){isolation(t)}
func TestIsolationB(t *testing.T){isolation(t)}
`
	put(t, e.Root, "engine_test.go", source)
	if err := e.X.commit(e.Root); err != nil {
		t.Fatal(err)
	}
	ms[0].Test.Name = "TestIsolationA"
	second := ms[0]
	second.ID = "second"
	second.Test.Name = "TestIsolationB"
	rs, err := e.run(append(ms, second), nil)
	if err != nil || len(rs) != 2 {
		t.Fatalf("results=%+v error=%v", rs, err)
	}
	for _, r := range rs {
		if r.State != "Caught" {
			t.Fatalf("isolation: %+v", r)
		}
	}
	// A control can fail for contamination and still be viable. Verify that
	// each control actually reached its own work folders before failing.
	for group := range 2 {
		for _, phase := range []string{"unchanged", "broken", "case_0"} {
			for _, dir := range []string{"home", "tmp", "baselines", "corpus/conformance", "corpus/steering"} {
				path := filepath.Join(e.Work, "worker_0", fmt.Sprintf("group_%d", group), phase, dir, "witness")
				data, err := os.ReadFile(path)
				if err != nil || string(data) != "witness" {
					t.Fatalf("phase did not reach its own folder %s: %q %v", path, data, err)
				}
			}
		}
	}
}
