package scorecard

import (
	"bytes"
	"strings"
	"testing"
)

func TestU10ModeDisplay(t *testing.T) {
	// QL5, QL7: display the supplied mode, grade identity and limits without rollups.
	for _, mode := range []string{"live", "replay"} {
		doc := object{"mode": mode, "live": object{"grade_id": "synthetic-grade", "statements": array{"synthetic statement"}}}
		var b bytes.Buffer
		if e := Render(&b, doc, nil, func(s string) string { return s }, nil); e != nil {
			t.Fatal(e)
		}
		for _, want := range []string{"mode: " + mode + "; standing: none", "grade id: synthetic-grade", "synthetic statement"} {
			if !strings.Contains(b.String(), want) {
				t.Fatal(want, b.String())
			}
		}
	}
}
