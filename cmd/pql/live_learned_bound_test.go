package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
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
	if m.ScanValuesOutsideText("AKIA"+"0000000000004096", nil) {
		t.Fatal("body shape past bound was learned")
	}
	if got := m.Live("414b4941" + strings.Repeat("30", 12) + "34303935"); got != strings.Repeat("*", 40) {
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
	if err := store.Observe(&relaywire.Fault{Cause: "recording_bound"}); err != nil {
		t.Fatal(err)
	}
	f := &relaywire.Exchange{Invocation: "one", Position: 1, Class: "answered", Request: learnedJSON(t, map[string]any{"method": "GET", "target": "items", "body": []byte("new-request")}), Response: learnedJSON(t, map[string]any{"status": 200, "body": []byte("new-response")}), Attribution: []byte(`{"closed":"completed"}`), Timing: []byte(`{"start":1,"end":2}`)}
	if err = s.Observe(f); err != nil {
		t.Fatal(err)
	}
	if len(s.exchanges) != 0 {
		t.Fatalf("raw invocation bodies retained after bound: %v", s.exchanges)
	}
}

func TestLiveRefusalCrossingReturnsLearnedEnd(t *testing.T) {
	m := livemask.New(nil, nil)
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: m})
	if err != nil {
		t.Fatal(err)
	}
	s := &liveCommandSource{store: store, exchanges: map[string][]observe.Exchange{}}
	for i := 0; i < 4095; i++ {
		m.AddValue(fmt.Sprintf("value-%08d", i))
	}
	f := &relaywire.Refusal{Record: learnedJSON(t, map[string]any{"invocation": "", "rule": "QL29", "status": 400, "incomplete": false, "truncated": false, "request": map[string]any{"method": "GET", "target": "/items", "headers": map[string][]string{"Authorization": {"crossing-refusal"}}, "body": []byte{}}})}
	if err := s.Observe(f); err != nil {
		t.Fatal(err)
	}
	var end *livecapture.LearnedBoundEnd
	if err := s.Refusal(f, livecapture.RelayRefusalContext{}); !errors.As(err, &end) {
		t.Fatalf("Refusal: %v", err)
	}
}

func TestRecordingBoundDecidesLaterInvocations(t *testing.T) {
	m := livemask.New(nil, nil)
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: m})
	if err != nil {
		t.Fatal(err)
	}
	s := &liveCommandSource{store: store}
	for i, id := range []string{"running", "later"} {
		if i == 0 {
			if err := store.Observe(&relaywire.Fault{Cause: "recording_bound"}); err != nil {
				t.Fatal(err)
			}
		}
		run := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: 1}}}
		s.applyRelayInputs(run.Live, id)
		ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"probe": "bare"}}
		got := decide.InvocationOutcome(ch, observe.Controls{}, run)
		if got.Outcome != decide.NotObserved || got.Reason != "harness_fault" || got.Cause != "recording_bound" {
			t.Fatalf("%s: %+v", id, got)
		}
	}
}

func TestFrameFlushPreservesStreamPrefix(t *testing.T) {
	for _, known := range []bool{false, true} {
		t.Run(fmt.Sprint(known), func(t *testing.T) {
			const value = "response-issued-value-123456789"
			m := livemask.New(nil, []string{strings.Repeat("v", 40)})
			if known {
				m.AddValue(value)
			}
			store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: m, Response: livemask.HeaderPolicy{ResponseCredentials: []string{"X-Issued"}}})
			if err != nil {
				t.Fatal(err)
			}
			rm := record.NewMasker(nil, nil)
			rm.SetLive(m)
			var out bytes.Buffer
			w := rm.Writer(&out)
			if _, err := w.Write([]byte("diag=" + value[:12])); err != nil {
				t.Fatal(err)
			}
			s := &liveCommandSource{store: store, streamMasker: rm, exchanges: map[string][]observe.Exchange{}}
			frame := &relaywire.Exchange{Invocation: "one", Position: 1, Class: "answered", Request: learnedJSON(t, map[string]any{"method": "GET", "target": "items"}), Response: learnedJSON(t, map[string]any{"status": 200, "headers": map[string][]string{"X-Issued": {value}}}), Attribution: []byte(`{"closed":"completed"}`), Timing: []byte(`{"start":1,"end":2}`)}
			if err := store.OpenInvocation("one", livecapture.RelayRefusalContext{Key: []byte(`{"kind":"probe","family":"bare","probe":null,"words":[],"occurrence":1}`)}); err != nil {
				t.Fatal(err)
			}
			if err := s.Observe(frame); err != nil {
				t.Fatal(err)
			}
			if out.Len() != 0 {
				t.Fatalf("frame released unfinished prefix: %q", out.String())
			}
			if _, err := w.Write([]byte(value[12:] + "\n")); err != nil {
				t.Fatal(err)
			}
			if err := w.Flush(); err != nil {
				t.Fatal(err)
			}
			if got, want := out.String(), "diag="+strings.Repeat("*", len(value))+"\n"; got != want {
				t.Fatalf("stream %q want %q", got, want)
			}
		})
	}
}

type streamFailWriter struct{}

func (streamFailWriter) Write([]byte) (int, error) { return 0, errors.New("synthetic stream failure") }
func TestFrameFlushDoesNotReturnStreamFailure(t *testing.T) {
	m := livemask.New(nil, nil)
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: m})
	if err != nil {
		t.Fatal(err)
	}
	rm := record.NewMasker(nil, nil)
	rm.SetLive(m)
	w := rm.Writer(streamFailWriter{})
	if _, err := w.Write([]byte("diagnostic\n")); err == nil {
		t.Fatal("writer did not fail")
	}
	s := &liveCommandSource{store: store, streamMasker: rm, exchanges: map[string][]observe.Exchange{}}
	if err := s.Observe(&relaywire.Refusal{Record: learnedJSON(t, map[string]any{"rule": "QL29", "status": 400, "request": map[string]any{"method": "GET", "target": "/", "headers": map[string][]string{"Authorization": {"new-frame-value"}}, "body": []byte{}}})}); err != nil {
		t.Fatalf("own stream error became relay fault: %v", err)
	}
	if store.Inputs().AnyRelayFault {
		t.Fatal("own stream error recorded as relay fault")
	}
	if err := w.Flush(); err == nil {
		t.Fatal("writer forgot own failure")
	}
}

func TestLivePlacedDecision(t *testing.T) {
	config := relaywire.Config{Credentials: []relaywire.Credential{{Env: "SYNTH_VALUE", Values: []string{"placed-value"}}, {Env: "SYNTH_EMPTY"}}}
	for _, row := range []struct {
		name, state, family string
		needed, want        bool
	}{
		{"supplied", "supplied", "bare", true, true}, {"none", "none", "bare", true, false}, {"not-needed", "supplied", "bare", false, false}, {"discovery", "supplied", "discovery", true, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			key := observe.Key{"family": row.family}
			spec := observe.Spec{NeedsCredential: row.needed}
			in := observe.LiveInput{Credentials: row.state}
			want := map[string]string{}
			if row.want {
				want["SYNTH_VALUE"] = "placed-value"
			}
			if got := livePlaced(config, key, spec, in); !reflect.DeepEqual(got, want) {
				t.Fatalf("placed=%v want=%v", got, want)
			}
			if liveNeedsCredential(key, spec, in) != row.want {
				t.Fatal("process placement diverged")
			}
		})
	}
}
