package grade

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// QS5: the placeholder override cannot turn a file-only exclusion into evidence.
// Parsing and the normal planner supply the complete checks and their calls.
func TestCurrentPlaceholderLeavesRemoteOut(t *testing.T) {
	o, d, saved := fixture(t)
	s, fault := subject.Parse([]byte(localSubject))
	if fault != nil {
		t.Fatal(fault)
	}
	subjectObject(subjectArray(s["commands"])[0])["changes_remote"] = true
	s["secret"] = strictjson.Object{"placeholder": "Supply the planted secret."}
	if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	code, err := Run(o, d, io.Discard)
	if err != nil || code == 70 || saved.JudgeInput == nil {
		t.Fatal(code, err)
	}
	input := subjectObject(saved.JudgeInput)
	excluded := map[string]bool{}
	for _, value := range subjectArray(input["required"]) {
		r := subjectObject(value)
		if r["not_run"] == "remote" {
			excluded[stringValue(r["id"])] = true
		}
	}
	if len(excluded) == 0 {
		t.Fatal("no excluded checks exercised")
	}
	overridden := false
	for _, value := range subjectArray(input["evidence"]) {
		e := subjectObject(value)
		if excluded[stringValue(e["check_id"])] {
			t.Fatal("placeholder created excluded evidence", e)
		}
		overridden = overridden || e["reason"] == "placeholder_unfilled"
	}
	if !overridden {
		t.Fatal("placeholder override was not exercised")
	}
}

// QS16: root config paths and ignored comments enter no offline check id.
func TestCurrentConfigCommentIdentity(t *testing.T) {
	s, fault := subject.Parse([]byte(localSubject))
	if fault != nil {
		t.Fatal(fault)
	}
	build := func() plan.Plan {
		t.Helper()
		parsed, fault := subject.Parse(strictjson.Write(s))
		if fault != nil {
			t.Fatal(fault)
		}
		p, err := plan.Build(plan.Input{Subject: parsed, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	before := build()
	s["config_paths"] = strictjson.Array{".config/synthetic"}
	s["comment"] = "An author note that the engine ignores."
	after := build()
	if len(before.Checks) < 4 || len(before.Checks) != len(after.Checks) {
		t.Fatal("check population changed")
	}
	for i, check := range after.Checks {
		if check.ID != before.Checks[i].ID || !reflect.DeepEqual(check.Preimage, before.Checks[i].Preimage) {
			t.Fatal("root declaration changed identity", check.Preimage)
		}
	}
}

// QR22: both foreign digest kinds refuse grades; anchors clear bookkeeping
// before the judge reads it, just as for a baseline made under confinement.
func TestCurrentForeignDigestPipeline(t *testing.T) {
	for _, field := range []string{"judge", "conformance"} {
		for _, anchor := range []bool{false, true} {
			t.Run(field+map[bool]string{false: "_grade", true: "_anchor"}[anchor], func(t *testing.T) {
				o, d, saved := fixture(t)
				doc := baseline20Fixture(t)
				subjectObject(doc["rules"])[field] = strings.Repeat("f", 64)
				o.Baseline = filepath.Join(t.TempDir(), "baseline.json")
				if err := os.WriteFile(o.Baseline, strictjson.Write(doc), 0600); err != nil {
					t.Fatal(err)
				}
				o.Anchor = anchor
				edits := filepath.Join(t.TempDir(), "edits.json")
				if err := os.WriteFile(edits, []byte(`["old_edit"]`), 0600); err != nil {
					t.Fatal(err)
				}
				o.Accept, o.Retired = edits, edits
				var result Result
				d.Result = &result
				code, err := Run(o, d, io.Discard)
				if !anchor {
					assertFailure(t, code, err, 2, "QR22", "baseline_other_rules")
					if saved.JudgeInput != nil {
						t.Fatal("foreign grade reached collection")
					}
					return
				}
				if err != nil || code == 2 || code == 70 || saved.JudgeInput == nil {
					t.Fatal(code, err)
				}
				input := subjectObject(saved.JudgeInput)
				if input["baseline"] != nil || len(subjectArray(input["retired"])) != 0 || len(subjectArray(input["accepted_regressions"])) != 0 || result.ForeignBaseline != "baseline_other_rules" {
					t.Fatalf("foreign bookkeeping survived: accepted_regressions=%q retired=%q baseline=%v cause=%q", input["accepted_regressions"], input["retired"], input["baseline"], result.ForeignBaseline)
				}
			})
		}
	}
}

// QR1: host facts are read once and change neither judge input nor its verdict.
func TestCurrentHostFactsDoNotDecide(t *testing.T) {
	var input, output any
	for i, fields := range []strictjson.Object{{"kind": "macos", "os_version": "synthetic", "os_build": "build", "arch": "arm64"}, {"kind": "other", "os_version": nil, "os_build": nil, "arch": nil}} {
		o, d, saved := fixture(t)
		calls := 0
		d.Host = func() (Host, error) { calls++; return HostFromSystem(fields), nil }
		code, err := Run(o, d, io.Discard)
		if err != nil || code == 70 || calls != 1 || saved.JudgeInput == nil {
			t.Fatal(code, err, calls)
		}
		if i == 0 {
			input, output = saved.JudgeInput, saved.JudgeOutput
		} else if !reflect.DeepEqual(input, saved.JudgeInput) || !reflect.DeepEqual(output, saved.JudgeOutput) {
			t.Fatal("host facts changed judge decision")
		}
		if !reflect.DeepEqual(saved.Document()["host"], strictjson.Object{"os_version": fields["os_version"], "os_build": fields["os_build"], "arch": fields["arch"]}) {
			t.Fatal("host facts lost")
		}
	}
}

// QR22: provenance never makes a live, replay or steering lane foreign.
func TestCurrentNonOfflineBaselineNotForeign(t *testing.T) {
	for _, lane := range []string{"live", "replay/" + strings.Repeat("a", 64)} {
		for _, version := range []string{"1.2", "1.3", "1.4", "1.5", "2.0"} {
			raw, err := os.ReadFile("../../testdata/formats/baseline/1.2/live-baseline.json")
			if err != nil {
				t.Fatal(err)
			}
			doc, rule := store.ParseBaseline(raw)
			if rule != "" {
				t.Fatal(rule)
			}
			doc["baseline_version"], doc["spec_version"], doc["lane"] = version, version, lane
			if strings.HasPrefix(lane, "replay/") {
				for _, entry := range subjectArray(subjectObject(doc["baseline"])["entries"]) {
					subjectObject(entry)["tier"] = "replay"
				}
				for _, standing := range subjectObject(doc["standings"]) {
					subjectObject(standing)["grade_id"], subjectObject(standing)["recording_digest"] = nil, nil
				}
			}
			doc, rule = store.ParseBaseline(strictjson.Write(doc))
			if rule != "" {
				t.Fatal(lane, version, rule)
			}
			cause, err := foreignBaseline(doc, *baseline20Result(t).Rules)
			if err != nil || cause != "" {
				t.Fatal(lane, version, cause, err)
			}
		}
	}
}
