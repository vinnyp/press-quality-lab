package scorecard

import (
	"bytes"
	"strings"
	"testing"
)

func TestU18CostDisplay(t *testing.T) {
	doc := object{"mode": "live", "live": object{"summary": object{"cost_report": object{"calls": array{object{"target": object{"words": array{"read"}}, "calls": 2, "cost": "0.5"}}, "overruns": array{object{"target": object{"words": array{"read"}}, "calls_over": 1, "cost_over": "0.25"}}, "total_calls": 3, "total_cost": "0.5", "bypass_counted": false}}}}
	var b bytes.Buffer
	if e := Render(&b, doc, nil, func(s string) string { return s }, nil); e != nil {
		t.Fatal(e)
	}
	for _, want := range []string{`calls {"words":["read"]}: calls=2 cost=0.5`, `overrun {"words":["read"]}: calls=1 cost=0.25`, `total calls: 3; total cost: 0.5`, `Calls bypassing the base URL were not counted.`} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %q: %s", want, b.String())
		}
	}
}
