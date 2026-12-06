package main

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
	"os"
	"strings"
	"testing"
)

func forcedBudgetScenario(t *testing.T, source observe.LiveSource, close func() error, p grade.Planned, w *throwaway.Workspace, checked *unconfined.CheckedRelay, recordPath string) {
	t.Helper()
	output := plan.Object{"setting": plan.Object{"argument": "max_items"}, "unit": "items", "items": "/records", "tool": "list_items", "arguments": plan.Object{}, "budget_part": plan.Object{"query": "limit"}, "signal": plan.Object{"pointer": "/truncated", "value": true}}
	if os.Getenv("PQL_MCP_FORM") == "ForcedEnv" {
		output["setting"] = plan.Object{"env": "OUTPUT_LIMIT"}
	}
	liveObject(liveObject(p.Subject["live"])["mcp"])["output_budget"] = output
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object(p.Subject), Preimage: plan.Object{"family": "mcp", "probe": "forced_budget", "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{"budget": strictjson.Number("2"), "output_budget": output}}}
	invoke := func(s observe.LiveSource, mode plan.Mode) {
		t.Helper()
		ch.Mode = mode
		e := decide.Evidence{Discovery: &decide.Discovery{}}
		homes := map[string]bool{}
		for i := 0; i < 3; i++ {
			home, err := w.LiveHome("")
			if err != nil {
				t.Fatal(err)
			}
			if homes[home] {
				t.Fatal("home reused")
			}
			homes[home] = true
			args := plan.Object{}
			if i == 1 && os.Getenv("PQL_MCP_FORM") != "ForcedEnv" {
				args["max_items"] = strictjson.Number("2")
			}
			key := plan.ToolCallKey(plan.ServerStartKey(nil, "mcp", i+2), "list_items", args, 1)
			run, err := s.Invoke(key, observe.Spec{HomePath: home, BudgetSeconds: 30, NeedsCredential: true, Preimage: ch.Preimage}, observe.LiveInput{Credentials: "supplied"})
			if err != nil {
				t.Fatal(err)
			}
			if run.Live == nil || run.Live.MCP == nil {
				t.Fatal("missing MCP facts")
			}
			for _, x := range run.Live.Exchanges {
				if x.Class == "unmatched" {
					t.Fatal("unmatched replay request")
				}
			}
			e.Invocations = append(e.Invocations, observe.Invocation{Key: key, Run: run})
		}
		got := decide.Resolve(ch, observe.Controls{}, e)
		want := decide.Outcome("held")
		cause := ""
		failure := ""
		reason := decide.Reason("")
		switch os.Getenv("PQL_MCP_FORM") {
		case "ForcedExtra":
			want = decide.NotObserved
			cause = "budget_diverged"
			reason = "precondition_unmet"
		case "ForcedFits":
			want = decide.NotObserved
			cause = "budget_fits"
			reason = "precondition_unmet"
		case "ForcedIgnored", "ForcedSignal":
			want = "not_held"
			failure = "predicate"
		}
		if got.Fault != nil || got.Outcome != want || got.Cause != cause || got.Reason != reason || got.FailureKind != failure {
			t.Fatalf("%s: %+v", mode, got)
		}
		if cause == "budget_diverged" && (got.CauseExchange == "" || strings.Contains(got.CauseExchange, "widgets")) {
			t.Fatalf("request not safely named: %+v", got)
		}
		if os.Getenv("PQL_MCP_FORM") == "ForcedPrefix" {
			if len(e.Invocations[0].Run.Live.Exchanges) != 3 || len(e.Invocations[1].Run.Live.Exchanges) != 1 || len(e.Invocations[2].Run.Live.Exchanges) != 3 {
				t.Fatalf("paging facts %+v", e.Invocations)
			}
		}
	}
	invoke(source, plan.LiveMode)
	if err := close(); err != nil {
		t.Fatal(err)
	}
	liveSource, ok := source.(*liveCommandSource)
	if !ok {
		t.Fatal("source type")
	}
	liveSource.FinishRecording(strictjson.Object{"evidence": strictjson.Array{}}, strictjson.Object{"summary": strictjson.Object{}}, true)
	set, err := recording.ReadReplay(recordPath, "http://127.0.0.1:1", "/api")
	if err != nil || set.Unusable != "" {
		t.Fatalf("recording %v %+v", err, set)
	}
	replay, finish, err := newReplayCommandSource(commandOptions{Mode: "replay"}, p, w, record.NewMasker(nil, nil), checked, set)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := finish(); err != nil {
			t.Error(err)
		}
	}()
	invoke(replay, plan.ReplayMode)
}
