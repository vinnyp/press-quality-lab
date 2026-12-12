package gateway

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
)

type fakeSubject struct {
	tools  []json.RawMessage
	calls  []string
	answer mcp.Answer
	err    error
}

func (f *fakeSubject) List() ([]json.RawMessage, mcp.Answer, error) {
	return f.tools, mcp.Answer{Kind: "result"}, nil
}
func (f *fakeSubject) Call(name string, _ json.RawMessage, budget mcp.Budget, window mcp.Window) (mcp.Answer, error) {
	f.calls = append(f.calls, name)
	if window != nil {
		if err := window.Open(); err != nil {
			return mcp.Answer{}, err
		}
		defer func() {
			if err := window.Close(); err != nil {
				panic(err)
			}
		}()
	}
	timing, err := budget(0)
	if err != nil {
		return mcp.Answer{}, err
	}
	if timing.Deadline != time.Second {
		return mcp.Answer{}, fmt.Errorf("wrong deadline: %v", timing)
	}
	return f.answer, f.err
}
func (*fakeSubject) Close() error { return nil }
func fixture(t *testing.T, f *fakeSubject, instructions string) *Server {
	t.Helper()
	config := ServerConfig{FrameBytes: 65536, ResultBytes: 4096, MaxResultSizeChars: 765, CallBound: time.Second, Forwarded: map[string]int{"echo": 2}, RefusalText: "refused", SubjectGoneText: "gone", SubjectFaultedText: "faulted", PastBoundText: "late", ResultTooLargeText: "large", MethodNotFoundText: "unknown", InvalidRequestText: "invalid", ServerInfo: json.RawMessage(`{"name":"fixture","version":"1"}`), Masker: livemask.New([]livemask.Credential{{Value: "synthetic_fixture_12345678", Secret: true}}, nil)}
	raw, err := json.Marshal(map[string]string{"instructions": instructions})
	if err != nil {
		t.Fatal(err)
	}
	s, err := prepareServer(f, mcp.Answer{Kind: "result", Result: raw}, config)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func request(t *testing.T, s *Server, id, method, params string) map[string]json.RawMessage {
	t.Helper()
	raw, err := s.respond("connection_1", []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"method":%q,"params":%s}`, id, method, params)))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if string(out["id"]) != id {
		t.Fatalf("id = %s want %s", out["id"], id)
	}
	return out
}
func TestServerRefusalAndBurstCap(t *testing.T) {
	f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[{"type":"text","text":"ok"}]}`)}}
	s := fixture(t, f, "")
	for i, name := range []string{"echo", "outside", "echo", "echo", "echo"} {
		out := request(t, s, fmt.Sprint(i), "tools/call", fmt.Sprintf(`{"name":%q,"arguments":{}}`, name))
		var result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		}
		if err := json.Unmarshal(out["result"], &result); err != nil {
			t.Fatal(err)
		}
		refused := i == 1 || i >= 3
		if result.IsError != refused || (refused && (len(result.Content) != 1 || result.Content[0].Text != "refused")) {
			t.Fatalf("call %d result %s", i, out["result"])
		}
	}
	if !reflect.DeepEqual(f.calls, []string{"echo", "echo"}) {
		t.Fatalf("subject calls = %v", f.calls)
	}
	records := s.CallJournal()
	want := []string{"forwarded", "refused_outside_forwarded_set", "forwarded", "refused_at_cap", "refused_at_cap"}
	if len(records) != 5 {
		t.Fatalf("journal = %+v", records)
	}
	for i, r := range records {
		if r.Order != uint64(i+1) || r.ConnectionID != "connection_1" || r.Outcome != want[i] || r.Finished.Before(r.Arrived) || r.Arrived.IsZero() {
			t.Fatalf("record %d = %+v", i, r)
		}
	}
}
func TestServerMaskingAndFrozenTools(t *testing.T) {
	supplied := "synthetic_fixture_12345678"
	forms := []string{supplied, base64.StdEncoding.EncodeToString([]byte(supplied)), base64.RawStdEncoding.EncodeToString([]byte(supplied)), base64.URLEncoding.EncodeToString([]byte(supplied)), base64.RawURLEncoding.EncodeToString([]byte(supplied)), hex.EncodeToString([]byte(supplied))}
	var percent, units strings.Builder
	for _, b := range []byte(supplied) {
		fmt.Fprintf(&percent, "%%%02X", b)
		fmt.Fprintf(&units, `\u%04x`, b)
	}
	forms = append(forms, percent.String(), units.String())
	for i, form := range forms {
		t.Run(fmt.Sprintf("Form%d", i), func(t *testing.T) {
			tool, err := json.Marshal(map[string]any{"name": "echo", "description": form, "inputSchema": map[string]any{"type": "object", "description": form}, "annotations": map[string]any{"title": form}, "_meta": map[string]any{"foreign": "drop"}, "extra": "drop"})
			if err != nil {
				t.Fatal(err)
			}
			f := &fakeSubject{tools: []json.RawMessage{tool}}
			s := fixture(t, f, form)
			list := request(t, s, `"string_id"`, "tools/list", `{}`)
			var page struct {
				Tools []map[string]json.RawMessage `json:"tools"`
			}
			if err := json.Unmarshal(list["result"], &page); err != nil {
				t.Fatal(err)
			}
			if len(page.Tools) != 1 || len(page.Tools[0]) != 5 {
				t.Fatalf("tools = %s", list["result"])
			}
			if string(page.Tools[0]["_meta"]) != `{"anthropic/maxResultSizeChars":765}` {
				t.Fatalf("meta = %s", page.Tools[0]["_meta"])
			}
			for _, raw := range [][]byte{list["result"], s.Instructions(), s.CanonicalTools()} {
				if !strings.Contains(string(raw), "*") || strings.Contains(string(raw), form) {
					t.Fatalf("unmasked served field: %s", raw)
				}
			}
			before := string(list["result"])
			f.tools = nil
			if after := request(t, s, "2", "tools/list", `{}`); string(after["result"]) != before {
				t.Fatal("frozen list changed")
			}
			for _, rpcError := range []bool{false, true} {
				text, err := json.Marshal(form)
				if err != nil {
					t.Fatal(err)
				}
				f.answer = mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[{"type":"text","text":` + string(text) + `}]}`)}
				field := "result"
				if rpcError {
					f.answer = mcp.Answer{Kind: "rpc_error", Error: json.RawMessage(`{"code":-32000,"message":` + string(text) + `}`)}
					field = "error"
				}
				out := request(t, s, "3", "tools/call", `{"name":"echo"}`)
				if !strings.Contains(string(out[field]), "*") || strings.Contains(string(out[field]), form) {
					t.Fatalf("unmasked %s: %s", field, out[field])
				}
			}
		})
	}
}
func TestServerMethods(t *testing.T) {
	s := fixture(t, &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{}`)}}, "")
	for i, method := range []string{"initialize", "notifications/initialized", "ping", "tools/list", "tools/call", "server/discover", "unknown"} {
		out := request(t, s, fmt.Sprint(i), method, `{"name":"echo"}`)
		if i < 5 {
			if out["error"] != nil {
				t.Fatalf("%s: %s", method, out["error"])
			}
		} else if string(out["error"]) != `{"code":-32601,"message":"unknown"}` {
			t.Fatalf("%s: %s", method, out["error"])
		}
		if method == "initialize" && !strings.Contains(string(out["result"]), `"protocolVersion":"2025-11-25"`) {
			t.Fatal(string(out["result"]))
		}
	}
	raw, err := s.respond("connection_1", []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	if err != nil || raw != nil {
		t.Fatalf("notification: %s %v", raw, err)
	}
}
func TestServerCallEnds(t *testing.T) {
	for _, row := range []struct {
		name, text, outcome string
		answer              mcp.Answer
		exited              bool
	}{
		{"Exit", "gone", "subject_gone", mcp.Answer{Crashed: true}, true},
		{"Timeout", "late", "past_bound", mcp.Answer{Timeout: true}, true},
		{"EndedTimeout", "gone", "subject_gone", mcp.Answer{ServerEnded: true, EndReason: mcp.EndReason{Timeout: true}}, true},
		{"EndedCeiling", "gone", "subject_gone", mcp.Answer{ServerEnded: true, EndReason: mcp.EndReason{Ceiling: true}}, true},
		{"Faulted", "faulted", "subject_faulted", mcp.Answer{Kind: "result", Result: json.RawMessage(`{}`), Faulted: true}, false},
		{"EmptyKind", "faulted", "subject_faulted", mcp.Answer{}, false},
		{"UnknownKind", "faulted", "subject_faulted", mcp.Answer{Kind: "unknown"}, false},
		{"Size", "large", "too_large", mcp.Answer{Cut: true}, false},
		{"ResultSize", "large", "too_large", mcp.Answer{Result: json.RawMessage(`{"text":"` + strings.Repeat("x", 4096) + `"}`)}, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := fixture(t, &fakeSubject{answer: row.answer}, "")
			out := request(t, s, "1", "tools/call", `{"name":"echo"}`)
			if string(out["result"]) != `{"content":[{"text":"`+row.text+`","type":"text"}],"isError":true}` {
				t.Fatalf("result = %s", out["result"])
			}
			records := s.CallJournal()
			if len(records) != 1 || records[0].Outcome != row.outcome || records[0].SubjectExited != row.exited {
				t.Fatalf("journal = %+v", records)
			}
		})
	}
}
func TestServerFramedClient(t *testing.T) {
	s := fixture(t, &fakeSubject{}, "")
	client, server := net.Pipe()
	done := make(chan error, 1)
	go func() { done <- s.Serve("connection_1", server) }()
	raw := []byte(`{"jsonrpc":"2.0","id":"abc","method":"ping"}`)
	if err := gatewaywire.WriteFrame(client, raw, 65536); err != nil {
		t.Fatal(err)
	}
	reply, err := gatewaywire.ReadFrame(client, 65536)
	if err != nil {
		t.Fatal(err)
	}
	if string(reply) != `{"id":"abc","jsonrpc":"2.0","result":{}}` {
		t.Fatalf("reply = %s", reply)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
}

type bufferedStream struct {
	io.Reader
	io.Writer
}

func TestServerQueuedBurst(t *testing.T) {
	f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[]}`)}}
	s := fixture(t, f, "")
	var input, output bytes.Buffer
	for i := 0; i < 4; i++ {
		raw := []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"echo"}}`, i))
		if err := gatewaywire.WriteFrame(&input, raw, 65536); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Serve("connection_burst", bufferedStream{&input, &output}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		raw, err := gatewaywire.ReadFrame(&output, 65536)
		if err != nil {
			t.Fatal(err)
		}
		var response struct {
			ID     int `json:"id"`
			Result struct {
				IsError bool `json:"isError"`
			} `json:"result"`
		}
		if err := json.Unmarshal(raw, &response); err != nil {
			t.Fatal(err)
		}
		if response.ID != i || response.Result.IsError != (i >= 2) {
			t.Fatalf("response %d = %s", i, raw)
		}
	}
	if len(f.calls) != 2 || len(s.CallJournal()) != 4 {
		t.Fatalf("calls = %v journal = %+v", f.calls, s.CallJournal())
	}
}

type observedWindow struct{ events *[]string }

func (w observedWindow) Open() error  { *w.events = append(*w.events, "open"); return nil }
func (w observedWindow) Close() error { *w.events = append(*w.events, "close"); return nil }
func TestServerWindowCallbacks(t *testing.T) {
	s := fixture(t, &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{}`)}}, "")
	var events []string
	s.config.Window = func(name string) mcp.Window { events = append(events, name); return observedWindow{&events} }
	request(t, s, "1", "tools/call", `{"name":"echo"}`)
	request(t, s, "2", "tools/call", `{"name":"outside"}`)
	if !reflect.DeepEqual(events, []string{"echo", "open", "close"}) {
		t.Fatalf("events = %v", events)
	}
}

func TestServerInvalidRequests(t *testing.T) {
	for _, row := range []struct {
		name, id, version, params string
		code                      int
	}{
		{"FractionID", "1.5", "2.0", `{"name":"echo"}`, -32600},
		{"ObjectID", "{}", "2.0", `{"name":"echo"}`, -32600},
		{"BoolID", "true", "2.0", `{"name":"echo"}`, -32600},
		{"Version", "1", "1.0", `{"name":"echo"}`, -32600},
		{"StringParams", "1", "2.0", `"echo"`, -32602},
		{"NullParams", "1", "2.0", `null`, -32602},
		{"ArrayParams", "1", "2.0", `[]`, -32602},
		{"NumberParams", "1", "2.0", `7`, -32602},
		{"BoolParams", "1", "2.0", `true`, -32602},
		{"MissingName", "1", "2.0", `{}`, -32602},
		{"NullName", "1", "2.0", `{"name":null}`, -32602},
		{"NumberName", "1", "2.0", `{"name":7}`, -32602},
		{"BoolName", "1", "2.0", `{"name":true}`, -32602},
		{"ArrayName", "1", "2.0", `{"name":[]}`, -32602},
		{"ObjectName", "1", "2.0", `{"name":{}}`, -32602},
		{"NullArguments", "1", "2.0", `{"name":"echo","arguments":null}`, -32602},
		{"ArrayArguments", "1", "2.0", `{"name":"echo","arguments":[]}`, -32602},
		{"StringArguments", "1", "2.0", `{"name":"echo","arguments":"x"}`, -32602},
		{"NumberArguments", "1", "2.0", `{"name":"echo","arguments":7}`, -32602},
		{"BoolArguments", "1", "2.0", `{"name":"echo","arguments":true}`, -32602},
		{"MissingParams", "1", "2.0", "", -32602},
	} {
		t.Run(row.name, func(t *testing.T) {
			f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{}`)}}
			s := fixture(t, f, "")
			control := request(t, s, "1", "tools/call", `{"name":"echo"}`)
			if string(control["result"]) != "{}" || len(f.calls) != 1 {
				t.Fatalf("control = %v calls = %v", control, f.calls)
			}
			params := ""
			if row.params != "" {
				params = `,"params":` + row.params
			}
			raw, err := s.respond("connection_1", []byte(fmt.Sprintf(`{"jsonrpc":%q,"id":%s,"method":"tools/call"%s}`, row.version, row.id, params)))
			if err != nil {
				t.Fatal(err)
			}
			var out map[string]json.RawMessage
			if err := json.Unmarshal(raw, &out); err != nil {
				t.Fatal(err)
			}
			want := fmt.Sprintf(`{"code":%d,"message":"invalid"}`, row.code)
			if string(out["error"]) != want || out["result"] != nil {
				t.Fatalf("response = %s want error %s", raw, want)
			}
			if len(f.calls) != 1 || len(s.CallJournal()) != 1 {
				t.Fatalf("refused request reached subject: %v journal %v", f.calls, s.CallJournal())
			}
		})
	}
}

func TestServerNumericCredential(t *testing.T) {
	for _, row := range []struct{ name, method, field, payload, want string }{
		{"CallResult", "tools/call", "result", `{"value":482913775,"safe":7}`, `{"safe":7,"value":"*********"}`},
		{"RPCData", "tools/call", "error", `{"code":-32000,"message":"failure","data":482913775,"safe":7}`, `{"code":-32000,"data":"*********","message":"failure","safe":7}`},
		{"SchemaDefault", "tools/list", "result", `{"default":482913775,"safe":7}`, `{"default":"*********","safe":7}`},
		{"Array", "tools/call", "result", `[482913775,7]`, `["*********",7]`},
	} {
		t.Run(row.name, func(t *testing.T) {
			f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(row.payload)}}
			if row.field == "error" {
				f.answer = mcp.Answer{Kind: "rpc_error", Error: json.RawMessage(row.payload)}
			}
			if row.method == "tools/list" {
				f.tools = []json.RawMessage{json.RawMessage(`{"name":"echo","inputSchema":` + row.payload + `}`)}
			}
			s := fixture(t, f, "")
			// Rebuild the discovery snapshot with the numeric synthetic credential registered.
			config := s.config
			config.Masker = livemask.New([]livemask.Credential{{Value: "482913775", Secret: true}}, nil)
			var err error
			s, err = prepareServer(f, mcp.Answer{Kind: "result", Result: json.RawMessage(`{}`)}, config)
			if err != nil {
				t.Fatal(err)
			}
			var input, output bytes.Buffer
			if err := gatewaywire.WriteFrame(&input, []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":%q,"params":{"name":"echo"}}`, row.method)), 65536); err != nil {
				t.Fatal(err)
			}
			if err := s.Serve("numeric", bufferedStream{&input, &output}); err != nil {
				t.Fatal(err)
			}
			frame, err := gatewaywire.ReadFrame(&output, 65536)
			if err != nil {
				t.Fatal(err)
			}
			var out map[string]json.RawMessage
			if err := json.Unmarshal(frame, &out); err != nil {
				t.Fatal(err)
			}
			got := out[row.field]
			if row.method == "tools/list" {
				var page struct {
					Tools []struct {
						InputSchema json.RawMessage `json:"inputSchema"`
					} `json:"tools"`
				}
				if err := json.Unmarshal(got, &page); err != nil {
					t.Fatal(err)
				}
				if len(page.Tools) != 1 {
					t.Fatalf("tools = %s", got)
				}
				got = page.Tools[0].InputSchema
			}
			if string(got) != row.want || bytes.Contains(frame, []byte("482913775")) {
				t.Fatalf("served = %s want %s; frame = %s", got, row.want, frame)
			}
		})
	}
}

func TestServerRequiresFixedTexts(t *testing.T) {
	control := fixture(t, &fakeSubject{}, "").config
	opening := mcp.Answer{Kind: "result", Result: json.RawMessage(`{}`)}
	if _, err := prepareServer(&fakeSubject{}, opening, control); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"RefusalText", "SubjectGoneText", "PastBoundText", "ResultTooLargeText", "SubjectFaultedText", "MethodNotFoundText", "InvalidRequestText"} {
		t.Run(name, func(t *testing.T) {
			config := control
			reflect.ValueOf(&config).Elem().FieldByName(name).SetString("")
			if _, err := prepareServer(&fakeSubject{}, opening, config); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("empty %s: error = %v", name, err)
			}
		})
	}
}

func TestServerCallFrameSize(t *testing.T) {
	text := strings.Repeat("<&>", 100)
	result := `{"content":[{"text":"` + text + `","type":"text"}]}`
	whole := `{"id":1,"jsonrpc":"2.0","result":` + result + `}`
	for _, row := range []struct {
		name          string
		bound         int
		want, outcome string
	}{
		{"MarkupFits", len(whole), whole, "forwarded"},
		{"EnvelopeExceeds", len(whole) - 1, `{"id":1,"jsonrpc":"2.0","result":{"content":[{"text":"large","type":"text"}],"isError":true}}`, "too_large"},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := fixture(t, &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(result)}}, "")
			s.config.FrameBytes = uint32(row.bound)
			s.config.ResultBytes = row.bound
			if len(result) >= row.bound {
				t.Fatal("fixture must fit the result bound")
			}
			var input, output bytes.Buffer
			for _, raw := range []string{`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo"}}`, `{"jsonrpc":"2.0","id":2,"method":"ping"}`} {
				if err := gatewaywire.WriteFrame(&input, []byte(raw), s.config.FrameBytes); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.Serve("sizing", bufferedStream{&input, &output}); err != nil {
				t.Fatalf("Serve: %v", err)
			}
			for _, want := range []string{row.want, `{"id":2,"jsonrpc":"2.0","result":{}}`} {
				got, err := gatewaywire.ReadFrame(&output, s.config.FrameBytes)
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != want {
					t.Fatalf("frame = %s want %s", got, want)
				}
			}
			records := s.CallJournal()
			if len(records) != 1 || records[0].Outcome != row.outcome {
				t.Fatalf("journal = %+v", records)
			}
		})
	}
}

func TestServerCallError(t *testing.T) {
	for _, row := range []struct {
		name, outcome string
		answer        mcp.Answer
	}{
		{"Timeout", "past_bound", mcp.Answer{Timeout: true}},
		{"Crash", "subject_gone", mcp.Answer{Crashed: true}},
		{"Cut", "too_large", mcp.Answer{Cut: true}},
	} {
		t.Run(row.name, func(t *testing.T) {
			failure := errors.New("synthetic teardown failure")
			s := fixture(t, &fakeSubject{answer: row.answer, err: failure}, "")
			var input, output bytes.Buffer
			if err := gatewaywire.WriteFrame(&input, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo"}}`), 65536); err != nil {
				t.Fatal(err)
			}
			err := s.Serve("failure", bufferedStream{&input, &output})
			if !errors.Is(err, failure) {
				t.Errorf("Serve error = %v want %v", err, failure)
			}
			records := s.CallJournal()
			if len(records) != 1 || records[0].Outcome != row.outcome || records[0].Finished.IsZero() {
				t.Fatalf("journal = %+v", records)
			}
			if output.Len() != 0 {
				t.Fatalf("unexpected response: %s", &output)
			}
		})
	}
}

func TestServerAnswerBranches(t *testing.T) {
	for _, row := range []struct {
		name, kind, payload, field, want, outcome string
		bound                                     int
	}{
		{"ErrorResult", "error_result", `{"isError":true,"content":[{"text":"synthetic_fixture_12345678","type":"text"}]}`, "result", `{"content":[{"text":"**************************","type":"text"}],"isError":true}`, "forwarded", 4096},
		{"RPCSize", "rpc_error", `{"code":-32000,"message":"oversized"}`, "result", `{"content":[{"text":"large","type":"text"}],"isError":true}`, "too_large", 2},
		{"AtLimit", "result", `{"ok":true}`, "result", `{"ok":true}`, "forwarded", 11},
	} {
		t.Run(row.name, func(t *testing.T) {
			answer := mcp.Answer{Kind: row.kind, Result: json.RawMessage(row.payload)}
			if row.kind == "rpc_error" {
				answer.Result = nil
				answer.Error = json.RawMessage(row.payload)
			}
			s := fixture(t, &fakeSubject{answer: answer}, "")
			s.config.ResultBytes = row.bound
			out := request(t, s, "1", "tools/call", `{"name":"echo"}`)
			if string(out[row.field]) != row.want || out["error"] != nil {
				t.Fatalf("response = %s want %s", out[row.field], row.want)
			}
			if records := s.CallJournal(); len(records) != 1 || records[0].Outcome != row.outcome {
				t.Fatalf("journal = %+v", records)
			}
		})
	}
}

func TestServerCredentialKeys(t *testing.T) {
	for _, kind := range []string{"result", "rpc_error", "schema", "collision"} {
		t.Run(kind, func(t *testing.T) {
			payload := `{"synthetic_fixture_12345678":"kept"}`
			f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(payload)}}
			want := `{"**************************":"kept"}`
			field, method := "result", "tools/call"
			if kind == "rpc_error" {
				f.answer = mcp.Answer{Kind: "rpc_error", Error: json.RawMessage(`{"code":-32000,"message":"failed","data":` + payload + `}`)}
				field = "error"
				want = `{"code":-32000,"data":` + want + `,"message":"failed"}`
			}
			if kind == "schema" {
				f.tools = []json.RawMessage{json.RawMessage(`{"name":"echo","inputSchema":` + payload + `}`)}
				method = "tools/list"
				want = `{"tools":[{"_meta":{"anthropic/maxResultSizeChars":765},"inputSchema":` + want + `,"name":"echo"}]}`
			}
			for i := 0; i < 20; i++ {
				s := fixture(t, f, "")
				if kind == "collision" {
					s.config.Masker = livemask.New([]livemask.Credential{{Value: "synthetic_key_a", Secret: true}, {Value: "synthetic_key_b", Secret: true}}, nil)
					f.answer.Result = json.RawMessage(`{"synthetic_key_b":"last","synthetic_key_a":"first"}`)
					want = `{"***************":"last"}`
				}
				var input, output bytes.Buffer
				if err := gatewaywire.WriteFrame(&input, []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":%q,"params":{"name":"echo"}}`, method)), 65536); err != nil {
					t.Fatal(err)
				}
				if err := s.Serve("keys", bufferedStream{&input, &output}); err != nil {
					t.Fatal(err)
				}
				frame, err := gatewaywire.ReadFrame(&output, 65536)
				if err != nil {
					t.Fatal(err)
				}
				var out map[string]json.RawMessage
				if err := json.Unmarshal(frame, &out); err != nil {
					t.Fatal(err)
				}
				if string(out[field]) != want {
					t.Fatalf("served = %s want %s", out[field], want)
				}
			}
		})
	}
}

func TestServerToolListFrameBound(t *testing.T) {
	f := &fakeSubject{tools: []json.RawMessage{json.RawMessage(`{"name":"echo","inputSchema":{}}`)}}
	control := fixture(t, f, "")
	out, err := control.respond("list", []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		t.Fatal(err)
	}
	config := control.config
	config.FrameBytes = uint32(len(out))
	opening := mcp.Answer{Kind: "result", Result: json.RawMessage(`{}`)}
	if _, err := prepareServer(f, opening, config); err != nil {
		t.Fatalf("at limit: %v", err)
	}
	config.FrameBytes--
	if _, err := prepareServer(f, opening, config); err == nil || !strings.Contains(err.Error(), "tool list exceeds frame bound") {
		t.Fatalf("oversized tool list: %v", err)
	}
}

func TestServerRPCErrorFrameBound(t *testing.T) {
	payload := `{"code":-32000,"message":"` + strings.Repeat("x", 200) + `"}`
	s := fixture(t, &fakeSubject{answer: mcp.Answer{Kind: "rpc_error", Error: json.RawMessage(payload)}}, "")
	s.config.FrameBytes = uint32(len(payload))
	out := request(t, s, "1", "tools/call", `{"name":"echo"}`)
	if string(out["result"]) != `{"content":[{"text":"large","type":"text"}],"isError":true}` || out["error"] != nil {
		t.Fatalf("response = %v", out)
	}
	if records := s.CallJournal(); len(records) != 1 || records[0].Outcome != "too_large" {
		t.Fatalf("journal = %+v", records)
	}
}
