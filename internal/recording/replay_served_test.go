package recording

import (
	"encoding/json"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestReplayServedResponses(t *testing.T) {
	r := matcherFixture(t, `{"method":"GET","target":"items","body":null}`, `[]`, nil, ReplayInvocation{})
	r.RegisterInvocation(matchObject(t, matchKey), "synthetic-home")
	// Unused recorded responses must never become dependencies.
	target, targetOK := r.invocations["run"].rows[0]["response"].(strictjson.Object)
	if !targetOK {
		t.Fatalf("expected object, got %T", r.invocations["run"].rows[0]["response"])
	}
	target["body"] = `{"n":pqlmasked00000001}`
	target["headers"] = strictjson.Array{strictjson.Array{"Content-Type", "application/json"}}
	r.set.Facts = strictjson.Object{"recording_version": "1"}
	response := askReplay(t, r, "run", "GET", "items", "", nil)
	request := json.RawMessage(`{"method":"GET","target":"items","body":null}`)
	event := &relaywire.Exchange{Invocation: "run", Position: 3, Class: "answered", Request: request, Response: response.Response, Timing: json.RawMessage(`{"start":19,"end":20}`), Attribution: json.RawMessage(`{"ordinal":2,"replay_match":"match"}`)}
	if err := r.ObserveServed(event); err != nil {
		t.Fatal(err)
	}
	r.Close("run")
	got := r.Served()
	if len(got) != 1 || len(got[0].Exchanges) != 1 {
		t.Fatalf("served=%+v", got)
	}
	x := got[0].Exchanges[0]
	if got[0].Home != "synthetic-home" || !x.Masked || !x.Broken || x.Position != 3 || x.Ordinal != 2 || x.Started != 19 || x.Method != "GET" {
		t.Fatalf("served=%+v exchange=%+v", got, x)
	}
	if !askReplay(t, r, "absent", "GET", "items", "", nil).Unmatched {
		t.Fatal("unmatched request matched")
	}
	if err := r.ObserveServed(&relaywire.Exchange{Invocation: "absent", Class: "unmatched", Request: request, Response: json.RawMessage(`{}`), Timing: json.RawMessage(`{}`), Attribution: json.RawMessage(`{}`)}); err != nil {
		t.Fatal(err)
	}
	if len(r.Served()) != 1 {
		t.Fatal("unmatched response became a dependency")
	}
}

func TestReplayMatchedBodyNotServed(t *testing.T) {
	r := matcherFixture(t, `{"method":"GET","target":"items","body":null}`, `[]`, nil, ReplayInvocation{})
	askReplay(t, r, "run", "GET", "items", "", nil)
	// A matched body can be discarded when the invocation closes before the
	// relay serves it. It is not a response the subject depended on.
	err := r.ObserveServed(&relaywire.Exchange{Invocation: "run", Class: "remote-failed", Request: []byte(`{"method":"GET","target":"items","body":null}`), Response: []byte(`null`), Timing: []byte(`{"start":1}`), Attribution: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	got := r.Served()
	if len(got) != 1 || len(got[0].Exchanges) != 0 {
		t.Fatalf("unserved response retained: %+v", got)
	}
}

func TestReplayIdenticalBodiesKeepTheirProvenance(t *testing.T) {
	r := matcherFixture(t, `{"method":"GET","target":"items","body":null}`, `[]`, nil, ReplayInvocation{})
	r.set.Facts = strictjson.Object{"recording_version": "2"}
	for i, row := range r.invocations["run"].rows {
		target, targetOK := row["response"].(strictjson.Object)
		if !targetOK {
			t.Fatalf("expected object, got %T", row["response"])
		}
		target["body"] = "pqlmasked00000001"
		target["status"] = strictjson.Number("200")
		row["masks"] = strictjson.Object{"response_body": strictjson.Array{}}
		if i == 0 {
			row["masks"] = strictjson.Object{"response_body": strictjson.Array{strictjson.Object{"at": strictjson.Number("0"), "length": strictjson.Number("17")}}}
		}
	}
	payload := []byte(`{"request":{"method":"GET","target":"items","body":null},"credentials":[]}`)
	first, err := r.Match(&relaywire.Match{ID: "first", Invocation: "run", Request: payload})
	if err != nil {
		t.Fatal(err)
	}
	second, err := r.Match(&relaywire.Match{ID: "second", Invocation: "run", Request: payload})
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range []struct {
		id       string
		response []byte
		position int64
	}{{"second", second.Response, 2}, {"first", first.Response, 1}} {
		attr := []byte(`{"replay_match":"` + event.id + `"}`)
		if err := r.ObserveServed(&relaywire.Exchange{Invocation: "run", Position: event.position, Class: "answered", Request: []byte(`{"method":"GET","target":"items","body":null}`), Response: event.response, Timing: []byte(`{"start":1}`), Attribution: attr}); err != nil {
			t.Fatal(err)
		}
	}
	got := r.Served()[0].Exchanges
	if len(got) != 2 || got[0].Masked || !got[1].Masked {
		t.Fatalf("completion order changed provenance: %+v", got)
	}
}

func TestReplayServedChainPositions(t *testing.T) {
	r := matcherFixture(t, `{"method":"GET","target":"items","body":null}`, `[]`, nil, ReplayInvocation{})
	response := askReplay(t, r, "run", "GET", "items", "", nil)
	if err := r.ObserveServed(&relaywire.Exchange{Invocation: "run", Position: 3, Class: "answered", Request: []byte(`{"method":"GET","target":"items","body":null}`), Response: response.Response, Timing: []byte(`{"start":1}`), Attribution: []byte(`{"replay_match":"match"}`)}); err != nil {
		t.Fatal(err)
	}
	if err := r.PositionServed(matchObject(t, matchKey), [][2]int{{1, 2}}); err != nil {
		t.Fatal(err)
	}
	x := r.Served()[0].Exchanges[0]
	if x.Position != 1 || x.Ordinal != 2 {
		t.Fatalf("arrival ordinal used as chain position: %+v", x)
	}
}
