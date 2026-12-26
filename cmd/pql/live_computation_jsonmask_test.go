package main

import (
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"testing"
)

// QL23, QL45: a live computation reads text masks alone.
func TestLiveComputationKeepsTextMasksForJSON(t *testing.T) {
	m := livemask.New([]livemask.Credential{{Value: "12345678", Secret: true}}, nil)
	m.Collect(livemask.Text{Raw: `[-12345678.5]`, Body: true})
	s := &liveCommandSource{p: grade.Planned{}, streamMasker: record.NewMasker(nil, nil)}
	s.streamMasker.SetLive(m)
	reads := []observe.Invocation{{Key: observe.Key{"step": "own"}, Run: observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Position: 1, Method: "POST", Path: "/", Class: "answered", Status: 200, RequestBody: []byte(`[-12345678.5]`), ResponseBody: []byte(`[12345678]`)}}}}}}
	got, err := s.computationFeed(reads)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"class":"answered","closed":null,"position":1,"request":{"body":"[-pqlmasked00000001.5]","method":"POST","path":"","query":[]},"response":{"body":"[pqlmasked00000001]","status":200},"step":"own"}` + "\n"
	if string(got) != want {
		t.Fatalf("got %s want %s", got, want)
	}
	if r := m.Finalize(); r.Texts[0] != `[2000000000]` {
		t.Fatal("recording did not use a number mask", r.Texts)
	}
}
