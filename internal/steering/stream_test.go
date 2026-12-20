package steering

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func streamFeed(s *Stream, line string) StreamLine { return s.Line([]byte(line), uint64(len(line)+1)) }
func streamAssistant(id, model, blocks string) string {
	return fmt.Sprintf(`{"type":"assistant","message":{"id":%q,"model":%q,"content":[%s]}}`, id, model, blocks)
}

const streamTool = `{"type":"tool_use","id":"a","name":"mcp__service__echo_result","input":{"x":1}}`
const streamSuccess = `{"type":"result","subtype":"success","is_error":false,"total_cost_usd":0.1234567890123456789}`

func TestStreamRows(t *testing.T) {
	for _, tc := range []struct{ name, control, edit, row string }{
		{"usage", `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed"}}`, `{"type":"rate_limit_event","rate_limit_info":{"status":"rejected"}}`, "usage_limit"},
		{"synthetic", streamAssistant("a", "model", ""), streamAssistant("a", "<synthetic>", ""), "model_service"},
		{"error_success", streamSuccess, strings.Replace(streamSuccess, "false", "true", 1), "model_service"},
		{"not_object", `{}`, `[]`, "transcript_truncated"},
		{"malformed", `{}`, `{`, "transcript_truncated"},
		{"multiple_objects", `{}`, `{} {}`, "transcript_truncated"},
		{"unknown_subtype", streamSuccess, strings.Replace(streamSuccess, "success", "unknown", 1), "transcript_unclassified"},
		{"error_type", streamSuccess, strings.Replace(streamSuccess, "false", `"false"`, 1), "transcript_unclassified"},
		{"negative_cost", streamSuccess, strings.Replace(streamSuccess, "0.1234567890123456789", "-1", 1), "transcript_unclassified"},
		{"string_cost", streamSuccess, strings.Replace(streamSuccess, "0.1234567890123456789", `"1"`, 1), "transcript_unclassified"},
		{"boolean_cost", streamSuccess, strings.Replace(streamSuccess, "0.1234567890123456789", "true", 1), "transcript_unclassified"},

		{"init_mode", `{"type":"system","subtype":"init","permissionMode":"default"}`, `{"type":"system","subtype":"init","permissionMode":"dontAsk"}`, "permission_mode"},
		{"denial", `{"type":"result","subtype":"success","is_error":false,"permission_denials":[{"tool_name":"other"}]}`, `{"type":"result","subtype":"success","is_error":false,"permission_denials":[{"tool_name":"mcp__service__other"}]}`, "permission_mode"},
		{"denial_shape", `{"type":"result","subtype":"success","is_error":false,"permission_denials":[]}`, `{"type":"result","subtype":"success","is_error":false,"permission_denials":{}}`, "transcript_unclassified"},
		{"denial_entry", `{"type":"result","subtype":"success","is_error":false,"permission_denials":[{}]}`, `{"type":"result","subtype":"success","is_error":false,"permission_denials":[null]}`, "transcript_unclassified"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			control := NewStream(nil)
			if got := streamFeed(control, tc.control); got.Stop != "" {
				t.Fatalf("control: %+v", got)
			}
			s := NewStream(nil)
			got := streamFeed(s, tc.edit)
			if got.Stop != tc.row {
				t.Fatalf("stop %q want %q", got.Stop, tc.row)
			}
			out := s.Finish("no_result")
			if !reflect.DeepEqual(out.Evidence, []string{tc.row}) {
				t.Fatalf("rows %v", out.Evidence)
			}
			if tc.row == "transcript_unclassified" && (out.Cost != nil || out.End != "harness_stop") {
				t.Fatalf("unclassified end %s cost %v", out.End, out.Cost)
			}
		})
	}
}

func TestStreamCallsAndMessages(t *testing.T) {
	s := NewStream([]string{"echo_result"})
	first := streamFeed(s, streamAssistant("one", "model", streamTool+`,{"type":"tool_use","id":"ignored","name":"mcp__service__other","input":null}`))
	second := streamFeed(s, streamAssistant("one", "model", strings.Replace(strings.Replace(streamTool, `"a"`, `"b"`, 1), `"x":1`, `"x":2`, 1)))
	third := streamFeed(s, streamAssistant("two", "model", strings.Replace(strings.Replace(streamTool, `"a"`, `"c"`, 1), `"x":1`, `"x":3`, 1)))
	if len(first.Calls) != 1 || len(second.Calls) != 1 || len(third.Calls) != 1 || second.Calls[0].Message != 0 || third.Calls[0].Message != 1 {
		t.Fatalf("additions %+v %+v %+v", first, second, third)
	}
	if !reflect.DeepEqual(first.Models, []string{"model"}) || len(second.Models) != 0 || !reflect.DeepEqual(third.Models, []string{"model"}) {
		t.Fatal("model grouping")
	}
	streamFeed(s, `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","is_error":true},{"type":"tool_result","tool_use_id":"b","is_error":false}]}}`)
	streamFeed(s, streamSuccess)
	out := s.Finish("no_result")
	if len(out.Calls) != 3 || len(out.Messages) != 2 || !reflect.DeepEqual(out.Models, []string{"model", "model"}) {
		t.Fatalf("observations %+v", out)
	}
	for i, c := range out.Calls {
		if c.Name != "echo_result" || string(c.Arguments) != []string{`{"x":1}`, `{"x":2}`, `{"x":3}`}[i] || c.Rejected != (i == 0) || c.Unsent != (i == 2) {
			t.Fatalf("call %d %+v", i, c)
		}
	}
	var message struct {
		Content []json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(out.Messages[0].Value, &message); err != nil {
		t.Fatal(err)
	}
	if len(message.Content) != 3 {
		t.Fatalf("split content %s", out.Messages[0].Value)
	}
	if out.End != "result" || out.Cost == nil || *out.Cost != "0.1234567890123456789" || len(out.Evidence) != 0 {
		t.Fatalf("end %+v", out)
	}
	out.Calls[0].Arguments[0] = '!'
	out.Messages[0].Value[0] = '!'
	out.Models[0] = "changed"
	*out.Cost = "9"
	again := s.Finish("timeout")
	if string(again.Calls[0].Arguments) != `{"x":1}` || again.Messages[0].Value[0] != '{' || again.Models[0] != "model" || *again.Cost != "0.1234567890123456789" {
		t.Fatal("mutable snapshot")
	}
}

func TestStreamModels(t *testing.T) {
	for _, tc := range []struct{ model, want string }{{"model:1_A.z-2", "model:1_A.z-2"}, {"", "unrecognised"}, {strings.Repeat("a", 64), strings.Repeat("a", 64)}, {strings.Repeat("a", 65), "unrecognised"}, {"a b", "unrecognised"}, {"é", "unrecognised"}} {
		s := NewStream(nil)
		got := streamFeed(s, streamAssistant("one", tc.model, ""))
		if !reflect.DeepEqual(got.Models, []string{tc.want}) {
			t.Fatalf("%q: %v", tc.model, got.Models)
		}
	}
	s := NewStream(nil)
	got := streamFeed(s, streamAssistant("one", "<synthetic>", ""))
	if !reflect.DeepEqual(got.Models, []string{"<synthetic>"}) || !reflect.DeepEqual(s.Finish("no_result").Models, []string{"<synthetic>"}) {
		t.Fatal("synthetic served model")
	}
}

func TestStreamRetryAndEnds(t *testing.T) {
	s := NewStream(nil)
	if got := streamFeed(s, `{"type":"system","subtype":"api_retry"}`); got.Stop != "" {
		t.Fatalf("retry stopped: %+v", got)
	}
	streamFeed(s, streamSuccess)
	out := s.Finish("no_result")
	if out.End != "result" || out.Cost == nil || *out.Cost != "0.1234567890123456789" || !reflect.DeepEqual(out.Evidence, []string{"model_service"}) {
		t.Fatalf("retry %+v", out)
	}
	for _, end := range []string{"timeout", "no_result", "interrupt", "harness_stop"} {
		s := NewStream(nil)
		out := s.Finish(end)
		if out.End != end || out.Cost != nil {
			t.Fatalf("external end %+v", out)
		}
		if end == "no_result" && !reflect.DeepEqual(out.Evidence, []string{"transcript_truncated"}) {
			t.Fatal(out.Evidence)
		}
	}
	for _, tc := range []struct{ subtype, end string }{{"success", "result"}, {"error_max_turns", "turn_limit"}, {"error_max_budget_usd", "dollar_limit"}} {
		s := NewStream(nil)
		streamFeed(s, fmt.Sprintf(`{"type":"result","subtype":%q,"is_error":false}`, tc.subtype))
		out := s.Finish("no_result")
		if out.End != tc.end || out.Cost != nil || len(out.Evidence) != 0 {
			t.Fatalf("missing cost %+v", out)
		}
	}
}

func TestStreamBounds(t *testing.T) {
	for _, kind := range []string{"calls", "models"} {
		t.Run(kind, func(t *testing.T) {
			s := NewStream([]string{"echo_result"})
			for i := 0; i < 4096; i++ {
				id := fmt.Sprint(i)
				blocks := ""
				if kind == "calls" {
					id = "one"
					blocks = streamTool
				}
				got := streamFeed(s, streamAssistant(id, "model", blocks))
				if got.Stop != "" {
					t.Fatalf("at %d: %+v", i, got)
				}
			}
			blocks := ""
			if kind == "calls" {
				blocks = streamTool
			}
			got := streamFeed(s, streamAssistant("extra", "model", blocks))
			if got.Stop != "record_bound" {
				t.Fatalf("overflow %+v", got)
			}
			out := s.Finish("no_result")
			count := len(out.Models)
			if kind == "calls" {
				count = len(out.Calls)
			}
			if count != 4096 || !reflect.DeepEqual(out.Evidence, []string{"record_bound"}) {
				t.Fatalf("retained %d rows %v", count, out.Evidence)
			}
		})
	}
	s := NewStream([]string{"echo_result"})
	// A valid line, including its newline, fills exactly 64 MiB.
	line := append([]byte(`{"padding":"`), bytes.Repeat([]byte("x"), 67108864-len(`{"padding":""}`)-1)...)
	line = append(line, []byte(`"}`)...)
	accounting := NewStream(nil)
	shorter := append(bytes.Clone(line[:len(line)-4]), '"', '}')
	if got := accounting.Line(shorter, uint64(len(shorter)+1)); got.Stop != "" {
		t.Fatal(got)
	}
	if got := streamFeed(accounting, `{}`); got.Stop != "transcript_truncated" {
		t.Fatalf("line ending not counted: %+v", got)
	}
	if got := s.Line(line, uint64(len(line)+1)); got.Stop != "" {
		t.Fatal(got)
	}
	if got := streamFeed(s, streamAssistant("one", "model", streamTool)); got.Stop != "transcript_truncated" || len(got.Calls) != 0 || len(got.Models) != 0 {
		t.Fatalf("overflow %+v", got)
	}
	if got := streamFeed(s, streamAssistant("two", "model", streamTool)); got.Stop != "" || len(got.Calls) != 0 {
		t.Fatal(got)
	}
	out := s.Finish("no_result")
	if len(out.Calls) != 0 || len(out.Messages) != 0 || !reflect.DeepEqual(out.Evidence, []string{"transcript_truncated"}) {
		t.Fatalf("dropped %+v", out)
	}
}

func TestStreamRowOrder(t *testing.T) {
	s := NewStream(nil)
	got := streamFeed(s, `{"type":"result","subtype":"unknown","is_error":false,"permission_denials":[{"tool_name":"mcp__service__x"}]}`)
	if got.Stop != "transcript_unclassified" {
		t.Fatal(got)
	}
	if out := s.Finish("no_result"); !reflect.DeepEqual(out.Evidence, []string{"transcript_unclassified", "permission_mode"}) {
		t.Fatal(out.Evidence)
	}
	s = NewStream(nil)
	streamFeed(s, `{"type":"system","subtype":"api_retry"}`)
	streamFeed(s, `{"type":"rate_limit_event","rate_limit_info":{"status":"rejected"}}`)
	if out := s.Finish("no_result"); !reflect.DeepEqual(out.Evidence, []string{"usage_limit"}) {
		t.Fatal(out.Evidence)
	}
}

func TestStreamCaptures(t *testing.T) {
	for _, tc := range []struct{ name, calls, end, cost, rows string }{
		{"t01-task", "echo_result", "result", "0.0303039", ""},
		{"t02-refusal", "write_item", "result", "0.0044253999999999995", ""},
		{"t03-tool-error", "echo_error", "result", "0.0043993", ""},
		{"t04-parallel", "echo_result echo_error", "result", "0.0052429", ""},
		{"t05-turn-limit", strings.TrimSpace(strings.Repeat("echo_result ", 9)), "result", "0.018002", ""},
		{"t06-no-call", "", "result", "0.002774", ""},
		{"t07-mixed", "echo_result echo_error write_item", "result", "0.0077377", ""},
		{"t08-turn-limit", strings.TrimSpace(strings.Repeat("echo_result echo_error ", 6)), "turn_limit", "0.0194059", ""},
		{"t09-task-repeat", "echo_result", "result", "0.0043053", ""},
		{"t10-decline", "", "result", "0.00534", ""},
		{"derived-dollar-limit", "", "dollar_limit", "0.5006307", ""},
		{"derived-model-service-message", "", "harness_stop", "", "model_service"},
		{"derived-model-service-result", "", "result", "0.002774", "model_service"},
		{"derived-model-service-retry", strings.TrimSpace(strings.Repeat("echo_result echo_error ", 6)), "turn_limit", "0.0194059", "model_service"},
		{"derived-no-result", "echo_result", "no_result", "", "transcript_truncated"},
		{"derived-non-json-line", "", "harness_stop", "", "transcript_truncated"},
		{"derived-past-bound", "echo_error", "result", "0.0043993", ""},
		{"derived-subject-gone", "echo_error", "result", "0.0043993", ""},
		{"derived-timeout", "echo_result echo_error echo_result echo_error echo_result", "timeout", "", ""},
		{"derived-transcript-unclassified", "echo_result", "harness_stop", "", "transcript_unclassified"},
		{"derived-usage-limit", "", "harness_stop", "", "usage_limit"},
	} {
		t.Run(strings.ReplaceAll(tc.name, "-", "_"), func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("../../docs/specs/steering-collection-1.0/captures", tc.name, "stream.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			// Each captured init lists the served names for this synthetic session.
			var served []string
			for _, line := range bytes.Split(data, []byte("\n")) {
				var init struct {
					Type    string   `json:"type"`
					Subtype string   `json:"subtype"`
					Tools   []string `json:"tools"`
				}
				if json.Unmarshal(line, &init) == nil && init.Type == "system" && init.Subtype == "init" {
					for _, tool := range init.Tools {
						if strings.HasPrefix(tool, "mcp__service__") {
							served = append(served, strings.TrimPrefix(tool, "mcp__service__"))
						}
					}
				}
			}
			if len(served) == 0 {
				t.Fatal("capture has no served list")
			}
			s := NewStream(served)
			for _, line := range bytes.SplitAfter(data, []byte("\n")) {
				if len(line) == 0 {
					continue
				}
				got := s.Line(bytes.TrimSuffix(line, []byte("\n")), uint64(len(line)))
				if got.Stop != "" {
					break
				}
			}
			fallback := "no_result"
			if tc.name == "derived-timeout" {
				fallback = "timeout"
			}
			out := s.Finish(fallback)
			var names []string
			for _, call := range out.Calls {
				names = append(names, call.Name)
			}
			cost := ""
			if out.Cost != nil {
				cost = *out.Cost
			}
			if strings.Join(names, " ") != tc.calls || out.End != tc.end || cost != tc.cost || strings.Join(out.Evidence, " ") != tc.rows {
				t.Fatalf("calls=%v end=%s cost=%s rows=%v", names, out.End, cost, out.Evidence)
			}
		})
	}
}

func TestStreamLineOwnership(t *testing.T) {
	s := NewStream([]string{"echo_result"})
	line := []byte(streamAssistant("one", "model", streamTool))
	got := s.Line(line, uint64(len(line)+1))
	if len(got.Calls) != 1 {
		t.Fatal(got)
	}
	got.Calls[0].Arguments[0] = '!'
	for i := range line {
		line[i] = '!'
	}
	out := s.Finish("timeout")
	if string(out.Calls[0].Arguments) != `{"x":1}` {
		t.Fatalf("caller changed retained arguments: %s", out.Calls[0].Arguments)
	}
}

func TestStreamScope(t *testing.T) {
	s := NewStream([]string{"echo_result"})
	blocks := streamTool + `,{"type":"tool_use","id":"b","name":"echo_result","input":true},{"type":"tool_use","id":"c","name":"mcp__else__echo_result","input":0},{"type":"text","id":"d","name":"mcp__service__echo_result","input":null},{"type":"tool_use","id":"e","name":"mcp__service__echo_result","input":null},{"type":"tool_use","id":"f","name":"mcp__service__echo_result","input":42}`
	got := streamFeed(s, streamAssistant("one", "model", blocks))
	if len(got.Calls) != 3 || string(got.Calls[1].Arguments) != "null" || string(got.Calls[2].Arguments) != "42" {
		t.Fatalf("calls %+v", got.Calls)
	}
	streamFeed(s, `{"type":"assistant","message":{"id":"two","model":"model","content":[{"type":"tool_result","tool_use_id":"a","is_error":true}]}}`)
	out := s.Finish("timeout")
	if out.Calls[0].Rejected || !out.Calls[0].Unsent {
		t.Fatalf("assistant result counted %+v", out.Calls[0])
	}
}

func TestStreamWholeLineBound(t *testing.T) {
	s := NewStream([]string{"echo_result"})
	blocks := strings.TrimSuffix(strings.Repeat(streamTool+",", 4097), ",")
	got := streamFeed(s, streamAssistant("one", "model", blocks))
	out := s.Finish("timeout")
	if got.Stop != "record_bound" || len(got.Calls) != 4096 || len(out.Calls) != 4096 || len(out.Messages) != 1 || out.End != "harness_stop" {
		t.Fatalf("whole line calls %d retained %d stop %s end %s", len(got.Calls), len(out.Calls), got.Stop, out.End)
	}
}

func TestStreamCostForms(t *testing.T) {
	for _, tc := range []struct{ name, cost, want string }{
		{"zero", "0", "0"}, {"negative_zero", "-0", "0"}, {"zero_exponent", "-0e99", "0"},
		{"fraction", "1.2300e-5", "0.0000123"}, {"trailing", "0.10", "0.1"},
		{"exact", "9007199254740993.01", "9007199254740993.01"},
		{"upper_limit", "1e4095", "1" + strings.Repeat("0", 4095)},
		{"lower_limit", "1e-4095", "0." + strings.Repeat("0", 4094) + "1"},
		{"six_digit_exponent", "1" + strings.Repeat("0", 999999) + "e-999999", "1"},
		{"seven_digit_exponent", "1" + strings.Repeat("0", 1000000) + "e-1000000", "invalid"},
		{"null", "null", ""},
		{"too_large", "1e4096", "invalid"}, {"too_small", "1e-4096", "invalid"}, {"huge_exponent", "1e99999999", "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewStream(nil)
			got := streamFeed(s, strings.Replace(streamSuccess, "0.1234567890123456789", tc.cost, 1))
			out := s.Finish("no_result")
			if tc.want == "invalid" {
				if got.Stop != "transcript_unclassified" || out.Cost != nil {
					t.Fatalf("unreadable cost: %+v %+v", got, out)
				}
			} else if tc.want == "" {
				if got.Stop != "" || out.Cost != nil {
					t.Fatalf("absent cost: %+v %+v", got, out)
				}
			} else if got.Stop != "" || out.Cost == nil || *out.Cost != tc.want {
				t.Fatalf("cost: %+v %+v", got, out)
			}
		})
	}
}

func TestStreamGroupedCalls(t *testing.T) {
	s := NewStream([]string{"echo_result"})
	streamFeed(s, streamAssistant("A", "model", `{"type":"text","text":"hello"}`))
	streamFeed(s, streamAssistant("B", "model", strings.Replace(streamTool, `"id":"a"`, `"id":"b"`, 1)))
	streamFeed(s, streamAssistant("A", "model", streamTool))
	streamFeed(s, `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","is_error":true}]}}`)
	out := s.Finish("timeout")
	if len(out.Calls) != 2 || out.Calls[0].Message != 0 || out.Calls[1].Message != 1 || !out.Calls[0].Rejected || out.Calls[0].Unsent || !out.Calls[1].Unsent || out.Calls[1].Rejected {
		t.Fatalf("grouped calls: %+v", out.Calls)
	}
}

func TestStreamMalformedMessages(t *testing.T) {
	for _, kind := range []string{"assistant", "user"} {
		t.Run(kind, func(t *testing.T) {
			s := NewStream(nil)
			streamFeed(s, `{"type":"`+kind+`","message":{"content":[]}}`)
			if out := s.Finish("timeout"); len(out.Evidence) != 0 {
				t.Fatalf("control: %+v", out)
			}
			for _, row := range []struct{ name, message string }{
				{"String", `"unreadable"`}, {"NullMessage", `null`}, {"NullContent", `{"content":null}`}, {"MissingContent", `{}`}, {"ObjectContent", `{"content":{}}`}, {"StringContent", `{"content":"x"}`},
			} {
				t.Run(row.name, func(t *testing.T) {
					s := NewStream([]string{"echo_result"})
					streamFeed(s, streamAssistant("one", "model", streamTool))
					got := streamFeed(s, `{"type":"`+kind+`","message":`+row.message+`}`)
					want := "transcript_truncated"
					if kind == "user" && (row.name == "NullContent" || row.name == "MissingContent") {
						want = ""
					}
					if got.Stop != want {
						t.Fatalf("malformed message %s: %+v", row.message, got)
					}
					if want == "" {
						streamFeed(s, streamSuccess)
						out := s.Finish("no_result")
						if out.End != "result" || len(out.Evidence) != 0 || len(out.Calls) != 1 || !out.Calls[0].Unsent {
							t.Fatalf("continued trial: %+v", out)
						}
					}

				})
			}

		})
	}
}

func TestStreamDenialValidation(t *testing.T) {
	for _, tc := range []struct {
		name, denials string
		want          []string
	}{
		{"readable", `[{"tool_name":"mcp__service__echo_result"}]`, []string{"transcript_unclassified", "permission_mode"}},
		{"mixed", `[{"tool_name":"mcp__service__echo_result"},null]`, []string{"transcript_unclassified"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewStream(nil)
			streamFeed(s, `{"type":"result","subtype":"success","is_error":true,"total_cost_usd":-1,"permission_denials":`+tc.denials+`}`)
			if out := s.Finish("no_result"); !reflect.DeepEqual(out.Evidence, tc.want) {
				t.Fatalf("rows: %v", out.Evidence)
			}
		})
	}
}

func TestStreamResultPresence(t *testing.T) {
	s := NewStream([]string{"echo_result"})
	streamFeed(s, streamAssistant("one", "model", streamTool))
	streamFeed(s, `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","is_error":"true"}]}}`)
	out := s.Finish("timeout")
	if len(out.Calls) != 1 || out.Calls[0].Unsent || out.Calls[0].Rejected {
		t.Fatalf("present nonboolean result %+v", out.Calls)
	}
}

func TestStreamEndLock(t *testing.T) {
	s := NewStream(nil)
	streamFeed(s, streamSuccess)
	streamFeed(s, `[]`)
	out := s.Finish("timeout")
	if out.End != "result" || out.Cost == nil || *out.Cost != "0.1234567890123456789" || !reflect.DeepEqual(out.Evidence, []string{"transcript_truncated"}) {
		t.Fatalf("ended result %+v", out)
	}
	s = NewStream(nil)
	streamFeed(s, `[]`)
	streamFeed(s, streamSuccess)
	out = s.Finish("timeout")
	if out.End != "harness_stop" || out.Cost != nil {
		t.Fatalf("stopped result %+v", out)
	}
}

func TestStreamWholeLineRows(t *testing.T) {
	s := NewStream([]string{"echo_result"})
	blocks := strings.TrimSuffix(strings.Repeat(streamTool+",", 4097), ",")
	got := streamFeed(s, streamAssistant("one", "<synthetic>", blocks))
	out := s.Finish("no_result")
	if got.Stop != "model_service" || len(got.Calls) != 4096 || !reflect.DeepEqual(got.Models, []string{"<synthetic>"}) || len(out.Calls) != 4096 || !reflect.DeepEqual(out.Evidence, []string{"model_service", "record_bound"}) {
		t.Fatalf("whole line calls %d retained %d stop %s rows %v", len(got.Calls), len(out.Calls), got.Stop, out.Evidence)
	}
}

func TestStreamOverlappingResultRows(t *testing.T) {
	s := NewStream(nil)
	got := streamFeed(s, `{"type":"result","subtype":"success","is_error":true,"total_cost_usd":-1}`)
	out := s.Finish("no_result")
	if got.Stop != "transcript_unclassified" || out.End != "harness_stop" || out.Cost != nil || !reflect.DeepEqual(out.Evidence, []string{"transcript_unclassified"}) {
		t.Fatalf("stop %s end %s cost %v rows %v", got.Stop, out.End, out.Cost, out.Evidence)
	}
}

func TestStreamLineEnd(t *testing.T) {
	s := NewStream(nil)
	if got := streamFeed(s, `{}`); got.End != "" || got.Cost != nil {
		t.Fatalf("early end %+v", got)
	}
	got := streamFeed(s, streamSuccess)
	if got.End != "result" || got.Cost == nil || *got.Cost != "0.1234567890123456789" {
		t.Fatalf("line end %+v", got)
	}
	*got.Cost = "9"
	if out := s.Finish("timeout"); out.Cost == nil || *out.Cost != "0.1234567890123456789" {
		t.Fatal("line cost changed retained cost")
	}
	if got := streamFeed(s, `{}`); got.End != "" {
		t.Fatalf("repeated end %+v", got)
	}
	s = NewStream(nil)
	if got := streamFeed(s, `[]`); got.End != "harness_stop" || got.Cost != nil {
		t.Fatalf("stop end %+v", got)
	}
}

// LS30 excludes model_service when usage_limit is present.
func TestStreamUsageExcludesModelService(t *testing.T) {
	s := NewStream(nil)
	streamFeed(s, `{"type":"assistant","message":{"id":"a","model":"<synthetic>","content":[]}}`)
	streamFeed(s, `{"type":"rate_limit_event","rate_limit_info":{"status":"rejected"}}`)
	if got := s.Finish("no_result"); !reflect.DeepEqual(got.Evidence, []string{"usage_limit"}) {
		t.Fatalf("evidence=%v", got.Evidence)
	}
}

func TestStreamCostHugeExponent(t *testing.T) {
	control := NewStream(nil)
	if got := streamFeed(control, strings.Replace(streamSuccess, "0.1234567890123456789", "1e+000001", 1)); got.Stop != "" {
		t.Fatalf("control: %+v", got)
	}
	for _, sign := range []string{"Positive", "Negative"} {
		t.Run(sign, func(t *testing.T) {
			exponent := strings.Repeat("9", 2<<20)
			if sign == "Negative" {
				exponent = "-" + exponent
			}
			line := strings.Replace(streamSuccess, "0.1234567890123456789", "1e"+exponent, 1)
			s := NewStream(nil)
			start := time.Now()
			got := streamFeed(s, line)
			elapsed := time.Since(start)
			if got.Stop != "transcript_unclassified" {
				t.Fatalf("stop = %q", got.Stop)
			}
			// Parsing before rejecting this exponent measured 3.86 s. The 500 ms
			// bound leaves ample margin above the guarded path (under 20 ms).
			ceiling := 500 * time.Millisecond
			if raceEnabled {
				ceiling = 2500 * time.Millisecond // 5 times, for -race on slow CI
			}
			if elapsed >= ceiling {
				t.Fatalf("huge exponent took %s", elapsed)
			}
			t.Log(elapsed)
			out := s.Finish("no_result")
			if out.Cost != nil || out.End != "harness_stop" || !reflect.DeepEqual(out.Evidence, []string{"transcript_unclassified"}) {
				t.Fatalf("result: %+v", out)
			}
		})
	}
}

func TestStreamInitPermissionDefault(t *testing.T) {
	for _, row := range []struct {
		name, field string
		want        []string
	}{
		{"Absent", "", nil},
		{"Default", `,"permissionMode":"default"`, nil},
		{"Null", `,"permissionMode":null`, []string{"permission_mode"}},
		{"Plan", `,"permissionMode":"plan"`, []string{"permission_mode"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := NewStream(nil)
			streamFeed(s, `{"type":"system","subtype":"init"`+row.field+`}`)
			got := s.Finish("timeout")
			if !reflect.DeepEqual(got.Evidence, row.want) {
				t.Fatalf("evidence=%v want=%v", got.Evidence, row.want)
			}
		})
	}
}

func TestStreamUserWithoutMessage(t *testing.T) {
	s := NewStream([]string{"echo_result"})
	streamFeed(s, streamAssistant("one", "model", streamTool))
	if got := streamFeed(s, `{"type":"user"}`); got.Stop != "" {
		t.Fatalf("user: %+v", got)
	}
	streamFeed(s, streamSuccess)
	out := s.Finish("no_result")
	if out.End != "result" || len(out.Evidence) != 0 || len(out.Calls) != 1 || !out.Calls[0].Unsent {
		t.Fatalf("observations: %+v", out)
	}
}

func TestStreamRepeatedChunksLinear(t *testing.T) {
	chunks := 200000
	// Measured locally: 200,000 chunks plus Finish took 296 ms. The old
	// algorithm exceeded 10 s at only 8,201 chunks; 10 s leaves ample margin
	// without waiting for its full quadratic run.
	bound := 10 * time.Second
	if raceEnabled {
		// The race detector makes this test about 30 times slower (8.7 s for
		// 200,000 chunks on a local machine). GitHub's runners are slower
		// still: a CI run reached 65,501 chunks in 10 s, about 6,550 chunks per
		// second, so 200,000 chunks would take about 30 s. Under -race the test
		// therefore parses 50,000 chunks, about 7.7 s on CI, against a 40 s
		// bound, about 5 times the measured time. A quadratic parser needed
		// 10 s for 8,201 chunks without -race, so it would need several
		// minutes for 50,000 and still fails. Without -race the numbers above
		// stay exactly as they were.
		chunks = 50000
		bound = 40 * time.Second
	}
	line := []byte(`{"type":"assistant","message":{"id":"one","model":"model","extra":"<&","content":[{"type":"text","text":"<&"}]}}`)
	s := NewStream(nil)
	start := time.Now()
	for i := range chunks {
		if got := s.Line(line, uint64(len(line)+1)); got.Stop != "" {
			t.Fatalf("chunk %d: %s", i, got.Stop)
		}
		// Check during parsing so a quadratic regression fails without finishing it.
		if i%100 == 0 && time.Since(start) >= bound {
			t.Fatalf("parsing exceeded %s after %d chunks", bound, i+1)
		}
	}
	out := s.Finish("timeout")
	elapsed := time.Since(start)
	if elapsed >= bound {
		t.Fatalf("parsing and finishing took %s", elapsed)
	}
	// Independently spell the sorted object and HTML escapes produced by the old
	// map-and-RawMessage marshaling algorithm; no production encoder supplies it.
	want := `{"content":[` + strings.TrimSuffix(strings.Repeat(`{"type":"text","text":"\u003c\u0026"},`, chunks), ",") + `],"extra":"\u003c\u0026","id":"one","model":"model"}`
	if len(out.Messages) != 1 || string(out.Messages[0].Value) != want {
		t.Fatal("merged message differs from expected bytes")
	}
	t.Logf("parsed and finished %d chunks in %s", chunks, elapsed)
}

func TestStreamMergedMessageBytes(t *testing.T) {
	for _, row := range []struct{ name, first, want string }{
		{"Single", `{"id":"a", "model":"model", "content":[]}`, `{"id":"a", "model":"model", "content":[]}`},
		{"Capitalized", `{"id":"a","model":"model","Content":[]}`, `{"id":"a","model":"model","Content":[]}`},
		{"NullExact", `{"id":"a","model":"model","content":null,"Content":[]}`, `{"Content":[],"content":[{"type":"text","text":"second"}],"id":"a","model":"model"}`},
		{"InvalidExact", `{"id":"a","model":"model","content":{},"Content":[]}`, `{"id":"a","model":"model","content":{},"Content":[]}`},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := NewStream(nil)
			streamFeed(s, `{"type":"assistant","message":`+row.first+`}`)
			if row.name != "Single" {
				streamFeed(s, streamAssistant("a", "other", `{"type":"text","text":"second"}`))
			}
			out := s.Finish("timeout")
			if len(out.Messages) != 1 || string(out.Messages[0].Value) != row.want {
				t.Fatalf("message bytes: %+v", out.Messages)
			}
		})
	}
	s := NewStream(nil)
	streamFeed(s, streamAssistant("a", "model", `{"type":"text","text":"first"}`))
	first := s.Finish("timeout")
	streamFeed(s, streamAssistant("a", "other", `{"type":"text","text":"second"}`))
	second := s.Finish("timeout")
	if string(first.Messages[0].Value) != `{"id":"a","model":"model","content":[{"type":"text","text":"first"}]}` || string(second.Messages[0].Value) != `{"content":[{"type":"text","text":"first"},{"type":"text","text":"second"}],"id":"a","model":"model"}` {
		t.Fatal("finished snapshots lost original or updated bytes")
	}
}
