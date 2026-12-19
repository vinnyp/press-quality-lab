package gateway

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/mcp"
)

// The gateway's own subject client reads a call's reply up to 16 MiB.
func TestSteeringSubjectOptionsReadSixteenMiB(t *testing.T) {
	got := steeringSubjectOptions(mcp.Options{Revision: "2026-07-28"})
	if got.ToolReplyBound != 16*mcp.MessageBound || got.Revision != "2026-07-28" {
		t.Fatalf("options = %+v", got)
	}
}

// A masked content array is over result_bytes by its canonical bytes alone: an
// error response is too_large just past the bound and forwarded at it, and a
// forwarded result over it stays too_large (LS21).
func TestServerResultBytesBoundary(t *testing.T) {
	const wrap = len(`[{"text":"","type":"text"}]`)
	for _, row := range []struct {
		name, kind string
		over       bool
	}{
		{"ErrorAt", "rpc_error", false},
		{"ErrorOver", "rpc_error", true},
		{"ResultAt", "result", false},
		{"ResultOver", "result", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			const bound = 4096
			n := bound - wrap
			if row.over {
				n++
			}
			message := strings.Repeat("m", n)
			answer := mcp.Answer{Kind: row.kind}
			content := `[{"type":"text","text":"` + message + `"}]`
			if row.kind == "rpc_error" {
				answer.Error = json.RawMessage(`{"code":-32000,"message":"` + message + `"}`)
			} else {
				answer.Result = json.RawMessage(`{"content":` + content + `}`)
			}
			s := fixture(t, &fakeSubject{answer: answer}, "")
			s.config.ResultBytes = bound
			out := request(t, s, "1", "tools/call", `{"name":"echo"}`)
			records := s.CallJournal()
			if len(records) != 1 {
				t.Fatalf("journal = %+v", records)
			}
			if row.over {
				if records[0].Outcome != OutcomeTooLarge || string(out["result"]) != `{"content":[{"text":"large","type":"text"}],"isError":true}` {
					t.Fatalf("over: outcome %q result %.80s", records[0].Outcome, out["result"])
				}
				return
			}
			wantTail := ``
			if row.kind == "rpc_error" {
				wantTail = `,"isError":true`
			}
			want := `{"content":[{"text":"` + message + `","type":"text"}]` + wantTail + `}`
			if records[0].Outcome != OutcomeForwarded || string(out["result"]) != want {
				t.Fatalf("at: outcome %q result %.80s", records[0].Outcome, out["result"])
			}
		})
	}
}

// A reply cut at the read bound keeps no subject error response, so it is
// too_large with no RPC error (its result is the gateway's own text; cmd/pql derives
// SubjectError only from a forwarded error result or an RPC error): the decision code counts it as subject_faulted only
// (TestTrialOversizedErrorCounting in internal/steering holds the counting).
func TestServerCutReplyKeepsNoSubjectError(t *testing.T) {
	s := fixture(t, &fakeSubject{answer: mcp.Answer{Cut: true, Message: []byte("{")}}, "")
	out := request(t, s, "1", "tools/call", `{"name":"echo"}`)
	records := s.CallJournal()
	if len(records) != 1 || records[0].Outcome != OutcomeTooLarge || len(records[0].RPCError) != 0 {
		t.Fatalf("journal = %+v", records)
	}
	if string(out["result"]) != `{"content":[{"text":"large","type":"text"}],"isError":true}` {
		t.Fatalf("result = %s", out["result"])
	}
}

// StartServer, not only steeringSubjectOptions, gives the subject client the
// steering reply bound: an error reply of about 1 MiB plus its envelope from a
// real subject is read whole, so it is too_large with its RPC error kept, where the QL48 cut would
// keep none (E-21).
func TestStartServerReadsOverMessageBoundErrorReply(t *testing.T) {
	s := startProcessServer(t)
	out := request(t, s, "1", "tools/call", `{"name":"echo","arguments":{"rpc_error":true,"oversize":true}}`)
	records := s.CallJournal()
	if len(records) != 1 || records[0].Outcome != OutcomeTooLarge || len(records[0].RPCError) == 0 {
		if len(records) != 1 {
			t.Fatalf("journal length %d", len(records))
		}
		t.Fatalf("outcome %q RPC error bytes %d", records[0].Outcome, len(records[0].RPCError))
	}
	if string(out["result"]) != `{"content":[{"text":"large","type":"text"}],"isError":true}` {
		t.Fatalf("result = %.80s", out["result"])
	}
}
