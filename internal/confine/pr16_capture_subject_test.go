package confine_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func seedCaptureSubject(t *testing.T, d map[string]any) {
	t.Helper()
	array := func(v any, minimum int) []any {
		a, ok := v.([]any)
		if !ok || len(a) < minimum {
			t.Fatalf("fixture array: %T", v)
		}
		return a
	}
	object := func(v any) map[string]any {
		o, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("fixture object: %T", v)
		}
		return o
	}
	steps := array(object(array(d["runbooks"], 1)[0])["steps"], 2)
	check := object(array(object(steps[1])["checks"], 1)[0])
	check["predicate"] = "row_count"
	check["path"] = "/widgets"
	check["expected"] = map[string]any{"computation": map[string]any{"argv": []any{"computations/capture", "{SEED}/data.json", "{CAPTURE:list all}"}, "budget_seconds": 10, "declared_files": []any{}, "captures": []any{"list all"}}}
}

func TestPR16SeedCaptureSubject(t *testing.T) {
	// QA4, QA5: the macOS fixture declares an earlier capture and its computation;
	// parsing validates the schema without executing someone else's computation.
	file, _ := gateSubject(t)
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	seedCaptureSubject(t, doc)
	data, err = json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := subject.Parse(data); err != nil {
		t.Fatal(err)
	}
}
