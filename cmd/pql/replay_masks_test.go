package main

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestReplayMaskServedMetadata(t *testing.T) {
	key := plan.ProbeKey("byte_bound", nil, plan.Array{"list"}, 1)
	digest, err := jcs.Digest(key)
	if err != nil {
		t.Fatal(err)
	}
	set := &recording.ReplaySet{Facts: strictjson.Object{"recording_version": "2"}, Exchanges: map[string][]strictjson.Object{digest: {{"key": key, "request": strictjson.Object{"method": "GET", "target": "items", "body": nil}, "response": strictjson.Object{"status": strictjson.Number("200"), "headers": strictjson.Array{}, "body": "2000000000"}, "class": "answered", "closed": "completed", "masks": strictjson.Object{"response_body": strictjson.Array{strictjson.Object{"at": strictjson.Number("0"), "length": strictjson.Number("10"), "value": strictjson.Number("1")}}}}}}}
	r, err := recording.NewReplayer(set, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.RegisterInvocation(key, "synthetic-home")
	if err := r.Open("run", recording.ReplayInvocation{Key: key}); err != nil {
		t.Fatal(err)
	}
	response, err := r.Match(&relaywire.Match{ID: "request", Invocation: "run", Request: []byte(`{"request":{"method":"GET","target":"items","body":null},"credentials":[]}`)})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.ObserveServed(&relaywire.Exchange{Invocation: "run", Position: 4, Class: "answered", Request: []byte(`{"method":"GET","target":"items","body":null}`), Response: response.Response, Timing: []byte(`{"start":12}`), Attribution: []byte(`{"ordinal":2}`)}); err != nil {
		t.Fatal(err)
	}
	source := &liveCommandSource{replay: r}
	got := source.replayServedResponses()
	if len(got) != 1 || len(got[0].Exchanges) != 1 {
		t.Fatalf("served=%+v", got)
	}
	x := got[0].Exchanges[0]
	want := `{"key":{"family":"byte_bound","kind":"probe","occurrence":1,"probe":null,"words":["list"]},"method":"GET","ordinal":2,"position":4}`
	if x.Name != want || !x.Masked || x.Broken || x.Started != 12 || got[0].Home != "synthetic-home" {
		t.Fatalf("got=%+v x=%+v", got, x)
	}
}
