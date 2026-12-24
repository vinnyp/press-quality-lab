package scorecard

import (
	"bytes"
	"strings"
	"testing"
)

func TestLiveListedDisplay(t *testing.T) {
	doc := object{"request": "grade", "mode": "live", "live": object{}, "judge_output": object{}, "listed": object{"hints": object{"writers_compared": 0, "destructive_compared": 0, "tools": array{object{"tool": "reader", "read_only_hint": "missing"}}}, "exclusions": object{"declared": 2, "ran": 0, "entries": array{object{"reason": "requires input"}}, "gaps": array{"bounding"}, "destructive_tools": array{"erase"}}}}
	var out bytes.Buffer
	if err := Render(&out, doc, nil, func(s string) string { return s }, nil); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"MCP hints: writers compared=0; destructive compared=0", "live entries run: 0 of 2", "requires input", "read_only_hint", "bounding", "erase"} {
		if !strings.Contains(out.String(), line) {
			t.Fatalf("missing %q in %s", line, out.String())
		}
	}
}
