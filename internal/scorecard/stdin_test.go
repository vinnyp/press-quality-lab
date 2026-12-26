package scorecard

import (
	"bytes"
	"strings"
	"testing"
)

// QE25: the scorecard shows each declared standard input's size and short part.
func TestDeclaredStdinDisplay(t *testing.T) {
	var out bytes.Buffer
	doc := object{"request": "grade", "judge_output": object{}, "listed": object{"stdin": array{object{"words": array{"read"}, "bytes": 12, "short_part": true}, object{"words": array{}, "bytes": 8, "short_part": false}}}}
	if err := Render(&out, doc, nil, func(s string) string { return s }, nil); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"standard input: read: 12 bytes", "a part shorter than 8 bytes is not masked", "standard input: bare binary: 8 bytes"} {
		if !strings.Contains(out.String(), line) {
			t.Fatalf("missing %q in %s", line, out.String())
		}
	}
}
