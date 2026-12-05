package unconfined

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

type handoffSink struct {
	relayMemory
	all     []relaywire.Frame
	context RelayRefusalContext
	refusal *relaywire.Refusal
}

func (s *handoffSink) Observe(f relaywire.Frame) error { s.all = append(s.all, f); return nil }
func (s *handoffSink) Refusal(f *relaywire.Refusal, c RelayRefusalContext) error {
	s.refusal = f
	s.context = c
	return nil
}
func TestRelayRawHandoffAllFrames(t *testing.T) {
	s := &handoffSink{}
	clock := time.Now()
	c := &RelayClient{sink: s, masker: wrongFrameMask{}, clock: clock, ready: clock, stopping: true, facts: map[string]RelayFacts{}, intervals: map[relayKey]int{}, barriers: map[relayWindow]chan struct{}{{invocation: "one"}: make(chan struct{})}, refusalContexts: map[string]RelayRefusalContext{"one": {Key: refusalKey, TargetPrefix: "/prefix/segment"}}}
	refusal := refusalFixture(t, "one", "GET", "/prefix/segment/test-secret", nil)
	before := bytes.Clone(refusal.Record)
	frames := []relaywire.Frame{&relaywire.ExchangeOpen{Invocation: "one", Position: 1}, &relaywire.Fault{Invocation: "one", Cause: "test-secret"}, &relaywire.EngineResult{ID: "engine", Cause: "test-secret"}, refusal, &relaywire.ExchangeClose{Invocation: "one", Position: 1}, &relaywire.Closed{Invocation: "one"}, &relaywire.Final{}}
	for _, f := range frames {
		if err := c.dispatch(f); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(s.all, frames) || s.refusal != refusal || !bytes.Equal(refusal.Record, before) || !bytes.Equal(s.context.Key, refusalKey) || s.context.TargetPrefix != "/prefix/segment" {
		t.Fatalf("raw handoff frames %d context %+v", len(s.all), s.context)
	}
	if relayFrameAs[*relaywire.Fault](t, frames[1]).Cause != "test-secret" || relayFrameAs[*relaywire.EngineResult](t, frames[2]).Cause != "test-secret" {
		t.Fatal("diagnostic masking reached evidence")
	}
}

type blockedDiagnostic struct{ entered, release chan struct{} }

func (m blockedDiagnostic) Text(p []byte) []byte {
	close(m.entered)
	<-m.release
	return bytes.Repeat([]byte("*"), len(p))
}
func TestRelayClosedDiagnosticDoesNotBlockBudget(t *testing.T) {
	m := blockedDiagnostic{make(chan struct{}), make(chan struct{})}
	c := &RelayClient{sink: &relayMemory{}, masker: m, barriers: map[relayWindow]chan struct{}{{invocation: "one"}: make(chan struct{})}}
	done := make(chan error, 1)
	go func() { done <- c.dispatch(&relaywire.Closed{Invocation: "one", Error: "test-secret"}) }()
	<-m.entered
	snapshot := make(chan error, 1)
	go func() { _, err := (relayBudget{client: c}).Snapshot(); snapshot <- err }()
	select {
	case err := <-snapshot:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(time.Second):
		t.Error("diagnostic masking blocked the budget state lock")
	}
	close(m.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	fault, ok := c.barrierError(relayWindow{invocation: "one"}).(*RelayInvocationFault)
	if !ok || fault.Cause != "***********" {
		t.Fatalf("diagnostic %v", fault)
	}
}

type factsHandoffSink struct {
	relayMemory
	client                 *RelayClient
	openSeen, exchangeSeen bool
}

func (s *factsHandoffSink) Observe(f relaywire.Frame) error {
	snapshot, err := (relayBudget{client: s.client, id: "one"}).Snapshot()
	if err != nil {
		return err
	}
	switch f.(type) {
	case *relaywire.ExchangeOpen:
		if len(snapshot.Outstanding) != 1 || snapshot.Outstanding[0].Start != time.Second+2 {
			return fmt.Errorf("opening not applied before callback")
		}
		s.openSeen = true
	case *relaywire.Exchange:
		if snapshot.Calls != 1 || len(snapshot.RetryAfter) != 1 || snapshot.RetryAfter[0].Start != time.Second+5 {
			return fmt.Errorf("exchange not applied before callback")
		}
		s.exchangeSeen = true
	}
	return s.relayMemory.Observe(f)
}
func TestRelayBudgetFactsBeforeRawCallback(t *testing.T) {
	clock := time.Now()
	c := &RelayClient{clock: clock, ready: clock.Add(time.Second), facts: map[string]RelayFacts{}, intervals: map[relayKey]int{}}
	s := &factsHandoffSink{client: c}
	c.sink = s
	if err := c.dispatch(&relaywire.ExchangeOpen{Invocation: "one", Position: 1, OffsetNanoseconds: 2}); err != nil {
		t.Fatal(err)
	}
	f := &relaywire.Exchange{Invocation: "one", Position: 1, Class: "answered", Timing: []byte(`{"start":2,"end":5,"own":1}`), Response: []byte(`{"status":200}`)}
	before := bytes.Clone(f.Timing)
	if err := c.dispatch(f); err != nil {
		t.Fatal(err)
	}
	if !s.openSeen || !s.exchangeSeen || !bytes.Equal(f.Timing, before) {
		t.Fatalf("facts %v %v raw timing %s", s.openSeen, s.exchangeSeen, f.Timing)
	}
}
