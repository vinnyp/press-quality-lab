package store

import (
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QR20: the Go baseline reader preserves the same approved-name spelling as
// the current record and JSON-report schemas.
func TestBaselineApprovedNameSpelling(t *testing.T) {
	raw, err := os.ReadFile("../../docs/specs/conformance-collection-1.5/examples/baseline-01.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, rule := ParseBaseline(raw)
	if rule != "" {
		t.Fatal(rule)
	}
	doc["baseline_version"], doc["spec_version"], doc["lane"] = "2.0", "2.0", "offline"
	delete(doc, "standings")
	rules := object{"judge": strings.Repeat("a", 64), "conformance": strings.Repeat("b", 64), "approved": nil}
	doc["rules"] = rules
	for _, name := range []string{"rules-1", "rules-10", "rules-0", "rules-01", "rules-a", "arbitrary"} {
		rules["approved"] = name
		_, rule := ParseBaseline(strictjson.Write(doc))
		want := name == "rules-1" || name == "rules-10"
		if (rule == "") != want {
			t.Fatalf("name %q: %s", name, rule)
		}
	}
}
