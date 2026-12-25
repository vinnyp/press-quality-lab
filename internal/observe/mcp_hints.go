package observe

import "github.com/vinnyp/press-quality-lab/internal/strictjson"

// ToolHints keeps each listing entry independently, including duplicate names.
type ToolHints struct {
	Name                  string
	ReadOnly, Destructive any
}

// KeepToolHints preserves the four wire states QL48 distinguishes.
func (m *MCPFacts) KeepToolHints(name string, tool strictjson.Object) {
	read, destructive := any("missing"), any("missing")
	if raw, present := tool["annotations"]; present {
		annotations, ok := raw.(strictjson.Object)
		if !ok {
			read, destructive = "malformed", "malformed"
		} else {
			read = hintValue(annotations, "readOnlyHint")
			destructive = hintValue(annotations, "destructiveHint")
		}
	}
	m.Hints = append(m.Hints, ToolHints{Name: name, ReadOnly: read, Destructive: destructive})
}
func hintValue(o strictjson.Object, key string) any {
	v, present := o[key]
	if !present {
		return "missing"
	}
	if b, ok := v.(bool); ok {
		return b
	}
	return "malformed"
}
