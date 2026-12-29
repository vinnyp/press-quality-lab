package grade

import (
	"os"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestLiveSummaryIncludesExclusionLast(t *testing.T) {
	p := plan.Plan{Checks: []plan.Check{
		{ID: "gap", Preimage: plan.Object{"family": "exclusion"}},
		{ID: "leak", Preimage: plan.Object{"family": "key_leak"}},
	}}
	output := strictjson.Object{"checks": strictjson.Array{
		strictjson.Object{"id": "gap", "result": "unobserved"},
		strictjson.Object{"id": "leak", "result": "held_crediting"},
	}}
	live := strictjson.Object{"summary": strictjson.Object{}}
	liveJudgeCounts(p, output, live, nil)
	want := strictjson.Array{
		strictjson.Object{"family": "key_leak", "judged": strictjson.Number("1"), "not_measured": strictjson.Number("0")},
		strictjson.Object{"family": "exclusion", "judged": strictjson.Number("0"), "not_measured": strictjson.Number("1")},
	}
	if got := subjectObject(live["summary"])["families"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("families=%v want %v", got, want)
	}
}

func TestExcludedOptionalLiveDeclarations(t *testing.T) {
	for _, kind := range []string{"command", "tool"} {
		for _, field := range []string{"calls", "cost_per_call", "arguments", "budget_seconds", "all"} {
			if kind == "command" && (field == "arguments" || field == "budget_seconds") {
				continue
			}
			for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
				t.Run(kind+"_"+field+"_"+string(mode), func(t *testing.T) {
					raw, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-184/subject.json")
					if err != nil {
						t.Fatal(err)
					}
					s, parseErr := subject.Parse(raw)
					if parseErr != nil {
						t.Fatal(parseErr)
					}
					s["subject_file_version"] = "1.3"
					live := subjectObject(s["live"])
					live["credentials"] = strictjson.Array{}
					entry := subjectObject(subjectArray(live["commands"])[0])
					if kind == "tool" {
						entry = subjectObject(subjectArray(subjectObject(live["mcp"])["tools"])[0])
					}
					entry["remote_effect"], entry["remote_safe"], entry["must_not_run"] = "none", nil, "requires input"
					entry["calls"], entry["cost_per_call"] = strictjson.Object{"min": strictjson.Number("1"), "max": strictjson.Number("1")}, "1"
					o := Options{Mode: mode, PlanOnly: true}
					check := func() error {
						t.Helper()
						parsed, e := subject.Parse(strictjson.Write(s))
						if e != nil {
							t.Fatal(e)
						}
						for _, planOnly := range []bool{true, false} {
							o.PlanOnly = planOnly
							if _, declarationErr := liveDeclarations(o, parsed, record.NewMasker(nil, nil)); declarationErr != nil {
								return declarationErr
							}
						}
						return nil
					}
					if e := check(); e != nil {
						t.Fatalf("control: %v", e)
					}
					fields := []string{field}
					if field == "all" {
						fields = []string{"calls", "cost_per_call"}
						if kind == "tool" {
							fields = append(fields, "arguments", "budget_seconds")
						}
					}
					for _, name := range fields {
						delete(entry, name)
					}
					if e := check(); e != nil {
						t.Fatalf("omitted: %v", e)
					}
					if mode == plan.LiveMode {
						for _, name := range []string{"calls", "cost_per_call"} {
							old, present := entry[name]
							entry[name] = strictjson.Object{"placeholder": "declare value"}
							e := check()
							assertFailure(t, 2, e, 2, "QL26", "live_declarations_missing")
							if present {
								entry[name] = old
							} else {
								delete(entry, name)
							}
						}
					}
				})
			}
		}
	}
}
