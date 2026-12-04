package decide

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestModeTable(t *testing.T) {
	for _, mode := range []plan.Mode{"", plan.OfflineMode, plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			ch := plan.Check{Mode: mode, Subject: plan.Object{}, Preimage: plan.Object{"probe": "bare", "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{}}, Keys: []plan.Object{{"words": plan.Array{}}}}
			run := observe.Run{}
			if mode.IsLive() {
				run.Live = &observe.LiveFacts{Timing: observe.LiveTiming{KnownFastWithin: true}}
			}
			e := Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Run: run}}}
			got := Resolve(ch, observe.Controls{PrivateCopyUnchanged: true}, e)
			want := Result{Outcome: NotObserved, Reason: NetworkUnverifiable, Level: 1}
			if mode.IsLive() {
				want = Result{Outcome: "held", Level: 8}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v want %+v", got, want)
			}
			if mode.IsLive() {
				run.CopyChanged = true
				run.Live = nil
				e.Invocations[0].Run = run
				if got := Resolve(ch, observe.Controls{PrivateCopyUnchanged: true}, e); got != (Result{Outcome: NotObserved, Reason: "harness_fault", Level: 5}) {
					t.Fatal(got)
				}
			}
		})
	}
}

func TestLiveInvocationEndTable(t *testing.T) {
	rows := []struct {
		name   string
		end    observe.End
		timing observe.LiveTiming
		cut    bool
		want   Result
	}{
		{name: "within", want: Result{}},
		{name: "external kill", end: observe.End{Signal: 9}, want: Result{Outcome: "not_held", FailureKind: "crashed", Level: 7}},
		{name: "engine kill", end: observe.End{Signal: 9, EngineKilled: true}, want: Result{Outcome: NotObserved, Reason: "harness_fault", Level: 7}},
		{name: "budget", timing: observe.LiveTiming{Elapsed: 2 * time.Second, Deadline: time.Second, KnownFastWithin: true}, want: Result{Outcome: "not_held", FailureKind: "over_budget", Level: 7}},
		{name: "host", timing: observe.LiveTiming{Elapsed: 2 * time.Second, Deadline: time.Second}, want: Result{Outcome: NotObserved, Reason: "harness_fault", Cause: "host_slow", Level: 7}},
		{name: "remote", timing: observe.LiveTiming{Elapsed: 2 * time.Second, Deadline: time.Second, KnownFastWithin: true, RemoteFailed: true}, want: Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "remote_slow", Level: 7}},
		{name: "ceiling", timing: observe.LiveTiming{Elapsed: 2 * time.Second, Deadline: 3 * time.Second, Ceiling: 2 * time.Second}, want: Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "remote_slow", Level: 7}},
		{name: "calls", timing: observe.LiveTiming{Elapsed: 2 * time.Second, Deadline: 3 * time.Second, Ceiling: 2 * time.Second, CallsExceeded: true}, want: Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "calls_exceeded", Level: 7}},
		{name: "cut after exit", cut: true, want: Result{Outcome: NotObserved, Reason: "harness_fault", Level: 7}},
	}
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		for _, row := range rows {
			t.Run(string(mode)+"/"+row.name, func(t *testing.T) {
				ch := plan.Check{Mode: mode, Subject: plan.Object{}, Preimage: plan.Object{"probe": "bare", "parameters": plan.Object{}}}
				run := observe.Run{End: row.end, OutputCutAfterExit: row.cut, Live: &observe.LiveFacts{Timing: row.timing}}
				if got := InvocationOutcome(ch, observe.Controls{}, run); got != row.want {
					t.Fatalf("got %+v want %+v", got, row.want)
				}
			})
		}
	}
}

func TestLiveCoveredExchange(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		for _, row := range []struct {
			name      string
			exchanges []observe.Exchange
			want      Result
		}{
			{"failure", []observe.Exchange{{Position: 1, Ordinal: 1, Class: "remote-failed"}}, Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "remote_failed", Level: 7}},
			{"retry", []observe.Exchange{{Position: 1, Ordinal: 1, Class: "remote-failed"}, {Position: 1, Ordinal: 2, Class: "answered"}}, Result{}},
			{"other request", []observe.Exchange{{Position: 1, Ordinal: 1, Class: "remote-failed"}, {Position: 2, Ordinal: 1, Class: "answered"}}, Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "remote_failed", Level: 7}},
			{"refused", []observe.Exchange{{Position: 1, Ordinal: 1, Class: "remote-refused"}}, Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "remote_refused", Level: 7}},
		} {
			t.Run(string(mode)+"/"+row.name, func(t *testing.T) {
				ch := plan.Check{Mode: mode, Preimage: plan.Object{"probe": "bare", "parameters": plan.Object{}}}
				run := observe.Run{Live: &observe.LiveFacts{Exchanges: row.exchanges}}
				if got := InvocationOutcome(ch, observe.Controls{}, run); got != row.want {
					t.Fatalf("got %+v want %+v", got, row.want)
				}
			})
		}
	}
}

func TestLiveFinalBudgetAndPrecedence(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"probe": "bare", "parameters": plan.Object{}}}
	run := observe.Run{End: observe.End{Signal: 9}, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Elapsed: 2 * time.Second, Deadline: time.Second, KnownFastWithin: true}, Exchanges: []observe.Exchange{{Position: 1, Ordinal: 1, Class: "remote-refused"}}}}
	want := Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "remote_refused", Level: 7}
	if got := InvocationOutcome(ch, observe.Controls{}, run); got != want {
		t.Fatalf("covered exchange before red budget: %+v", got)
	}
	// Final elapsed time below the extended deadline cannot be over budget,
	// whatever signal ended the subject. The engine did not send this SIGKILL.
	run.Live.Timing.Deadline = 3 * time.Second
	run.Live.Exchanges = nil
	want = Result{Outcome: "not_held", FailureKind: "crashed", Level: 7}
	if got := InvocationOutcome(ch, observe.Controls{}, run); got != want {
		t.Fatalf("final deadline: %+v", got)
	}
}

func TestLiveInvocationOrderAcrossReasons(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"probe": "bare", "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{}}, Keys: []plan.Object{{}}}
	e := Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{
		{Run: observe.Run{End: observe.End{Signal: 9}, Live: &observe.LiveFacts{}}},
		{Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Elapsed: time.Second, Ceiling: time.Second}}}},
	}}
	want := Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "remote_slow", Level: 7}
	if got := Resolve(ch, observe.Controls{}, e); got != want {
		t.Fatalf("later ceiling precedes earlier crash: %+v", got)
	}
}

func TestLiveCommonPreimages(t *testing.T) {
	for _, family := range []string{"bare", "byte_bound", "exit_codes", "store_unchanged"} {
		t.Run(family, func(t *testing.T) {
			pre := plan.Object{"family": family, "probe": nil, "earlier": plan.Array{}, "expected": nil, "invocation": plan.Object{"words": plan.Array{}, "args": plan.Array{}}, "parameters": plan.Object{"bound": strictjson.Number("1"), "exit_codes": plan.Array{strictjson.Number("0")}}, "store": nil}
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}, "exit_codes": plan.Array{strictjson.Number("0")}}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}}}}}, Preimage: pre, Keys: []plan.Object{{}}}
			e := Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Run: observe.Run{Stdout: []byte("ok"), StdoutSeen: 2, Live: &observe.LiveFacts{}}}}}
			want := Result{Outcome: "held", Level: 8}
			if family == "byte_bound" {
				want = Result{Outcome: "not_held", FailureKind: "predicate", Level: 8}
			}
			if family == "store_unchanged" {
				want = Result{Outcome: NotObserved, Reason: "empty_target", Level: 8}
			}
			if got := Resolve(ch, observe.Controls{}, e); got != want {
				t.Fatalf("got %+v want %+v", got, want)
			}
			if pre["probe"] != nil || pre["words"] != nil {
				t.Fatal("decision changed canonical preimage")
			}
		})
	}
}

func TestLiveComputationWithoutMarker(t *testing.T) {
	comp := plan.Object{"argv": plan.Array{"/bin/synthetic"}, "captures": plan.Array{}}
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"probe": nil, "earlier": plan.Array{}, "predicate": "stdout_equals", "expected": plan.Object{"computation": comp}}, Keys: []plan.Object{{}}}
	key := observe.Key{"runbook": nil, "step": nil, "computation": plan.Array{"/bin/synthetic"}}
	for _, ended := range []bool{false, true} {
		t.Run(map[bool]string{false: "exited", true: "engine ended"}[ended], func(t *testing.T) {
			e := Evidence{Invocations: []observe.Invocation{
				{Key: observe.Key{}, Run: observe.Run{Stdout: []byte("ok"), StdoutSeen: 2, Live: &observe.LiveFacts{}}},
				{Key: key, Run: observe.Run{End: observe.End{EngineKilled: ended}, Details: observe.RunDetails{Printed: &observe.PrintedValue{Value: "ok"}}, Live: &observe.LiveFacts{}}},
			}}
			want := Result{Outcome: "held", Level: 8, Expected: "ok"}
			if ended {
				want = Result{Outcome: NotObserved, Reason: "computation_failed", Level: 6}
			}
			if got := Resolve(ch, observe.Controls{}, e); !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v want %+v", got, want)
			}
		})
	}
}

func TestLiveFinalRemoteFailure(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"probe": "bare", "parameters": plan.Object{}}}
	run := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Elapsed: 2 * time.Second, Deadline: time.Second, KnownFastWithin: true}, Exchanges: []observe.Exchange{{Position: 1, Ordinal: 1, Class: "remote-failed"}, {Position: 1, Ordinal: 2, Class: "answered"}}}}
	want := Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "remote_slow", Level: 7}
	if got := InvocationOutcome(ch, observe.Controls{}, run); got != want {
		t.Fatalf("final remote facts: %+v", got)
	}
}

func TestLiveDiscoveryReasonOrder(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "discovery", "probe": nil, "earlier": plan.Array{}, "expected": nil}}
	d := &Discovery{Ran: true, Unreadable: true, Invocations: []observe.Invocation{
		{Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Elapsed: time.Second, Deadline: time.Second, KnownFastWithin: true}}}},
		{Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Elapsed: time.Second, Ceiling: time.Second}}}},
	}}
	want := Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "remote_slow", Level: 7}
	if got := Resolve(ch, observe.Controls{}, Evidence{Discovery: d}); got != want {
		t.Fatalf("discovery reason order: %+v", got)
	}
	d.Invocations = []observe.Invocation{{Run: observe.Run{End: observe.End{Signal: 9}, Live: &observe.LiveFacts{}}}}
	want = Result{Outcome: NotObserved, Reason: "precondition_unmet", Level: 8}
	if got := Resolve(ch, observe.Controls{}, Evidence{Discovery: d}); got != want {
		t.Fatalf("discovery crash belongs to QD5: %+v", got)
	}
}

func TestLiveDiscoveryRequest(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"declared_count": strictjson.Number("0")}, Preimage: plan.Object{"family": "discovery", "probe": nil, "earlier": plan.Array{}, "expected": nil}}
	d := &Discovery{Ran: true, Invocations: []observe.Invocation{{Run: observe.Run{Live: &observe.LiveFacts{}}}}}
	if got := Resolve(ch, observe.Controls{}, Evidence{Discovery: d}); got != (Result{Outcome: "held", Level: 8}) {
		t.Fatal(got)
	}
	d.Invocations[0].Run.Live.Exchanges = []observe.Exchange{{Refusal: "discovery"}}
	want := Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "discovery_request", Level: 8}
	if got := Resolve(ch, observe.Controls{}, Evidence{Discovery: d}); got != want {
		t.Fatalf("QL44: %+v", got)
	}
}

func TestLiveCouldNotStart(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"probe": "bare", "parameters": plan.Object{}}}
	run := observe.Run{End: observe.End{Code: 127}, Live: &observe.LiveFacts{CouldNotStart: true}}
	want := Result{Outcome: NotObserved, Reason: "could_not_start", Level: 7}
	if got := InvocationOutcome(ch, observe.Controls{}, run); got != want {
		t.Fatal(got)
	}
	run.Live.CouldNotStart = false
	want = Result{Outcome: "not_held", FailureKind: "wrong_exit", Level: 7}
	if got := InvocationOutcome(ch, observe.Controls{}, run); got != want {
		t.Fatalf("exit code is not a start failure: %+v", got)
	}
}

func TestLiveRunbookServingBrake(t *testing.T) {
	safe := plan.Object{"words": plan.Array{"read"}, "class": "safe", "writes": false}
	other := plan.Object{"words": plan.Array{"change"}, "class": "safe", "writes": false}
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"commands": plan.Array{safe, other}, "runbooks": plan.Array{}, "live": plan.Object{"runbooks": plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"call": plan.Object{"words": plan.Array{"change"}}}, plan.Object{"call": plan.Object{"words": plan.Array{"read"}}}}}}}}, Preimage: plan.Object{}}
	key := plan.Object{"runbook": "book", "words": plan.Array{"read"}}
	if err := MayPlanServe(ch, key, nil); err != nil {
		t.Fatal(err)
	}
	key["words"] = plan.Array{"unknown"}
	var fault *plan.Fault
	if err := MayPlanServe(ch, key, nil); !errors.As(err, &fault) || fault.Rule != "QA7" || fault.Cause != "unresolved runbook key" {
		t.Fatalf("unresolved key: %v", err)
	}
	key["words"] = plan.Array{"read"}
	other["class"] = "destructive"
	if err := MayPlanServe(ch, key, nil); !errors.As(err, &fault) || fault.Rule != "QS6" || fault.Cause != "destructive invocation outside allowed runbook scope" {
		t.Fatalf("sibling destructive step: %v", err)
	}
	if err := MayPlanServe(ch, key, []rulebook.Scope{"destructive"}); err != nil {
		t.Fatal(err)
	}
}
