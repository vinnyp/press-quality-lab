package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"

	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QL4: scoped anchors retain unmeasured entries' standings.
func TestBaselineStandingLifecycle(t *testing.T) {
	// QR5: scoped anchors replace only measured entries, including failed ones.
	for _, legacy := range []bool{false, true} {
		old := baselineFixture(t)
		ids := []string{}
		for _, v := range subjectArray(subjectObject(old["baseline"])["entries"]) {
			ids = append(ids, stringValue(subjectObject(v)["check_id"]))
		}
		if len(ids) < 2 {
			t.Fatal("fixture needs two entries")
		}
		flagged := Result{Standing: Standing{Standing: "flagged", Promotions: []PromotionRef{}}}
		named := Result{Standing: Standing{Standing: "named", Promotions: []PromotionRef{{EvidenceSHA256: strings.Repeat("a", 64), TestedCommit: strings.Repeat("b", 40), Build: "synthetic", Arch: "arm64"}}}}
		output := strictjson.Object{"rulebook_version": "1.0", "anchor": strictjson.Object{"baseline": old["baseline"]}, "checks": strictjson.Array{}}
		for _, id := range ids {
			output["checks"] = append(subjectArray(output["checks"]), strictjson.Object{"id": id, "result": "held_crediting"})
		}
		if !legacy {
			var err error
			old, err = buildBaseline(old, plan.Plan{}, output, "/synthetic/subject.json", strings.Repeat("0", 64), time.Now(), flagged)
			if err != nil {
				t.Fatal(err)
			}
		}
		want := "flagged"
		if legacy {
			want = "made_under_1_0"
		}
		if got := baselineStanding(old); got != want {
			t.Fatalf("before anchor got %s want %s", got, want)
		}
		output["checks"] = strictjson.Array{strictjson.Object{"id": ids[0], "result": "failed_expected"}, strictjson.Object{"id": ids[1], "result": "out_of_scope"}}
		next, err := buildBaseline(old, plan.Plan{}, output, "/synthetic/subject.json", strings.Repeat("0", 64), time.Now(), named)
		if err != nil {
			t.Fatal(err)
		}
		standings := subjectObject(next["standings"])
		if subjectObject(standings[ids[0]])["standing"] != "named" {
			t.Fatal("measured entry did not take named", standings)
		}
		if legacy {
			if standings[ids[1]] != "made_under_1_0" {
				t.Fatal("legacy entry lost", standings)
			}
		} else if subjectObject(standings[ids[1]])["standing"] != "flagged" {
			t.Fatal("out_of_scope entry lost flagged", standings)
		}
		if got := baselineStanding(next); got != want {
			t.Fatalf("after anchor got %s want %s", got, want)
		}
		if _, rule := store.ParseBaseline(strictjson.Write(next)); rule != "" {
			t.Fatal(rule)
		}
		droppedOutput := strictjson.Object{"rulebook_version": "1.0", "anchor": strictjson.Object{"baseline": strictjson.Object{"entries": strictjson.Array{subjectArray(subjectObject(next["baseline"])["entries"])[0]}}}, "checks": output["checks"]}
		dropped, err := buildBaseline(next, plan.Plan{}, droppedOutput, "/synthetic/subject.json", strings.Repeat("0", 64), time.Now(), named)
		if err != nil || len(subjectObject(dropped["standings"])) != 1 || subjectObject(dropped["standings"])[ids[0]] == nil {
			t.Fatal("dropped entry retained standing", dropped, err)
		}

		delete(standings, ids[0])
		if _, rule := store.ParseBaseline(strictjson.Write(next)); rule != "QE4" {
			t.Fatalf("mismatched keys: %s", rule)
		}
	}
	if got := baselineStanding(strictjson.Object{"baseline": strictjson.Object{"entries": strictjson.Array{}}, "standings": strictjson.Object{}}); got != "no_entries" {
		t.Fatal(got)
	}
}

func TestBaselineWithdrawalResult(t *testing.T) {
	// QE22: the pipeline exposes the note returned for the compared baseline.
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
	d.WithdrawalNote = func(got strictjson.Object) []string {
		if !strictjson.EqualJSON(got, doc) {
			t.Fatal("compared baseline lost")
		}
		return []string{b, a}
	}
	var result Result
	d.Result = &result
	if code, err := Run(o, d, io.Discard); err != nil || code == 70 {
		t.Fatal(code, err)
	}
	if !reflect.DeepEqual(result.WithdrawalNote, []string{b, a}) || result.BaselineStanding != "named" {
		t.Fatalf("result %+v", result)
	}
	if !strictjson.EqualJSON(subjectObject(saved.JudgeInput)["baseline"], doc["baseline"]) {
		t.Fatal("judge baseline differs from file")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("baseline rewritten on read", err)
	}
}

// QE1: code-checkable part of the rule.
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
	// QR5/QE1: a named comparison cannot reclassify stored flagged or legacy entries.
	for _, legacy := range []bool{false, true} {
		o, d, _ := fixture(t)
		doc := baselineFixture(t)
		want := "made_under_1_0"
		if !legacy {
			doc["baseline_version"], doc["spec_version"] = "1.1", "1.1"
			standings := strictjson.Object{}
			for _, v := range subjectArray(subjectObject(doc["baseline"])["entries"]) {
				standings[stringValue(subjectObject(v)["check_id"])] = strictjson.Object{"standing": "flagged", "os_version": "X-test.1", "os_build": nil, "arch": nil, "promotions": strictjson.Array{}}
			}
			doc["standings"] = standings
			want = "flagged"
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
		if code, err := Run(o, d, io.Discard); err != nil || code == 70 {
			t.Fatal(code, err)
		}
		if result.Standing.Standing != "named" || result.BaselineStanding != want {
			t.Fatalf("comparison reclassified baseline: %+v", result)
		}
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("baseline rewritten on read", err)
		}
	}
}
