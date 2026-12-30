//go:build scripted

package main

import (
	"bytes"
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestPR18AnchorScope(t *testing.T) {
	// QE3, GKD8, QT2, X1: anchor scopes select required checks on both judge calls and the baseline.
	for _, name := range []string{"Default", "Wide", "Unknown", "Exact"} {
		t.Run(name, func(t *testing.T) {
			const kit = "../../" + kitpath.Certified
			var c caseassembly.Case
			dir := filepath.Join(kit, "cases", "case-069")
			if err := caseassembly.Read(filepath.Join(dir, "case.json"), &c); err != nil {
				t.Fatal(err)
			}
			l := caseassembly.Assemble(t, kit, dir, c)
			path := filepath.Join(l.Subject, c.Input.SubjectFile)
			var subject map[string]any
			if err := caseassembly.Read(path, &subject); err != nil {
				t.Fatal(err)
			}
			// Add a destructive authored check to an existing recorded step.
			books := scopeValue[[]any](t, subject["runbooks"])
			step := scopeValue[map[string]any](t, scopeValue[[]any](t, scopeValue[map[string]any](t, books[0])["steps"])[0])
			check := scopeValue[map[string]any](t, scopeValue[[]any](t, step["checks"])[0])
			extra := map[string]any{}
			for k, v := range check {
				extra[k] = v
			}
			extra["dimension"] = "destructive-guard"
			step["checks"] = append(scopeValue[[]any](t, step["checks"]), extra)
			data, err := json.Marshal(subject)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			recording, err := os.ReadFile(filepath.Join(kit, "behaviour", "known-good.json"))
			if err != nil {
				t.Fatal(err)
			}
			host := []byte(`{"system":{"kind":"macos","os_version":"X-test.1","os_build":"synthetic","arch":"arm64","binary_commit":"unknown"},"variants":{"subject":{"applied":true,"sandbox_exec_exit":null},"computation":{"applied":true,"sandbox_exec_exit":null}},"confinement":{"applied":true,"sandbox_exec_exit":null},"self_test":"passed","known_fast":"within","read_calibration":"moved","store_control":"detected","read_control":"killed","private_copy":"unchanged","kill_attribution":[]}`)
			root := filepath.Join(t.TempDir(), "store")
			old := collectionDependencies
			defer func() { collectionDependencies = old }()
			wantScope := []any{"conformance"}
			args := []string{"anchor", path, "--json"}
			if name != "Default" {
				scope := "conformance,destructive"
				wantScope = []any{"conformance", "destructive"}
				if name == "Unknown" {
					scope = "conformance,unknown"
					wantScope = []any{"conformance", "unknown"}
				}
				if name == "Exact" {
					scope = "destructive,conformance"
					wantScope = []any{"destructive", "conformance"}
				}
				args = append(args, "--scope", scope)
			}
			calls := 0
			requiredIDs := []map[string]bool{}
			collectionDependencies = func(commandOptions) grade.Dependencies {
				return grade.Dependencies{OfflineApproval: func(grade.Planned) error { return nil }, IDs: func() (int, int) { return 1000, 1000 }, ReadStoreRoot: func() (string, error) { return root, nil }, StoreRoot: func() (string, error) { return root, nil }, Workspace: func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(t.TempDir(), "runs")) },
					Source: func(grade.Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
						s, e := scripted.Read(host, recording, &bytes.Buffer{})
						return s, func() error { return nil }, e
					},
					Judge: func(b []byte) ([]byte, int) {
						calls++
						var input map[string]any
						if err := json.Unmarshal(b, &input); err != nil {
							t.Fatal(err)
						}
						if !reflect.DeepEqual(input["scope"], wantScope) {
							t.Fatalf("call %d scope=%v want %v", calls, input["scope"], wantScope)
						}
						found := false
						ids := map[string]bool{}
						for _, v := range scopeValue[[]any](t, input["required"]) {
							r := scopeValue[map[string]any](t, v)
							if r["dimension"] == "destructive-guard" {
								found = true
								ids[scopeValue[string](t, r["id"])] = true
							}
						}
						requiredIDs = append(requiredIDs, ids)
						if name != "Unknown" && found != (name != "Default") {
							t.Fatalf("call %d destructive required=%v", calls, found)
						}
						return judge.Judge(b)
					},
				}
			}
			var out, diagnostic bytes.Buffer
			code := run(args, bytes.NewReader(nil), &out, &diagnostic)
			if name == "Unknown" {
				if code != 2 || calls != 1 || !bytes.Contains(diagnostic.Bytes(), []byte("X1: user caused pre-check rejection")) {
					t.Fatal(code, calls, out.String(), diagnostic.String())
				}
				return
			}
			if code != 0 || calls != 2 {
				t.Fatal(code, calls, out.String(), diagnostic.String())
			}
			paths, err := filepath.Glob(filepath.Join(root, "*", "baselines", "*.json"))
			if err != nil || len(paths) != 1 {
				t.Fatal(paths, err)
			}
			var baseline map[string]any
			if err := caseassembly.Read(paths[0], &baseline); err != nil {
				t.Fatal(err)
			}
			found := false
			authored := false
			for _, v := range scopeValue[[]any](t, scopeValue[map[string]any](t, baseline["baseline"])["entries"]) {
				r := scopeValue[map[string]any](t, v)
				if r["dimension"] == "destructive-guard" {
					found = true
					id := scopeValue[string](t, r["check_id"])
					pre := scopeValue[map[string]any](t, scopeValue[map[string]any](t, baseline["preimages"])[id])
					if pre["runbook"] == scopeValue[map[string]any](t, books[0])["name"] && pre["step"] == step["name"] {
						if !requiredIDs[0][id] || !requiredIDs[1][id] {
							t.Fatal("authored check missing from judge call", id, requiredIDs)
						}
						authored = true
					}
				}
			}
			if found != (name != "Default") || authored != (name != "Default") {
				t.Fatal("baseline destructive entry", found)
			}
		})
	}
}

func scopeValue[T any](t *testing.T, v any) T {
	t.Helper()
	result, ok := v.(T)
	if !ok {
		t.Fatalf("unexpected scope fixture type %T", v)
	}
	return result
}
