package collect

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

type liveStub struct {
	t      *testing.T
	keys   []observe.Key
	homes  []string
	inputs []observe.LiveInput
	specs  []observe.Spec
	change func(observe.Key, observe.Run) observe.Run
}

func (s *liveStub) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (s *liveStub) Invoke(k observe.Key, spec observe.Spec, in observe.LiveInput) (observe.Run, error) {
	s.keys = append(s.keys, k)
	s.homes = append(s.homes, spec.HomePath)
	s.inputs = append(s.inputs, in)
	s.specs = append(s.specs, spec)
	if spec.HomePath == "" {
		s.t.Fatal("invocation has no fresh home")
	}
	if _, ok := k["offline_args"]; ok {
		s.t.Fatal("live key carries offline arguments")
	}
	if k["family"] == "bare" && spec.HomeKind != "seed" {
		s.t.Fatalf("bare home %q", spec.HomeKind)
	}
	text := "ok"
	if k["computation"] != nil {
		if spec.HomeKind != "scratch" || in.Credentials != "none" {
			s.t.Fatalf("computation context: %+v %+v", spec, in)
		}
		return observe.Run{Details: observe.RunDetails{Printed: &observe.PrintedValue{Value: "ok"}}, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: 1000000000}}}, nil
	}
	if k["family"] == "discovery" {
		text = "Usage: synthetic\n"
		if spec.HomeKind != "empty" || in.Credentials != "none" || in.Stimulus != "refuse" || spec.BudgetSeconds != 10 {
			s.t.Fatalf("discovery context: %+v %+v", spec, in)
		}
	}
	run := observe.Run{Stdout: []byte(text), StdoutSeen: int64(len(text)), Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: 1000000000, KnownFastWithin: true}}}
	if s.change != nil {
		run = s.change(k, run)
	}
	return run, nil
}

func TestLiveCommonSequence(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			sub := plan.Object{"binary": "bin/synthetic", "declared_count": strictjson.Number("0"), "commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}}}, "runbooks": plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "setup", "words": plan.Array{}}, plan.Object{"name": "first", "words": plan.Array{}}}}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}, "needs_credential": true}}}}
			pre := func(f any) plan.Object {
				return plan.Object{"family": f, "probe": nil, "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{}, "invocation": nil}
			}
			discovery := plan.Check{ID: "discovery", Mode: mode, Subject: sub, Preimage: pre("discovery")}
			bare := plan.Check{ID: "bare", Mode: mode, Subject: sub, Preimage: pre("bare"), Keys: []plan.Object{plan.ProbeKey("bare", nil, plan.Array{}, 1)}}
			bare.Preimage["invocation"] = plan.Object{"words": plan.Array{}, "args": plan.Array{}}
			authored := plan.Check{ID: "authored", Mode: mode, Subject: sub, Preimage: pre(nil)}
			authored.Preimage["runbook"], authored.Preimage["step"], authored.Preimage["predicate"] = "book", "first", "stdout_equals"
			authored.Preimage["expected"] = plan.Object{"computation": plan.Object{"argv": plan.Array{"/bin/synthetic"}, "budget_seconds": strictjson.Number("1"), "captures": plan.Array{}, "reads": plan.Array{"setup", "first"}}, "reads": plan.Array{"setup", "first"}}
			authored.Preimage["invocation"] = plan.Object{"words": plan.Array{}, "args": plan.Array{}}
			step := plan.LiveStepKey(sub, "book", "first", 2, plan.Array{})
			authored.Keys = []plan.Object{step, {"computation": plan.Array{"/bin/synthetic"}, "runbook": "book", "step": "first", "words": nil, "home": "scratch"}}
			p := plan.Plan{Checks: []plan.Check{discovery, bare, authored}, Runbooks: []plan.Runbook{{Steps: []plan.Step{{Key: plan.LiveStepKey(sub, "book", "setup", 1, plan.Array{})}, {Key: step, Required: []int{2}}}}}}
			before, err := json.Marshal(p.Checks)
			if err != nil {
				t.Fatal(err)
			}
			source := &liveStub{t: t}
			checks, err := CollectLive(p, source, Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			for i := 1; i < 4; i++ {
				if source.inputs[i].Credentials != "supplied" {
					t.Fatalf("invocation %d credential %s", i, source.inputs[i].Credentials)
				}
			}
			reads := source.specs[4].ExchangeReads
			if len(reads) != 2 || reads[0].Key["step"] != "setup" || reads[1].Key["step"] != "first" {
				t.Fatalf("computation reads %+v", reads)
			}
			if len(checks) != 3 || len(source.keys) != 5 {
				t.Fatalf("checks %d invocations %d", len(checks), len(source.keys))
			}
			after, err := json.Marshal(p.Checks)
			if err != nil {
				t.Fatal(err)
			}
			if string(before) != string(after) {
				t.Fatal("collection mutated input plan")
			}
			if len(checks[2].Captures) != 1 || checks[2].Captures[0].Key["step"] != "setup" || string(checks[2].Captures[0].Run.Stdout) != "ok" {
				t.Fatalf("missing setup capture: %+v", checks[2].Captures)
			}
			for _, ch := range checks {
				if ch.Result.Outcome != "held" {
					t.Fatalf("%s: %+v", ch.Plan.ID, ch.Result)
				}
			}
			if source.homes[0] == source.homes[1] || source.homes[1] == source.homes[2] || source.homes[2] != source.homes[3] || source.homes[3] == source.homes[4] {
				t.Fatal("homes reused across probes/runbook")
			}
			if !reflect.DeepEqual(source.keys[0], map[string]any(plan.ProbeKey("discovery", nil, plan.Array{"--help"}, 1))) || !reflect.DeepEqual(source.keys[1], map[string]any(bare.Keys[0])) || !reflect.DeepEqual(source.keys[3], map[string]any(step)) {
				t.Fatalf("sequence: %+v", source.keys)
			}
		})
	}
}

func TestLiveMissingFactsRefused(t *testing.T) {
	source := &liveSource{source: liveMissing{}}
	_, err := source.Observe(observe.Key{}, observe.Spec{})
	var fault *plan.Fault
	if !errors.As(err, &fault) || fault.Rule != "QL8" || fault.Cause != "live source omitted final facts" {
		t.Fatalf("%v", err)
	}
}

type liveMissing struct{}

func (liveMissing) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (liveMissing) Invoke(observe.Key, observe.Spec, observe.LiveInput) (observe.Run, error) {
	return observe.Run{}, nil
}

func TestLiveDiscoveryDecisionDoesNotSkipProbe(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "bare", "probe": nil, "earlier": plan.Array{}, "expected": nil}}
	e := decide.Evidence{Discovery: &decide.Discovery{Ran: true, Missing: true}}
	if !mayInvoke(ch, observe.Controls{}, e) {
		t.Fatal("QL43: QD4 skipped the invocation")
	}
	ch.Subject["binary"] = plan.Object{"placeholder": "Supply the binary."}
	if mayInvoke(ch, observe.Controls{}, e) {
		t.Fatal("QS5: placeholder invocation served")
	}
}

func TestCollectLiveRefusesOffline(t *testing.T) {
	sub := plan.Object{"binary": "synthetic", "declared_count": strictjson.Number("0"), "commands": plan.Array{}, "runbooks": plan.Array{}, "live": plan.Object{"commands": plan.Array{}}}
	p := plan.Plan{Checks: []plan.Check{{Mode: plan.LiveMode, ID: "discovery", Subject: sub, Preimage: plan.Object{"family": "discovery", "probe": nil, "earlier": plan.Array{}, "expected": nil}}}}
	source := &liveStub{t: t}
	checks, err := CollectLive(p, source, Options{RunDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if len(checks) != 1 || checks[0].Result.Outcome != "held" || len(source.keys) != 1 {
		t.Fatalf("positive control: %+v", checks)
	}
	p.Checks[0].Mode = plan.OfflineMode
	_, err = CollectLive(p, source, Options{RunDirectory: t.TempDir()})
	var f *plan.Fault
	if !errors.As(err, &f) || f.Rule != "QL7" || f.Cause != "offline check in live collection" {
		t.Fatal(err)
	}
	if len(source.keys) != 1 {
		t.Fatal("refused plan served an invocation")
	}
}

func TestCollectLiveDiscoveryEnds(t *testing.T) {
	for _, row := range []struct {
		name   string
		change func(observe.Run) observe.Run
		want   decide.Result
	}{
		{"credential needed", func(r observe.Run) observe.Run { return r }, decide.Result{Outcome: "held", Level: 8}},
		{"no credential", func(r observe.Run) observe.Run { return r }, decide.Result{Outcome: "held", Level: 8}},
		{"crash", func(r observe.Run) observe.Run { r.End.Signal = 9; return r }, decide.Result{Outcome: decide.NotObserved, Reason: "precondition_unmet", Level: 8}},
		{"could not start", func(r observe.Run) observe.Run { r.Live.CouldNotStart = true; return r }, decide.Result{Outcome: decide.NotObserved, Reason: "could_not_start", Level: 7}},
		{"copy changed", func(r observe.Run) observe.Run { return observe.Run{CopyChanged: true} }, decide.Result{Outcome: decide.NotObserved, Reason: "harness_fault", Level: 5}},
	} {
		t.Run(row.name, func(t *testing.T) {
			sub := plan.Object{"binary": "synthetic", "declared_count": strictjson.Number("1"), "commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false}, plan.Object{"words": plan.Array{"child"}, "class": "safe", "writes": false}}, "runbooks": plan.Array{}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}}}}}
			decl := discoveryObject(discoveryArray(discoveryObject(sub["live"])["commands"])[0])
			decl["needs_credential"] = row.name == "credential needed"
			pre := func(f string) plan.Object {
				return plan.Object{"family": f, "probe": nil, "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{}, "invocation": plan.Object{"words": plan.Array{}, "args": plan.Array{}}}
			}
			p := plan.Plan{Checks: []plan.Check{{ID: "discovery", Mode: plan.LiveMode, Subject: sub, Preimage: pre("discovery")}, {ID: "bare", Mode: plan.LiveMode, Subject: sub, Preimage: pre("bare"), Keys: []plan.Object{plan.ProbeKey("bare", nil, plan.Array{}, 1)}}}}
			source := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
				if k["family"] == "discovery" {
					if len(discoveryArray(k["words"])) == 1 {
						r.Stdout = []byte("Commands:\n  child  synthetic child\n")
						r.StdoutSeen = int64(len(r.Stdout))
					}
					return row.change(r)
				}
				return r
			}}
			got, err := CollectLive(p, source, Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			wantCredential := "none"
			if row.name == "credential needed" {
				wantCredential = "supplied"
			}
			if source.inputs[len(source.inputs)-1].Credentials != wantCredential {
				t.Fatalf("credentials %s want %s", source.inputs[len(source.inputs)-1].Credentials, wantCredential)
			}
			if got[0].Result != row.want {
				t.Fatalf("discovery %+v", got[0].Result)
			}
			wantInvocations := 3
			if row.name == "could not start" || row.name == "copy changed" {
				wantInvocations = 2
			}
			if row.name == "could not start" && (got[0].Discovery.FoundCount != 0 || got[0].Discovery.Unreadable) {
				t.Fatalf("unstarted help was read: %+v", got[0].Discovery)
			}
			if row.name == "crash" && got[0].Discovery.FoundCount != 1 {
				t.Fatal("crashed help was not walked")
			}
			if len(source.keys) != wantInvocations || got[1].Result.Outcome != "held" {
				t.Fatalf("grade did not continue: %+v", got)
			}
		})
	}
}

func TestLiveByteBoundCountRange(t *testing.T) {
	for _, extra := range []int64{0, 1} {
		t.Run(map[int64]string{0: "within", 1: "sum exceeds"}[extra], func(t *testing.T) {
			sub := plan.Object{"binary": "synthetic", "declared_count": strictjson.Number("0"), "commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false}}, "runbooks": plan.Array{}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}}}}}
			discovery := plan.Check{ID: "discovery", Mode: plan.LiveMode, Subject: sub, Preimage: plan.Object{"family": "discovery", "probe": nil, "earlier": plan.Array{}, "expected": nil}}
			ch := plan.Check{ID: "bound", Mode: plan.LiveMode, Subject: sub, Preimage: plan.Object{"family": "byte_bound", "probe": nil, "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{"bound": strictjson.Number("9007199254740991")}, "invocation": plan.Object{"words": plan.Array{}, "args": plan.Array{}}}, Keys: []plan.Object{plan.ProbeKey("byte_bound", nil, plan.Array{}, 1)}}
			source := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
				if k["family"] == "byte_bound" {
					r.StdoutSeen = 9007199254740991
					r.StderrSeen = extra
				}
				return r
			}}
			got, err := CollectLive(plan.Plan{Checks: []plan.Check{discovery, ch}}, source, Options{RunDirectory: t.TempDir()})
			if extra == 0 {
				if err != nil {
					t.Fatal(err)
				}
				if got[1].Result.Outcome != "held" {
					t.Fatal(got[1].Result)
				}
				return
			}
			if err == nil || err.Error() != "QE8: byte bound sum outside judge range" {
				t.Fatalf("got %v", err)
			}
		})
	}
}
