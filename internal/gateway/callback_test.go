package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
)

func callbackStream(t *testing.T, names ...string) (*bytes.Buffer, *bytes.Buffer, bufferedStream) {
	t.Helper()
	var input, output bytes.Buffer
	for _, name := range names {
		raw := []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":{ "x": 1 }}}`, name))
		if err := gatewaywire.WriteFrame(&input, raw, 65536); err != nil {
			t.Fatal(err)
		}
	}
	return &input, &output, bufferedStream{&input, &output}
}

func requireWithheld(t *testing.T, err error) {
	t.Helper()
	var withheld *WithheldError
	if !errors.As(err, &withheld) {
		t.Fatalf("want withheld, got %v", err)
	}
}

func TestArrivalBeforeJournalAndCount(t *testing.T) {
	f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[]}`)}}
	s := fixture(t, f, "")
	arrivals, completions, windows := 0, 0, 0
	s.config.Window = func(string) mcp.Window { windows++; return nil }
	s.config.OnArrival = func(name string, args json.RawMessage) bool {
		arrivals++
		if name != "echo" || string(args) != `{ "x": 1 }` {
			t.Error("arrival changed")
		}
		if arrivals == 1 && len(s.CallJournal()) != 0 {
			t.Error("arrival after journal")
		}
		return arrivals != 1
	}
	s.config.OnComplete = func(CallRecord) bool { completions++; _ = s.CallJournal(); return true }
	_, out, stream := callbackStream(t, "echo")
	requireWithheld(t, s.Serve("c", stream))
	if len(s.CallJournal()) != 0 || s.forwarded != 0 || s.counts["echo"] != 0 || len(f.calls) != 0 || windows != 0 || completions != 0 || out.Len() != 0 {
		t.Fatal("withheld arrival changed state")
	}
	_, out, stream = callbackStream(t, "echo", "echo", "echo")
	if err := s.Serve("c", stream); err != nil {
		t.Fatal(err)
	}
	records := s.CallJournal()
	if len(records) != 3 || records[0].Outcome != "forwarded" || records[1].Outcome != "forwarded" || records[2].Outcome != "refused_at_cap" || len(f.calls) != 2 || windows != 2 || completions != 3 || out.Len() == 0 {
		t.Fatalf("full cap lost: %+v", records)
	}
}

func TestCompletionWithholdsQueuedCalls(t *testing.T) {
	f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[]}`)}}
	s := fixture(t, f, "")
	seen := 0
	s.config.OnComplete = func(r CallRecord) bool {
		seen++
		if r.Outcome != "forwarded" || string(r.Result) != `{"content":[]}` || r.Finished.IsZero() {
			t.Error("unfinished completion")
		}
		_ = s.CallJournal()
		return false
	}
	_, out, stream := callbackStream(t, "echo", "echo")
	requireWithheld(t, s.Serve("c", stream))
	if seen != 1 || out.Len() != 0 || len(f.calls) != 1 || len(s.CallJournal()) != 1 || s.CallJournal()[0].Outcome != "forwarded" {
		t.Fatal("completion did not stop stream")
	}
}

func TestArrivalWhileIdle(t *testing.T) {
	f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[]}`)}}
	s := fixture(t, f, "")
	var stopped atomic.Bool
	s.config.OnArrival = func(string, json.RawMessage) bool { return !stopped.Load() }
	server, client := net.Pipe()
	defer closeConnection(t, server)
	defer closeConnection(t, client)
	done := make(chan error, 1)
	go func() { done <- s.Serve("c", server) }()
	stopped.Store(true)
	if err := gatewaywire.WriteFrame(client, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo"}}`), 65536); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		requireWithheld(t, err)
	case <-time.After(time.Second):
		t.Fatal("idle arrival blocked")
	}
	if len(f.calls) != 0 || len(s.CallJournal()) != 0 {
		t.Fatal("idle arrival forwarded")
	}
}

func TestRefusalsReachBothCallbacks(t *testing.T) {
	for _, name := range []string{"echo", "outside"} {
		t.Run(name, func(t *testing.T) {
			s := fixture(t, &fakeSubject{}, "")
			s.config.Forwarded["echo"] = 0
			arrivals, complete := 0, 0
			s.config.OnArrival = func(got string, _ json.RawMessage) bool {
				arrivals++
				if got != name || len(s.CallJournal()) != 0 {
					t.Error("arrival ordering")
				}
				return true
			}
			s.config.OnComplete = func(r CallRecord) bool {
				complete++
				want := "refused_at_cap"
				if name == "outside" {
					want = "refused_outside_forwarded_set"
				}
				if r.Outcome != want || string(r.Result) != `{"content":[{"text":"refused","type":"text"}],"isError":true}` || r.Finished.IsZero() {
					t.Errorf("final refusal %+v", r)
				}
				return true
			}
			_, _, stream := callbackStream(t, name)
			if err := s.Serve("c", stream); err != nil {
				t.Fatal(err)
			}
			if arrivals != 1 || complete != 1 {
				t.Fatalf("callbacks %d %d", arrivals, complete)
			}
		})
	}
}

func TestCompletionFinalRecords(t *testing.T) {
	for _, row := range []string{"frame", "credential", "failed", "failed_withheld", "rpc_error"} {
		t.Run(row, func(t *testing.T) {
			fault := errors.New("window close failed")
			f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[{"type":"text","text":"synthetic_fixture_12345678"}]}`)}}
			s := fixture(t, f, "")
			if row == "frame" {
				s.config.FrameBytes = 180
				f.answer.Result = json.RawMessage(`{"content":[{"type":"text","text":"` + string(bytes.Repeat([]byte("x"), 200)) + `"}]}`)
			}
			if row == "failed" || row == "failed_withheld" {
				f.err = fault
			}
			if row == "rpc_error" {
				f.answer = mcp.Answer{Kind: "rpc_error", Error: json.RawMessage(`{"code":-32602,"message":"invalid arguments"}`)}
			}
			arrivals := 0
			s.config.OnArrival = func(_ string, args json.RawMessage) bool {
				arrivals++
				if string(args) != `{ "x": 1 }` {
					t.Fatalf("arrival arguments %s", args)
				}
				args[0] = '!'
				return true
			}
			seen := 0
			var observed CallRecord
			s.config.OnComplete = func(r CallRecord) bool { seen++; observed = r; _ = s.CallJournal(); return row != "failed_withheld" }
			_, out, stream := callbackStream(t, "echo")
			err := s.Serve("c", stream)
			if row == "failed" || row == "failed_withheld" {
				if !errors.Is(err, fault) || out.Len() != 0 {
					t.Fatalf("lost original error %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if row == "failed_withheld" {
				requireWithheld(t, err)
			}
			if arrivals != 1 || seen != 1 || !reflect.DeepEqual(observed, s.CallJournal()[0]) || observed.Finished.IsZero() {
				t.Fatalf("completion not final: %+v", observed)
			}
			if string(observed.Arguments) != `{ "x": 1 }` {
				t.Fatalf("arrival callback changed journal arguments: %s", observed.Arguments)
			}
			if row == "rpc_error" {
				if observed.Outcome != "forwarded" || string(observed.RPCError) != `{"code":-32602,"message":"invalid arguments"}` {
					t.Fatalf("RPC error record %+v", observed)
				}
			} else if row == "frame" {
				if observed.Outcome != "too_large" || string(observed.Result) != `{"content":[{"text":"large","type":"text"}],"isError":true}` {
					t.Fatalf("frame result %+v", observed)
				}
			} else if observed.Outcome != "forwarded" || !observed.CredentialSeen || len(observed.Result) == 0 || bytes.Contains(observed.Result, []byte("synthetic_fixture_12345678")) || !bytes.Contains(observed.Result, []byte("*")) {
				t.Fatalf("credential record %+v", observed)
			}
			// Mutating the callback's byte slices must not mutate the journal.
			// Copy the bytes: a CallRecord copy still shares its slices.
			journal := s.CallJournal()[0]
			before := []string{string(journal.Arguments), string(journal.Result), string(journal.RPCError)}
			observed.Arguments[0] = '!'
			if len(observed.Result) != 0 {
				observed.Result[0] = '!'
			}
			if len(observed.RPCError) != 0 {
				observed.RPCError[0] = '!'
			}
			journal = s.CallJournal()[0]
			if after := []string{string(journal.Arguments), string(journal.Result), string(journal.RPCError)}; !reflect.DeepEqual(after, before) {
				t.Fatalf("callback record aliases journal: %q, was %q", after, before)
			}
		})
	}
}

func TestReconnectReportedBeforeClose(t *testing.T) {
	var reportErr error
	reports := 0
	l, err := Listen("", Config{Token: "synthetic_current", BuildID: "build_a", Version: 1, FrameBytes: 1024, AcceptTimeout: time.Second, HelloTimeout: time.Second, OnReconnect: func(c net.Conn) {
		reports++
		reportErr = c.SetWriteDeadline(time.Now().Add(time.Second))
		if reportErr == nil {
			_, reportErr = c.Write([]byte("open"))
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	}()
	h := gatewaywire.Hello{Token: "synthetic_current", BuildID: "build_a", Version: 1}
	helper(t, l, &h)
	c, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer closeConnection(t, c)
	peer := helper(t, l, &h)
	_, err = l.AcceptUntil(time.Now().Add(time.Second), nil)
	var harness *HarnessError
	if !errors.As(err, &harness) || reports != 1 || reportErr != nil {
		t.Fatalf("reconnect report %d %v %v", reports, reportErr, err)
	}
	b := make([]byte, 4)
	if _, err := io.ReadFull(peer, b); err != nil || string(b) != "open" {
		t.Fatalf("socket report %q %v", b, err)
	}
	if got := l.Journal(); len(got) != 2 || got[1].Outcome != "reconnect" {
		t.Fatalf("journal %+v", got)
	}
}

// callbackSubject mirrors the MCP boundary: opening precedes the subject write.
type callbackSubject struct{ *fakeSubject }

func (f callbackSubject) Call(name string, args json.RawMessage, budget mcp.Budget, window mcp.Window) (mcp.Answer, error) {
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
	return f.fakeSubject.Call(name, args, budget, nil)
}

type withheldWindow struct{ err error }

func (w withheldWindow) Open() error { return w.err }
func (withheldWindow) Close() error  { return nil }

func TestGatewayOpenWithheldRestoresState(t *testing.T) {
	for _, closeFailed := range []bool{false, true} {
		name := "closed"
		if closeFailed {
			name = "close_failed"
		}
		t.Run(name, func(t *testing.T) {
			f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[]}`)}}
			s := fixture(t, f, "")
			s.subject = callbackSubject{f}
			s.config.Forwarded["echo"] = 1
			complete := 0
			s.config.OnComplete = func(CallRecord) bool { complete++; return true }
			fault := errors.New("synthetic close failure")
			s.config.Window = func(string) mcp.Window {
				err := error(&WithheldError{})
				if closeFailed {
					err = errors.Join(err, fault)
				}
				return withheldWindow{err}
			}
			_, out, stream := callbackStream(t, "echo")
			err := s.Serve("c", stream)
			requireWithheld(t, err)
			if errors.Is(err, fault) != closeFailed {
				t.Fatalf("close error lost: %v", err)
			}
			if len(s.CallJournal()) != 0 || s.forwarded != 0 || s.counts["echo"] != 0 || complete != 0 || len(f.calls) != 0 || out.Len() != 0 {
				t.Fatalf("withheld open changed state: journal=%+v count=%d total=%d complete=%d calls=%v", s.CallJournal(), s.counts["echo"], s.forwarded, complete, f.calls)
			}
			s.config.Window = nil
			_, _, stream = callbackStream(t, "echo")
			if err := s.Serve("c", stream); err != nil {
				t.Fatal(err)
			}
			journal := s.CallJournal()
			if len(f.calls) != 1 || complete != 1 || len(journal) != 1 || journal[0].Order != 1 || journal[0].Outcome != "forwarded" {
				t.Fatalf("cap or order consumed: %+v calls=%v", journal, f.calls)
			}
		})
	}
}
