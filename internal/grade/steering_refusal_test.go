package grade

import (
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// QL9, QL59: steering declarations are checked after live declarations.
// LS37: the sealed price table is checked before any agent script is read.
func TestSteeringEarlyDeclarations(t *testing.T) {
	data, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-718/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name, rule, cause string
		change            func(subject.File)
	}{
		{"control", "", "", func(subject.File) {}},
		{"opus", "", "", func(s subject.File) { subjectObject(s["steering"])["model"] = "claude-opus-5-5" }},
		{"haiku", "", "", func(s subject.File) { subjectObject(s["steering"])["model"] = "claude-haiku-5-5" }},
		{"old_version", "QL9", "steering_declarations_missing", func(s subject.File) { s["subject_file_version"] = "1.1"; delete(s, "steering") }},
		{"missing_steering", "QL9", "steering_declarations_missing", func(s subject.File) { delete(s, "steering") }},
		{"no_mcp", "QL9", "steering_declarations_missing", func(s subject.File) { subjectObject(s["live"])["mcp"] = "none" }},
		{"placeholder_mcp", "QL9", "steering_declarations_missing", func(s subject.File) {
			subjectObject(s["live"])["mcp"] = strictjson.Object{"placeholder": "declare MCP"}
		}},
		{"unpriced", "LS37", "model_unpriced", func(s subject.File) { subjectObject(s["steering"])["model"] = "unpriced-model" }},
		{"live_first", "QL10", "live_declarations_missing", func(s subject.File) { delete(s, "steering"); subjectObject(s["live"])["origin"] = nil }},
	} {
		t.Run(row.name, func(t *testing.T) {
			s, parseErr := subject.Parse(data)
			if parseErr != nil {
				t.Fatal(parseErr)
			}
			row.change(s)
			o := Options{Mode: plan.LiveMode, PlanOnly: true, Scope: []string{"steering"}}
			_, err := liveDeclarations(o, s, record.NewMasker(nil, nil))
			if row.rule == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), row.rule+": "+row.cause) {
				t.Fatalf("got %v want %s %s", err, row.rule, row.cause)
			}
		})
	}
	// Out-of-scope steering declarations do not refuse conformance.
	s, parseErr := subject.Parse(data)
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	subjectObject(s["steering"])["model"] = "unpriced-model"
	if _, err := liveDeclarations(Options{Mode: plan.LiveMode, PlanOnly: true, Scope: []string{"conformance"}}, s, record.NewMasker(nil, nil)); err != nil {
		t.Fatal(err)
	}
}

// QL60, QL59, LS37: the exit funnel retains the early steering refusal.
func TestSteeringEarlyRefusalReport(t *testing.T) {
	for _, row := range []struct {
		name, rule, cause string
		remove            bool
	}{
		{"missing", "QL9", "steering_declarations_missing", true},
		{"unpriced", "LS37", "model_unpriced", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			o, d, result := frontFixture(t)
			data, e := os.ReadFile(o.SubjectFile)
			if e != nil {
				t.Fatal(e)
			}
			s, parseErr := subject.Parse(data)
			if parseErr != nil {
				t.Fatal(parseErr)
			}
			o.Scope = []string{"steering"}
			s["subject_file_version"] = "1.2"
			if !row.remove {
				data, e = os.ReadFile("../../" + kitpath.Current + "/cases/case-718/subject.json")
				if e != nil {
					t.Fatal(e)
				}
				template, parseErr := subject.Parse(data)
				if parseErr != nil {
					t.Fatal(parseErr)
				}
				s["steering"] = template["steering"]
				subjectObject(s["steering"])["model"] = "unpriced-model"
				subjectObject(s["live"])["mcp"] = subjectObject(template["live"])["mcp"]
			}
			if e := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); e != nil {
				t.Fatal(e)
			}
			code, err := Run(o, d, io.Discard)
			assertFailure(t, code, err, 2, row.rule, row.cause)
			report := result.Report()
			want := strictjson.Object{"rule": row.rule, "cause": row.cause}
			if !reflect.DeepEqual(report["refusal"], want) || report["standing"] != "not_determined" || report["host"] != "not_determined" || report["live"] != nil {
				t.Fatal(report)
			}
			if value, present := report["steering"]; !present || value != nil {
				t.Fatal(report)
			}
		})
	}
}

// LS1, LS37: every accepted subject version can declare either new priced model.
func TestSteeringCurrentDeclarations(t *testing.T) {
	data, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-718/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"1.2", "1.3", "1.4"} {
		for _, model := range []string{"claude-sonnet-5-6", "claude-opus-5-6"} {
			t.Run(strings.ReplaceAll(version, ".", "_")+"_"+strings.ReplaceAll(model, "-", "_"), func(t *testing.T) {
				s, failure := subject.Parse(data)
				if failure != nil {
					t.Fatal(failure)
				}
				s["subject_file_version"] = version
				subjectObject(s["steering"])["model"] = model
				if _, err := liveDeclarations(Options{Mode: plan.LiveMode, PlanOnly: true, Scope: []string{"steering"}}, s, record.NewMasker(nil, nil)); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
