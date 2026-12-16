//go:build scripted

package grade

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestConformanceCompletedRecoveryLines(t *testing.T) {
	o, d, _ := frontFixture(t)
	const fixed = "2026-12-15T01:02:03Z"
	d.SteeringNow = func() time.Time {
		value, err := time.Parse(time.RFC3339, fixed)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	st, err := durableStore(d)
	if err != nil {
		t.Fatal(err)
	}
	trials, err := st.LiveTrials(nil)
	if err != nil {
		t.Fatal(err)
	}
	path, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	_, approval := frontPlan(t, o, d)
	for _, n := range []uint64{1, 2, 9, 10} {
		if err := trials.WriteLaunch(path, store.LaunchRecord{Launch: n, SubjectFile: path, Status: "launched", Agent: "scripted", WorstCase: "5.78"}); err != nil {
			t.Fatal(err)
		}
		if n == 2 || n == 10 {
			if err := trials.WritePromptSent(path, store.PromptSent{Launch: n, Index: n, Sent: "2026-12-14T12:00:00Z"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	o.PlanOnly, o.Approve, o.JSON = false, approval, false
	d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
		return &mixedOrderSource{}, func() error { return nil }, nil
	}
	var saved store.Record
	d.Write = func(r store.Record) error { saved = r; return nil }
	var out bytes.Buffer
	code, err := Run(o, d, &out)
	if err != nil || code == 70 || saved.JudgeOutput == nil {
		t.Fatalf("completed run: %d %v record=%+v", code, err, saved)
	}
	for _, n := range []uint64{2, 10} {
		observation, err := trials.ReadObservation(path, n)
		if err != nil || observation.Ended != fixed {
			t.Fatalf("recovery clock ended=%s want=%s error=%v", observation.Ended, fixed, err)
		}
	}
	var recovered []string
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.HasSuffix(line, " recovered") {
			recovered = append(recovered, line)
		}
	}
	const want = "1 recovered\n2 recovered\n9 recovered\n10 recovered"
	if got := strings.Join(recovered, "\n"); got != want {
		t.Fatalf("recovery lines=%q want=%q", got, want)
	}
	if strings.Contains(out.String(), "launch_interrupted") || saved.Steering != nil {
		t.Fatalf("conformance run included other steering output: %q member=%v", out.String(), saved.Steering)
	}
}

func TestSteeringStoreFaultSuppressesOutput(t *testing.T) {
	for _, mixed := range []bool{false, true} {
		for _, jsonMode := range []bool{false, true} {
			t.Run(map[bool]string{false: "steering", true: "mixed"}[mixed]+map[bool]string{false: "_text", true: "_json"}[jsonMode], func(t *testing.T) {
				o, d := steeringFaultFixture(t)
				if mixed {
					o.Scope = []string{"conformance", "steering"}
				}
				_, approval := frontPlan(t, o, d)
				o.PlanOnly, o.Approve, o.JSON = false, approval, jsonMode
				d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
					return &mixedOrderSource{}, func() error { return nil }, nil
				}
				writes, grades := 0, 0
				original := defaults(d).Judge
				d.Judge = func(raw []byte) ([]byte, int) { grades++; return original(raw) }
				d.Write = func(store.Record) error { writes++; return nil }
				d.SteeringRun = func(_ Planned, _ *throwaway.Workspace, _ observe.LiveSource, trials *store.TrialStore, path string, _ store.Recovery) (record.SteeringInput, error) {
					trials.LeaveTrialValueUnmasked("synthetic-store-secret")
					fault := trials.WriteLaunch(path, store.LaunchRecord{Launch: 1, Prompt: "synthetic-store-secret"})
					var scan *store.ErrMaskingUnconfirmed
					if !errors.As(fault, &scan) {
						t.Fatalf("expected store scan fault: %v", fault)
					}
					return record.SteeringInput{Agent: "scripted", Tier: "scripted", Spent: "0", Prompts: []steering.Prompt{{Name: "find-listing", Condition: strings.Repeat("a", 64), Count: 16}}}, fault
				}
				var out bytes.Buffer
				code, err := Run(o, d, &out)
				if code != 70 || err == nil || grades != 1 || writes != 0 {
					t.Fatalf("fault: %d %v grades=%d writes=%d", code, err, grades, writes)
				}
				if out.Len() != 0 {
					t.Fatalf("store fault printed steering output: %q", out.String())
				}
			})
		}
	}
}

type baselineLiveSource struct{ mixedOrderSource }

func (*baselineLiveSource) GradeID() string                                            { return "cccccccccccccccccccccccccccccccc" }
func (*baselineLiveSource) FinishRecording(strictjson.Object, strictjson.Object, bool) {}

func TestMixedLivePromptBaselineRoundTrip(t *testing.T) {
	o, d := steeringFaultFixture(t)
	o.Scope = []string{"conformance", "steering"}
	o.Anchor = false
	_, approval := frontPlan(t, o, d)
	o.PlanOnly, o.Approve = false, approval
	d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
		return &baselineLiveSource{}, func() error { return nil }, nil
	}
	d.SteeringRun = func(_ Planned, _ *throwaway.Workspace, _ observe.LiveSource, _ *store.TrialStore, _ string, _ store.Recovery) (record.SteeringInput, error) {
		condition := strings.Repeat("a", 64)
		id := "a67de18ed86abc0dd126017868e93adc8f6145c7c7e5bc7264bafc76f3adf6f8"
		pool := steering.Pool{PoolKey: steering.PoolKey{CheckID: id, Condition: condition}, Sequence: 1, DeclaredCount: 16}
		for n := 1; n <= 16; n++ {
			pool.Observations = append(pool.Observations, steering.Observation{Trial: steering.Trial{Outcome: "held", End: "result", Tier: "scripted"}, Index: n - 1, Launch: n, PlanModel: "claude-sonnet-5-5", Framing: strings.Repeat("f", 64), SubjectDigest: strings.Repeat("b", 64)})
		}
		return record.SteeringInput{Agent: "scripted", Tier: "scripted", Prompts: []steering.Prompt{{Name: "find-listing", Condition: condition, Count: 16}}, Pools: []steering.Pool{pool}, FrozenAfter: &condition, Spent: "0", Stop: steering.Stop{Kind: "completed"}}, nil
	}
	d.Write = nil
	code, err := Run(o, d, &bytes.Buffer{})
	if err != nil || code == 70 {
		t.Fatalf("mixed run: %d %v", code, err)
	}
	if got := strings.TrimSpace(string(strictjson.Write(subjectObject(d.Result.Live["summary"])["authored"]))); got != `{"judged":0,"not_measured":0}` {
		t.Fatalf("steering prompt counted as conformance authored check: %s", got)
	}
	root, err := d.StoreRoot()
	if err != nil {
		t.Fatal(err)
	}
	path, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	id := "a67de18ed86abc0dd126017868e93adc8f6145c7c7e5bc7264bafc76f3adf6f8"
	// Exercise baseline construction with plain live entries and a prompt, then
	// publish and read the result through the durable store.
	raw, err := os.ReadFile("../../docs/specs/conformance-collection-1.3/cases/case-468/baseline.json")
	if err != nil {
		t.Fatal(err)
	}
	old, rule := store.ParseBaseline(raw)
	if rule != "" {
		t.Fatal(rule)
	}
	entry := strictjson.Object{"check_id": id, "kind": "prompt", "dimension": "steering", "result": "held", "rulebook_version": "1.0", "tier": "live", "condition": strings.Repeat("a", 64), "k": strictjson.Number("16"), "n": strictjson.Number("16")}
	entries := append(subjectArray(subjectObject(old["baseline"])["entries"]), entry)
	output := strictjson.Object{"rulebook_version": "1.0", "anchor": strictjson.Object{"baseline": strictjson.Object{"entries": entries}}, "checks": strictjson.Array{strictjson.Object{"id": id, "result": "held_crediting"}}}
	p := plan.Plan{}
	p.Scopes = append(p.Scopes, "conformance", "steering")
	addPromptChecks(&p, strictjson.Array{strictjson.Object{"id": id, "record": "find-listing"}})
	gradeID := "cccccccccccccccccccccccccccccccc"
	baseline, err := buildBaseline(old, p, output, path, strings.Repeat("b", 64), time.Now(), Result{Mode: "live", GradeID: &gradeID, Standing: Standing{Standing: "none"}})
	if err != nil {
		t.Fatalf("mixed live baseline: %v", err)
	}
	st, err := durableStore(d)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := st.PrepareBaseline(path, strictjson.Write(baseline))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prepared.Publish(); err != nil {
		t.Fatal(err)
	}
	baseline, err = store.ReadBaselineLane(root, path, "live")
	if err != nil || baseline == nil {
		t.Fatalf("read live baseline: %v", err)
	}
	want := `{"prompt":"find-listing","scheme":"pql-steering-prompt-1"}`
	if got := strings.TrimSpace(string(strictjson.Write(subjectObject(baseline["live_preimages"])[id]))); got != want {
		t.Fatalf("prompt preimage: %s want %s", got, want)
	}
	// The next mixed run reads the stored baseline and must retain the prompt id.
	o.Anchor = false
	o.PlanOnly = true
	_, approval = frontPlan(t, o, d)
	o.PlanOnly, o.Approve = false, approval
	d.ReadStoreRoot = func() (string, error) { return root, nil }
	o.JSON = false
	var later bytes.Buffer
	seenBaseline := false
	originalJudge := defaults(d).Judge
	d.Judge = func(raw []byte) ([]byte, int) {
		v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: len(raw), Depth: 100, NumberChars: 1024, ExponentDigits: 8}, nil)
		if !ok {
			t.Fatal("invalid later judge input")
		}
		for _, v := range subjectArray(subjectObject(subjectObject(v)["baseline"])["entries"]) {
			if subjectObject(v)["check_id"] == id {
				seenBaseline = true
			}
		}
		return originalJudge(raw)
	}
	code, err = Run(o, d, &later)
	if err != nil || code == 70 {
		t.Fatalf("later run: %d %v", code, err)
	}
	if !seenBaseline {
		t.Fatal("later run did not read the prompt baseline")
	}
	if strings.Contains(later.String(), id+": not in the new required set") {
		t.Fatal("later run lost prompt id from the required set")
	}
}

func TestLiveEngineFaultSuppressesRecoveryLines(t *testing.T) {
	for _, jsonMode := range []bool{false, true} {
		t.Run(map[bool]string{false: "text", true: "json"}[jsonMode], func(t *testing.T) {
			o, d, result := frontFixture(t)
			_, approval := frontPlan(t, o, d)
			st, err := durableStore(d)
			if err != nil {
				t.Fatal(err)
			}
			trials, err := st.LiveTrials(nil)
			if err != nil {
				t.Fatal(err)
			}
			path, err := physicalSubjectPath(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			if err := trials.WriteLaunch(path, store.LaunchRecord{Launch: 1, SubjectFile: path, Status: "launched", Agent: "scripted", WorstCase: "5.78"}); err != nil {
				t.Fatal(err)
			}
			if err := trials.WritePromptSent(path, store.PromptSent{Launch: 1, Index: 0, Sent: "2026-12-14T12:00:00Z"}); err != nil {
				t.Fatal(err)
			}
			o.PlanOnly, o.Approve, o.JSON = false, approval, jsonMode
			fault := errors.New("synthetic source fault after recovery")
			d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
				return nil, nil, fault
			}
			writes := 0
			d.Write = func(store.Record) error { writes++; return nil }
			var out bytes.Buffer
			code, err := Run(o, d, &out)
			assertFailure(t, code, err, 70, "QE16", "synthetic source fault after recovery")
			if writes != 0 {
				t.Fatalf("engine fault stored %d records", writes)
			}
			launches, err := trials.Launches(path)
			if err != nil || len(launches) != 1 || launches[0].State != store.Committed || len(result.recovery.Trials) != 1 {
				t.Fatalf("fault lost committed recovery: %+v %v", launches, err)
			}
			if out.Len() != 0 {
				t.Fatalf("engine fault printed recovery output: %q", out.String())
			}
		})
	}
}

func TestSteeringInterruptIsNotEngineFault(t *testing.T) {
	for _, fault := range []bool{false, true} {
		t.Run(map[bool]string{false: "interrupt", true: "interrupt_with_write_fault"}[fault], func(t *testing.T) {
			o, d := steeringFaultFixture(t)
			_, approval := frontPlan(t, o, d)
			o.PlanOnly, o.Approve, o.JSON = false, approval, false
			signals := make(chan os.Signal, 1)
			d.Signals = signals
			d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
				return &mixedOrderSource{}, func() error {
					if fault {
						return errors.New("synthetic write fault during interrupt")
					}
					return nil
				}, nil
			}
			d.SteeringRun = func(Planned, *throwaway.Workspace, observe.LiveSource, *store.TrialStore, string, store.Recovery) (record.SteeringInput, error) {
				signals <- os.Interrupt
				collected := record.SteeringInput{Agent: "scripted", Tier: "scripted", Spent: "0", Prompts: []steering.Prompt{{Name: "find-listing", Condition: strings.Repeat("a", 64), Count: 16}}, Stop: steering.Stop{Kind: "interrupt"}}
				return collected, nil
			}
			writes := 0
			d.Write = func(store.Record) error { writes++; return nil }
			var out bytes.Buffer
			code, err := Run(o, d, &out)
			if code != 70 || err == nil || writes != 0 {
				t.Fatalf("interrupt exit=%d err=%v writes=%d", code, err, writes)
			}
			want := `{"check_id":"a67de18ed86abc0dd126017868e93adc8f6145c7c7e5bc7264bafc76f3adf6f8","condition":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","declared_count":16,"earlier":[],"name":"find-listing","pool":{"builds":[],"cap_refused":0,"counted":0,"ends":{},"errored":{},"held":0,"sequence":null,"trials":0,"versions":[]}}` + "\ninterrupt\n"
			if fault {
				want = ""
			}
			if out.String() != want {
				t.Fatalf("interrupt scorecard=%q want=%q", out.String(), want)
			}
		})
	}
}
