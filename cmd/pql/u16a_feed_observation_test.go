package main

import (
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"reflect"
	"testing"
)

func TestU16aFeedPreservesRelayQuery(t *testing.T) {
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: livemask.New(nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.OpenInvocation("one", livecapture.RelayRefusalContext{Key: []byte(`{"kind":"probe","family":"bare","probe":null,"words":[],"occurrence":1}`)}); err != nil {
		t.Fatal(err)
	}
	s := &liveCommandSource{store: store, exchanges: map[string][]observe.Exchange{}}
	if err := s.Observe(&relaywire.ExchangeOpen{Invocation: "one", Position: 1}); err != nil {
		t.Fatal(err)
	}
	frame := &relaywire.Exchange{Invocation: "one", Position: 1, Class: "answered", Request: learnedJSON(t, map[string]any{"method": "GET", "target": "/raw%2fpath?z=first&a=space%20value&z=last&plus=a+b", "body": []byte{}}), Response: learnedJSON(t, map[string]any{"status": 200, "body": []byte{}}), Attribution: []byte(`{"closed":"completed"}`), Timing: []byte(`{"start":1,"end":2}`)}
	if err := s.Observe(frame); err != nil {
		t.Fatal(err)
	}
	xs := s.exchanges["one"]
	if len(xs) != 1 || xs[0].Path != "/raw%2fpath" || xs[0].Closed != "completed" || !reflect.DeepEqual(xs[0].Query, [][2]string{{"z", "first"}, {"a", "space value"}, {"z", "last"}, {"plus", "a+b"}}) {
		t.Fatalf("exchanges %+v", xs)
	}
}

func TestU16aReplayFeedPerGrade(t *testing.T) {
	s := &liveCommandSource{replaySet: &recording.ReplaySet{Facts: strictjson.Object{"per_grade": strictjson.Array{strictjson.Object{"value": "recorded-grade"}}}}}
	raw, err := s.computationFeed([]observe.Invocation{{Key: observe.Key{"step": "own"}, Run: observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Position: 1, Method: "GET", Path: "/", Class: "answered", Status: 200, ResponseBody: []byte("recorded-grade")}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"class":"answered","closed":null,"position":1,"request":{"body":null,"method":"GET","path":"","query":[]},"response":{"body":"{PER_GRADE}","status":200},"step":"own"}` + "\n"
	if string(raw) != want {
		t.Fatalf("got %s want %s", raw, want)
	}
}

func TestU16aFeedEmptyQuery(t *testing.T) {
	for _, name := range []string{"NoCredential", "HeaderCredential"} {
		t.Run(name, func(t *testing.T) {
			credentials := plan.Array{}
			if name == "HeaderCredential" {
				credentials = append(credentials, plan.Object{"location": plan.Object{"header": "X-Supplied"}})
			}
			s := &liveCommandSource{p: grade.Planned{Subject: subject.File{"live": plan.Object{"credentials": credentials}}}}
			raw, err := s.computationFeed([]observe.Invocation{{Key: observe.Key{"step": "own"}, Run: observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Position: 1, Method: "GET", Query: [][2]string{{"", "value"}}, Class: "answered", Status: 200}}}}}})
			if err != nil {
				t.Fatal(err)
			}
			want := `{"class":"answered","closed":null,"position":1,"request":{"body":null,"method":"GET","path":"","query":[["","value"]]},"response":{"body":null,"status":200},"step":"own"}` + "\n"
			if string(raw) != want {
				t.Fatalf("got %s want %s", raw, want)
			}
		})
	}
}
