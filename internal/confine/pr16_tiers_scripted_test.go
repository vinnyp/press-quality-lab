//go:build scripted

package confine_test

import (
	"bytes"
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"io"
	"os"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestPR16RealTiers(t *testing.T) {
	// QE9: a non-scripted grade retains each evidence and target tier from case-069.
	file, _ := gateSubject(t)
	recording, err := os.ReadFile("../../" + kitpath.Collection10 + "/behaviour/known-good.json")
	if err != nil {
		t.Fatal(err)
	}
	host := []byte(`{"system":{"kind":"macos","os_version":"X-test.1","os_build":"synthetic","arch":"arm64","binary_commit":"unknown"},"variants":{"subject":{"applied":true,"sandbox_exec_exit":null},"computation":{"applied":true,"sandbox_exec_exit":null}},"confinement":{"applied":true,"sandbox_exec_exit":null},"self_test":"passed","known_fast":"within","read_calibration":"moved","store_control":"detected","read_control":"killed","private_copy":"unchanged","kill_attribution":[]}`)
	var trace bytes.Buffer
	source, err := scripted.Read(host, recording, &trace)
	if err != nil {
		t.Fatal(err)
	}
	var saved store.Record
	d := grade.Dependencies{ReadStoreRoot: func() (string, error) { return t.TempDir() + "/absent", nil }, IDs: func() (int, int) { return 1000, 1000 }, Write: func(r store.Record) error { saved = r; return nil }, Source: func(grade.Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
		return source, func() error { return nil }, nil
	}}
	code, err := grade.Run(grade.Options{SubjectFile: file, Scope: []string{"conformance"}, Scripted: false}, d, io.Discard)
	if err != nil || code == 70 {
		t.Fatalf("grade %d %v", code, err)
	}
	data, err := os.ReadFile("../../" + kitpath.Collection10 + "/cases/case-069/input.json")
	if err != nil {
		t.Fatal(err)
	}
	var expected struct {
		Evidence []struct {
			CheckID string `json:"check_id"`
			Tier    string
			Targets []struct{ Kind, ID, Tier string }
		}
	}
	if err := json.Unmarshal(data, &expected); err != nil {
		t.Fatal(err)
	}
	doc, ok := saved.JudgeInput.(strictjson.Object)
	if !ok {
		t.Fatal("missing judge input")
	}
	evidence, ok := doc["evidence"].(strictjson.Array)
	if !ok || len(evidence) != len(expected.Evidence) {
		t.Fatalf("evidence %d want %d", len(evidence), len(expected.Evidence))
	}
	want := map[string]any{}
	for _, e := range expected.Evidence {
		targets := map[string]string{}
		for _, target := range e.Targets {
			targets[target.Kind+":"+target.ID] = target.Tier
		}
		want[e.CheckID] = struct {
			Tier    string
			Targets map[string]string
		}{e.Tier, targets}
	}
	got := map[string]any{}
	for _, v := range evidence {
		e, ok := v.(strictjson.Object)
		if !ok {
			t.Fatalf("evidence is %T", v)
		}
		targets := map[string]string{}
		list, ok := e["targets"].(strictjson.Array)
		if !ok || len(list) == 0 {
			t.Fatalf("missing targets %v", e)
		}
		for _, v := range list {
			target, ok := v.(strictjson.Object)
			if !ok {
				t.Fatalf("target is %T", v)
			}
			targets[tierString(t, target, "kind")+":"+tierString(t, target, "id")] = tierString(t, target, "tier")
		}
		got[tierString(t, e, "check_id")] = struct {
			Tier    string
			Targets map[string]string
		}{tierString(t, e, "tier"), targets}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tiers got %v want %v", got, want)
	}
}

func tierString(t *testing.T, object strictjson.Object, key string) string {
	t.Helper()
	value, ok := object[key].(string)
	if !ok {
		t.Fatalf("%s is %T", key, object[key])
	}
	return value
}
