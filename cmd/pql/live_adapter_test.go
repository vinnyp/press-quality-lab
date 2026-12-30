package main

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func TestLiveAdapterFacts(t *testing.T) {
	r := unconfined.Result{
		Stdout: []byte("out"), Stderr: []byte("err"), StdoutSeen: 9, StderrSeen: 10,
		StdoutCut: true, StderrCut: true, ExitCode: 4, Signal: syscall.SIGTERM,
		CouldNotStart: true, EngineKilled: true,
		Timing: unconfined.Timing{Budget: time.Second, Deadline: 2 * time.Second,
			Ceiling: 3 * time.Second, Elapsed: 4 * time.Second, OverBudget: true,
			AtCeiling: true, CallsExceeded: true, RemoteFailed: true, KnownFastWithin: true},
	}
	got, err := liveRun(r)
	want := observe.Run{Stdout: []byte("out"), Stderr: []byte("err"), StdoutSeen: 9, StderrSeen: 10,
		StdoutCut: true, StderrCut: true,
		End: observe.End{Code: 4, Signal: int(syscall.SIGTERM), SignalName: "SIGTERM", EngineKilled: true, BudgetExpired: true, RunningAtBudget: true},
		Live: &observe.LiveFacts{CouldNotStart: true, Timing: observe.LiveTiming{
			Budget: time.Second, Deadline: 2 * time.Second, Ceiling: 3 * time.Second, Elapsed: 4 * time.Second,
			OverBudget: true, AtCeiling: true, CallsExceeded: true, RemoteFailed: true, KnownFastWithin: true}},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("run=%+v live=%+v err=%v", got, got.Live, err)
	}
	r = unconfined.Result{Timing: unconfined.Timing{Budget: time.Second}}
	got, err = liveRun(r)
	if err != nil || got.End != (observe.End{}) || got.Live.Timing != (observe.LiveTiming{Budget: time.Second}) {
		t.Fatalf("natural facts: %+v %v", got, err)
	}
	for _, budget := range []time.Duration{0, -time.Second} {
		r.Timing.Budget = budget
		_, err = liveRun(r)
		var fault *plan.Fault
		if !errors.As(err, &fault) || fault.Rule != "QL8" || fault.Cause != "live invocation budget is not positive" {
			t.Fatalf("missing budget: %v", err)
		}
	}
	got, err = liveRun(unconfined.Result{CopyChanged: true})
	if err != nil || !reflect.DeepEqual(got, observe.Run{CopyChanged: true}) {
		t.Fatalf("copy facts: %+v %v", got, err)
	}
}

type adapterIntervals struct {
	facts   unconfined.RelayFacts
	delay   time.Duration
	release func()
}

func (i *adapterIntervals) Snapshot() (unconfined.RelayFacts, error) {
	if i.release != nil {
		i.release()
		i.release = nil
	}
	if i.delay > 0 {
		time.Sleep(i.delay)
		i.delay = 0
	}
	return i.facts, nil
}

type adapterRelay struct {
	at func(time.Time) unconfined.Intervals
	t  *testing.T
}

func (r adapterRelay) BudgetIntervals(id string, start time.Time) unconfined.Intervals {
	if id != "synthetic-invocation" {
		r.t.Errorf("wrong invocation: %s", id)
	}
	return r.at(start)
}

func TestLiveAdapterProcessDecisions(t *testing.T) {
	// The parent owns all temporary paths; no helper creates a directory.
	for _, row := range []struct {
		name, script   string
		ceiling        bool
		outcome        decide.Outcome
		reason         decide.Reason
		cause, failure string
	}{
		{name: "natural", script: "printf observed", outcome: "held"},
		{name: "budget", script: "printf observed; sleep 10", outcome: "not_held", failure: "over_budget"},
		{name: "ceiling", script: "printf observed; sleep 10", ceiling: true, outcome: decide.NotObserved, reason: "precondition_unmet", cause: "calls_exceeded"},
	} {
		t.Run(row.name, func(t *testing.T) {
			w, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "work"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := w.EndGroups(os.Stderr); err != nil {
					t.Error(err)
				}
				if err := w.Remove(); err != nil {
					t.Error(err)
				}
			})
			shell := filepath.Join(t.TempDir(), "synthetic-shell")
			if err := testexecfile.WriteFile(shell, []byte("#!/bin/sh\nexec /bin/sh \"$@\"\n"), 0700); err != nil {
				t.Fatal(err)
			}
			copy, err := w.StageLive(shell, true, filepath.Dir(shell))
			if err != nil {
				t.Fatal(err)
			}
			home, err := w.LiveHome("")
			if err != nil {
				t.Fatal(err)
			}
			if row.name == "natural" {
				fifo := filepath.Join(home, "release")
				if err := syscall.Mkfifo(fifo, 0600); err != nil {
					t.Fatal(err)
				}
				row.script = "read value < '" + fifo + "'; printf observed"
			}
			source := unconfined.Source{Workspace: w, KnownFastWithin: true}
			called := false
			var launch time.Time
			before := time.Now()
			inv := unconfined.Invocation{
				Copy: copy, Args: []string{"-c", row.script}, Settings: unconfined.Settings{Home: home},
				Budget: unconfined.Budget{Duration: 500 * time.Millisecond},
			}
			relay := adapterRelay{t: t, at: func(start time.Time) unconfined.Intervals {
				called = true
				launch = start
				if start.Before(before) || start.After(time.Now()) {
					t.Error("wrong invocation clock")
				}
				facts := unconfined.RelayFacts{}
				if row.ceiling {
					// A due injected delay adds to the ceiling even for a zero-call declaration.
					facts = unconfined.RelayFacts{Outstanding: []unconfined.Interval{{Start: 0}}, Calls: 1,
						InjectedRetryAfter: &unconfined.Delay{Start: 0, Duration: 500 * time.Millisecond}}
				}
				intervals := &adapterIntervals{facts: facts}
				if row.name == "natural" {
					intervals.delay = 600 * time.Millisecond
					intervals.release = func() {
						// The subject cannot exit until sampling has begun.
						f, err := os.OpenFile(filepath.Join(home, "release"), os.O_WRONLY, 0)
						if err != nil {
							t.Fatal(err)
						}
						if _, err := f.WriteString("go\n"); err != nil {
							t.Error(err)
						}
						if err := f.Close(); err != nil {
							t.Error(err)
						}
					}
				}
				return intervals
			}}
			var run observe.Run
			if row.name == "natural" {
				result, err := observeLiveResult(&source, inv, relay, "synthetic-invocation")
				if err != nil {
					t.Fatal(err)
				}
				run, err = liveRun(result)
				if err != nil {
					t.Fatal(err)
				}
				if !launch.Equal(result.Started) {
					t.Fatalf("relay bound to %v; launch was %v", launch, result.Started)
				}
			} else {
				run, err = observeLive(&source, inv, relay, "synthetic-invocation")
				if err != nil {
					t.Fatal(err)
				}
			}
			if !called {
				t.Fatal("relay clock factory was not called")
			}
			if string(run.Stdout) != "observed" {
				t.Fatalf("process did not evaluate: %q", run.Stdout)
			}
			key := plan.Object{"words": plan.Array{}}
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{
				"commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}}},
				"live":     plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}}}},
			}, Keys: []plan.Object{key}, Preimage: plan.Object{"family": "bare", "earlier": plan.Array{}, "expected": nil, "invocation": plan.Object{"words": plan.Array{}}}}
			got := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{Ran: true}, Invocations: []observe.Invocation{{Key: key, Run: run}}})
			if got.Outcome != row.outcome || got.Reason != row.reason || got.Cause != row.cause || got.FailureKind != row.failure {
				t.Fatalf("decision=%+v timing=%+v end=%+v", got, run.Live.Timing, run.End)
			}
			if row.name == "natural" && run.Live.Timing.Elapsed <= run.Live.Timing.Budget {
				t.Fatalf("natural exit was not sampled past its budget: %+v", run.Live.Timing)
			}
			if row.name == "natural" && (run.Live.Timing.OverBudget || run.Live.Timing.AtCeiling || run.End.BudgetExpired || run.End.RunningAtBudget) {
				t.Fatalf("natural exit retained stop flags: %+v", run)
			}
			if row.ceiling && (!run.Live.Timing.AtCeiling || run.Live.Timing.Deadline <= run.Live.Timing.Budget) {
				t.Fatalf("not a QL42 step 13 ceiling: %+v", run.Live.Timing)
			}
			if !row.ceiling && row.name == "budget" && !run.Live.Timing.OverBudget {
				t.Fatal("budget stop not mapped")
			}
		})
	}
}

func TestLiveAdapterTimingOneHot(t *testing.T) {
	fields := []string{"Budget", "Elapsed", "Deadline", "Ceiling", "OverBudget", "AtCeiling", "CallsExceeded", "RemoteFailed", "KnownFastWithin", "Extended"}
	if reflect.TypeFor[unconfined.Timing]().NumField() != len(fields) || reflect.TypeFor[observe.LiveTiming]().NumField() != len(fields) {
		t.Fatal("Timing fields changed: extend the adapter and its independent field inventory")
	}
	for _, field := range fields {
		t.Run(field, func(t *testing.T) {
			input := unconfined.Result{Timing: unconfined.Timing{Budget: time.Second}}
			want := observe.LiveTiming{Budget: time.Second}
			from := reflect.ValueOf(&input.Timing).Elem().FieldByName(field)
			to := reflect.ValueOf(&want).Elem().FieldByName(field)
			if from.Kind() == reflect.Bool {
				from.SetBool(true)
				to.SetBool(true)
			} else {
				from.SetInt(int64(2 * time.Second))
				to.SetInt(int64(2 * time.Second))
			}
			run, err := liveRun(input)
			if err != nil || run.Live.Timing != want {
				t.Fatalf("%s: %+v %v; want %+v", field, run.Live, err, want)
			}
		})
	}
}

func TestLiveAdapterSignalNames(t *testing.T) {
	for _, row := range []struct {
		signal syscall.Signal
		name   string
	}{
		{syscall.SIGBUS, "SIGBUS"}, {syscall.SIGUSR1, "SIGUSR1"}, {syscall.SIGUSR2, "SIGUSR2"},
		{syscall.SIGCHLD, "SIGCHLD"}, {syscall.SIGCONT, "SIGCONT"}, {syscall.SIGSTOP, "SIGSTOP"}, {syscall.SIGSYS, "SIGSYS"},
	} {
		run, err := liveRun(unconfined.Result{Signal: row.signal, Timing: unconfined.Timing{Budget: time.Second}})
		if err != nil || run.End.SignalName != row.name {
			t.Fatalf("%d: %+v %v", row.signal, run.End, err)
		}
	}
}
