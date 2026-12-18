package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/mcp"
)

func TestServerTotalForwardedCap(t *testing.T) {
	f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[]}`)}}
	f.tools = []json.RawMessage{json.RawMessage(`{"name":"tool0"}`), json.RawMessage(`{"name":"tool1"}`), json.RawMessage(`{"name":"tool2"}`), json.RawMessage(`{"name":"tool3"}`)}
	s := fixture(t, f, "")
	for i := 0; i < 4; i++ {
		s.config.Forwarded[fmt.Sprintf("tool%d", i)] = 8
	}
	request(t, s, "0", "tools/call", `{"name":"outside"}`)
	for i := 0; i < 25; i++ {
		out := request(t, s, fmt.Sprint(i+1), "tools/call", fmt.Sprintf(`{"name":"tool%d"}`, i%4))
		want := `{"content":[]}`
		if i == 24 {
			want = `{"content":[{"text":"refused","type":"text"}],"isError":true}`
		}
		if string(out["result"]) != want {
			t.Fatalf("call %d result = %s want %s", i+1, out["result"], want)
		}
	}
	journal := s.CallJournal()
	if len(f.calls) != 24 || len(journal) != 26 || journal[25].Outcome != "refused_at_cap" {
		t.Fatalf("forwarded %d journal %+v", len(f.calls), journal)
	}
}

func TestServerListingToolCount(t *testing.T) {
	f := &fakeSubject{}
	config := fixture(t, f, "").config
	opening := mcp.Answer{Kind: "result", Result: json.RawMessage(`{}`)}
	for i := 0; i < 129; i++ {
		f.tools = append(f.tools, json.RawMessage(fmt.Sprintf(`{"name":"tool%d"}`, i)))
		if i < 127 {
			continue
		}
		_, err := prepareServer(f, opening, config)
		if i == 127 && err != nil {
			t.Fatalf("128 tools: %v", err)
		}
		if i == 128 && (err == nil || !strings.Contains(err.Error(), "128 tools")) {
			t.Fatalf("129 tools: %v", err)
		}
	}
}

func TestServerMalformedContent(t *testing.T) {
	for _, raw := range []string{`{"content":[]}`, `{"isError":false}`, `{"content":null}`, `{"content":"bad"}`} {
		f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(raw)}}
		s := fixture(t, f, "")
		out := request(t, s, "1", "tools/call", `{"name":"echo"}`)
		want, outcome := `{"content":[]}`, "forwarded"
		if raw != want {
			want = `{"content":[{"text":"faulted","type":"text"}],"isError":true}`
			outcome = "subject_faulted"
		}
		if string(out["result"]) != want || s.CallJournal()[0].Outcome != outcome {
			t.Fatalf("input %s: result %s fate %s", raw, out["result"], s.CallJournal()[0].Outcome)
		}
	}
}

type interruptedSubject struct {
	*fakeSubject
	server *Server
}

func (s *interruptedSubject) Call(string, json.RawMessage, mcp.Budget, mcp.Window) (mcp.Answer, error) {
	if err := s.server.Close(); err != nil {
		return mcp.Answer{}, err
	}
	return mcp.Answer{Faulted: true}, nil
}
func TestServerShutdownPreservesForwarded(t *testing.T) {
	f := &interruptedSubject{fakeSubject: &fakeSubject{}}
	s := fixture(t, f.fakeSubject, "")
	s.subject = f
	f.server = s
	raw, err := s.respond("connection_1", []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo"}}`))
	var withheld *WithheldError
	if !errors.As(err, &withheld) || raw != nil {
		t.Fatalf("shutdown reply=%s error=%v", raw, err)
	}
	if got := s.CallJournal()[0].Outcome; got != "forwarded" {
		t.Fatalf("shutdown fate = %s want forwarded", got)
	}
}
