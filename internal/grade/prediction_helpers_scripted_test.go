//go:build scripted

package grade

import (
	"encoding/json"
	"testing"
)

// predictedEnding remains a fixture type for the scripted source's unit tests.
type predictedEnding struct {
	Phase string   `json:"phase"`
	Rules []string `json:"rules"`
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
