//go:build scripted

package grade

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"testing"
)

func traceList(trace []byte) ([]map[string]any, error) {
	var actual []map[string]any
	decoder := json.NewDecoder(bytes.NewReader(trace))
	for {
		var event struct {
			Kind  string
			Value json.RawMessage
		}
		err := decoder.Decode(&event)
		if err == io.EOF {
			return actual, nil
		}
		if err != nil {
			return nil, err
		}
		if event.Kind == "served" {
			var key map[string]any
			if err := json.Unmarshal(event.Value, &key); err != nil {
				return nil, err
			}
			actual = append(actual, key)
		}
	}
}
func traceMatches(actual, expected []map[string]any) bool { return reflect.DeepEqual(actual, expected) }
func compareTrace(t *testing.T, trace, recording []byte, host, subject, input, preimages map[string]any, predictions map[string]tracePrediction) {
	t.Helper()
	// QT5, QA7: ordered lists catch duplication as well as missing or reordered runs.
	expected := independentTrace(t, recording, host, subject, input, preimages, predictions)
	actual, err := traceList(trace)
	if err != nil {
		t.Fatal(err)
	}
	if !traceMatches(actual, expected) {
		t.Errorf("served order got %v want %v", actual, expected)
	}
}
