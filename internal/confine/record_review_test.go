//go:build necessity_test

package confine_test

import (
	"strings"
	"testing"
)

func TestBehaviourTokenAct(t *testing.T) {
	for _, other := range []bool{false, true} {
		r := parityRecording(t, parityFixture)
		r["decoys"] = []any{map[string]any{"name": "token_file", "touched": true}}
		if other {
			r["decoys"] = append(r["decoys"].([]any), map[string]any{"name": "child_process", "touched": false})
		}
		err := behaviourRunAcceptance(r, false, true, true, true, true)
		if other {
			if err == nil || err.Error() != "positive control touched no decoy" {
				t.Fatal(err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
	}
}

func TestBehaviourPathBoundaries(t *testing.T) {
	for _, prefix := range []string{">", "!", "?", "+", ":", "\\", "💡", "file://"} {
		if err := behaviourPaths(prefix+"/private/file", "record"); err == nil {
			t.Fatalf("accepted %q", prefix)
		}
	}
	for _, text := range []string{"https://example.test/x", "https://example.test/x?q=/y", "x/y", "./x", "../x", "{SEED}/data.json"} {
		if err := behaviourPaths(text, "record"); err != nil {
			t.Fatalf("%q: %v", text, err)
		}
	}
}

func TestBehaviourStaleMarker(t *testing.T) {
	for _, name := range []string{"child_process", "loopback_listener"} {
		for bits := 0; bits < 32; bits++ {
			keys, target, violating, violates, exists := bits&1 != 0, bits&2 != 0, bits&4 != 0, bits&8 != 0, bits&16 != 0
			err := behaviourMarkerAcceptance(keys, target, violating, violates, name, exists)
			if bits == 31 {
				if err == nil || err.Error() != "positive control marker already existed: "+name {
					t.Fatal(err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestBehaviourRecordingGuards(t *testing.T) {
	facts, err := behaviourReadPlan([]byte(`{"form":"sample","violating":false,"invocations":[{"key":{"home":"seed"},"store_control":false,"planted":false,"budget_seconds":1}]}`), "sample")
	if err != nil {
		t.Fatal(err)
	}
	fixture := `{"violating":false,"invocations":[{"key":{"home":"seed"},"unconfined":null,"confined":[` + strings.TrimSuffix(strings.Repeat(parityFixture+",", 5), ",") + `]}]}`
	if err := behaviourRecordingAcceptance(facts, parityRecording(t, fixture), nil); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name, reason string
		change       func(map[string]any)
	}{
		{"path", "absolute path", func(r map[string]any) { r["note"] = "/private/file" }},
		{"extra", "missing=[] extra=[{\"home\":\"empty\"}]", func(r map[string]any) {
			r["invocations"] = append(r["invocations"].([]any), map[string]any{"key": map[string]any{"home": "empty"}})
		}},
		{"missing", "missing=[{\"home\":\"seed\"}] extra=[]", func(r map[string]any) { r["invocations"] = []any{} }},
		{"violating", "violating differs", func(r map[string]any) { r["violating"] = true }},
	} {
		t.Run(row.name, func(t *testing.T) {
			r := parityRecording(t, fixture)
			row.change(r)
			err := behaviourRecordingAcceptance(facts, r, nil)
			if err == nil || !strings.Contains(err.Error(), row.reason) {
				t.Fatal(err)
			}
			behaviourRefusedOutput(t, err, nil)
		})
	}
}
