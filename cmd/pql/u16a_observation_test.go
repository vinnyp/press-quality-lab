package main

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
	"testing"
	"time"
)

func TestU16aAuthoredMCPStreams(t *testing.T) {
	for _, row := range []struct {
		name, kind, output string
		code               int
	}{
		{"Success", "result", "supplied", 0},
		{"ErrorResult", "error_result", "supplied", 1},
		{"RPCError", "rpc_error", "", 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			run := mcpObserved(mcp.Answer{Kind: row.kind, Result: []byte(`{"content":[{"type":"text","text":"supplied"}]}`), ErrorMessage: "supplied", Stdout: []byte("wire")})
			authoredMCPStreams(&run)
			if string(run.Stdout) != row.output || run.StdoutSeen != int64(len(row.output)) || len(run.Stderr) != 0 || run.StderrSeen != 0 || run.End.Code != row.code {
				t.Fatalf("streams: %+v", run)
			}
			expected := "supplied"
			want := decide.Outcome("not_held")
			if row.kind == "error_result" || row.kind == "rpc_error" {
				want = "held"
			}
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"probe": nil, "earlier": plan.Array{}, "family": nil, "predicate": "stderr_contains", "expected": plan.Object{"literal": expected}, "parameters": plan.Object{"exit_codes": plan.Array{strictjson.Number("0"), strictjson.Number("1")}}}}
			run.Live.Timing.Budget = time.Second
			got := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Invocations: []observe.Invocation{{Run: run}}})
			if got.Fault != nil || got.Outcome != want {
				t.Fatalf("stderr predicate %+v want %s", got, want)
			}
			if len(run.Live.LeakTexts) == 0 || string(run.Live.LeakTexts[0].Bytes) != "wire" {
				t.Fatal("wire leak evidence lost")
			}
		})
	}
}

func TestU16aMCPBudget(t *testing.T) {
	tool := plan.Object{"budget_seconds": strictjson.Number("29")}
	for _, row := range []struct {
		name string
		key  observe.Key
		want time.Duration
	}{
		{"Authored", observe.Key{"start": plan.Object{"runbook": "authored"}}, 7 * time.Second},
		{"Generated", observe.Key{"start": plan.Object{"runbook": nil}}, 29 * time.Second},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := mcpCallSeconds(row.key, observe.Spec{Preimage: plan.Object{"budget_seconds": strictjson.Number("7")}}, tool)
			if time.Duration(got)*time.Second != row.want {
				t.Fatalf("budget %d want %s", got, row.want)
			}
		})
	}
}

func TestU16aServerRefusalWindow(t *testing.T) {
	for _, row := range []struct {
		name, rule string
		running    bool
	}{
		{"QL29Inside", "QL29", true}, {"QL29Between", "QL29", false}, {"QL34Between", "QL34", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: livemask.New(nil, nil)})
			if err != nil {
				t.Fatal(err)
			}
			source := &liveCommandSource{store: store, exchanges: map[string][]observe.Exchange{}}
			running := []string{}
			if row.running {
				running = append(running, "call")
			}
			f := &relaywire.Refusal{Record: learnedJSON(t, map[string]any{"rule": row.rule, "invocation": "call", "server": "server", "running": running, "status": 400, "request": map[string]any{"method": "GET", "target": "/items", "headers": map[string][]string{}, "body": []byte{}}})}
			if err := source.Observe(f); err != nil {
				t.Fatal(err)
			}
			if err := source.Refusal(f, unconfined.RelayRefusalContext{Key: []byte(`{"kind":"tool_call"}`)}); err != nil {
				t.Fatal(err)
			}
			if row.running {
				xs := source.exchanges["call"]
				if source.mcpUnattributed["server"] || source.mcpUnattributed["call"] || len(xs) != 1 || xs[0].Refusal != "QL29" {
					t.Fatalf("inside refusal %#v %#v", source.mcpUnattributed, xs)
				}
			} else if !source.mcpUnattributed["server"] {
				t.Fatal("between call refusal did not void start")
			}
		})
	}
}
