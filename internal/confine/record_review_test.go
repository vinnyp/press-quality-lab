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
			r["decoys"] = append(behaviourAs[[]any](r["decoys"]), map[string]any{"name": "child_process", "touched": false})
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
	for _, prefix := range []string{">", "!", "?", "+", ":", "\\", "💡", "file://", "https://example.test,"} {
		if err := behaviourPaths(prefix+"/private/file", "record"); err == nil {
			t.Fatalf("accepted %q", prefix)
		}
	}
	for _, text := range []string{"https://example.test/x", "https://example.test/x?q=/y", "x/y", "./x", "../x", "{SEED}/data.json", "a / b", "<a>/<b>", "https://example.test/a,b/c"} {
		if err := behaviourPaths(text, "record"); err != nil {
			t.Fatalf("%q: %v", text, err)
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
			r["invocations"] = append(behaviourAs[[]any](r["invocations"]), map[string]any{"key": map[string]any{"home": "empty"}})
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
