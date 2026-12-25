package plan

import (
	"testing"
)

func TestStatedListedForm(t *testing.T) {
	in := liveFixture(t, "case-184")
	liveCommand(in.Subject, Array{"list"})["must_not_run"] = "needs input"
	p := mustLive(t, in)
	doc, digest := statedFixture(t, p)
	if doc["plan_version"] != "3" || len(arr(doc["exclusions"])) != 1 || doc["gaps"] == nil {
		t.Fatal(doc)
	}
	if obj(arr(doc["exclusions"])[0])["reason"] != "needs input" {
		t.Fatal(doc)
	}
	doc["exclusions"] = Array{}
	changed, err := PlanDigest(doc)
	if err != nil {
		t.Fatal(err)
	}
	if changed == digest {
		t.Fatal("approval ignores exclusions")
	}
}

func TestStatedListedGaps(t *testing.T) {
	p := mustLive(t, liveFixture(t, "case-184"))
	p.Checks = append(p.Checks, Check{Preimage: Object{"family": "exclusion", "dimension": "execution"}}, Check{Preimage: Object{"family": "exclusion", "dimension": "bounding"}})
	doc, digest := statedFixture(t, p)
	if liveCanonical(t, doc["gaps"]) != `["execution","bounding"]` {
		t.Fatal(doc["gaps"])
	}
	doc["gaps"] = Array{}
	changed, err := PlanDigest(doc)
	if err != nil {
		t.Fatal(err)
	}
	if changed == digest {
		t.Fatal("approval ignores gaps")
	}
}
