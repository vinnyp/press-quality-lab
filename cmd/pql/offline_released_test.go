package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// The deliberately incomplete root-only declaration disagrees with the widget
// command listing, so the measured verdict is red (and the anchor is refused).
func TestReleasedOfflineGradeAndAnchor(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("approved positive control requires a non-root user")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "pql")
	suitebuild.Build(t, "cmd/pql", "", binary)
	tool := filepath.Join(dir, "widgets")
	suitebuild.Build(t, "testdata/offline-subject", "form_known_good,form_u12_start_log", tool)
	for _, request := range []string{"grade", "anchor"} {
		t.Run(request, func(t *testing.T) {
			root := t.TempDir()
			home := filepath.Join(root, "home")
			config := filepath.Join(root, "config")
			temp := filepath.Join(root, "tmp")
			for _, p := range []string{home, config, temp} {
				if err := os.Mkdir(p, 0700); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", config)
			t.Setenv("TMPDIR", temp)
			support, err := os.UserConfigDir()
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(support, 0700); err != nil {
				t.Fatal(err)
			}
			log := filepath.Join(root, "starts")
			file := filepath.Join(dir, request+".json")
			doc := strictjson.Object{}
			if err := json.Unmarshal([]byte(pipelineSubject), &doc); err != nil {
				t.Fatal(err)
			}
			doc["binary"] = "widgets"
			doc["offline"] = []any{map[string]any{"applies_to": []any{[]any{}}, "args": []any{}, "env": map[string]any{"PQL_SYNTHETIC_START_LOG": log}}}
			raw, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, raw, 0600); err != nil {
				t.Fatal(err)
			}
			invoke := func(approved bool) (int, []byte, string) {
				args := []string{request, file, "--json"}
				if approved {
					args = append(args, "--approve-unconfined")
				}
				cmd := exec.Command(binary, args...)
				cmd.Stdin = strings.NewReader("")
				var out, diagnostic bytes.Buffer
				cmd.Stdout, cmd.Stderr = &out, &diagnostic
				err := cmd.Run()
				code := 0
				if err != nil {
					var exited *exec.ExitError
					if !errors.As(err, &exited) {
						t.Fatal(err)
					}
					code = exited.ExitCode()
				}
				return code, out.Bytes(), diagnostic.String()
			}
			code, out, diagnostic := invoke(false)
			if code != 2 || len(out) != 0 || !strings.Contains(diagnostic, "Not approved, so nothing ran.") {
				t.Fatalf("unapproved: %d %s %s", code, out, diagnostic)
			}
			if _, err := os.Stat(log); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("subject started without approval: %v", err)
			}
			code, out, diagnostic = invoke(true)
			wantCode := 1
			wantOutcome := "verdict"
			if request == "anchor" {
				wantCode = 5
				wantOutcome = "refused"
			}
			if code != wantCode {
				t.Fatalf("approved: %d %s %s", code, out, diagnostic)
			}
			var verdict map[string]any
			if err := json.Unmarshal(out, &verdict); err != nil {
				t.Fatal(err)
			}
			verdictKey := "verdict"
			if request == "anchor" {
				verdictKey = "own_verdict"
			}
			value, ok := verdict[verdictKey].(map[string]any)
			if verdict["outcome"] != wantOutcome || verdict["exit_code"] != float64(wantCode) || !ok || value["plain"] != "red" {
				t.Fatalf("verdict: %s", out)
			}
			starts, err := os.ReadFile(log)
			if err != nil || !bytes.Contains(starts, []byte("started\n")) {
				t.Fatalf("no positive subject start: %q %v", starts, err)
			}
			storeRoot, err := os.UserConfigDir()
			if err != nil {
				t.Fatal(err)
			}
			records := 0
			err = filepath.WalkDir(filepath.Join(storeRoot, "pql"), func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if entry.IsDir() || !strings.HasSuffix(path, ".json") {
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
				if record["request"] != request {
					return nil
				}
				records++
				output, ok := record["judge_output"].(map[string]any)
				if record["mode"] != "offline" || record["exit_code"] != float64(wantCode) || !ok || !reflect.DeepEqual(output, verdict) {
					t.Fatalf("record: %s", raw)
				}
				input, ok := record["judge_input"].(map[string]any)
				if !ok || len(requireFixtureType[[]any](t, input["evidence"])) == 0 {
					t.Fatalf("no recorded evidence: %s", raw)
				}
				return nil
			})
			if err != nil || records != 1 {
				t.Fatalf("stored records %d: %v", records, err)
			}
		})
	}
}
