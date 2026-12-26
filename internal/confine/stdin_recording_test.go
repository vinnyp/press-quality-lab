package confine_test

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"testing"
)

// QT5: a recording is of behaviour version 1.2 exactly when a run has a standard input.
func TestDeclaredStdinRecordingVersion(t *testing.T) {
	inv := func(key observe.Key) any { return map[string]any{"key": key} }
	for _, row := range []struct {
		name string
		keys []any
		want string
	}{
		{"Plain", []any{inv(observe.Key{})}, "1.1"},
		{"Input", []any{inv(observe.Key{"stdin": "1b00c3e1c22a4a49969ee94fabc50d88a3383aa3bc92bd35d45c29b76c2b48a8"})}, "1.2"},
		{"AfterRefusal", []any{inv(observe.Key{"refusal": map[string]any{}}), inv(observe.Key{"stdin": "1b00c3e1c22a4a49969ee94fabc50d88a3383aa3bc92bd35d45c29b76c2b48a8"})}, "1.2"},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := behaviourVersion(row.keys); got != row.want {
				t.Fatalf("version %s want %s", got, row.want)
			}
		})
	}
}
