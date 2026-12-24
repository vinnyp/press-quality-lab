//go:build scripted

package grade

import (
	"bytes"
	"io"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU10LegacyAutoSelection(t *testing.T) {
	// QL6, QL4: an offline 1.2 grade auto-selects the owner's 1.1 anchor, Same.
	o, d, root := scriptedAnchorFixture(t)
	if code, e := Run(o, d, io.Discard); code != 0 || e != nil {
		t.Fatal(code, e)
	}
	canonical, e := physicalSubjectPath(o.SubjectFile)
	if e != nil {
		t.Fatal(e)
	}
	doc, e := store.ReadBaseline(root, canonical)
	if e != nil {
		t.Fatal(e)
	}
	earlierProbeBaseline(doc)
	doc["baseline_version"], doc["spec_version"], doc["created_at"] = "1.1", "1.1", "2099-01-01T00:00:00Z"
	delete(doc, "lane")
	delete(doc, "live_preimages")
	storeFixture(t, root, canonical, doc)
	chosen, e := store.ReadBaseline(root, canonical)
	if e != nil || chosen["baseline_version"] != "1.1" {
		t.Fatal(chosen, e)
	}
	o.Anchor = false
	o.JSON = true
	var output bytes.Buffer
	code, e := Run(o, d, &output)
	if e != nil || code == 70 {
		t.Fatal(code, e)
	}
	v, ok := strictjson.Read(output.Bytes(), strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 4096, ExponentDigits: 4}, nil)
	comparison := subjectObject(subjectObject(v)["comparison"])
	if !ok || comparison["result"] != "not_regressed" {
		t.Fatal(subjectObject(v)["comparison"])
	}
	entries := subjectArray(comparison["entries"])
	if len(entries) == 0 {
		t.Fatal("comparison has no entries")
	}
	for _, entry := range entries {
		if subjectObject(entry)["class"] != "same" {
			t.Fatal(entry)
		}
	}
}
