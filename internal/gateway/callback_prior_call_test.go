package gateway

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/mcp"
)

func TestGatewayWithheldWindowKeepsEarlierCall(t *testing.T) {
	f := &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[]}`)}}
	s := fixture(t, f, "")
	s.subject = callbackSubject{f}
	_, _, stream := callbackStream(t, "echo")
	if err := s.Serve("c", stream); err != nil {
		t.Fatal(err)
	}
	before := s.CallJournal()
	if len(before) != 1 || before[0].Order != 1 || before[0].Outcome != "forwarded" {
		t.Fatalf("positive control: %+v", before)
	}
	s.config.Window = func(string) mcp.Window { return withheldWindow{&WithheldError{}} }
	_, out, stream := callbackStream(t, "echo")
	requireWithheld(t, s.Serve("c", stream))
	if !reflect.DeepEqual(s.CallJournal(), before) || len(f.calls) != 1 || s.counts["echo"] != 1 || s.forwarded != 1 || out.Len() != 0 {
		t.Fatalf("withheld call changed earlier state: %+v", s.CallJournal())
	}
	s.config.Window = nil
	_, _, stream = callbackStream(t, "echo")
	if err := s.Serve("c", stream); err != nil {
		t.Fatal(err)
	}
	after := s.CallJournal()
	if len(after) != 2 || !reflect.DeepEqual(after[0], before[0]) || after[1].Order != 2 || after[1].Outcome != "forwarded" || len(f.calls) != 2 {
		t.Fatalf("next call lost order or cap: %+v", after)
	}
}
