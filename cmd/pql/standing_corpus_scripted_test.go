//go:build scripted

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestStandingCorpus(t *testing.T) {
	// QR3, QT3: every scripted judge-checked case exercises the command's real
	// standing and host wiring in process; expectations stay independent.
	t.Setenv("PQL_SCRIPTED_TRACE", "")
	kit := "../../" + kitpath.Offline
	entries, err := os.ReadDir(filepath.Join(kit, "cases"))
	if err != nil {
		t.Fatal(err)
	}
	pendingBytes, err := os.ReadFile("../../internal/corpusrunner/pending.txt")
	if err != nil {
		t.Fatal(err)
	}
	pending := map[string]bool{}
	for _, line := range strings.Split(string(pendingBytes), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			pending[line] = true
		}
	}
	for _, entry := range entries {
		var c caseassembly.Case
		source := filepath.Join(kit, "cases", entry.Name())
		if err := caseassembly.Read(filepath.Join(source, "case.json"), &c); err != nil {
			t.Fatal(err)
		}
		if c.Kind != "judge-checked" || c.Input.Verifier != "scripted" {
			continue
		}
		t.Run(strings.ReplaceAll(c.ID, "-", "_"), func(t *testing.T) {
			l := caseassembly.Assemble(t, kit, source, c)
			var completionError error
			c, _, completionError = caseassembly.OfflineOracle(kitpath.Resolve(".", "."), source, c)
			if completionError != nil {
				t.Fatal(completionError)
			}
			host := filepath.Join(l.Work, "host.json")
			b, err := json.Marshal(c.Input.Host)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(host, b, 0600); err != nil {
				t.Fatal(err)
			}
			d := collectionDependencies(commandOptions{ApproveUnconfined: true, Verifier: "scripted", Host: host, Behaviour: filepath.Join(kit, "behaviour", c.Input.Form+".json")})
			d.IDs = func() (int, int) { return 1000, 1000 }
			d.Workspace = func() (*throwaway.Workspace, error) { return throwaway.BeginAt(l.Work) }
			d.ReadStoreRoot = func() (string, error) { return filepath.Join(l.Config, "absent"), nil }
			d.StoreRoot = func() (string, error) { return l.Config, nil }
			var result grade.Result
			var saved store.Record
			d.Result = &result
			d.Write = func(r store.Record) error { saved = r; return nil }
			_, err = grade.Run(grade.Options{SubjectFile: filepath.Join(l.Subject, c.Input.SubjectFile), Scope: c.Input.Scope, Scripted: true, Baseline: l.Baseline, Anchor: c.Input.Request == "anchor"}, d, io.Discard)
			failure := err
			defer func() {
				if pending[c.ID] && failure == nil {
					t.Error("pending case passed; remove it from pending")
				}
				if !pending[c.ID] && failure != nil {
					t.Errorf("required case failed: %v", failure)
				}
			}()
			if failure != nil {
				return
			}
			decoder := json.NewDecoder(bytes.NewReader(strictjson.Write(saved.JudgeOutput)))
			decoder.UseNumber()
			var output any
			if e := decoder.Decode(&output); e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(output, c.Expect["judge_output"]) {
				failure = fmt.Errorf("judge output differs")
				return
			}

			if expected, ok := c.Expect["baseline_standing"].(map[string]any); ok {
				raw, e := json.Marshal(result.WithdrawalNote)
				if e != nil {
					t.Fatal(e)
				}
				var note any
				if e := json.Unmarshal(raw, &note); e != nil {
					t.Fatal(e)
				}
				expectedReport, ok := c.Expect["report"].(map[string]any)
				if !ok {
					t.Fatal("expected report is not an object")
				}
				if !reflect.DeepEqual(note, expected["withdrawn"]) || result.Report()["baseline_standing"] != expectedReport["baseline_standing"] {
					failure = fmt.Errorf("baseline standing or withdrawal differs")
					return
				}
			}

			if c.Expect["baseline_standing"] == nil && (result.BaselineStanding != "" || len(result.WithdrawalNote) != 0) {
				failure = fmt.Errorf("unexpected baseline standing")
				return
			}

			raw, err := json.Marshal(result.Standing)
			if err != nil {
				t.Fatal(err)
			}
			var got any
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.Expect["standing"]) {
				t.Errorf("standing got %s want %v", raw, c.Expect["standing"])
			}
			raw, err = json.Marshal(saved.Host)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.Expect["host"]) {
				t.Errorf("host got %s want %v", raw, c.Expect["host"])
			}
			raw, err = json.Marshal(saved.Document())
			if err != nil {
				t.Fatal(err)
			}
			var record map[string]any
			if err := json.Unmarshal(raw, &record); err != nil {
				t.Fatal(err)
			}
			for _, field := range []string{"record_version", "spec_version"} {
				if record[field] != kitpath.Version {
					failure = fmt.Errorf("missing %s %s", field, kitpath.Version)
					return
				}
			}
			if _, ok := record["standing"].(map[string]any); !ok {
				failure = fmt.Errorf("missing standing object")
			}
		})
	}
}
