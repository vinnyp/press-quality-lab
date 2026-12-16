package relay

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestToolCloseWaitsForLifetimeReport(t *testing.T) {
	arrived, release := make(chan struct{}), make(chan struct{})
	h, sink := steeringRelay(t, func(r *http.Request) (*http.Response, error) {
		close(arrived)
		select {
		case <-release:
			return okResponse(r), nil
		case <-r.Context().Done():
			return nil, context.Canceled
		}
	})
	requestDone := make(chan struct{})
	go func() { defer close(requestDone); request(h, "/"+testPrefix+"/"+testSegment+"/items") }()
	<-arrived
	if err := h.Open(Invocation{ID: "call", Segment: testSegment, Server: "subject", SteeringTool: true, CallLimit: 1}); err != nil {
		t.Fatal(err)
	}
	closed := make(chan error, 1)
	go func() { closed <- h.Close("call", testSegment) }()
	select {
	case err := <-closed:
		close(release)
		<-requestDone
		t.Fatalf("call barrier passed before lifetime report: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	<-requestDone
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.ex) != 1 || sink.ex[0].Invocation != "lifetime" {
		t.Fatalf("lifetime report missing at barrier: %+v", sink.ex)
	}
}

func TestToolCloseIgnoresLaterLifetimeRequest(t *testing.T) {
	before, after := make(chan struct{}), make(chan struct{})
	releaseBefore, releaseAfter := make(chan struct{}), make(chan struct{})
	h, _ := steeringRelay(t, func(r *http.Request) (*http.Response, error) {
		entered, release := before, releaseBefore
		if r.URL.Path == "/after" {
			entered, release = after, releaseAfter
		}
		close(entered)
		select {
		case <-release:
			return okResponse(r), nil
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
	})
	firstDone, lastDone := make(chan struct{}), make(chan struct{})
	go func() { defer close(firstDone); request(h, "/"+testPrefix+"/"+testSegment+"/before") }()
	<-before
	if err := h.Open(Invocation{ID: "call", Segment: testSegment, Server: "subject", SteeringTool: true, CallLimit: 1}); err != nil {
		t.Fatal(err)
	}
	closed := make(chan error, 1)
	go func() { closed <- h.Close("call", testSegment) }()
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		h.mu.Lock()
		restored := h.segments[testSegment].inv.ID == "lifetime"
		h.mu.Unlock()
		if restored {
			break
		}
		select {
		case <-tick.C:
		case <-deadline.C:
			close(releaseBefore)
			close(releaseAfter)
			<-firstDone
			t.Fatal("tool window did not return to lifetime")
		}
	}
	go func() { defer close(lastDone); request(h, "/"+testPrefix+"/"+testSegment+"/after") }()
	<-after
	close(releaseBefore)
	<-firstDone
	var closeErr error
	waited := false
	select {
	case closeErr = <-closed:
	case <-time.After(10 * time.Second):
		waited = true
	}
	close(releaseAfter)
	<-lastDone
	if waited {
		closeErr = <-closed
		t.Error("call barrier waited for a lifetime request begun after the result")
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
}
