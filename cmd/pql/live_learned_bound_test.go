package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func learnedJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestLiveLearnedBoundEndsBeforeNextInvocation(t *testing.T) {
	m := livemask.New(nil, nil)
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: m})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.OpenInvocation("one", livecapture.RelayRefusalContext{Key: []byte(`{"kind":"probe","family":"bare","probe":null,"words":[],"occurrence":1}`)}); err != nil {
		t.Fatal(err)
	}
	s := &liveCommandSource{store: store, exchanges: map[string][]observe.Exchange{}}
	var body strings.Builder
	for i := 0; i < 4097; i++ {
		fmt.Fprintf(&body, "AKIA%016d ", i)
	}
	if err = s.Observe(&relaywire.ExchangeOpen{Invocation: "one", Position: 1}); err != nil {
		t.Fatal(err)
	}
	f := &relaywire.Exchange{Invocation: "one", Position: 1, Class: "answered", Request: learnedJSON(t, map[string]any{"method": "GET", "target": "items", "body": []byte{}}), Response: learnedJSON(t, map[string]any{"status": 200, "body": []byte(body.String())}), Attribution: []byte(`{"closed":"completed"}`)}
	err = s.Observe(f)
	var end *livecapture.LearnedBoundEnd
	if !errors.As(err, &end) {
		t.Fatalf("Observe: %v", err)
	}
	// No relay installed: a later invocation must return the end before accessing it.
	if _, err = s.Invoke(observe.Key{}, observe.Spec{}, observe.LiveInput{}); !errors.As(err, &end) {
		t.Fatalf("later invocation: %v", err)
	}
	// A raw shape echo would discover itself and hide incomplete frame learning.
	if !m.ScanValuesOutsideText("AKIA"+"0000000000004096", nil) {
		t.Fatal("crossing frame's last value was not learned")
	}
	if got := m.Live("414b4941" + strings.Repeat("30", 12) + "34303936"); got != strings.Repeat("*", 40) {
		t.Fatalf("encoded last shape leaked: %q", got)
	}
	if got := m.Live("AKIA" + "0000000000004096"); got != "********************" {
		t.Fatal(got)
	}
}

func TestLiveRefusalFloodLearnsUnkeptValue(t *testing.T) {
	m := livemask.New(nil, nil)
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: m})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.OpenInvocation("one", livecapture.RelayRefusalContext{Key: []byte(`{"kind":"probe","family":"bare","probe":null,"words":[],"occurrence":1}`)}); err != nil {
		t.Fatal(err)
	}
	s := &liveCommandSource{store: store, exchanges: map[string][]observe.Exchange{}}
	last := ""
	for i := 0; i < 1002; i++ {
		last = fmt.Sprintf("foreign-refusal-value-%04d", i)
		f := &relaywire.Refusal{Record: learnedJSON(t, map[string]any{"invocation": "", "rule": "QL29", "status": 400, "incomplete": false, "truncated": false, "request": map[string]any{"method": "GET", "target": "/items", "headers": map[string][]string{"Authorization": {last}}, "body": []byte{}}})}
		if err = s.Observe(f); err != nil {
			t.Fatal(err)
		}
		if err = s.Refusal(f, livecapture.RelayRefusalContext{}); err != nil {
			t.Fatal(err)
		}
	}
	rm := record.NewMasker(nil, nil)
	rm.SetLive(m)
	var out bytes.Buffer
	w := rm.Writer(&out)
	if _, err = w.Write([]byte("stdout witness=" + last)); err != nil {
		t.Fatal(err)
	}
	if err = w.Flush(); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "stdout witness="+strings.Repeat("*", len(last)); got != want {
		t.Fatalf("stdout %q want %q", got, want)
	}
	if err = s.Observe(&relaywire.ExchangeOpen{Invocation: "one", Position: 1}); err != nil {
		t.Fatal(err)
	}
	f := &relaywire.Exchange{Invocation: "one", Position: 1, Class: "answered", Request: learnedJSON(t, map[string]any{"method": "GET", "target": "items", "body": []byte{}}), Response: learnedJSON(t, map[string]any{"status": 200, "body": []byte("echo=" + last)}), Attribution: []byte(`{"closed":"completed"}`), Timing: []byte(`{"start":1,"end":2}`)}
	if err = s.Observe(f); err != nil {
		t.Fatal(err)
	}
	final, err := store.Finalize()
	if err != nil {
		t.Fatal(err)
	}
	if len(final.Exchanges) != 1 || !bytes.Contains(final.Exchanges[0], []byte(`"body":"echo=pqlmasked`)) || bytes.Contains(final.Exchanges[0], []byte(last)) {
		t.Fatalf("response echo: %s", final.Exchanges)
	}
	if final.RefusalsNotKept != 2 {
		t.Fatal(final.RefusalsNotKept)
	}
}

func TestLiveSourceDropsRawBodiesAtRecordingBound(t *testing.T) {
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: livemask.New(nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.OpenInvocation("one", livecapture.RelayRefusalContext{Key: []byte(`{"kind":"probe","family":"bare","probe":null,"words":[],"occurrence":1}`)}); err != nil {
		t.Fatal(err)
	}
	s := &liveCommandSource{store: store, exchanges: map[string][]observe.Exchange{"previous": {{RequestBody: []byte("old-request"), ResponseBody: []byte("old-response")}}}}
	store.AccountFile(1 << 30)
	f := &relaywire.Exchange{Invocation: "one", Position: 1, Class: "answered", Request: learnedJSON(t, map[string]any{"method": "GET", "target": "items", "body": []byte("new-request")}), Response: learnedJSON(t, map[string]any{"status": 200, "body": []byte("new-response")}), Attribution: []byte(`{"closed":"completed"}`), Timing: []byte(`{"start":1,"end":2}`)}
	if err = s.Observe(f); err != nil {
		t.Fatal(err)
	}
	if len(s.exchanges) != 0 {
		t.Fatalf("raw invocation bodies retained after bound: %v", s.exchanges)
	}
}
