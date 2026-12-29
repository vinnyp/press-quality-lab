//go:build scripted

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func reportCase(t *testing.T, id string) (caseassembly.Case, caseassembly.Layout, []string) {
	t.Helper()
	kit := "../../" + kitpath.Offline
	source := filepath.Join(kit, "cases", id)
	var c caseassembly.Case
	if err := caseassembly.Read(filepath.Join(source, "case.json"), &c); err != nil {
		t.Fatal(err)
	}
	runCase := c
	var completionError error
	c, _, completionError = caseassembly.OfflineOracle(kitpath.Resolve(".", "."), source, c)
	if completionError != nil {
		t.Fatal(completionError)
	}
	l := caseassembly.Assemble(t, kit, source, runCase)
	host := filepath.Join(l.Work, "host.json")
	raw, err := json.Marshal(c.Input.Host)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(host, raw, 0600); err != nil {
		t.Fatal(err)
	}
	old := collectionDependencies
	t.Cleanup(func() { collectionDependencies = old })
	collectionDependencies = func(o commandOptions) grade.Dependencies {
		d := old(o)
		d.IDs = func() (int, int) { return 1000, 1000 }
		d.Workspace = func() (*throwaway.Workspace, error) { return throwaway.BeginAt(l.Work) }
		d.ReadStoreRoot = func() (string, error) { return filepath.Join(l.Config, "absent"), nil }
		d.StoreRoot = func() (string, error) { return l.Config, nil }
		d.Write = func(store.Record) error { return nil }
		return d
	}
	args := []string{c.Input.Request, "--approve-unconfined", "--verifier", "scripted", "--host", host, "--behaviour", filepath.Join(kit, "behaviour", c.Input.Form+".json"), "--scope", strings.Join(c.Input.Scope, ",")}
	if l.Baseline != "" {
		args = append(args, "--baseline", l.Baseline)
	}
	args = append(args, filepath.Join(l.Subject, c.Input.SubjectFile))
	return c, l, args
}

func readReport(t *testing.T, diagnostic string) map[string]any {
	t.Helper()
	if !strings.HasSuffix(diagnostic, "\n") {
		t.Fatal("report lacks terminal newline")
	}
	lines := strings.Split(strings.TrimSuffix(diagnostic, "\n"), "\n")
	var report map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &report); err != nil {
		t.Fatal(err, diagnostic)
	}
	reportSchema(t, report)
	// Match the case reader's number representation after schema validation.
	decoder := json.NewDecoder(strings.NewReader(lines[len(lines)-1]))
	decoder.UseNumber()
	if err := decoder.Decode(&report); err != nil {
		t.Fatal(err)
	}
	return report
}

func TestReportCorpus(t *testing.T) {
	t.Setenv("PQL_SCRIPTED_TRACE", "")
	// QE16/QE23: real command paths for all collection exits; 64 and 2 from
	// --named-list are exercised by TestRejectedJSONReport.
	for _, id := range []string{"case-001", "case-010", "case-067", "case-003", "case-071", "case-100", "case-158", "case-169", "case-174", "case-177", "case-181"} {
		t.Run(strings.ReplaceAll(id, "-", "_"), func(t *testing.T) {
			c, _, args := reportCase(t, id)
			var out, diagnostic bytes.Buffer
			code := run(append(args, "--json"), strings.NewReader(""), &out, &diagnostic)
			number, ok := c.Expect["exit_code"].(json.Number)
			if !ok {
				t.Fatal("invalid exit code")
			}
			wantCode, err := number.Int64()
			if err != nil {
				t.Fatal(err)
			}
			if code != int(wantCode) {
				t.Fatal(code, diagnostic.String())
			}
			report := readReport(t, diagnostic.String())
			if !reflect.DeepEqual(report, c.Expect["report"]) {
				t.Fatalf("report got %v want %v", report, c.Expect["report"])
			}
			if expected, ok := c.Expect["judge_output"]; ok {
				decoder := json.NewDecoder(&out)
				decoder.UseNumber()
				var got any
				if err := decoder.Decode(&got); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, expected) {
					t.Fatal("stdout differs from judge", got)
				}
				if err := decoder.Decode(&got); err != io.EOF {
					t.Fatal("extra stdout")
				}
			} else if out.Len() != 0 {
				t.Fatal("rejected run wrote stdout", out.String())
			}
		})
	}
	t.Run("EngineFault", func(t *testing.T) {
		_, _, args := reportCase(t, "case-001")
		old := collectionDependencies
		collectionDependencies = func(o commandOptions) grade.Dependencies {
			d := old(o)
			d.IDs = func() (int, int) { return 0, 0 }
			return d
		}
		var out, diagnostic bytes.Buffer
		if code := run(append(args, "--json"), strings.NewReader(""), &out, &diagnostic); code != 70 {
			t.Fatal(code)
		}
		report := readReport(t, diagnostic.String())
		if report["host"] != "not_determined" || report["standing"] != nil || out.Len() != 0 {
			t.Fatal(report, out.String())
		}
	})
}

func TestWithdrawalReportBeyond64(t *testing.T) {
	t.Setenv("PQL_SCRIPTED_TRACE", "")
	_, l, args := reportCase(t, "case-178")
	var baseline map[string]any
	if err := caseassembly.Read(l.Baseline, &baseline); err != nil {
		t.Fatal(err)
	}
	standings, ok := baseline["standings"].(map[string]any)
	if !ok {
		t.Fatal("missing standings")
	}
	ids := []string{}
	for id := range standings {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	// Two entries can each retain <=64 promotions and together name 65.
	// Descending digests ensure sorting instead of QR8 order is detected.
	for i, id := range ids[:2] {
		refs := []any{}
		for j := 0; j < 33; j++ {
			n := i*32 + j
			digest := fmt.Sprintf("%064x", 1000-n)
			refs = append(refs, map[string]any{"evidence_sha256": digest, "tested_commit": strings.Repeat("c", 40), "build": "TEST1", "arch": "arm64"})

		}
		entry, ok := standings[id].(map[string]any)
		if !ok {
			t.Fatal("invalid standing")
		}
		entry["promotions"] = refs
	}
	raw, err := json.Marshal(baseline)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.Baseline, raw, 0600); err != nil {
		t.Fatal(err)
	}
	var out, diagnostic bytes.Buffer
	if code := run(append(args, "--json"), strings.NewReader(""), &out, &diagnostic); code != 2 {
		t.Fatal(code, diagnostic.String())
	}
	report := readReport(t, diagnostic.String())
	if !reflect.DeepEqual(report["refusal"], map[string]any{"rule": "QR22", "cause": "baseline_confined"}) {
		t.Fatal(report)
	}
	for _, field := range []string{"standing", "baseline_standing", "withdrawn"} {
		if _, present := report[field]; present {
			t.Fatal("obsolete promotion metadata", field)
		}
	}
	out.Reset()
	diagnostic.Reset()
	if code := run(args, strings.NewReader(""), &out, &diagnostic); code != 2 || out.Len() != 0 || !strings.Contains(diagnostic.String(), "Anchor again.") {
		t.Fatal(code, out.String(), diagnostic.String())
	}
	// Verify reading and displaying did not rewrite the stored standing.
	after, err := os.ReadFile(l.Baseline)
	if err != nil || !bytes.Equal(after, raw) {
		t.Fatal("baseline changed", err)
	}
}

func TestStandingScorecardCases(t *testing.T) {
	t.Setenv("PQL_SCRIPTED_TRACE", "")
	for _, row := range []struct{ id, sentence string }{
		{"case-181", "Anchor again."},
		{"case-001", "Network use was not checked, and a result may depend on the network."},
		{"case-964", "These rules are not approved: the build's commit is unknown."},
		{"case-169", "pql grade: green (exit 0)"},
		{"case-158", "These rules are not approved: the build's commit is unknown."},
		{"case-174", "Anchor again."},
	} {
		t.Run(strings.ReplaceAll(row.id, "-", "_"), func(t *testing.T) {
			_, _, args := reportCase(t, row.id)
			old := collectionDependencies
			var saved store.Record
			collectionDependencies = func(o commandOptions) grade.Dependencies {
				d := old(o)
				d.Write = func(r store.Record) error { saved = r; return nil }
				return d
			}
			var out, diagnostic bytes.Buffer
			code := run(args, strings.NewReader(""), &out, &diagnostic)
			if code == 70 || !strings.Contains(out.String()+diagnostic.String(), row.sentence) {
				t.Fatal(code, out.String(), diagnostic.String())
			}
			if row.id == "case-964" && strings.Contains(out.String(), "is not on pql's named list") {
				t.Fatal("earlier promotion described as absent from list", out.String())
			}
			if row.id == "case-181" && strings.Contains(out.String(), "Baseline:") {
				t.Fatal("empty baseline standing displayed", out.String())
			}
			if row.id == "case-001" && strings.Contains(out.String(), "self-test") {
				t.Fatal("obsolete confinement qualification")
			}
			if row.id == "case-169" && strings.Contains(out.String(), "Confinement could not be verified on this machine.") {
				t.Fatal("retired gate advice survived", out.String())
			}
			if row.id == "case-169" {
				input, ok := saved.JudgeInput.(strictjson.Object)
				if !ok {
					t.Fatal("missing judge input")
				}
				required, ok := input["required"].(strictjson.Array)
				if !ok || len(required) == 0 {
					t.Fatal("missing required checks")
				}
				actions := map[string]string{}
				for _, v := range saved.NextActions {
					a, ok := v.(strictjson.Object)
					if !ok {
						t.Fatal(v)
					}
					id, ok := a["check_id"].(string)
					if !ok {
						continue
					}
					text, ok := a["action"].(string)
					if !ok {
						t.Fatal(a)
					}
					actions[id] = text
				}
				for _, v := range required {
					ch, ok := v.(strictjson.Object)
					if !ok {
						t.Fatal(v)
					}
					id, ok := ch["id"].(string)
					if !ok {
						t.Fatal(ch)
					}
					if actions[id] != "" {
						t.Fatal("gate action", id, actions[id])
					}
				}
			}
		})
	}
}
