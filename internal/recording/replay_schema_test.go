package recording

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestReplaySchemaExamples(t *testing.T) {
	root := matchObject(t, replaySchemaText)
	for _, invalid := range []bool{false, true} {
		base := kitpath.Resolve(".", kitpath.Current) + "/examples"
		if invalid {
			base += "/invalid"
		}
		paths, err := filepath.Glob(filepath.Join(base, "recording-set-*.json"))
		if err != nil || len(paths) == 0 {
			t.Fatal(paths, err)
		}
		for _, path := range paths {
			name := strings.ReplaceAll(strings.TrimSuffix(filepath.Base(path), ".json"), "-", "")
			if invalid {
				name = "invalid" + name
			}
			t.Run(name, func(t *testing.T) {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				value, ok := replayJSON(data)
				if !ok {
					t.Fatal("invalid JSON fixture")
				}
				if got := recordingSchema(root, root, value); got == invalid {
					t.Fatalf("valid=%v want %v", got, !invalid)
				}
			})
		}
	}
}

func TestReplaySchemaKeywords(t *testing.T) {
	for _, row := range []struct{ name, schema, held, refused string }{
		{"required", `{"required":["closed"]}`, `{"closed":"completed"}`, `{}`},
		{"pattern", `{"pattern":"^[A-Z]+$"}`, `"GET"`, `"get"`},
		{"conditional", `{"if":{"properties":{"incomplete":{"const":true}},"required":["incomplete"]},"then":{"properties":{"rule":{"const":"QL32"}}}}`, `{"incomplete":true,"rule":"QL32"}`, `{"incomplete":true,"rule":"QL29"}`},
		{"oneOf", `{"oneOf":[{"type":"string"},{"const":"duplicate"}]}`, `"unique"`, `"duplicate"`},
		{"enum", `{"enum":["completed","bound"]}`, `"bound"`, `"other"`},
		{"minimum", `{"minimum":100}`, `100`, `99`},
		{"maximum", `{"maximum":599}`, `599`, `600`},
		{"minLength", `{"minLength":2}`, `"ab"`, `"a"`},
		{"maxLength", `{"maxLength":2}`, `"ab"`, `"abc"`},
		{"minItems", `{"minItems":1}`, `[1]`, `[]`},
		{"maxItems", `{"maxItems":1}`, `[1]`, `[1,2]`},
	} {
		t.Run(row.name, func(t *testing.T) {
			schema := matchObject(t, row.schema)
			for _, input := range []struct {
				text string
				want bool
			}{{row.held, true}, {row.refused, false}} {
				value, ok := replayJSON([]byte(input.text))
				if !ok {
					t.Fatal("fixture JSON")
				}
				if got := recordingSchema(strictjson.Object{}, schema, value); got != input.want {
					t.Fatalf("input=%s valid=%v want %v", input.text, got, input.want)
				}
			}
		})
	}
}
