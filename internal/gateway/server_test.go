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
	tools    []json.RawMessage
	calls    []string
	answer   mcp.Answer
	err      error
	closeErr error
}

func (f *fakeSubject) List() ([]json.RawMessage, mcp.Answer, error) {
	tools := f.tools
	if tools == nil {
		tools = []json.RawMessage{json.RawMessage(`{"name":"echo"}`)}
	}
	return tools, mcp.Answer{Kind: "result"}, nil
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
func (f *fakeSubject) Close() error { return f.closeErr }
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
				}
				out := request(t, s, "3", "tools/call", `{"name":"echo"}`)
				if !strings.Contains(string(out[field]), "*") || strings.Contains(string(out[field]), form) {
					t.Fatalf("unmasked %s: %s", field, out[field])
				}
				journal := s.CallJournal()
				if !journal[len(journal)-1].CredentialSeen {
					t.Fatalf("masked %s credential was not observed", field)
				}
			}
		})
	}
}
func TestServerCredentialObservation(t *testing.T) {
	for _, row := range []struct {
		name, text string
		rpc, want  bool
	}{
		{"result", "synthetic_fixture_12345678", false, true},
		{"error", "synthetic_fixture_12345678", true, true},
		{"clean", "ordinary result", false, false},
		{"already_masked", "**************************", false, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			text, err := json.Marshal(row.text)
			if err != nil {
				t.Fatal(err)
			}
			f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[{"type":"text","text":` + string(text) + `}]}`)}}
			if row.rpc {
				f.answer = mcp.Answer{Kind: "rpc_error", Error: json.RawMessage(`{"code":-32000,"message":` + string(text) + `}`)}
			}
			s := fixture(t, f, "")
			request(t, s, "1", "tools/call", `{"name":"echo","arguments":{"key":`+fmt.Sprintf("%q", strings.Join([]string{"synthetic", "fixture", "12345678"}, "_"))+`}}`)
			journal := s.CallJournal()
			if len(journal) != 1 || journal[0].CredentialSeen != row.want {
				t.Fatalf("credential observation: %+v; want %v", journal, row.want)
			}
		})
	}
}

func TestServerCredentialIdentity(t *testing.T) {
	for _, row := range []struct {
		name, credential, text string
		learned, want          bool
	}{
		{"declared_mask_bytes", "********", "********", false, true},
		{"response_credential", "issued-session-value", "issued-session-value", true, true},
		{"unplaced_shape", "placed-value", "ghp_" + strings.Repeat("a", 36), false, false},
		{"gateway_token", "placed-value", "gateway-token-value", false, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			raw, err := json.Marshal(map[string]any{"content": []any{map[string]any{"type": "text", "text": row.text}}})
			if err != nil {
				t.Fatal(err)
			}
			f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: raw}}
			s := fixture(t, f, "")
			s.config.Masker = livemask.New(nil, nil)
			if row.learned {
				s.config.Masker.Learn(livemask.Text{Raw: row.credential, Whole: row.credential, Force: true})
			} else {
				s.config.Masker.AddCredentials([]livemask.Credential{{Value: row.credential, Secret: true}})
			}
			s.config.Masker.AddValue("gateway-token-value")
			request(t, s, "1", "tools/call", `{"name":"echo"}`)
			request(t, s, "2", "tools/call", `{"name":"echo"}`)
			journal := s.CallJournal()
			if len(journal) != 2 || journal[0].CredentialSeen != row.want || journal[1].CredentialSeen != row.want {
				t.Fatalf("credential identity: %+v; want %v", journal, row.want)
			}
		})
	}
}

func TestServerMethods(t *testing.T) {
	s := fixture(t, &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[]}`)}}, "")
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
		{"Faulted", "faulted", "subject_faulted", mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[]}`), Faulted: true}, false},
		{"EmptyKind", "faulted", "subject_faulted", mcp.Answer{}, false},
		{"UnknownKind", "faulted", "subject_faulted", mcp.Answer{Kind: "unknown"}, false},
		{"Size", "large", "too_large", mcp.Answer{Cut: true}, false},
		{"ResultSize", "large", "too_large", mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[{"text":"` + strings.Repeat("x", 4096) + `"}]}`)}, false},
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
	s := fixture(t, &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[]}`)}}, "")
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
		{"StringParams", "1", "2.0", `"echo"`, -32600},
		{"NullParams", "1", "2.0", `null`, -32600},
		{"ArrayParams", "1", "2.0", `[]`, -32600},
		{"NumberParams", "1", "2.0", `7`, -32600},
		{"BoolParams", "1", "2.0", `true`, -32600},
		{"MissingName", "1", "2.0", `{}`, -32600},
		{"NullName", "1", "2.0", `{"name":null}`, -32600},
		{"NumberName", "1", "2.0", `{"name":7}`, -32600},
		{"BoolName", "1", "2.0", `{"name":true}`, -32600},
		{"ArrayName", "1", "2.0", `{"name":[]}`, -32600},
		{"ObjectName", "1", "2.0", `{"name":{}}`, -32600},
		{"NullArguments", "1", "2.0", `{"name":"echo","arguments":null}`, -32600},
		{"ArrayArguments", "1", "2.0", `{"name":"echo","arguments":[]}`, -32600},
		{"StringArguments", "1", "2.0", `{"name":"echo","arguments":"x"}`, -32600},
		{"NumberArguments", "1", "2.0", `{"name":"echo","arguments":7}`, -32600},
		{"BoolArguments", "1", "2.0", `{"name":"echo","arguments":true}`, -32600},
		{"MissingParams", "1", "2.0", "", -32600},
	} {
		t.Run(row.name, func(t *testing.T) {
			f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[]}`)}}
			s := fixture(t, f, "")
			control := request(t, s, "1", "tools/call", `{"name":"echo"}`)
			if string(control["result"]) != `{"content":[]}` || len(f.calls) != 1 {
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
		{"CallResult", "tools/call", "result", `{"content":[{"value":482913775,"safe":7}]}`, `{"content":[{"safe":7,"value":"*********"}]}`},
		{"RPCData", "tools/call", "result", `{"code":-32000,"message":"failure","data":482913775,"safe":7}`, `{"content":[{"text":"failure","type":"text"}],"isError":true}`},
		{"SchemaDefault", "tools/list", "result", `{"default":482913775,"safe":7}`, `{"default":"*********","safe":7}`},
		{"Array", "tools/call", "result", `{"content":[{"values":[482913775,7]}]}`, `{"content":[{"values":["*********",7]}]}`},
	} {
		t.Run(row.name, func(t *testing.T) {
			f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(row.payload)}}
			if row.name == "RPCData" {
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
		{"TransportEnd", "forwarded", mcp.Answer{}},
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
		{"AtLimit", "result", `{"content":[]}`, "result", `{"content":[]}`, "forwarded", 14},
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
	for _, kind := range []string{"result", "rpc_error", "collision"} {
		t.Run(kind, func(t *testing.T) {
			payload := `{"synthetic_fixture_12345678":"kept"}`
			f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[],"extra":` + payload + `}`)}}
			want := `{"**************************":"kept"}`
			field, method := "result", "tools/call"
			if kind == "result" {
				want = `{"content":[]}`
			}
			if kind == "rpc_error" {
				f.answer = mcp.Answer{Kind: "rpc_error", Error: json.RawMessage(`{"code":-32000,"message":"failed","data":` + payload + `}`)}
				want = `{"content":[{"text":"failed","type":"text"}],"isError":true}`
			}

			for i := 0; i < 20; i++ {
				s := fixture(t, f, "")
				if kind == "collision" {
					s.config.Masker = livemask.New([]livemask.Credential{{Value: "synthetic_key_a", Secret: true}, {Value: "synthetic_key_b", Secret: true}}, nil)
					f.answer.Result = json.RawMessage(`{"content":[{"synthetic_key_b":"last","synthetic_key_a":"first"}]}`)
					want = `{"content":[{"***************":"last"}]}`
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

func TestServerKeepsCredentialWhenRelayCloseFails(t *testing.T) {
	for _, rpcError := range []bool{false, true} {
		t.Run(fmt.Sprintf("rpc_%t", rpcError), func(t *testing.T) {
			// The MCP client can return a complete answer together with the
			// deferred relay-window Close error. The answer remains evidence.
			fault := errors.New("relay window close failed")
			f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[{"type":"text","text":"synthetic_fixture_12345678"}]}`)}, err: fault}
			if rpcError {
				f.answer = mcp.Answer{Kind: "rpc_error", Error: json.RawMessage(`{"code":-32000,"message":"synthetic_fixture_12345678"}`)}
			}
			s := fixture(t, f, "")
			out, err := s.respond("connection_1", []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo"}}`))
			if !errors.Is(err, fault) || len(out) != 0 {
				t.Fatalf("response %s, error %v", out, err)
			}
			journal := s.CallJournal()
			if len(journal) != 1 || !journal[0].CredentialSeen {
				t.Fatalf("complete answer lost credential evidence: %+v", journal)
			}
			raw := journal[0].Result
			if rpcError {
				raw = journal[0].RPCError
			}
			if len(raw) == 0 || bytes.Contains(raw, []byte("synthetic_fixture_12345678")) || !bytes.Contains(raw, []byte("*")) {
				t.Fatalf("stored answer must be present and masked: %s", raw)
			}
		})
	}
}

func TestServerProtocolAndResultShape(t *testing.T) {
	s := fixture(t, &fakeSubject{}, "")
	out := request(t, s, "1", "initialize", `{}`)
	var init map[string]json.RawMessage
	if err := json.Unmarshal(out["result"], &init); err != nil {
		t.Fatal(err)
	}
	if string(init["capabilities"]) != `{"tools":{"listChanged":false}}` {
		t.Fatalf("capabilities = %s", init["capabilities"])
	}
	for _, row := range []struct{ name, kind, payload, want string }{
		{"ClosedFields", "result", `{"content":[],"isError":false,"structuredContent":{"x":1},"_meta":{"x":2},"extra":3}`, `{"content":[],"isError":false}`},
		{"ErrorData", "rpc_error", `{"code":-32000,"message":"synthetic_fixture_12345678","data":{"x":1}}`, `{"content":[{"text":"**************************","type":"text"}],"isError":true}`},
		{"NonStringMessage", "malformed_rpc_error", `{"code":-32000,"message":42}`, `{"content":[{"text":"faulted","type":"text"}],"isError":true}`},
	} {
		t.Run(row.name, func(t *testing.T) {
			a := mcp.Answer{Kind: row.kind, Result: json.RawMessage(row.payload)}
			if row.kind == "rpc_error" {
				a.Result = nil
				a.Error = json.RawMessage(row.payload)
			}
			if row.kind == "malformed_rpc_error" {
				a = mcp.Answer{Faulted: true, MalformedError: json.RawMessage(row.payload)}
			}
			s := fixture(t, &fakeSubject{answer: a}, "")
			out := request(t, s, "1", "tools/call", `{"name":"echo"}`)
			if string(out["result"]) != row.want || out["error"] != nil {
				t.Fatalf("response = %s error = %s; want %s", out["result"], out["error"], row.want)
			}
		})
	}
}

func TestServerCanonicalContentBound(t *testing.T) {
	// Numeric spelling, whitespace and escapes do not inflate canonical UTF-8 bytes.
	for _, kind := range []string{"result", "rpc_error", "error_result"} {
		for _, over := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s_over_%t", kind, over), func(t *testing.T) {
				content := `[{"n":1.0,"text":"é<&>","type":"text"}]`
				canonicalContent := `[{"n":1,"text":"é<&>","type":"text"}]`
				payload := `{"content": [ { "n":1.0, "type":"text", "text":"\u00e9\u003c&>" } ],"data":"` + strings.Repeat("x", 5000) + `"}`
				a := mcp.Answer{Kind: kind, Result: json.RawMessage(payload)}
				if kind == "rpc_error" {
					content = `[{"text":"é<&>","type":"text"}]`
					canonicalContent = content
					a.Result = nil
					a.Error = json.RawMessage(`{"code":-32000,"message":"é<&>","data":"` + strings.Repeat("x", 5000) + `"}`)
				}
				if kind == "error_result" {
					a.Result = json.RawMessage(strings.Replace(payload, `{"content"`, `{"isError":true,"content"`, 1))
				}
				s := fixture(t, &fakeSubject{answer: a}, "")
				s.config.ResultBytes = len(canonicalContent)
				if over {
					s.config.ResultBytes--
				}
				out := request(t, s, "1", "tools/call", `{"name":"echo"}`)
				want := `{"content":` + content + `}`
				outcome := "forwarded"
				if kind != "result" {
					want = `{"content":` + content + `,"isError":true}`
				}
				if over {
					want = `{"content":[{"text":"large","type":"text"}],"isError":true}`
					outcome = "too_large"
				}
				if string(out["result"]) != want || out["error"] != nil {
					t.Fatalf("response = %s error = %s; want %s", out["result"], out["error"], want)
				}
				if got := s.CallJournal()[0].Outcome; got != outcome {
					t.Fatalf("outcome = %s want %s", got, outcome)
				}
				if kind == "rpc_error" && len(s.CallJournal()[0].RPCError) == 0 {
					t.Fatal("error response evidence lost")
				}
			})
		}
	}
}

func TestServerCapsBeforeGone(t *testing.T) {
	for _, row := range []struct {
		name          string
		cap, earlier  int
		outcome, text string
	}{
		{"PerTool", 1, 0, "refused_at_cap", "refused"},
		{"AllTools", 8, 23, "refused_at_cap", "refused"},
		{"BelowCap", 8, 0, "subject_gone", "gone"},
	} {
		t.Run(row.name, func(t *testing.T) {
			f := &fakeSubject{answer: mcp.Answer{Timeout: true}}
			s := fixture(t, f, "")
			s.config.Forwarded["echo"] = row.cap
			s.forwarded = row.earlier
			request(t, s, "0", "tools/call", `{"name":"echo"}`)
			for i := 1; i < 4; i++ {
				out := request(t, s, fmt.Sprint(i), "tools/call", `{"name":"echo"}`)
				want := `{"content":[{"text":"` + row.text + `","type":"text"}],"isError":true}`
				if string(out["result"]) != want {
					t.Fatalf("%s call %d = %s want %s", row.name, i, out["result"], want)
				}
				r := s.CallJournal()[i]
				if r.Outcome != row.outcome || r.SubjectExited {
					t.Fatalf("%s later arrival = %+v", row.name, r)
				}
			}
			if len(f.calls) != 1 || s.forwarded != row.earlier+1 || s.counts["echo"] != 1 {
				t.Fatalf("%s sent calls = %v total = %d per tool = %d", row.name, f.calls, s.forwarded, s.counts["echo"])
			}
		})
	}
}

func TestServerJournalsMaskFailure(t *testing.T) {
	s := fixture(t, &fakeSubject{}, "")
	var order uint64
	_, _, err := s.call("connection_1", "echo", json.RawMessage(`{"broken":`), &order)
	if err == nil {
		t.Fatal("invalid arguments unexpectedly masked")
	}
	records := s.CallJournal()
	if len(records) != 1 || records[0].Arrived.IsZero() || records[0].Finished.IsZero() || records[0].Arguments != nil {
		t.Fatalf("arrival lost on masking failure: %+v", records)
	}
}

func TestServerBoundAfterMasking(t *testing.T) {
	for _, bound := range []int{14, 15} {
		t.Run(fmt.Sprintf("Bytes_%d", bound), func(t *testing.T) {
			s := fixture(t, &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[482913775,7]}`)}}, "")
			s.config.Masker = livemask.New([]livemask.Credential{{Value: "482913775", Secret: true}}, nil)
			s.config.ResultBytes = bound
			out := request(t, s, "1", "tools/call", `{"name":"echo"}`)
			want := `{"content":["*********",7]}`
			if bound == 14 {
				want = `{"content":[{"text":"large","type":"text"}],"isError":true}`
			}
			if string(out["result"]) != want {
				t.Fatalf("masked content at %d bytes = %s want %s", bound, out["result"], want)
			}
		})
	}
}

func TestLiveSafeToolMustBeServed(t *testing.T) {
	for _, present := range []bool{true, false} {
		t.Run(fmt.Sprint(present), func(t *testing.T) {
			f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[{"type":"text","text":"ok"}]}`)}}
			if present {
				f.tools = []json.RawMessage{json.RawMessage(`{"name":"echo","inputSchema":{"type":"object"}}`)}
			} else {
				f.tools = []json.RawMessage{json.RawMessage(`{"name":"other","inputSchema":{"type":"object"}}`)}
			}
			s := fixture(t, f, "")
			s.config.Forwarded = map[string]int{"echo": 8}
			out := request(t, s, "1", "tools/call", `{"name":"echo","arguments":{}}`)
			wantOutcome, wantCalls, wantText := "refused_outside_forwarded_set", 0, "refused"
			if present {
				wantOutcome, wantCalls, wantText = "forwarded", 1, "ok"
			}
			journal := s.CallJournal()
			if len(journal) != 1 || journal[0].Outcome != wantOutcome || len(f.calls) != wantCalls {
				t.Fatalf("served=%v journal=%+v subject calls=%v; want outcome %s and %d calls", present, journal, f.calls, wantOutcome, wantCalls)
			}
			var result struct {
				IsError bool `json:"isError"`
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			}
			if err := json.Unmarshal(out["result"], &result); err != nil {
				t.Fatal(err)
			}
			if result.IsError != !present || len(result.Content) != 1 || result.Content[0].Type != "text" || result.Content[0].Text != wantText {
				t.Fatalf("served=%v result=%s; want isError=%v and text %q", present, out["result"], !present, wantText)
			}
		})
	}
}

func TestListingCredentialKeysScope(t *testing.T) {
	for _, row := range []struct {
		name, field string
		refused     bool
	}{
		{"input_schema", "inputSchema", true}, {"annotations", "annotations", true},
		{"dropped_output_schema", "outputSchema", false}, {"dropped_meta", "_meta", false},
		{"dropped_root", "synthetic_fixture_12345678", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			config := fixture(t, &fakeSubject{}, "").config
			raw := json.RawMessage(`{"name":"echo","` + row.field + `":{"synthetic_fixture_12345678":{}}}`)
			s, err := prepareServer(&fakeSubject{tools: []json.RawMessage{raw}}, mcp.Answer{Kind: "result", Result: json.RawMessage(`{}`)}, config)
			if row.refused {
				if err == nil || err.Error() != "credential in listing key" {
					t.Fatalf("kept key refusal = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("dropped key refused: %v", err)
			}
			if string(s.CanonicalTools()) != `[{"_meta":{"anthropic/maxResultSizeChars":765},"name":"echo"}]` {
				t.Fatalf("served tools = %s", s.CanonicalTools())
			}
		})
	}
}

func TestSubjectPreparationCloseError(t *testing.T) {
	listing := "invalid tool name"
	closing := errors.New("subject close failed")
	config := fixture(t, &fakeSubject{}, "").config
	_, err := prepareStartedServer(&fakeSubject{tools: []json.RawMessage{json.RawMessage(`{"name":null}`)}, closeErr: closing}, mcp.Answer{Kind: "result", Result: json.RawMessage(`{}`)}, config)
	var subject *SubjectStartError
	if !errors.As(err, &subject) || !strings.Contains(err.Error(), listing) || !errors.Is(err, closing) {
		t.Fatalf("subject failure with cleanup = %v; want SubjectStartError retaining both causes", err)
	}
}

// Measured locally: the 2 MiB id took 8 ms, versus 2.224 s with the old
// integer conversion. One second leaves substantial machine-speed margin.
func TestServerIntegerIDLinear(t *testing.T) {
	s := fixture(t, &fakeSubject{}, "")
	for _, row := range []struct {
		name, id string
		valid    bool
	}{
		{"Large", strings.Repeat("9", 2<<20), true},
		{"Fraction", "1.0", false},
		{"Exponent", "1e3", false},
		{"NegativeZero", "-0", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			start := time.Now()
			out := request(t, s, row.id, "ping", `{}`)
			elapsed := time.Since(start)
			if row.valid {
				if string(out["result"]) != `{}` || out["error"] != nil {
					t.Fatal("integer id not answered")
				}
			} else if string(out["error"]) != `{"code":-32600,"message":"invalid"}` || out["result"] != nil {
				t.Fatalf("invalid id response: %s", out["error"])
			}
			// A CI run under -race took 1.01 s for the 2 MiB id (8 ms without it),
			// so under -race the bound is 5 s, about 5 times that; the old integer
			// conversion took 2.2 s without -race and far longer with it.
			bound := time.Second
			if raceEnabled {
				bound = 5 * time.Second
			}
			if elapsed >= bound {
				t.Fatalf("id response took %s", elapsed)
			}
			t.Log(elapsed)
		})
	}
}
