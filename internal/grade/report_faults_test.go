package grade

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/scorecard"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"io"
	"os"
	"strings"
	"testing"
)

func TestListedCountsCapturedRun(t *testing.T) {
	sub := strictjson.Object{"commands": strictjson.Array{strictjson.Object{"words": strictjson.Array{"read"}}}, "live": strictjson.Object{"commands": strictjson.Array{strictjson.Object{"words": strictjson.Array{"read"}}}}}
	p := plan.Plan{Scopes: []rulebook.Scope{"conformance"}}
	checks := []collect.Check{{Captures: []observe.Invocation{{Key: observe.Key{"words": strictjson.Array{"read"}, "runbook": "book", "step": "first"}}}}}
	listed := listedFacts(p, plan.LiveMode, sub, checks, record.NewMasker(nil, nil))
	if subjectObject(listed["exclusions"])["ran"] != strictjson.Number("1") {
		t.Fatal(listed)
	}
}

func TestShortEnvironmentWithoutDiscovery(t *testing.T) {
	for _, probe := range []string{"refusal", "unknown_flag", "exit_codes"} {
		t.Run(probe, func(t *testing.T) {
			ch := collect.Check{Plan: plan.Check{Subject: strictjson.Object{"offline": strictjson.Array{strictjson.Object{"env": strictjson.Object{"SHORT": "tiny"}}}}, Preimage: strictjson.Object{"probe": probe}}, Result: decide.Result{Outcome: decide.NotObserved}}
			r, err := checkResolution(ch, record.NewMasker(nil, nil))
			if err != nil {
				t.Fatal(err)
			}
			if string(strictjson.Write(subjectObject(r.Observed)["short_env_names"])) != "[\"SHORT\"]\n" {
				t.Fatalf("short declaration omitted: %#v", r.Observed)
			}
			var out bytes.Buffer
			doc := strictjson.Object{"scope": strictjson.Array{"destructive"}, "judge_input": strictjson.Object{"evidence": strictjson.Array{strictjson.Object{"check_id": "one", "observed": r.Observed}}}}
			if err := scorecard.Render(&out, doc, nil, func(s string) string { return s }, nil); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "SHORT: not masked: shorter than 8 bytes") {
				t.Fatal("warning absent without discovery")
			}

		})
	}
}

func TestReplayRefusalMasksListedEnvironment(t *testing.T) {
	for _, later := range []bool{false, true} {
		t.Run(map[bool]string{false: "recording_unreadable", true: "precheck_refusal"}[later], func(t *testing.T) {
			o, d, r := frontFixture(t)
			o.Mode, o.PlanOnly, o.ReplayFrom = plan.ReplayMode, false, t.TempDir()+"/set"
			raw, err := os.ReadFile(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			sub, e := subject.Parse(raw)
			if e != nil {
				t.Fatal(e)
			}
			const value = "synthetic-listed-private"
			live := subjectObject(sub["live"])
			live["env"] = strictjson.Object{"SETTING": value}
			live["commands"] = strictjson.Array{strictjson.Object{"words": strictjson.Array{}, "must_not_run": value, "remote_effect": "none", "remote_safe": nil, "local_writes": false, "calls": strictjson.Object{"min": strictjson.Number("1"), "max": strictjson.Number("1")}, "cost_per_call": "0", "needs_credential": false, "network_down": "fails", "fallback": strictjson.Array{}, "per_grade_arg": nil, "live_args": strictjson.Array{}, "store_only_args": nil, "prints_source": false, "volatile": strictjson.Object{"request": strictjson.Array{}, "response": strictjson.Array{}, "output": strictjson.Array{}}, "links": strictjson.Array{}, "end_marker": nil}}
			sub["subject_file_version"] = "1.3"
			if err := os.WriteFile(o.SubjectFile, strictjson.Write(sub), 0600); err != nil {
				t.Fatal(err)
			}
			d.Masker = record.NewMasker(nil, nil)
			d.ReadReplay = func(string, string, string) (*ReplaySet, error) { return nil, os.ErrNotExist }
			if later {
				d.ReadReplay = func(string, string, string) (*ReplaySet, error) { return &ReplaySet{}, nil }
				d.Judge = func([]byte) ([]byte, int) {
					return []byte(`{"exit_code":2,"outcome":"rejected","rejected_by":"X1"}`), 2
				}
			}
			code, err := Run(o, d, io.Discard)
			if err == nil || code != 2 || r.Listed == nil {
				t.Fatalf("%d %v %#v", code, err, r.Report())
			}
			if strings.Contains(string(strictjson.Write(r.Report())), value) {
				t.Fatal("listed leaked environment")
			}
		})
	}
}
