package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"

	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QL4: scoped anchors retain unmeasured entries' standings.
func TestBaselineStandingLifecycle(t *testing.T) {
	// QR5: successive offline anchors retain entries and preimages, no standings.
	old := baseline20Fixture(t)
	output := strictjson.Object{"rulebook_version": "1.1", "anchor": strictjson.Object{"baseline": old["baseline"]}, "checks": strictjson.Array{}}
	for range 2 {
		next, err := buildBaseline(old, plan.Plan{}, output, "/synthetic/subject.json", strings.Repeat("0", 64), time.Now(), baseline20Result(t))
		if err != nil {
			t.Fatal(err)
		}
		if _, present := next["standings"]; present {
			t.Fatal("offline standings")
		}
		if !strictjson.EqualJSON(next["baseline"], old["baseline"]) || !strictjson.EqualJSON(next["preimages"], old["preimages"]) {
			t.Fatal("carried metadata lost")
		}
		old = next
	}
}

func TestBaselineWithdrawalResult(t *testing.T) {
	// QR22: foreign offline baselines never reach the withdrawal lookup.
	o, d, saved := fixture(t)
	doc := baselineFixture(t)
	doc["baseline_version"], doc["spec_version"] = "1.1", "1.1"
	ids := []string{}
	for _, v := range subjectArray(subjectObject(doc["baseline"])["entries"]) {
		ids = append(ids, stringValue(subjectObject(v)["check_id"]))
	}
	sort.Strings(ids)
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	entry := func(refs ...string) strictjson.Object {
		ps := strictjson.Array{}
		for _, ref := range refs {
			ps = append(ps, strictjson.Object{"evidence_sha256": ref, "tested_commit": strings.Repeat("c", 40), "build": "synthetic", "arch": "arm64"})
		}
		return strictjson.Object{"standing": "named", "os_version": "X-test.1", "os_build": nil, "arch": nil, "promotions": ps}
	}
	standings := strictjson.Object{}
	for _, id := range ids {
		standings[id] = entry(a)
	}
	standings[ids[0]] = entry(b, a)
	doc["standings"] = standings
	path := filepath.Join(t.TempDir(), "baseline.json")
	before := strictjson.Write(doc)
	if err := os.WriteFile(path, before, 0600); err != nil {
		t.Fatal(err)
	}
	o.Baseline = path
	d.WithdrawalNote = func(strictjson.Object) []string { t.Fatal("foreign withdrawal queried"); return nil }
	var result Result
	d.Result = &result
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QR22", "baseline_confined")
	if saved.JudgeInput != nil || result.BaselineStanding != "" {
		t.Fatal(result)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("baseline rewritten", err)
	}
}

func TestStoredRecordStanding(t *testing.T) {
	// QR3/QE17: every grade publishes its immutable decision and nullable host facts.
	o, d, saved := fixture(t)
	d.Host = func() (Host, error) {
		return HostFromSystem(strictjson.Object{"kind": "other", "os_version": nil, "os_build": nil, "arch": nil, "binary_commit": "unknown"}), nil
	}
	cause := "not_macos"
	d.Standing = func() (func(Host, observe.Controls) Standing, error) {
		return func(Host, observe.Controls) Standing {
			return Standing{Standing: "flagged", List: ListIdentity{"1", strings.Repeat("a", 64)}, BinaryCommit: "unknown", Promotions: []PromotionRef{}, Cause: &cause}
		}, nil
	}
	if code, err := Run(o, d, io.Discard); err != nil || code == 70 {
		t.Fatal(code, err)
	}
	doc := saved.Document()
	if !bytes.Equal(bytes.TrimSpace(strictjson.Write(doc["host"])), []byte(`{"arch":null,"os_build":null,"os_version":null}`)) {
		t.Fatal("nullable host facts lost")
	}
	want := []byte(`{"binary_commit":"unknown","cause":"not_macos","list":{"format_version":"1","sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"promotions":[],"standing":"flagged"}`)
	if doc["record_version"] != kitpath.Version || doc["spec_version"] != kitpath.Version || !bytes.Equal(bytes.TrimSpace(strictjson.Write(doc["standing"])), want) {
		t.Fatalf("record %s", strictjson.Write(doc))
	}
}

func TestComparedBaselineStanding(t *testing.T) {
	// QR22: neither legacy nor flagged foreign baseline standings are consulted.
	for _, legacy := range []bool{false, true} {
		o, d, _ := fixture(t)
		doc := baselineFixture(t)
		if !legacy {
			doc["baseline_version"], doc["spec_version"] = "1.1", "1.1"
			standings := strictjson.Object{}
			for _, v := range subjectArray(subjectObject(doc["baseline"])["entries"]) {
				standings[stringValue(subjectObject(v)["check_id"])] = strictjson.Object{"standing": "flagged", "os_version": "X-test.1", "os_build": nil, "arch": nil, "promotions": strictjson.Array{}}
			}
			doc["standings"] = standings
		}
		root := filepath.Join(t.TempDir(), "store")
		canonical, err := physicalSubjectPath(o.SubjectFile)
		if err != nil {
			t.Fatal(err)
		}
		path := storeFixture(t, root, canonical, doc)
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		d.ReadStoreRoot = func() (string, error) { return root, nil }
		d.Standing = func() (func(Host, observe.Controls) Standing, error) {
			return func(Host, observe.Controls) Standing {
				return Standing{Standing: "named", List: ListIdentity{"1", strings.Repeat("a", 64)}, BinaryCommit: "unknown", Promotions: []PromotionRef{{EvidenceSHA256: strings.Repeat("b", 64), TestedCommit: strings.Repeat("c", 40), Build: "synthetic", Arch: "arm64"}}}
			}, nil
		}
		var result Result
		d.Result = &result
		code, err := Run(o, d, io.Discard)
		assertFailure(t, code, err, 2, "QR22", "baseline_confined")
		if result.BaselineStanding != "" {
			t.Fatal("foreign standing used", result)
		}
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("baseline rewritten on read", err)
		}
	}
}
