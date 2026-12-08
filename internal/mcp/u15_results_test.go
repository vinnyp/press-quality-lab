package mcp

import (
	"bytes"
	"testing"
	"time"
)

func TestResultsAcrossPages(t *testing.T) {
	earlier := Answer{Results: []Stream{{Bytes: []byte(`{"first":true}`)}}}
	later := Answer{Results: []Stream{{Bytes: []byte(`{"last":true}`)}}}
	prependEvidence(&later, earlier)
	if len(later.Results) != 2 || !bytes.Equal(later.Results[0].Bytes, []byte(`{"first":true}`)) || !bytes.Equal(later.Results[1].Bytes, []byte(`{"last":true}`)) {
		t.Fatalf("results %+v", later.Results)
	}
}

func TestResultsFromListing(t *testing.T) {
	c := wire(t, "2026-07-28", []wireStep{
		{"tools/list", "2026-07-28", `{"jsonrpc":"2.0","id":1,"result":{"tools":[],"nextCursor":"next","opaque":"first"}}`},
		{"tools/list", "2026-07-28", `{"jsonrpc":"2.0","id":2,"result":{"tools":[],"opaque":"last"}}`},
	})
	c.startClock = time.Now()
	_, answer, err := c.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(answer.Results) != 2 || string(answer.Results[0].Bytes) != `{"tools":[],"nextCursor":"next","opaque":"first"}` || string(answer.Results[1].Bytes) != `{"tools":[],"opaque":"last"}` {
		t.Fatalf("results %+v", answer.Results)
	}
}

func TestErrorResultFromListing(t *testing.T) {
	c := wire(t, "2026-07-28", []wireStep{{"tools/list", "2026-07-28", `{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"supplied"}}`}})
	c.startClock = time.Now()
	_, answer, err := c.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(answer.Results) != 1 || string(answer.Results[0].Bytes) != `{"code":-32602,"message":"supplied"}` {
		t.Fatalf("results %+v", answer.Results)
	}
}
