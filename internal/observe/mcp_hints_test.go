package observe

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
	"testing"
)

// QL48: annotations preserve boolean, missing and malformed states separately.
func TestToolAnnotationStates(t *testing.T) {
	for _, row := range []struct {
		name              string
		tool              strictjson.Object
		read, destructive any
	}{
		{"absent", strictjson.Object{}, "missing", "missing"},
		{"null", strictjson.Object{"annotations": nil}, "malformed", "malformed"},
		{"array", strictjson.Object{"annotations": strictjson.Array{}}, "malformed", "malformed"},
		{"empty", strictjson.Object{"annotations": strictjson.Object{}}, "missing", "missing"},
		{"booleans", strictjson.Object{"annotations": strictjson.Object{"readOnlyHint": true, "destructiveHint": false}}, true, false},
		{"malformed_read", strictjson.Object{"annotations": strictjson.Object{"readOnlyHint": nil, "destructiveHint": true}}, "malformed", true},
		{"malformed_destructive", strictjson.Object{"annotations": strictjson.Object{"readOnlyHint": false, "destructiveHint": "false"}}, false, "malformed"},
	} {
		t.Run(row.name, func(t *testing.T) {
			m := &MCPFacts{}
			m.KeepToolHints("tool", row.tool)
			want := []ToolHints{{Name: "tool", ReadOnly: row.read, Destructive: row.destructive}}
			if !reflect.DeepEqual(m.Hints, want) {
				t.Fatalf("got %+v want %+v", m.Hints, want)
			}
		})
	}
}
