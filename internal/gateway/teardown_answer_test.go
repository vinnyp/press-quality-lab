package gateway

import (
	"errors"
	"testing"
)

func TestServerTeardownWithholdsMissingAnswer(t *testing.T) {
	for _, name := range []string{"clean", "close_error"} {
		t.Run(name, func(t *testing.T) {
			fault := errors.New("synthetic subject close failure")
			f := &interruptedSubject{fakeSubject: &fakeSubject{}}
			if name == "close_error" {
				f.closeErr = fault
			}
			s := fixture(t, f.fakeSubject, "")
			s.subject = f
			f.server = s
			raw, err := s.respond("connection_1", []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{}}}`))
			var withheld *WithheldError
			if raw != nil || !errors.As(err, &withheld) || errors.Is(err, fault) != (name == "close_error") {
				t.Fatalf("response=%s error=%v", raw, err)
			}
			journal := s.CallJournal()
			if len(journal) != 1 || journal[0].Order != 1 || journal[0].Outcome != "forwarded" || string(journal[0].Arguments) != "{}" || len(journal[0].Result) != 0 || len(journal[0].RPCError) != 0 || s.counts["echo"] != 1 || s.forwarded != 1 {
				t.Fatalf("teardown lost call evidence: %+v counts=%v total=%d", journal, s.counts, s.forwarded)
			}
		})
	}
}
