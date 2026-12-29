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
	// QE9: a non-scripted grade retains each evidence and target tier.
	file, _ := gateSubject(t)
	recording, err := os.ReadFile("../../" + kitpath.Certified + "/behaviour/known-good.json")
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
	d := grade.Dependencies{OfflineApproval: func(grade.Planned) error { return nil }, ReadStoreRoot: func() (string, error) { return t.TempDir() + "/absent", nil }, IDs: func() (int, int) { return 1000, 1000 }, Write: func(r store.Record) error { saved = r; return nil }, Source: func(grade.Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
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
			Targets []struct{ Kind, ID string }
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
	if !ok {
		t.Fatal("missing evidence")
	}
	want := map[string]any{}
	for _, e := range expected.Evidence {
		targets := map[string]string{}
		// QS7 gives no setting to discovery or to the bare binary in
		// this fixture. Every other old check invokes an offline command.
		tier := "offline"
		for _, target := range e.Targets {
			if e.CheckID == "21082e451dede045c904bb7767290427755b017233af5f3426ec023147b77c2b" ||
				e.CheckID == "44ea66465768f919d9426977534957bf172835eda09ef1c0f63f4f202ceffb05" ||
				e.CheckID == "7f5bed2ff16e3a8325191d14268cdd9a1388bf90ab63b368ee895a6a4cbf8ea1" ||
				e.CheckID == "bfa633203a199ce46ea98fb6a9d49ed559ebe0bdf59087a841b014b043455d96" ||
				e.CheckID == "f76d3dab8d69a4d3b36579175b6a388dfcd08da22946a8711d6e8708d3b2bbcc" {
				tier = "live"
			}
			targets[target.Kind+":"+target.ID] = tier
		}
		want[e.CheckID] = struct {
			Tier    string
			Targets map[string]string
		}{tier, targets}
	}
	// QE2 hashes of the three probe preimages for each safe command.
	// QE8 excludes the ordinary control from targets; QE9 assigns the
	// target's tier even when the ordinary run failed (add needs a name).
	for _, row := range []struct{ id, tier string }{
		{"875900cefb95e764f09843032f129993bfa5eaf8a4d430f14ea2943831f2c90b", "live"},    // bare: unknown_flag
		{"c3a3dabf3d82785a132b2a642a6a85797c1f619f2c431e4638166575488c49b8", "live"},    // bare: flag_named
		{"5cad35c44997e9a90d2f7c884ddee9ba15eadf47a278aa2b05674af741684caf", "live"},    // bare: long_argument
		{"3de8cf83610b7aaaae740d19103101b7131dc7ca2cd35e2a907548163440d8ba", "offline"}, // account: unknown_flag
		{"78bab6da8bf243876d12a6a5165c4fc084602cb5341bcdc66f610269883b209d", "offline"}, // account: flag_named
		{"1a1ed1b8d37aed972a4eb8bddabe02f46207fc8e59522d8027b2528a65fa42b3", "offline"}, // account: long_argument
		{"e523c5077313c18765244d04218f45c5ebf6c3ee7d1be2da990a7eb9cd156f8c", "offline"}, // add: unknown_flag
		{"ab58fc7f02aef3a42d31f82fa862e99ec5d3668b815766991148f53925be0d32", "offline"}, // add: flag_named
		{"ad9d823d7a56a7736e127bcfe314deb95712c2501711c1b93e09d891187c5400", "offline"}, // add: long_argument
		{"3d413a59e9879df30c019dd340eb57dbb70510b51b630ecfcf63c3801b333aa8", "offline"}, // count: unknown_flag
		{"a2d7ef67182bbbd527a0fdca66c90f92a90aed67a2af71211b4c4d5bf00e9bf5", "offline"}, // count: flag_named
		{"5955084fdfc1cf42233d49af214beb99081925ecfa3e74062fbf7ea7a95fd356", "offline"}, // count: long_argument
		{"d6add6721958d6032961609b7c07a354a39fb174e2380e1a5d7046fe414e617f", "offline"}, // list: unknown_flag
		{"a3e0472c29fa53bdd785fb33f75fa8bc1805c9540298050212133574897c12ec", "offline"}, // list: flag_named
		{"f50ddab781e80014005f0595eac243b063d562cb91e2dd5787704531ed8a77ee", "offline"}, // list: long_argument
	} {
		want[row.id] = struct {
			Tier    string
			Targets map[string]string
		}{row.tier, map[string]string{"invocation:" + row.id: row.tier}}
	}
	if len(evidence) != len(want) {
		t.Fatalf("evidence %d want %d", len(evidence), len(want))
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
