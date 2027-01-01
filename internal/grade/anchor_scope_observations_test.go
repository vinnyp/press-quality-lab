package grade

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/judge"
)

// QE3: both judge calls and the published baseline use the requested scopes.
// This preserves TestPR18AnchorScope without an offline recording reader.
func TestAnchorScopeObservations(t *testing.T) {
	for _, name := range []string{"Default", "Wide", "Unknown", "Exact"} {
		t.Run(name, func(t *testing.T) {
			o, d, root := scriptedAnchorFixture(t)
			data, err := os.ReadFile(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			var sub map[string]any
			if err := json.Unmarshal(data, &sub); err != nil {
				t.Fatal(err)
			}
			books := requireFixtureType[[]any](t, sub["runbooks"])
			book := requireFixtureType[map[string]any](t, books[0])
			step := requireFixtureType[map[string]any](t, requireFixtureType[[]any](t, book["steps"])[0])
			checks := requireFixtureType[[]any](t, step["checks"])
			original := requireFixtureType[map[string]any](t, checks[0])
			extra := map[string]any{}
			for k, v := range original {
				extra[k] = v
			}
			extra["dimension"] = "destructive-guard"
			step["checks"] = append(checks, extra)
			data, err = json.Marshal(sub)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(o.SubjectFile, data, 0600); err != nil {
				t.Fatal(err)
			}
			switch name {
			case "Wide":
				o.Scope = []string{"conformance", "destructive"}
			case "Unknown":
				o.Scope = []string{"conformance", "unknown"}
			case "Exact":
				o.Scope = []string{"destructive", "conformance"}
			}
			wantScope := make([]any, len(o.Scope))
			for i, s := range o.Scope {
				wantScope[i] = s
			}
			calls := 0
			requiredIDs := []map[string]bool{}
			d.Judge = func(data []byte) ([]byte, int) {
				calls++
				var in map[string]any
				if err := json.Unmarshal(data, &in); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(in["scope"], wantScope) {
					t.Fatalf("call %d scope=%v want %v", calls, in["scope"], wantScope)
				}
				found := false
				ids := map[string]bool{}
				for _, v := range requireFixtureType[[]any](t, in["required"]) {
					r := requireFixtureType[map[string]any](t, v)
					if r["dimension"] == "destructive-guard" {
						found = true
						ids[requireFixtureType[string](t, r["id"])] = true
					}
				}
				requiredIDs = append(requiredIDs, ids)
				if name != "Unknown" && found != (name != "Default") {
					t.Fatalf("call %d destructive required=%t", calls, found)
				}
				return judge.Judge(data)
			}
			code, err := Run(o, d, io.Discard)
			if name == "Unknown" {
				if code != 2 || calls != 1 || err == nil || !strings.Contains(err.Error(), "X1") {
					t.Fatal(code, calls, err)
				}
				return
			}
			if code != 0 || calls != 2 || err != nil {
				t.Fatal(code, calls, err)
			}
			paths, err := filepath.Glob(filepath.Join(root, "*", "baselines", "*.json"))
			if err != nil || len(paths) != 1 {
				t.Fatal(paths, err)
			}
			data, err = os.ReadFile(paths[0])
			if err != nil {
				t.Fatal(err)
			}
			var baseline map[string]any
			if err := json.Unmarshal(data, &baseline); err != nil {
				t.Fatal(err)
			}
			found, authored := false, false
			for _, v := range requireFixtureType[[]any](t, requireFixtureType[map[string]any](t, baseline["baseline"])["entries"]) {
				r := requireFixtureType[map[string]any](t, v)
				if r["dimension"] == "destructive-guard" {
					found = true
					id := requireFixtureType[string](t, r["check_id"])
					pre := requireFixtureType[map[string]any](t, requireFixtureType[map[string]any](t, baseline["preimages"])[id])
					if pre["runbook"] == book["name"] && pre["step"] == step["name"] {
						if !requiredIDs[0][id] || !requiredIDs[1][id] {
							t.Fatal("authored check missing from judge call", id)
						}
						authored = true
					}
				}
			}
			if found != (name != "Default") || authored != (name != "Default") {
				t.Fatal("baseline destructive entry", found, authored)
			}
		})
	}
}
