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
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU10CarriedStanding(t *testing.T) {
	// QL4, QR5: two successive anchors preserve unmeasured entries from 1.1.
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
		next, e := buildBaseline(old, plan.Plan{}, output, "/synthetic/subject.json", strings.Repeat("a", 64), time.Now(), Result{})
		if e != nil {
			t.Fatal(e)
		}
		if next["baseline_version"] != "1.2" || next["lane"] != "offline" || len(subjectObject(next["live_preimages"])) != 0 {
			t.Fatal(next)
		}
		if !reflect.DeepEqual(next["standings"], standings) {
			t.Fatalf("standing changed: %s", strictjson.Write(next["standings"]))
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
		if len(report) != 8 || report["report_version"] != "2" || report["mode"] != want || report["live"] != nil || report["refusal"] != nil {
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
	raw, e := os.ReadFile("../../" + kitpath.Active + "/cases/case-468/baseline.json")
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
