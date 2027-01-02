package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

// QS1 permits the same valid version 1.5 file without its live declaration.
func TestSeededOptionalLive(t *testing.T) {
	s := version15Fixture(t)
	if _, fault := Parse(strictjson.Write(s)); fault != nil {
		t.Fatal(fault)
	}
	delete(s, "live")
	if _, fault := Parse(strictjson.Write(s)); fault != nil {
		t.Fatalf("QS1 version 1.5 without live rejected: rule=%s part=%s", fault.Rule, fault.Part)
	}
}

// QL8 preserves QS14's rejection in the parser shared by every grade mode.
func TestSeededLiveContradiction(t *testing.T) {
	s := version15Fixture(t)
	entry := v13Entry()
	obj(s["live"])["commands"] = strictjson.Array{entry}
	v13Read(s)["changes_remote"] = false
	if _, fault := Parse(strictjson.Write(s)); fault != nil {
		t.Fatal(fault)
	}
	entry["remote_effect"], entry["remote_safe"] = "writes", false
	_, fault := Parse(strictjson.Write(s))
	if fault == nil {
		t.Fatal("QL8 QS14 contradictory local command and live writer accepted")
	}
	if fault.Rule != "QS14" {
		t.Fatalf("contradiction refused by another rule: %v", fault)
	}
}
