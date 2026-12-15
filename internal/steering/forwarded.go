package steering

import (
	"slices"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// Forwarded returns the live-safe names admitted by the served list and scope.
// The subject is validated before this computation.
func Forwarded(served []string, subject strictjson.Object, scope []string) []string {
	object := func(v any) strictjson.Object {
		o, ok := v.(strictjson.Object)
		if !ok {
			return nil
		}
		return o
	}
	array := func(v any) strictjson.Array {
		a, ok := v.(strictjson.Array)
		if !ok {
			return nil
		}
		return a
	}
	declarations := map[string]any{}
	for _, v := range array(object(object(subject["live"])["mcp"])["tools"]) {
		t := object(v)
		name, ok := t["name"].(string)
		if !ok {
			continue
		}
		declarations[name] = t["remote_effect"]
	}
	names := []string{}
	for _, v := range array(object(subject["steering"])["live_safe"]) {
		entry := object(v)
		name, ok := entry["tool"].(string)
		if !ok {
			continue
		}
		effect := declarations[name]
		if slices.Contains(served, name) && (effect == "none" || effect == "writes") && (entry["destructive"] != true || slices.Contains(scope, "destructive")) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}
