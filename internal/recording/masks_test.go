package recording

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func recordingWithMasks(t *testing.T) (string, string) {
	t.Helper()
	root := copyReplayFixture(t)
	editReplayJSON(t, root, "facts.json", func(doc map[string]any) { doc["spec_version"] = "1.5"; doc["recording_version"] = "2" })
	names, err := filepath.Glob(filepath.Join(root, "exchanges", "*.jsonl"))
	if err != nil || len(names) != 1 {
		t.Fatalf("exchange fixture: %v %v", names, err)
	}
	name := "exchanges/" + filepath.Base(names[0])
	editReplayJSON(t, root, name, func(doc map[string]any) {
		doc["masks"] = map[string]any{"target": []any{}, "request_headers": []any{}, "request_body": []any{}, "response_headers": []any{}, "response_body": []any{}, "location": []any{}}
	})
	completeReplayFixture(t, root)
	return root, name
}

// QL54, QL55: each condition that makes a set of version 1.5 unusable.
func TestRecordingMaskValidation(t *testing.T) {
	root, name := recordingWithMasks(t)
	assertReplayUsable(t, root)
	for _, kind := range []string{"outside", "overlap", "order", "header", "location", "not_number", "below_range", "above_range", "ordinal_conflict", "missing"} {
		t.Run(kind, func(t *testing.T) {
			root, name := recordingWithMasks(t)
			editReplayJSON(t, root, name, func(doc map[string]any) {
				masks, masksOK := doc["masks"].(map[string]any)
				if !masksOK {
					t.Fatalf("expected map[string]any, got %T", doc["masks"])
				}
				span := func(at, length int, value any) map[string]any {
					return map[string]any{"at": at, "length": length, "value": value}
				}
				req, reqOK := doc["request"].(map[string]any)
				if !reqOK {
					t.Fatalf("expected map[string]any, got %T", doc["request"])
				}
				req["target"] = "2000000000/2000001009"
				switch kind {
				case "outside":
					masks["target"] = []any{span(21, 1, nil)}
				case "overlap":
					masks["target"] = []any{span(0, 3, nil), span(2, 3, nil)}
				case "order":
					masks["target"] = []any{span(4, 1, nil), span(0, 1, nil)}
				case "header":
					p := span(0, 1, nil)
					p["header"] = 255
					masks["request_headers"] = []any{p}
				case "location":
					p := span(0, 1, nil)
					p["member"] = "rewritten"
					doc["location"] = map[string]any{"original": "okay", "rewritten": nil}
					masks["location"] = []any{p}
				case "not_number":
					req["target"] = "abcdefghij"
					masks["target"] = []any{span(0, 10, 1)}
				case "below_range":
					req["target"] = "1999999999"
					masks["target"] = []any{span(0, 10, 1)}
				case "above_range":
					req["target"] = "2147483648"
					masks["target"] = []any{span(0, 10, 1)}
				case "ordinal_conflict":
					masks["target"] = []any{span(0, 10, 1), span(11, 10, 1)}
				case "missing":
					delete(masks, "target")
				}
			})
			completeReplayFixture(t, root)
			set, err := ReadReplay(root, replayOrigin, "/api")
			if err != nil || set.Unusable == "" {
				t.Fatalf("accepted %s: %v %v", kind, set, err)
			}
			if kind != "missing" && !strings.Contains(set.Unusable, "mask") {
				t.Fatalf("wrong refusal: %s", set.Unusable)
			}
		})
	}
	// Integrity covers provenance too.
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, name), append(data, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	set, err := ReadReplay(root, replayOrigin, "/api")
	if err != nil || set.Unusable != "recording digest mismatch" {
		t.Fatalf("digest: %v %v", set, err)
	}
}

// QE1, QL54, QL55: the recording version each specification version allows.
func TestRecordingMaskVersions(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		t.Run("version"+version, func(t *testing.T) {
			root, name := recordingWithMasks(t)
			if version == "1" {
				editReplayJSON(t, root, "facts.json", func(doc map[string]any) { doc["recording_version"] = "1"; doc["spec_version"] = "1.4" })
			} else {
				editReplayJSON(t, root, name, func(doc map[string]any) { delete(doc, "masks") })
			}
			completeReplayFixture(t, root)
			set, err := ReadReplay(root, replayOrigin, "/api")
			if err != nil || set.Unusable != "recording masks version differs" {
				t.Fatalf("version: %v %v", set, err)
			}
		})
	}
	t.Run("wrong_pair_1_5", func(t *testing.T) {
		// Without masks the lines fit recording version 1, so only the pair is wrong.
		root, name := recordingWithMasks(t)
		editReplayJSON(t, root, name, func(doc map[string]any) { delete(doc, "masks") })
		editReplayJSON(t, root, "facts.json", func(doc map[string]any) { doc["recording_version"] = "1" })
		completeReplayFixture(t, root)
		set, err := ReadReplay(root, replayOrigin, "/api")
		if err != nil || set.Unusable != "recording schema: facts.json" {
			t.Fatalf("version pairing: %v %v", set, err)
		}
	})
	for _, spec := range []string{"1.2", "1.3", "1.4"} {
		t.Run("wrong_pair_"+strings.ReplaceAll(spec, ".", "_"), func(t *testing.T) {
			root, _ := recordingWithMasks(t)
			editReplayJSON(t, root, "facts.json", func(doc map[string]any) { doc["spec_version"] = spec })
			completeReplayFixture(t, root)
			set, err := ReadReplay(root, replayOrigin, "/api")
			if err != nil || set.Unusable != "recording schema: facts.json" {
				t.Fatalf("version pairing: %v %v", set, err)
			}
		})
	}
}
