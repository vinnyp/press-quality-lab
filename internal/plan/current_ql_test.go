package plan

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// QL6: upgrading the same file to 1.5 preserves the complete offline check
// population and preimages; changing live declarations contributes no identity.
func TestCurrentQLOfflineIdentity(t *testing.T) {
	in := liveFixture(t, "case-190")
	in.Mode = OfflineMode
	in.Subject["subject_file_version"] = "1.4"
	if _, fault := subject.Parse(strictjson.Write(in.Subject)); fault != nil {
		t.Fatal(fault)
	}
	before, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Checks) == 0 {
		t.Fatal("no checks")
	}
	in.Subject["subject_file_version"] = "1.5"
	for _, v := range arr(in.Subject["commands"]) {
		c := obj(v)
		c["takes_arguments"] = true
		c["changes_remote"] = liveCommand(in.Subject, arr(c["words"]))["remote_effect"] == "writes"
	}
	for _, change := range []func(){func() {}, func() { obj(in.Subject["live"])["origin"] = "https://synthetic.invalid" }, func() { delete(in.Subject, "live") }} {
		change()
		if _, fault := subject.Parse(strictjson.Write(in.Subject)); fault != nil {
			t.Fatal(fault)
		}
		after, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		if len(after.Checks) != len(before.Checks) {
			t.Fatalf("check count: %d want %d", len(after.Checks), len(before.Checks))
		}
		for i, c := range after.Checks {
			if c.ID != before.Checks[i].ID || !reflect.DeepEqual(c.Preimage, before.Checks[i].Preimage) {
				t.Fatalf("changed check %d: %v", i, c)
			}
		}
	}
}
