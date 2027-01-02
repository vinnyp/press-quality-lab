package ruleset

import (
	"testing"
	"testing/fstest"
)

// QR19: changing a case cannot change the digest of the rule files alone.
func TestCaseOutsideRulesDigest(t *testing.T) {
	files := fstest.MapFS{
		"kit/rule.md":               {Data: []byte("A synthetic rule.")},
		"kit/cases/one/case.json":   {Data: []byte(`{"expect":0}`)},
		"kit/schema/synthetic.json": {Data: []byte(`{"type":"object"}`)},
	}
	before, err := folderDigest(files, "kit")
	if err != nil {
		t.Fatal(err)
	}
	files["kit/cases/one/case.json"].Data = []byte(`{"expect":1}`)
	after, err := folderDigest(files, "kit")
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("case changed rules digest=%v before=%s after=%s", after != before, before, after)
	}
}
