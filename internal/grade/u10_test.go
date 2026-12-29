package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestU10CarriedStanding(t *testing.T) {
	// QR5: successive offline anchors retain no legacy standings.
	old := baselineFixture(t)
	old["baseline_version"], old["spec_version"] = "1.1", "1.1"
	standings := strictjson.Object{}
	for _, v := range subjectArray(subjectObject(old["baseline"])["entries"]) {
		id := stringValue(subjectObject(v)["check_id"])
		standings[id] = strictjson.Object{"standing": "flagged", "os_version": "synthetic", "os_build": nil, "arch": nil, "promotions": strictjson.Array{}}
	}
	old["standings"] = standings
	output := strictjson.Object{"anchor": strictjson.Object{"baseline": old["baseline"]}, "rulebook_version": "1.0", "checks": strictjson.Array{}}
	for range 2 {
		next, e := buildBaseline(old, plan.Plan{}, output, "/synthetic/subject.json", strings.Repeat("a", 64), time.Now(), baseline20Result(t))
		if e != nil {
			t.Fatal(e)
		}
		if next["baseline_version"] != "2.0" || next["lane"] != "offline" || len(subjectObject(next["live_preimages"])) != 0 {
			t.Fatal(next)
		}
		if _, present := next["standings"]; present {
			t.Fatal("offline standings retained")
		}

		old = next
	}
}
func TestU10Report(t *testing.T) {
	// QL60: the v2 envelope carries mode and refusal, preserving unknown before parse.
	for _, mode := range []string{"", "offline", "live", "replay"} {
		r := Result{Mode: mode}
		report := r.Report()
		want := mode
		if want == "" {
			want = "not_determined"
		}
		if len(report) != map[bool]int{true: 10, false: 8}[mode == "live" || mode == "replay"] || report["report_version"] != "6" || report["mode"] != want || report["live"] != nil || report["refusal"] != nil {
			t.Fatal(report)
		}
		r.Refusal = strictjson.Object{"rule": "QL27", "cause": "nonce_expired"}
		if !reflect.DeepEqual(r.Report()["refusal"], r.Refusal) {
			t.Fatal("refusal lost")
		}
	}
	r := Result{Mode: "live", Standing: Standing{Standing: "none"}}
	if r.Report()["standing"] != "none" {
		t.Fatal(r.Report())
	}
	if got := r.standingNotes()[0]; got != "This grade ran without confinement. The subject and its computations ran with your privileges, in a fresh home set by environment only." {
		t.Fatal(got)
	}
}

func TestU10LiveAnchorProvenance(t *testing.T) {
	// QL4: measured live entries carry this grade and set; carried ones retain theirs.
	raw, e := os.ReadFile("../../" + kitpath.Current + "/cases/case-468/baseline.json")
	if e != nil {
		t.Fatal(e)
	}
	old, rule := store.ParseBaseline(raw)
	if rule != "" {
		t.Fatal(rule)
	}
	entries := subjectArray(subjectObject(old["baseline"])["entries"])
	if len(entries) < 2 {
		t.Fatal("fixture entries")
	}
	id := stringValue(subjectObject(entries[0])["check_id"])
	output := strictjson.Object{"anchor": strictjson.Object{"baseline": old["baseline"]}, "rulebook_version": "1.0", "checks": strictjson.Array{strictjson.Object{"id": id, "result": "held_crediting"}}}
	grade, digest := strings.Repeat("c", 32), strings.Repeat("d", 64)
	next, e := buildBaseline(old, plan.Plan{}, output, "/synthetic/subject.json", strings.Repeat("a", 64), time.Now(), Result{Mode: "live", GradeID: &grade, RecordingDigest: &digest})
	if e != nil {
		t.Fatal(e)
	}
	if next["lane"] != "live" || len(subjectObject(next["preimages"])) != 0 || len(subjectObject(next["live_preimages"])) != len(entries) {
		t.Fatal(next)
	}
	want := strictjson.Object{"standing": "none", "grade_id": grade, "recording_digest": digest}
	for _, v := range entries {
		entryID := stringValue(subjectObject(v)["check_id"])
		expected := subjectObject(old["standings"])[entryID]
		if entryID == id {
			expected = want
		}
		if !reflect.DeepEqual(subjectObject(next["standings"])[entryID], expected) {
			t.Fatal(entryID, next["standings"])
		}
	}
}

func TestU10ReplayAnchorProvenance(t *testing.T) {
	// QL4: replay anchors carry the set in the lane, with null entry provenance.
	raw, e := os.ReadFile("../../" + kitpath.Current + "/cases/case-468/baseline.json")
	if e != nil {
		t.Fatal(e)
	}
	old, rule := store.ParseBaseline(raw)
	if rule != "" {
		t.Fatal(rule)
	}
	digest := strings.Repeat("d", 64)
	old["lane"] = "replay/" + digest
	checks := strictjson.Array{}
	for _, v := range subjectArray(subjectObject(old["baseline"])["entries"]) {
		entry := subjectObject(v)
		entry["tier"] = "replay"
		id := stringValue(entry["check_id"])
		subjectObject(old["standings"])[id] = strictjson.Object{"standing": "none", "grade_id": nil, "recording_digest": nil}
		checks = append(checks, strictjson.Object{"id": id, "result": "held_crediting"})
	}
	output := strictjson.Object{"anchor": strictjson.Object{"baseline": old["baseline"]}, "rulebook_version": "1.0", "checks": checks}
	next, e := buildBaseline(old, plan.Plan{}, output, "/synthetic/subject.json", strings.Repeat("a", 64), time.Now(), Result{Mode: "replay", RecordingDigest: &digest})
	if e != nil {
		t.Fatal(e)
	}
	if next["lane"] != "replay/"+digest || len(subjectObject(next["preimages"])) != 0 {
		t.Fatal(next)
	}
	want := strictjson.Object{"standing": "none", "grade_id": nil, "recording_digest": nil}
	for _, v := range subjectObject(next["standings"]) {
		if !reflect.DeepEqual(v, want) {
			t.Fatal(v)
		}
	}
	if _, rule = store.ParseBaseline(strictjson.Write(next)); rule != "" {
		t.Fatal(rule)
	}
	if _, e = buildBaseline(old, plan.Plan{}, output, "/synthetic/subject.json", strings.Repeat("a", 64), time.Now(), Result{Mode: "replay"}); e == nil || e.Error() != "replay recording digest missing" {
		t.Fatal(e)
	}
}

func TestU10LiveMissingCause(t *testing.T) {
	// QL3/QL4, QE4: generated live checks with a null probe are not runbooks.
	raw, e := os.ReadFile("../../" + kitpath.Current + "/cases/case-468/baseline.json")
	if e != nil {
		t.Fatal(e)
	}
	old, rule := store.ParseBaseline(raw)
	if rule != "" {
		t.Fatal(rule)
	}
	var pre strictjson.Object
	for _, v := range subjectObject(old["live_preimages"]) {
		candidate := subjectObject(v)
		if candidate["family"] == "store_unchanged" && reflect.DeepEqual(subjectObject(candidate["invocation"])["words"], strictjson.Array{"list"}) {
			pre = candidate
			break
		}
	}
	if pre == nil {
		t.Fatal("fixture lacks null-probe generated check")
	}
	id, e := plan.CheckID(pre)
	if e != nil {
		t.Fatal(e)
	}
	old["baseline"] = strictjson.Object{"entries": strictjson.Array{strictjson.Object{"check_id": id}}}
	p := plan.Plan{Scopes: []rulebook.Scope{rulebook.ConformanceScope}}
	sub := subject.File{"commands": strictjson.Array{strictjson.Object{"words": strictjson.Array{"list"}}}, "runbooks": strictjson.Array{}}
	if got := missingIDs(old, p, sub); !reflect.DeepEqual(got, []missingID{{id, "no check of this kind is placed now"}}) {
		t.Fatal(got)
	}
	sub["commands"] = strictjson.Array{}
	if got := missingIDs(old, p, sub); !reflect.DeepEqual(got, []missingID{{id, "the command is gone"}}) {
		t.Fatal(got)
	}
	sub["commands"] = strictjson.Array{strictjson.Object{"words": strictjson.Array{"list"}}}
	current := strictjson.Object{}
	for k, v := range pre {
		current[k] = v
	}
	current["budget_seconds"] = strictjson.Number("99")
	var otherFamily strictjson.Object
	for _, v := range subjectObject(old["live_preimages"]) {
		candidate := subjectObject(v)
		if candidate["family"] == "byte_bound" && reflect.DeepEqual(subjectObject(candidate["invocation"])["words"], strictjson.Array{"list"}) {
			otherFamily = candidate
			break
		}
	}
	if otherFamily == nil {
		t.Fatal("fixture lacks other null-probe family")
	}
	p.Checks = []plan.Check{{ID: "other-family", Preimage: otherFamily}, {ID: "different-id", Preimage: current}}
	if got := missingIDs(old, p, sub); !reflect.DeepEqual(got, []missingID{{id, "changed: budget_seconds"}}) {
		t.Fatal(got)
	}
}

func TestU10LiveNotes(t *testing.T) {
	// QL7 replaces QE22's S/W; QE23 rejects without confinement text.
	for _, mode := range []string{"live", "replay"} {
		for _, lane := range []string{"", "live", "replay/" + strings.Repeat("a", 64)} {
			r := Result{Mode: mode, Standing: Standing{Standing: "none"}, BaselineLane: lane, BaselineStanding: "none", WithdrawalNote: []string{strings.Repeat("b", 64)}}
			want := []string{"This grade ran without confinement. The subject and its computations ran with your privileges, in a fresh home set by environment only."}
			if lane != "" {
				want = append(want, "Baseline lane: "+lane+".")
			}
			if got := r.standingNotes(); !reflect.DeepEqual(got, want) {
				t.Fatal(got, want)
			}
			if got := r.rejectionNotes(); !reflect.DeepEqual(got, []string{}) {
				t.Fatal(got)
			}
			r.Standing = Standing{}
			if got := r.rejectionNotes(); !reflect.DeepEqual(got, []string{}) {
				t.Fatal(got)
			}
		}
	}
}

func TestBaselineStandingNone(t *testing.T) {
	// QL60: a measured live/replay baseline rolls up to none.
	doc := strictjson.Object{"baseline": strictjson.Object{"entries": strictjson.Array{strictjson.Object{"check_id": "a"}}}, "standings": strictjson.Object{"a": strictjson.Object{"standing": "none", "grade_id": nil, "recording_digest": nil}}}
	if got := baselineStanding(doc); got != "none" {
		t.Fatal(got)
	}
}
