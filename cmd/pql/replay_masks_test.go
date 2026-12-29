package main

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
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
	if err := r.ObserveServed(&relaywire.Exchange{Invocation: "run", Position: 4, Class: "answered", Request: []byte(`{"method":"GET","target":"items","body":null}`), Response: response.Response, Timing: []byte(`{"start":12}`), Attribution: []byte(`{"ordinal":2,"replay_match":"request"}`)}); err != nil {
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

func TestReplayMaskServedAvailability(t *testing.T) {
	if got := (&liveCommandSource{}).replayServedResponses(); got != nil {
		t.Fatalf("unavailable=%v", got)
	}
	r, err := recording.NewReplayer(&recording.ReplaySet{Facts: strictjson.Object{}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := (&liveCommandSource{replay: r}).replayServedResponses(); got == nil || len(got) != 0 {
		t.Fatalf("available empty collection=%v", got)
	}
}

func TestReplayMaskPositionFault(t *testing.T) {
	key := observe.Key(plan.ProbeKey("byte_bound", nil, nil, 1))
	r, err := recording.NewReplayer(&recording.ReplaySet{Facts: strictjson.Object{}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.RegisterInvocation(strictjson.Object(key), "synthetic-home")
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: livemask.Replay(nil)})
	if err != nil {
		t.Fatal(err)
	}
	source := &liveCommandSource{replay: r, store: store}
	err = source.positionReplayServed(key, observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Position: 1, Ordinal: 1}}}})
	var fault *relaywire.ClientFault
	if !errors.As(err, &fault) || !fault.RelayEnded() || fault.Error() != "relay_fault" || fault.Err == nil || len(fault.Running) != 1 {
		t.Fatalf("position fault=%v", err)
	}
	if in := store.Inputs(); !in.RelayFault || !in.AnyRelayFault || in.Complete {
		t.Fatalf("position fault not retained: %+v", in)
	}
	// Refusals have no arrival ordinal; an empty available collection agrees.
	if err := source.positionReplayServed(key, observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Refusal: "QL34"}}}}); err != nil {
		t.Fatal(err)
	}
}

func TestReplayMaskSourceAvailability(t *testing.T) {
	r, err := recording.NewReplayer(&recording.ReplaySet{Facts: strictjson.Object{}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	original := newReplaySource
	t.Cleanup(func() { newReplaySource = original })
	newReplaySource = func(commandOptions, grade.Planned, *throwaway.Workspace, *record.Masker, *unconfined.CheckedRelay, *recording.ReplaySet) (observe.LiveSource, func() error, error) {
		return &liveCommandSource{replay: r}, func() error { return nil }, nil
	}
	var d grade.Dependencies
	prepareLiveDependencies(commandOptions{Mode: "replay"}, &d)
	read := func() *grade.ReplaySet {
		t.Helper()
		set, err := d.ReadReplay(kitpath.Resolve(".", kitpath.Certified)+"/recordings/known-good-get", "http://127.0.0.1:1", "/api")
		if err != nil {
			t.Fatal(err)
		}
		return set
	}
	set := read()
	if got := set.Served(); got != nil {
		t.Fatalf("source not started: %v", got)
	}
	if _, _, err := d.LiveSource(grade.Planned{}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got := set.Served(); got == nil || len(got) != 0 {
		t.Fatalf("source available: %v", got)
	}
	if got := read().Served(); got != nil {
		t.Fatalf("new set retained previous source: %v", got)
	}
}

func TestReplayMaskPositionLearnedBound(t *testing.T) {
	key := observe.Key(plan.ProbeKey("byte_bound", nil, nil, 1))
	r, err := recording.NewReplayer(&recording.ReplaySet{Facts: strictjson.Object{}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Open("run", recording.ReplayInvocation{Key: strictjson.Object(key)}); err != nil {
		t.Fatal(err)
	}
	if err := r.ObserveServed(&relaywire.Exchange{Invocation: "run", Class: "unmatched", Position: 1}); err != nil {
		t.Fatal(err)
	}
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: livemask.Replay(nil)})
	if err != nil {
		t.Fatal(err)
	}
	store.End(&livecapture.LearnedBoundEnd{})
	source := &liveCommandSource{replay: r, store: store}
	// QL32 removes the raw exchange list at this early end. Its positions are
	// unavailable, rather than evidence of an additional transport failure.
	err = source.positionReplayServed(key, observe.Run{Live: &observe.LiveFacts{}})
	var bound *livecapture.LearnedBoundEnd
	if !errors.As(err, &bound) {
		t.Fatalf("lost recording bound: %v", err)
	}
	if in := store.Inputs(); in.RelayFault || in.AnyRelayFault || !in.LearnedBound || in.Complete {
		t.Fatalf("bound changed to relay fault: %+v", in)
	}
}
