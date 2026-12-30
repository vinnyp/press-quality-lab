//go:build scripted

package grade

import (
	"io"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU10LegacyAutoSelection(t *testing.T) {
	// QE4, QR22: the latest 1.1 anchor is selected, refused by a grade,
	// and ignored by a new anchor. No older baseline is tried instead.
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
	delete(doc, "rules")
	delete(doc, "lane")
	delete(doc, "live_preimages")
	standings := subjectObject(baselineFixture(t)["standings"])
	if standings == nil {
		standings = strictjson.Object{}
	}
	for _, value := range subjectArray(subjectObject(doc["baseline"])["entries"]) {
		standings[stringValue(subjectObject(value)["check_id"])] = "made_under_1_0"
	}
	doc["standings"] = standings
	storeFixture(t, root, canonical, doc)
	chosen, e := store.ReadBaseline(root, canonical)
	if e != nil || chosen["baseline_version"] != "1.1" {
		t.Fatal(chosen, e)
	}
	o.Anchor = false
	code, e := Run(o, d, io.Discard)
	assertFailure(t, code, e, 2, "QR22", "baseline_confined")
	o.Anchor = true
	var result Result
	d.Result = &result
	code, e = Run(o, d, io.Discard)
	if code != 0 || e != nil || result.ForeignBaseline != "baseline_confined" {
		t.Fatal(code, e, result)
	}
}
