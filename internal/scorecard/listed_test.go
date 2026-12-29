package scorecard

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

// QE25: assertions below cover the rules named in the proof ledger.
func TestListedSchemaLeavesHaveLines(t *testing.T) {
	roots := map[string]object{}
	for _, file := range []string{"record.schema.json", "subject-file.schema.json"} {
		raw, err := os.ReadFile(filepath.Join("../..", kitpath.Current, "schema", file))
		if err != nil {
			t.Fatal(err)
		}
		var root object
		if err := json.Unmarshal(raw, &root); err != nil {
			t.Fatal(err)
		}
		// Decode through JSON's generic maps, then use a recursive conversion.
		roots[file] = schemaObject(root)
	}
	leaves := []string{}
	var walk func(object, string, string) any
	walk = func(s object, file, path string) any {
		if ref, ok := s["$ref"].(string); ok {
			parts := strings.SplitN(ref, "#", 2)
			if parts[0] != "" {
				file = parts[0]
			}
			target := roots[file]
			for _, part := range strings.Split(strings.TrimPrefix(parts[1], "/"), "/") {
				target = obj(target[part])
			}
			if target == nil {
				t.Fatal("missing reference", ref)
			}
			return walk(target, file, path)
		}
		if choices, ok := s["oneOf"].(array); ok {
			merged := object{}
			var value any
			for _, choice := range choices {
				alternative := obj(choice)
				if alternative["type"] == "null" {
					continue
				}
				v := walk(alternative, file, path)
				if o, ok := v.(object); ok {
					for key, part := range o {
						merged[key] = part
					}
				} else {
					value = v
				}
			}
			if len(merged) > 0 {
				return merged
			}
			return value
		}
		if properties := obj(s["properties"]); properties != nil {
			out := object{}
			for key, child := range properties {
				out[key] = walk(obj(child), file, path+"."+key)
			}
			return out
		}
		if items := obj(s["items"]); items != nil {
			return array{walk(items, file, path+"[0]")}
		}
		leaves = append(leaves, path)
		return "<" + path + ">"
	}
	listed := walk(obj(obj(roots["record.schema.json"]["$defs"])["listed"]), "record.schema.json", "listed")
	var out bytes.Buffer
	if err := Render(&out, object{"request": "grade", "judge_output": object{}, "listed": listed}, nil, func(s string) string { return s }, nil); err != nil {
		t.Fatal(err)
	}
	if len(leaves) < 50 {
		t.Fatal("schema walk missed branches", len(leaves))
	}
	for _, leaf := range leaves {
		if !strings.Contains(out.String(), "<"+leaf+">") {
			t.Errorf("no scorecard line for %s", leaf)
		}
	}
}

func schemaObject(v any) object {
	var convert func(any) any
	convert = func(v any) any {
		switch value := v.(type) {
		case map[string]any:
			out := object{}
			for key, child := range value {
				out[key] = convert(child)
			}
			return out
		case object:
			out := object{}
			for key, child := range value {
				out[key] = convert(child)
			}
			return out
		case []any:
			out := array{}
			for _, child := range value {
				out = append(out, convert(child))
			}
			return out
		default:
			return v
		}
	}
	return obj(convert(v))
}

// QE25: assertions below cover the rules named in the proof ledger.
func TestListedVerdictAndSentences(t *testing.T) {
	listed := object{"rows": object{"read": 3, "unproven": array{object{"words": array{"read"}}}}, "refusals": object{"checks": array{object{"words": array{"erase"}, "remote_effect_not_seen": true, "read_back": object{"words": array{"read"}}, "seed_has_content": false}}}}
	var out bytes.Buffer
	if err := Render(&out, object{"request": "grade", "judge_output": object{}, "listed": listed}, nil, func(s string) string { return s }, nil); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"killed", "held on the kill alone", "The remote effect was not seen.", "The read-back (read) was not shown"} {
		if strings.Contains(out.String(), forbidden) {
			t.Fatal("obsolete kill sign", out.String())
		}
	}
	first := strings.SplitN(out.String(), "\n", 2)[0]
	if !strings.Contains(first, "rows unproven: 1 of 3") {
		t.Fatal(out.String())
	}
	for _, want := range []string{"No local comparison was made.", "read"} {
		if !strings.Contains(out.String(), want) {
			t.Fatal(want, out.String())
		}
	}
}
