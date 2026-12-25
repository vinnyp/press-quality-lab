package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"reflect"
	"strings"
	"testing"
	"time"
)

// QP22: assertions below cover the rules named in the proof ledger.
func TestCountRows(t *testing.T) {
	for _, r := range []struct {
		name, format, pointer, raw string
		cut                        bool
		count                      int64
		status                     RowStatus
	}{
		{"json_array", "json", "/items", `{"items":[1,2]}`, false, 2, ""},
		{"json_empty", "json", "", `[]`, false, 0, ""},
		{"json_null", "json", "/items", `{"items":null}`, false, 0, ""},
		{"json_missing", "json", "/items", `{}`, false, 0, "unreadable"},
		{"json_scalar", "json", "", `1`, false, 0, "unreadable"},
		{"json_invalid", "json", "", `[`, false, 0, "unreadable"},
		{"json_multiple", "json", "", `[] []`, false, 0, "unreadable"},
		{"json_duplicate", "json", "/items", `{"items":[],"items":[1]}`, false, 0, "unreadable"},
		{"json_utf8", "json", "", "[\"\xff\"]", false, 0, "unreadable"},
		{"cut_first", "json", "", `[`, true, 0, "cut"},
		{"ndjson_empty", "ndjson", "", "", false, 0, ""},
		{"ndjson_whitespace", "ndjson", "", " \t\r\n\t", false, 0, ""},
		{"ndjson_last_line", "ndjson", "", "1\n2", false, 2, ""},
		{"ndjson_values", "ndjson", "/items", "{\"items\":1}\n{}\n{\"items\":null}\n{\"items\":[]}\n{\"items\":[1,2]}\n{\"items\":{}}", false, 3, ""},
		{"ndjson_missing", "ndjson", "/items", "{}\n{}", false, 0, ""},
		{"ndjson_null", "ndjson", "", "null\n[]\n{}\nfalse\n\"\"", false, 3, ""},
		{"ndjson_invalid", "ndjson", "", "1\nx", false, 0, "unreadable"},
		{"ndjson_duplicate", "ndjson", "", "{\"a\":1,\"a\":2}", false, 0, "unreadable"},
		{"ndjson_utf8", "ndjson", "", "\"\xff\"", false, 0, "unreadable"},
		{"ndjson_nonjson_space", "ndjson", "", "\v", false, 0, "unreadable"},
		{"pointer_escaped", "json", "/a~1b/~0", `{"a/b":{"~":[1]}}`, false, 1, ""},
	} {
		t.Run(r.name, func(t *testing.T) {
			n, s := CountRows([]byte(r.raw), r.cut, subject.RowLocation{Format: r.format, Pointer: r.pointer})
			if n != r.count || s != r.status {
				t.Fatalf("got %d %s want %d %s", n, s, r.count, r.status)
			}
		})
	}
}

// QP22: assertions below cover the rules named in the proof ledger.
func TestToolRows(t *testing.T) {
	for _, r := range []struct {
		name, source, format, raw string
		count                     int64
		status                    RowStatus
	}{
		{"text_json", "text", "json", `{"content":[{"type":"text","text":"[1"},{"type":"image","text":"ignored"},{"type":"text","text":"2]"}],"structuredContent":[]}`, 1, ""},
		{"text_ndjson", "text", "ndjson", `{"content":[{"type":"text","text":"1"},{"type":"text","text":"2"}]}`, 2, ""},
		{"structured", "structured", "json", `{"content":[{"type":"text","text":"[]"}],"structuredContent":[1,2]}`, 2, ""},
		{"structured_null", "structured", "json", `{"structuredContent":null}`, 0, ""},
		{"structured_absent", "structured", "json", `{"content":[{"type":"text","text":"[]"}]}`, 0, "unreadable"},
	} {
		t.Run(r.name, func(t *testing.T) {
			n, s := CountToolRows([]byte(r.raw), false, subject.RowLocation{Source: r.source, Format: r.format})
			if n != r.count || s != r.status {
				t.Fatalf("got %d %s", n, s)
			}
		})
	}
}

// QP23: assertions below cover the rules named in the proof ledger.
func TestRowsDecision(t *testing.T) {
	for _, mode := range []plan.Mode{plan.OfflineMode, plan.LiveMode, plan.ReplayMode} {
		for _, row := range []struct {
			name, raw  string
			cut, empty bool
			code       int
			out        Outcome
			reason     Reason
			cause      string
		}{
			{"nonempty", `[1]`, false, false, 0, "held", "", ""},
			{"zero", `[]`, false, false, 0, NotObserved, "empty_target", "zero_rows"},
			{"unreadable", `{}`, false, false, 0, NotObserved, "precondition_unmet", "rows_unreadable"},
			{"cut", `[`, true, false, 0, NotObserved, "harness_fault", "rows_cut"},
			{"may_empty", `[]`, false, true, 0, "held", "", ""},
			{"may_unreadable", `{}`, false, true, 0, NotObserved, "precondition_unmet", "rows_unreadable"},
			{"may_cut", `[`, true, true, 0, NotObserved, "harness_fault", "rows_cut"},
			{"wrong_exit_zero", `[]`, false, false, 2, "not_held", "", ""},
		} {
			t.Run(string(mode)+"_"+row.name, func(t *testing.T) {
				ch := plan.Check{ID: "rows_check", Mode: mode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"list"}}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"list"}}}}}, Rows: &plan.RowPolicy{Location: subject.RowLocation{Format: "json"}, MayBeEmpty: row.empty}, Preimage: plan.Object{"expected": nil, "earlier": plan.Array{}, "probe": "exit_codes", "words": plan.Array{"list"}, "parameters": plan.Object{"exit_codes": plan.Array{strictjson.Number("0")}}}, Keys: []plan.Object{{"words": plan.Array{"list"}}}}
				if mode.IsLive() {
					ch.Preimage["family"] = "exit_codes"
					ch.Preimage["probe"] = nil
					ch.Preimage["invocation"] = plan.Object{"words": plan.Array{"list"}}
				}
				run := observe.Run{Stdout: []byte(row.raw), StdoutSeen: int64(len(row.raw)), StdoutCut: row.cut, End: observe.End{Code: row.code}}
				if mode.IsLive() {
					run.Live = &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}
				} else {
					run.Markers.Confinement = true
				}
				e := Evidence{Invocations: []observe.Invocation{{Key: ch.Keys[0], Run: run}}, Discovery: &Discovery{}}
				got := Resolve(ch, passing(), e)
				if got.Outcome != row.out || got.Reason != row.reason || got.Cause != row.cause {
					t.Fatalf("%+v", got)
				}
				if got.Rows == nil || got.Rows.CheckID != "rows_check" || len(got.Rows.Runs) != 1 || got.Rows.Runs[0].Run != 1 {
					t.Fatalf("missing run count: %+v", got.Rows)
				}
			})
		}
	}
}

// QP23: assertions below cover the rules named in the proof ledger.
func TestRowsDeterminism(t *testing.T) {
	for _, row := range []struct {
		name, a, b                 string
		empty, body, answered, cut bool
		out                        Outcome
		cause                      string
	}{
		{"equal_zero", `{"items":[],"total":0}`, `{"items":[],"total":0}`, false, true, true, false, NotObserved, "zero_rows"},
		{"different_rows", `{"items":[]}`, `{"items":[1]}`, false, true, true, false, "not_held", ""},
		{"empty_comparison_first", `[]`, `[]`, false, true, true, false, NotObserved, "empty_comparison"},
		{"may_empty_comparison", `[]`, `[]`, true, true, true, false, "held", ""},
		{"may_empty_body", `[]`, `[]`, true, false, true, false, "held", ""},
		{"may_requires_answer", `[]`, `[]`, true, false, false, false, NotObserved, "runs_not_comparable"},
		{"may_one_nonempty", `[]`, `[1]`, true, false, true, false, NotObserved, "runs_not_comparable"},
		{"cut_stream_first", `[]`, `[]`, true, true, true, true, NotObserved, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			pointer := ""
			if row.a[0] == '{' {
				pointer = "/items"
			}
			ch := plan.Check{ID: "det", Mode: plan.LiveMode, Subject: plan.Object{}, Rows: &plan.RowPolicy{Location: subject.RowLocation{Format: "json", Pointer: pointer}, MayBeEmpty: row.empty}, Preimage: plan.Object{"family": "determinism", "probe": nil, "expected": nil, "earlier": plan.Array{}}}
			e := Evidence{Discovery: &Discovery{}}
			for _, raw := range []string{row.a, row.b} {
				run := observe.Run{Stdout: []byte(raw), StdoutCut: row.cut, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}
				if row.answered {
					body := []byte(`null`)
					if row.body {
						body = []byte(`[1]`)
					}
					run.Live.Exchanges = []observe.Exchange{{Position: 1, Ordinal: 1, Method: "GET", Path: "/items", Class: "answered", Status: 200, ResponseBody: body}}
				}
				e.Invocations = append(e.Invocations, observe.Invocation{Run: run})
			}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != row.out || got.Cause != row.cause {
				t.Fatalf("%+v", got)
			}
			if got.Rows == nil || len(got.Rows.Runs) != 2 || got.Rows.Runs[1].Run != 2 {
				t.Fatal("missing counts")
			}
		})
	}
}

// QP23: assertions below cover the rules named in the proof ledger.
func TestRowsAcrossRuns(t *testing.T) {
	for _, row := range []struct {
		name, a, b string
		cut        bool
		cause      string
	}{
		{"cut_before_unreadable", `{}`, `[`, true, "rows_cut"},
		{"cut_before_zero", `[]`, `[`, true, "rows_cut"},
		{"unreadable_before_zero", `[]`, `{}`, false, "rows_unreadable"},
		{"zero_second", `[1]`, `[]`, false, "zero_rows"},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch := plan.Check{ID: "pair", Rows: &plan.RowPolicy{Location: subject.RowLocation{Format: "json"}}}
			e := Evidence{Invocations: []observe.Invocation{{Run: observe.Run{Stdout: []byte(row.a)}}, {Run: observe.Run{Stdout: []byte(row.b), StdoutCut: row.cut}}}}
			got := rowsResult(ch, e, Result{Outcome: "held", Level: 8})
			if got.Cause != row.cause {
				t.Fatalf("%+v", got)
			}
			for _, earlier := range []Result{{Outcome: "not_held", FailureKind: "predicate", Level: 8}, {Outcome: NotObserved, Reason: "precondition_unmet", Cause: "remote_failed", Level: 7}} {
				got := rowsResult(ch, e, earlier)
				got.Rows = nil
				if got != earlier {
					t.Fatalf("earlier result changed: %+v", got)
				}
			}
		})
	}
}

// QP22: assertions below cover the rules named in the proof ledger.
func TestRowsStrictBounds(t *testing.T) {
	for _, row := range []struct {
		name, raw string
		count     int64
		status    RowStatus
	}{
		{"depth_limit", strings.Repeat("[", 64) + strings.Repeat("]", 64), 1, ""},
		{"depth_exceeded", strings.Repeat("[", 65) + strings.Repeat("]", 65), 0, "unreadable"},
		{"number_limit", "[" + strings.Repeat("1", 32) + "]", 1, ""},
		{"number_exceeded", "[" + strings.Repeat("1", 33) + "]", 0, "unreadable"},
		{"exponent_limit", "[1e9999]", 1, ""},
		{"exponent_exceeded", "[1e00001]", 0, "unreadable"},
		{"kept_limit", "[]" + strings.Repeat(" ", (1<<20)-2), 0, ""},
		{"surrogate", `["\ud800"]`, 0, "unreadable"},
		{"no_json", "", 0, "unreadable"},
	} {
		t.Run(row.name, func(t *testing.T) {
			n, status := CountRows([]byte(row.raw), false, subject.RowLocation{Format: "json"})
			if n != row.count || status != row.status {
				t.Fatalf("%d %s", n, status)
			}
		})
	}
}

// QP22, QP23: assertions below cover the rules named in the proof ledger.
func TestRowsMCPDecision(t *testing.T) {
	for _, probe := range []string{"call", "bounding"} {
		for _, row := range []struct {
			name, raw string
			cut       bool
			out       Outcome
			reason    Reason
			cause     string
		}{
			{"zero", `{"structuredContent":[]}`, false, NotObserved, "empty_target", "zero_rows"},
			{"nonempty", `{"structuredContent":[1]}`, false, "held", "", ""},
			{"absent", `{"content":[{"type":"text","text":"[]"}]}`, false, NotObserved, "precondition_unmet", "rows_unreadable"},
			{"result_cut_first", `{`, true, NotObserved, "harness_fault", "result_cut"},
		} {
			t.Run(probe+"_"+row.name, func(t *testing.T) {
				ch := plan.Check{ID: "tool", Mode: plan.LiveMode, Subject: plan.Object{"live": plan.Object{"mcp": plan.Object{"tools": plan.Array{plan.Object{"name": "list"}}}}}, Rows: &plan.RowPolicy{Location: subject.RowLocation{Format: "json", Source: "structured"}}, Preimage: plan.Object{"family": "mcp", "probe": probe, "expected": nil, "earlier": plan.Array{}, "invocation": plan.Object{"tool": "list"}, "parameters": plan.Object{"bound": strictjson.Number("100")}}}
				e := Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Key: observe.Key{"kind": "tool_call", "tool": "list"}, Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &observe.MCPFacts{Kind: "result", Result: []byte(row.raw), Content: []byte("[]"), Cut: row.cut}}}}}}
				got := Resolve(ch, observe.Controls{}, e)
				if got.Outcome != row.out || got.Reason != row.reason || got.Cause != row.cause {
					t.Fatalf("%+v", got)
				}
			})
		}
	}
}

func TestRowsSurviveOverride(t *testing.T) {
	counts := &RowCounts{CheckID: "check", Runs: []RunRowCount{{Run: 1, Count: 0}}}
	ch := plan.Check{Subject: plan.Object{"seed": plan.Object{"placeholder": "supply seed"}}, Preimage: plan.Object{"dimension": "execution"}}
	got := FinalOverride(ch, Result{Outcome: "held", Level: 8, Rows: counts})
	if got.Outcome != NotObserved || got.Reason != "placeholder_unfilled" || got.Rows != counts {
		t.Fatalf("%+v", got)
	}
}

// QP22: assertions below cover the rules named in the proof ledger.
func TestRowsUnmodifiedOutput(t *testing.T) {
	ch := plan.Check{ID: "raw", Mode: plan.LiveMode, Subject: plan.Object{}, Rows: &plan.RowPolicy{Location: subject.RowLocation{Format: "json", Pointer: "/items"}}, Preimage: plan.Object{"family": "determinism", "probe": nil, "expected": nil, "earlier": plan.Array{}, "volatile": plan.Array{plan.Object{"output": plan.Array{plan.Object{"pointer": "/items"}}}}}}
	e := Evidence{Discovery: &Discovery{}}
	for _, raw := range []string{`{"items":[1],"total":1}`, `{"items":[2],"total":1}`} {
		e.Invocations = append(e.Invocations, observe.Invocation{Run: observe.Run{Stdout: []byte(raw), Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{{Position: 1, Ordinal: 1, Class: "answered", Method: "GET", Path: "/items", Status: 200, ResponseBody: []byte(`[1]`)}}}}})
	}
	got := Resolve(ch, observe.Controls{}, e)
	want := &RowCounts{CheckID: "raw", Runs: []RunRowCount{{Run: 1, Count: 1}, {Run: 2, Count: 1}}}
	if got.Outcome != "held" || !reflect.DeepEqual(got.Rows, want) {
		t.Fatalf("result %+v rows %+v", got, got.Rows)
	}
}
