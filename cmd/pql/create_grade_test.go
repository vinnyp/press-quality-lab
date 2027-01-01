package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCreateThenGrade(t *testing.T) {
	// QS5, QT6, QE16: grade create's unchanged declarations through the released
	// offline path, using only a synthetic subject and test-owned homes.
	if os.Geteuid() == 0 {
		t.Skip("approved grade requires a non-root user")
	}
	root := t.TempDir()
	binary := filepath.Join(root, "pql")
	CachedPackageBuild(t, "cmd/pql", "", binary)
	tool := filepath.Join(root, "widgets")
	CachedPackageBuild(t, "testdata/offline-subject", "form_known_good", tool)
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "TMPDIR"} {
		dir := filepath.Join(root, key)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		t.Setenv(key, dir)
	}
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(config, 0700); err != nil {
		t.Fatal(err)
	}
	create := exec.Command(binary, "create", "widgets")
	var diagnostic bytes.Buffer
	create.Stderr = &diagnostic
	data, err := create.Output()
	if err != nil {
		t.Fatalf("create: %v %s", err, &diagnostic)
	}
	subjectPath := filepath.Join(root, "subject.json")
	if err := os.WriteFile(subjectPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	grade := exec.Command(binary, "grade", subjectPath, "--approve-unconfined", "--json")
	diagnostic.Reset()
	grade.Stderr = &diagnostic
	output, err := grade.Output()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 4 {
		t.Fatalf("grade: %v %s %s", err, output, &diagnostic)
	}
	var judged map[string]any
	if err := json.Unmarshal(output, &judged); err != nil {
		t.Fatal(err)
	}
	records := 0
	err = filepath.WalkDir(filepath.Join(config, "pql"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || filepath.Ext(path) != ".json" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var record map[string]any
		if err := json.Unmarshal(raw, &record); err != nil {
			return err
		}
		if record["record_version"] == nil {
			return nil
		}
		records++
		if record["mode"] != "offline" || record["exit_code"] != float64(4) || !reflect.DeepEqual(record["judge_output"], judged) {
			t.Fatalf("record: %s", raw)
		}
		input := requireFixtureType[map[string]any](t, record["judge_input"])
		judgeInput, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		judge := exec.Command(binary, "judge")
		judge.Stdin = bytes.NewReader(judgeInput)
		again, err := judge.Output()
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 4 {
			t.Fatalf("rejudge: %v %s", err, again)
		}
		var rejudged map[string]any
		if err := json.Unmarshal(again, &rejudged); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(rejudged, judged) {
			t.Fatalf("rejudged output differs: %s", again)
		}

		evidence := requireFixtureType[[]any](t, input["evidence"])
		if len(evidence) != 6 || len(requireFixtureType[[]any](t, input["required"])) != 6 {
			t.Fatalf("check set: %v", input)
		}
		discoveries := 0
		for _, value := range evidence {
			e := requireFixtureType[map[string]any](t, value)
			if e["outcome"] != "not_observed" || e["reason"] != "placeholder_unfilled" {
				t.Fatalf("placeholder evidence: %v", e)
			}
			observed := requireFixtureType[map[string]any](t, e["observed"])
			if observed["probe"] == "discovery" {
				discoveries++
				discovery := requireFixtureType[map[string]any](t, observed["discovery"])
				if discovery["ran"] != true || discovery["found_count"] != float64(5) || len(requireFixtureType[[]any](t, observed["streams"])) != 6 {
					t.Fatalf("discovery did not walk: %v", observed)
				}
			}

		}
		if discoveries != 1 {
			t.Fatalf("discovery checks: %d", discoveries)
		}
		for _, value := range requireFixtureType[map[string]any](t, input["subject_facts"]) {
			if value != nil {
				t.Fatalf("stated fact: %v", value)
			}
		}
		return nil
	})
	if err != nil || records != 1 {
		t.Fatalf("records=%d: %v", records, err)
	}
}
