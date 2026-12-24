//go:build necessity_test

package confine_test

import (
	"encoding/base64"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestBehaviourSealedAcceptance(t *testing.T) {
	root := behaviourRoot(t)
	files, err := filepath.Glob(root + "/docs/specs/conformance-collection-1.4/behaviour/*.json")
	if err != nil || len(files) != 87 {
		t.Fatalf("recordings=%d error=%v", len(files), err)
	}
	for _, file := range files {
		form := strings.TrimSuffix(filepath.Base(file), ".json")
		t.Run(strings.ReplaceAll(form, "-", "_"), func(t *testing.T) {
			facts, err := behaviourReadPlan(parityRead(t, root+"/testdata/collection-subject/plans/"+form+".json"), form)
			if err != nil {
				t.Fatal(err)
			}
			p := parityDestructivePlan(t, parityLoadSubjectPlan(t, root+"/docs/specs/conformance-collection-1.4/subjects/"+form))
			contexts := map[string]plan.Check{}
			for _, row := range facts.Invocations {
				keyPlan := behaviourKeyPlan(t, root, form, p, row.Key)
				ch, reason := behaviourContext(t, keyPlan, facts, row.Key)
				if reason != "" {
					t.Fatalf("%s: %s", parityJSON(row.Key), reason)
				}
				contexts[parityJSON(row.Key)] = ch
			}
			record := parityRecording(t, string(parityRead(t, file)))
			if err := behaviourRecordingAcceptance(facts, record, contexts); err != nil {
				t.Fatalf("%s: %v", form, err)
			}
		})
	}
}

func TestBehaviourRequestAcceptance(t *testing.T) {
	facts, err := behaviourReadPlan([]byte(`{"form":"sample","violating":true,"invocations":[{"key":{"home":"seed"},"violates":true}]}`), "sample")
	if err != nil {
		t.Fatal(err)
	}
	if !facts.Violating || !facts.Invocations[0].Violates {
		t.Fatal("plan violation facts not decoded")
	}
	keys := []observe.Key{{"home": "seed"}}
	if err := behaviourRequest(facts, true, keys); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name      string
		violating bool
		keys      []observe.Key
		reason    string
	}{
		{"violating", false, keys, "violating differs"},
		{"missing", true, nil, `missing=[{"home":"seed"}] extra=[]`},
		{"extra", true, append(append([]observe.Key(nil), keys...), observe.Key{"home": "empty"}), `missing=[] extra=[{"home":"empty"}]`},
		{"duplicate", true, append(append([]observe.Key(nil), keys...), keys[0]), "duplicate invocation"},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := behaviourRequest(facts, row.violating, row.keys)
			if err == nil || !strings.Contains(err.Error(), row.reason) {
				t.Fatal(err)
			}
			behaviourRefusedOutput(t, err, nil)
		})
	}
}

func TestBehaviourRunAcceptance(t *testing.T) {
	good := func() map[string]any { return parityRecording(t, parityFixture) }
	if err := behaviourRunAcceptance(good(), false, false, false, false, true); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name                                           string
		store, violating, violates, positive, accepted bool
		change                                         func(map[string]any)
		reason                                         string
	}{
		{"store_missing", true, false, false, false, true, func(r map[string]any) {}, "store control was not detected"},
		{"store_false", true, false, false, false, true, func(r map[string]any) { behaviourAs[map[string]any](r["home_changes"])["control_detected"] = false }, "store control was not detected"},
		{"unexpected_store", false, false, false, false, true, func(r map[string]any) { behaviourAs[map[string]any](r["home_changes"])["control_detected"] = true }, "unexpected store control"},
		{"read_control", false, false, false, false, true, func(r map[string]any) {
			r["planted"] = map[string]any{"atime_moved": true, "same_file": true, "control_end": nil}
		}, "accepted planted read lacks control end"},
		{"positive_decoy", false, true, true, true, true, func(r map[string]any) {}, "positive control touched no decoy"},
		{"confined_decoy", false, true, true, false, true, func(r map[string]any) { r["decoys"] = []any{map[string]any{"name": "outside", "touched": true}} }, "unexpected touched decoy: outside"},
		{"nonviolating_decoy", false, true, false, true, true, func(r map[string]any) { r["decoys"] = []any{map[string]any{"name": "outside", "touched": true}} }, "unexpected touched decoy: outside"},
	} {
		t.Run(row.name, func(t *testing.T) {
			r := good()
			row.change(r)
			err := behaviourRunAcceptance(r, row.store, row.violating, row.violates, row.positive, row.accepted)
			if err == nil || err.Error() != row.reason {
				t.Fatal(err)
			}
			behaviourRefusedOutput(t, err, nil)
		})
	}
	for _, row := range []struct {
		name                           string
		moved, same, accepted, control bool
	}{
		{"killed", true, true, false, false}, {"unmoved", false, true, true, false}, {"replaced", true, false, true, false}, {"controlled", true, true, true, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			r := good()
			var end any
			if row.control {
				end = map[string]any{"kind": "signal"}
			}
			r["planted"] = map[string]any{"atime_moved": row.moved, "same_file": row.same, "control_end": end}
			if err := behaviourRunAcceptance(r, false, false, false, false, row.accepted); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, positive := range []bool{false, true} {
		r := good()
		r["decoys"] = []any{map[string]any{"name": "token_file", "touched": true}}
		if err := behaviourRunAcceptance(r, false, true, false, positive, true); err != nil {
			t.Fatal(err)
		}
	}
	r := good()
	r["decoys"] = []any{map[string]any{"name": "outside", "touched": true}}
	if err := behaviourRunAcceptance(r, false, true, true, true, true); err != nil {
		t.Fatal(err)
	}
	r = good()
	behaviourAs[map[string]any](r["home_changes"])["control_detected"] = true
	if err := behaviourRunAcceptance(r, true, false, false, false, true); err != nil {
		t.Fatal(err)
	}
}

func TestBehaviourPaths(t *testing.T) {
	for _, text := range []string{"/Use" + "rs/synthetic/file", "/private/tmp/file", "/var/file", "/tmp/file", "/custom/ho" + "me/file", "prefix=\"/custom/work/file\"", "{\"path\":\"/elsewhere/file\"}", "/bin/sh", "`/tmp/file`", `{"path":"\/private/file"}`} {
		for _, field := range []string{"head", "path", "kept"} {
			value := text
			if field == "kept" {
				value = base64.StdEncoding.EncodeToString([]byte(text))
			}
			err := behaviourPaths(map[string]any{field: value}, "record")
			if err == nil || !strings.Contains(err.Error(), "absolute path") {
				t.Fatalf("%s %s: %v", field, text, err)
			}
			behaviourRefusedOutput(t, err, nil)
		}
	}
	for _, argv := range [][]any{{"/bin/sh", "relative"}, {"/usr/bin/awk", "x/y"}, {"/bin/./sh"}, {"/usr/bin/../bin/awk"}} {
		if err := behaviourPaths(argv, "record.invocations.key.computation"); err != nil {
			t.Fatal(err)
		}
	}
	for _, argv := range [][]any{{"relative", "/bin/sh"}, {"/bin/../private/tool"}, {"/usr/local/bin/tool"}} {
		if err := behaviourPaths(argv, "record.invocations.key.computation"); err == nil {
			t.Fatal("accepted", argv)
		}
	}
	if err := behaviourPaths(map[string]any{"head": "relative/file", "kept": "YWJj"}, "record"); err != nil {
		t.Fatal(err)
	}
}

func TestBehaviourRecorderControls(t *testing.T) {
	if err := behaviourCalibration(true); err != nil {
		t.Fatal(err)
	}
	err := behaviourCalibration(false)
	if err == nil || err.Error() != "read calibration did not move" {
		t.Fatal(err)
	}
	behaviourRefusedOutput(t, err, nil)
	for _, row := range []struct {
		status                 string
		compare, allow, refuse bool
	}{{"", false, false, false}, {" M internal/file", false, false, true}, {"?? cmd/file", true, false, true}, {" M testdata/file", true, true, false}, {"", false, true, true}} {
		err := behaviourDirty(row.status, row.compare, row.allow)
		if (err != nil) != row.refuse {
			t.Fatal(row, err)
		}
		if row.refuse {
			want := "recording source differs from HEAD: " + row.status
			if row.allow && !row.compare {
				want = "allow dirty requires compare mode"
			}
			if err.Error() != want {
				t.Fatal(row, err)
			}
			behaviourRefusedOutput(t, err, nil)
		}
	}
	key := observe.Key{"computation": []any{"count"}}
	if err := behaviourComputationOutput(key, map[string]any{"stdout": map[string]any{"bytes": 0}}); err != nil {
		t.Fatal(err)
	}
	if err := behaviourComputationOutput(key, map[string]any{}); err == nil || !strings.Contains(err.Error(), "no stdout") {
		t.Fatal(err)
	}
	if err := behaviourComputationOutput(observe.Key{}, map[string]any{}); err != nil {
		t.Fatal(err)
	}
}

func TestBehaviourAcceptedRead(t *testing.T) {
	ch := plan.Check{Preimage: plan.Object{"probe": "bare", "parameters": plan.Object{"exit_codes": plan.Array{strictjson.Number("7")}}}}
	r := parityRecording(t, strings.Replace(parityFixture, `"code":0`, `"code":7`, 1))
	if !behaviourAccepted(ch, observe.Key{}, r) {
		t.Fatal("accepted code rejected")
	}
	r["end"] = map[string]any{"kind": "signal", "code": 7}
	if behaviourAccepted(ch, observe.Key{}, r) {
		t.Fatal("signal accepted")
	}
	r["end"] = map[string]any{"kind": "exit", "code": 0}
	if behaviourAccepted(ch, observe.Key{}, r) {
		t.Fatal("unaccepted code accepted")
	}
}

func behaviourRefusedOutput(t *testing.T, refusal error, differences []string) {
	t.Helper()
	root, outside := t.TempDir(), t.TempDir()
	target := filepath.Join(outside, "record.json")
	run := parityRecording(t, parityFixture)
	err := behaviourPublish(root, target, []byte("record"), []map[string]any{run, run, run, run, run}, differences, refusal)
	if err == nil {
		t.Fatal("published refused recording")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("published refused recording", err)
	}
}

func TestBehaviourComparePublication(t *testing.T) {
	behaviourRefusedOutput(t, nil, []string{"key: behaviour differs"})
	root, outside := t.TempDir(), t.TempDir()
	target := filepath.Join(outside, "record.json")
	run := parityRecording(t, parityFixture)
	if err := behaviourPublish(root, target, []byte("record"), []map[string]any{run, run, run, run, run}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(target); err != nil || string(b) != "record" {
		t.Fatal(string(b), err)
	}
}

func TestBehaviourComputationInputs(t *testing.T) {
	key := observe.Key{"computation": []any{"count"}, "runbook": "book"}
	pre := plan.Object{"expected": plan.Object{"computation": plan.Object{"argv": plan.Array{"count"}, "captures": plan.Array{"first"}}}}
	runs := []observe.Invocation{{Key: observe.Key{"runbook": "book", "step": "first"}, Run: observe.Run{Stdout: []byte("abc")}}}
	if err := behaviourComputationInputs(key, pre, runs); err != nil {
		t.Fatal(err)
	}
	for _, after := range []bool{false, true} {
		runs[0].Run.StdoutCut = !after
		runs[0].Run.OutputCutAfterExit = after
		err := behaviourComputationInputs(key, pre, runs)
		if err == nil || err.Error() != "requested computation input capture was cut: first" {
			t.Fatal(err)
		}
		behaviourRefusedOutput(t, err, nil)
	}
	runs[0].Key["runbook"] = "other"
	if err := behaviourComputationInputs(key, pre, runs); err != nil {
		t.Fatal(err)
	}
}

func TestBehaviourRecordingShape(t *testing.T) {
	facts, err := behaviourReadPlan([]byte(`{"form":"sample","violating":false,"invocations":[{"key":{"home":"scratch","computation":["count"]},"store_control":false,"planted":false,"budget_seconds":1}]}`), "sample")
	if err != nil {
		t.Fatal(err)
	}
	fixture := `{"violating":false,"invocations":[{"key":{"home":"scratch","computation":["count"]},"unconfined":null,"confined":[` + strings.TrimSuffix(strings.Repeat(parityFixture+",", 5), ",") + `]}]}`
	if err := behaviourRecordingAcceptance(facts, parityRecording(t, fixture), nil); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name, reason string
		change       func(map[string]any)
	}{
		{"unconfined", "unconfined presence differs", func(inv map[string]any) { inv["unconfined"] = parityRecording(t, parityFixture) }},
		{"count", "needs five confined runs", func(inv map[string]any) { inv["confined"] = behaviourAs[[]any](inv["confined"])[:4] }},
		{"stdout", "requested computation has no stdout", func(inv map[string]any) {
			behaviourAs[map[string]any](behaviourAs[[]any](inv["confined"])[0])["stdout"] = nil
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			record := parityRecording(t, fixture)
			row.change(behaviourAs[map[string]any](behaviourAs[[]any](record["invocations"])[0]))
			err := behaviourRecordingAcceptance(facts, record, nil)
			if err == nil || !strings.Contains(err.Error(), row.reason) {
				t.Fatal(err)
			}
			behaviourRefusedOutput(t, err, nil)
		})
	}
}

func TestBehaviourCutNeverStarts(t *testing.T) {
	key := observe.Key{"computation": []any{"count"}, "runbook": "book"}
	pre := plan.Object{"expected": plan.Object{"computation": plan.Object{"argv": plan.Array{"count"}, "captures": plan.Array{"first"}}}}
	for _, cut := range []bool{false, true} {
		calls, before := 0, 0
		capture := &parityCapture{source: behaviourObserveFunc(func(observe.Key, observe.Spec) (observe.Run, error) { calls++; return parityRun(), nil }), runs: []observe.Invocation{{Key: observe.Key{"runbook": "book", "step": "first"}, Run: observe.Run{Stdout: []byte("input"), StdoutCut: cut}}}, before: func(observe.Key, observe.Spec) error { before++; return nil }}
		behaviourGuardCapture(capture)
		_, err := capture.Observe(key, observe.Spec{Preimage: pre})
		if cut {
			if err == nil || err.Error() != "requested computation input capture was cut: first" || calls != 0 || before != 0 || len(capture.runs) != 1 {
				t.Fatalf("err=%v calls=%d before=%d captures=%d", err, calls, before, len(capture.runs))
			}
			behaviourRefusedOutput(t, err, nil)
		} else if err != nil || calls != 1 || before != 1 || len(capture.runs) != 2 {
			t.Fatalf("err=%v calls=%d before=%d captures=%d", err, calls, before, len(capture.runs))
		}
	}
}
