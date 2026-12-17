//go:build scripted

package grade

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestSteeringPlanOnlyDisclosures(t *testing.T) {
	for _, name := range []string{"certain_P0", "outside_forwarded", "acceptable_forwarded", "no_frozen", "earlier_pool", "no_frozen_earlier_pool"} {
		t.Run(name, func(t *testing.T) {
			o, d := steeringFaultFixture(t)
			o.JSON = false
			d.SteeringSampling = func([]byte) (any, error) { return nil, nil }
			d.ConfigureTrials = func(trials *store.TrialStore) {
				path, err := physicalSubjectPath(o.SubjectFile)
				if err != nil {
					t.Fatal(err)
				}
				if name == "no_frozen" {
					return
				}
				served := json.RawMessage(`{"tools":[]}`)
				if name == "acceptable_forwarded" {
					served = json.RawMessage(`{"tools":[{"name":"list_items","description":"Synthetic lookup","inputSchema":{"type":"object"}}]}`)
				}
				if name != "no_frozen_earlier_pool" {
					if err := trials.WriteFrozen(path, store.FrozenList{Digest: "served", Served: served}); err != nil {
						t.Fatal(err)
					}
				}
				if name != "certain_P0" && name != "earlier_pool" && name != "no_frozen_earlier_pool" {
					return
				}
				s, e := subject.Parse(mustReadSteeringPlan(t, o.SubjectFile))
				if e != nil {
					t.Fatal(e)
				}
				snapshot, err := ReadSteeringSnapshot(trials, path, s, nil, o.Scope)
				if err != nil {
					t.Fatal(err)
				}
				p := snapshot.Prompts[0]
				id, err := steering.PromptID(p.Name)
				if err != nil {
					t.Fatal(err)
				}
				condition := p.Condition
				if name == "earlier_pool" || name == "no_frozen_earlier_pool" {
					condition = "earlier_condition"
				}
				if err := trials.WritePools(path, store.PoolSequence{Pools: []store.PoolEntry{{CheckID: id, Condition: condition, Sequence: 1}}}); err != nil {
					t.Fatal(err)
				}
				row := "model_service"
				for n := uint64(1); n <= 5; n++ {
					if err := trials.WriteLaunch(path, store.LaunchRecord{Launch: n, SubjectFile: path, Status: "launched", Agent: "scripted"}); err != nil {
						t.Fatal(err)
					}
					if err := trials.WriteObservation(path, store.ObservationRecord{Launch: n, Prompt: p.Name, CheckID: id, Condition: condition, DeclaredCount: 16, Tier: "scripted", ErroredRow: &row, End: "result", CostCharged: "0"}); err != nil {
						t.Fatal(err)
					}
				}
			}
			var out bytes.Buffer
			code, err := Run(o, d, &out)
			if err != nil || code != 6 {
				t.Fatalf("plan exit=%d error=%v", code, err)
			}
			if name == "earlier_pool" {
				if !strings.Contains(out.String(), `"condition":"earlier_condition"`) || !strings.Contains(out.String(), `"judged":true`) {
					t.Fatalf("fitting earlier pool not judged: %s", out.String())
				}
				if strings.Contains(out.String(), " not judged") {
					t.Fatalf("fitting earlier pool labelled not judged: %s", out.String())
				}
			}
			if name == "no_frozen_earlier_pool" {
				want := `"condition":"earlier_condition","counts":{"builds":[""],"cap_refused":0,"counted":0,"ends":{"result":5},"errored":{"model_service":5},"held":0,"sequence":1,"trials":5,"versions":[]},"judged":false,"sequence":1}`
				if !strings.Contains(out.String(), want) || !strings.Contains(out.String(), "{"+want+" not judged") {
					t.Fatalf("pool without frozen list must be not judged: %s", out.String())
				}
			}
			want := name == "certain_P0"
			if got := strings.Contains(out.String(), "An errored trial spends the prompt's error budget"); got != want {
				t.Fatalf("P0 disclosure=%v want=%v: %s", got, want, out.String())
			}
			want = name != "no_frozen" && name != "no_frozen_earlier_pool" && name != "acceptable_forwarded"
			if got := strings.Contains(out.String(), "None of this prompt's acceptable tools is forwarded"); got != want {
				t.Fatalf("forwarding disclosure=%v want=%v: %s", got, want, out.String())
			}
		})
	}
}

func TestSteeringRefusedAfterPlanPromptBeforeRecovery(t *testing.T) {
	o, d := steeringFaultFixture(t)
	_, approval := frontPlan(t, o, d)
	o.PlanOnly, o.JSON, o.Approve = false, false, approval
	o.SteeringCap = ""
	d.LiveConfirm = func() (bool, error) { return true, nil }
	d.SteeringSampling = func([]byte) (any, error) { return nil, nil }
	d.ConfigureTrials = func(trials *store.TrialStore) {
		path, err := physicalSubjectPath(o.SubjectFile)
		if err != nil {
			t.Fatal(err)
		}
		id, err := steering.PromptID("find-listing")
		if err != nil {
			t.Fatal(err)
		}
		if err := trials.WritePools(path, store.PoolSequence{Next: 2, Pools: []store.PoolEntry{{CheckID: id, Condition: "recovered_condition", Sequence: 1}}}); err != nil {
			t.Fatal(err)
		}
		if err := trials.WriteLaunch(path, store.LaunchRecord{Launch: 1, SubjectFile: path, Prompt: "find-listing", CheckID: id, Condition: "recovered_condition", DeclaredCount: 16, Status: "launched", Agent: "scripted", WorstCase: "5.78"}); err != nil {
			t.Fatal(err)
		}
		if err := trials.WritePromptSent(path, store.PromptSent{Launch: 1, Index: 1, Sent: "2026-12-14T12:00:00Z"}); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	code, err := Run(o, d, &out)
	if code != 2 || err == nil {
		t.Fatalf("refusal exit=%d error=%v", code, err)
	}
	got := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	for i, line := range got {
		if strings.HasPrefix(line, `{"check_id":`) {
			got = got[i:]
			break
		}
	}
	want := []string{
		`{"check_id":"a67de18ed86abc0dd126017868e93adc8f6145c7c7e5bc7264bafc76f3adf6f8","condition":null,"declared_count":16,"earlier":[{"condition":"recovered_condition","counts":{"builds":[""],"cap_refused":0,"counted":0,"ends":{"interrupt":1},"errored":{"recovered":1},"held":0,"sequence":1,"trials":1,"versions":[]},"judged":false,"sequence":1}],"name":"find-listing","pool":{"builds":[],"cap_refused":0,"counted":0,"ends":{},"errored":{},"held":0,"sequence":null,"trials":0,"versions":[]}}`,
		"1 recovered",
		`{"condition":"recovered_condition","counts":{"builds":[""],"cap_refused":0,"counted":0,"ends":{"interrupt":1},"errored":{"recovered":1},"held":0,"sequence":1,"trials":1,"versions":[]},"judged":false,"sequence":1} not judged`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("steering lines got=%q want=%q", got, want)
	}
}
