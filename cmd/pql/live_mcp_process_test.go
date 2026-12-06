package main

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiveMCPScenario(t *testing.T) {
	if os.Getenv("PQL_MCP_SUBJECT") == "" {
		t.Skip("subprocess fixture")
	}
	w, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "work"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if e := w.EndGroups(os.Stderr); e != nil {
			t.Error(e)
		}
		if e := w.Remove(); e != nil {
			t.Error(e)
		}
	})
	binary := os.Getenv("PQL_MCP_SUBJECT")
	copy, err := w.StageLive(binary, true, filepath.Dir(binary))
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	tools := strictjson.Array{}
	for _, name := range []string{"list_items", "get_item", "search_items", "create_item"} {
		tools = append(tools, strictjson.Object{"name": name, "needs_credential": true, "budget_seconds": strictjson.Number("30"), "calls": strictjson.Object{"min": strictjson.Number("1"), "max": strictjson.Number("20")}})
	}
	live := strictjson.Object{"origin": "http://127.0.0.1:1", "base_path": "/api", "base_url": strictjson.Object{"env": "LIVE_SUBJECT_BASE_URL"}, "env": strictjson.Object{}, "credentials": strictjson.Array{configCredential("LIVE_SUBJECT_API_KEY", "header", "X-API-Key")}, "mcp": strictjson.Object{"args": strictjson.Array{"mcp"}, "revision": "2026-07-28", "start_budget_seconds": strictjson.Number("30"), "calls_per_start": strictjson.Object{"max": strictjson.Number("2")}, "tools": tools}}
	if os.Getenv("PQL_MCP_FORM") == "Relaunch" {
		liveObject(live["mcp"])["revision"] = nil
	}
	p := grade.Planned{SubjectFileDigest: strings.Repeat("a", 64), LiveBinary: copy, LiveBindings: map[string]string{"LIVE_SUBJECT_API_KEY": os.Getenv("PQL_MCP_VALUE")}, Subject: subject.File{"live": live}}
	p.Binary.Digest = fmt.Sprintf("%x", copy.Sum)
	checked, err := unconfined.CheckRelay(w)
	if err != nil {
		t.Fatal(err)
	}
	recordPath := filepath.Join(t.TempDir(), "set")
	source, close, err := newLiveCommandSource(commandOptions{RecordTo: recordPath, Mode: "live", Seams: []string{"origin-map=http://127.0.0.1:1=" + strings.TrimPrefix(os.Getenv("PQL_MCP_API"), "http://")}}, p, w, record.NewMasker(nil, nil), checked)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if e := close(); e != nil {
			t.Error(e)
		}
	})
	start := plan.ServerStartKey(nil, "mcp", 1)
	spec := observe.Spec{HomePath: home, BudgetSeconds: 30, NeedsCredential: true, Preimage: plan.Object{"family": "mcp", "probe": "call"}}
	in := observe.LiveInput{Credentials: "supplied"}
	r, err := source.Invoke(start, spec, in)
	if err != nil {
		t.Fatal(err)
	}
	if r.Live == nil || r.Live.MCP == nil || r.Live.MCP.Kind != "result" || len(r.Live.MCP.Names) != 4 {
		t.Fatalf("start %+v %v", r.Live, err)
	}
	for i, args := range []plan.Object{{"id": "a"}, {}, {"id": "a"}} {
		key := plan.ToolCallKey(start, "get_item", args, i+1)
		r, err = source.Invoke(key, spec, in)
		if err != nil {
			t.Fatal(err)
		}
		want := "result"
		if i == 1 || os.Getenv("PQL_MCP_FORM") == "Remote503" {
			want = "error_result"
		}
		if r.Live == nil || r.Live.MCP == nil || r.Live.MCP.Kind != want {
			t.Fatalf("call %d %+v", i, r.Live)
		}
		if i != 1 && os.Getenv("PQL_MCP_FORM") == "Remote503" {
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "mcp", "probe": "call", "expected": nil, "earlier": plan.Array{}}}
			result := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{}, Invocations: []observe.Invocation{{Key: key, Run: r}}})
			if result.Outcome != decide.NotObserved || result.Cause != "remote_failed" {
				t.Fatalf("LAE18 call %d: %+v facts=%+v exchanges=%+v", i, result, r.Live.MCP, r.Live.Exchanges)
			}
		}
		if i != 1 && len(r.Live.Exchanges) == 0 {
			t.Fatal("tool API exchange lost")
		}
	}
	if os.Getenv("PQL_MCP_FORM") == "Oversize" {
		key := plan.ToolCallKey(start, "list_items", plan.Object{}, 4)
		run, e := source.Invoke(key, spec, in)
		if e != nil {
			t.Fatal(e)
		}
		ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "mcp", "probe": "bounding", "parameters": plan.Object{"bound": strictjson.Number("100")}, "expected": nil, "earlier": plan.Array{}}}
		result := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{}, Invocations: []observe.Invocation{{Key: key, Run: run}}})
		if result.Outcome != decide.NotObserved || result.Cause != "result_cut" {
			t.Fatalf("cut bounding: %+v", result)
		}
	}
	if err = close(); err != nil {
		t.Fatal(err)
	}
	close = func() error { return nil }
	liveSource, ok := source.(*liveCommandSource)
	if !ok {
		t.Fatal("source type")
	}
	liveSource.FinishRecording(strictjson.Object{"evidence": strictjson.Array{}}, strictjson.Object{"summary": strictjson.Object{}}, true)
	set, e := recording.ReadReplay(recordPath, "http://127.0.0.1:1", "/api")
	if e != nil || set.Unusable != "" {
		t.Fatalf("recording %v %+v", e, set)
	}
	replay, finish, e := newReplayCommandSource(commandOptions{Mode: "replay"}, p, w, record.NewMasker(nil, nil), checked, set)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if e := finish(); e != nil {
			t.Error(e)
		}
	})
	home, e = w.LiveHome("")
	if e != nil {
		t.Fatal(e)
	}
	spec.HomePath = home
	for i, args := range []plan.Object{{"id": "a"}, {}, {"id": "a"}} {
		r, e = replay.Invoke(plan.ToolCallKey(start, "get_item", args, i+1), spec, in)
		if e != nil {
			t.Fatal(e)
		}
		want := "result"
		if i == 1 || os.Getenv("PQL_MCP_FORM") == "Remote503" {
			want = "error_result"
		}
		if r.Live.MCP.Kind != want {
			t.Fatalf("replay call %d: %+v exchanges=%+v", i, r.Live.MCP, r.Live.Exchanges)
		}
		for _, x := range r.Live.Exchanges {
			if x.Class == "unmatched" {
				t.Fatal("replay lost recorded tool exchange")
			}
		}
	}

}
