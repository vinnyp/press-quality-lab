package main_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	pql "github.com/vinnyp/press-quality-lab/cmd/pql"
	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

type steeringObservations struct {
	mu        sync.Mutex
	exchanges []relay.Exchange
	refusals  []relay.Refusal
}

func (s *steeringObservations) Exchange(e relay.Exchange) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.exchanges = append(s.exchanges, e)
	return nil
}
func (s *steeringObservations) Refusal(r relay.Refusal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refusals = append(s.refusals, r)
	return nil
}
func (*steeringObservations) Interval(string, int64, bool, time.Duration) error    { return nil }
func (*steeringObservations) OwnInterval(string, int64, bool, time.Duration) error { return nil }
func (*steeringObservations) Fault(string, string) error                           { return nil }

func TestSteeringGatewaySubject(t *testing.T) {
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	workspace, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "work"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := workspace.Remove(); err != nil {
			t.Error(err)
		}
	}()
	copy, err := workspace.StageLive(binary, true, filepath.Dir(binary))
	if err != nil {
		t.Fatal(err)
	}
	home, err := workspace.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	api := fakeapi.Start(t, fixture, false)
	sink := &steeringObservations{}
	process := startSteeringRelay(t, api.URL, sink, []relaywire.Credential{{Env: "LIVE_SUBJECT_API_KEY", Location: "header", Name: "X-API-Key", Values: []string{fixture.Credential.Key}}})
	adapter := process.callbacks()
	var lifetime relaywire.Close
	var pid int
	lifetimeClosed := false
	originalClose := adapter.Close
	adapter.Close = func(ctx context.Context, frame relaywire.Close) error {
		if frame.Invocation == lifetime.Invocation && frame.Segment == lifetime.Segment {
			lifetimeClosed = true
			// pid is zero only when the test failed before reading it; skip, so that failure is not reported twice.
			if pid != 0 {
				exited, err := throwaway.ProcessExited(pid)
				if !errors.Is(err, os.ErrNotExist) && (err != nil || !exited) {
					t.Errorf("LS25: lifetime window closed before subject server stopped: exited=%v err=%v", exited, err)
				}
			}
		}
		return originalClose(ctx, frame)
	}
	server, err := pql.StartSteeringGateway(pql.SteeringGatewayOptions{Subject: mcp.Options{Workspace: workspace, Copy: copy, Args: []string{"mcp"}, Revision: "2025-11-25", Budget: func(elapsed time.Duration) (mcp.Timing, error) {
		return mcp.Timing{Elapsed: elapsed, Deadline: 10 * time.Second, Ceiling: 10 * time.Second, OverBudget: elapsed >= 10*time.Second}, nil
	}}, Environment: unconfined.Settings{Home: home, BaseName: "LIVE_SUBJECT_BASE_URL", NeedsCredential: true, Credentials: map[string]string{"LIVE_SUBJECT_API_KEY": fixture.Credential.Key}, Declared: map[string]string{"LIVE_SUBJECT_STEERING": `{}`}}, Relay: adapter, CallsPerStart: 1, ToolCalls: map[string]int{"write_item": 1}, Server: gateway.ServerConfig{FrameBytes: 1 << 20, ResultBytes: 1 << 20, MaxResultSizeChars: 4096, CallBound: 10 * time.Second, Forwarded: map[string]int{"write_item": 1}, RefusalText: "unavailable", SubjectGoneText: "gone", SubjectFaultedText: "faulted", PastBoundText: "past bound", ResultTooLargeText: "too large", MethodNotFoundText: "unknown method", InvalidRequestText: "invalid", ServerInfo: json.RawMessage(`{"name":"service","version":"1"}`), Masker: livemask.New(nil, nil)}})
	if err != nil {
		t.Fatal(err)
	}
	closeServer := sync.OnceValue(server.Close)
	defer func() {
		if err := closeServer(); err != nil {
			t.Error(err)
		}
	}()
	lifetime = pql.SteeringLifetime(server)
	// Observe the actual subject process on both sides of shutdown. A close
	// callback must never see a server that could still send shutdown traffic.
	processData, err := os.ReadFile(filepath.Join(workspace.Path(), "process.json"))
	if err != nil {
		t.Fatal(err)
	}
	var publication struct{ Groups []struct{ PID int } }
	if err := json.Unmarshal(processData, &publication); err != nil {
		t.Fatal(err)
	}
	if len(publication.Groups) != 1 {
		t.Fatalf("expected one running subject: %s", processData)
	}
	pid = publication.Groups[0].PID
	if exited, err := throwaway.ProcessExited(pid); err != nil || exited {
		t.Fatalf("subject must be alive before shutdown: exited=%v err=%v", exited, err)
	}
	// A framed session uses the same boundary as an authenticated helper.
	var input bytes.Buffer
	if err := gatewaywire.WriteFrame(&input, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"write_item","arguments":{}}}`), 1<<20); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	stream := struct {
		io.Reader
		io.Writer
	}{bytes.NewReader(input.Bytes()), &output}
	if err := server.Serve("connection_1", stream); err != nil {
		t.Fatal(err)
	}
	reply, err := gatewaywire.ReadFrame(&output, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(reply, []byte(`"result"`)) || bytes.Contains(reply, []byte(`"isError":true`)) {
		t.Fatalf("reply %s", reply)
	}
	base := adapter.BaseURL(lifetime.Segment)
	if got := steeringGet(t, base+"/widgets", fixture.Credential.Key); got != 200 {
		t.Fatalf("between-call status %d", got)
	}
	req, err := http.NewRequest("GET", base+"/widgets", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-API-Key", fixture.Credential.Key)
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 409 {
		t.Fatalf("past-cap status %d", response.StatusCode)
	}
	if err := closeServer(); err != nil {
		t.Fatal(err)
	}
	if !lifetimeClosed {
		t.Fatal("LS25: lifetime close was not observed")
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.exchanges) != 3 || sink.exchanges[1].Invocation != lifetime.Invocation+":call:1" || sink.exchanges[2].Invocation != lifetime.Invocation {
		t.Fatalf("attribution %+v", sink.exchanges)
	}
	if len(sink.refusals) != 1 || sink.refusals[0].Invocation != lifetime.Invocation || sink.refusals[0].Rule != "LS25" {
		t.Fatalf("refusals %+v", sink.refusals)
	}
	if len(server.CallJournal()) != 1 {
		t.Fatal("missing gateway call")
	}
}

func TestSteeringGatewayFreshSegmentAndOpenFailure(t *testing.T) {
	refused := errors.New("relay acknowledgement missing")
	segments := map[string]bool{}
	for range 2 {
		var opened relaywire.Open
		server, err := pql.StartSteeringGateway(pql.SteeringGatewayOptions{Relay: pql.SteeringRelay{OpenReady: func(frame relaywire.Open) error { opened = frame; return refused }}})
		if server != nil || !errors.Is(err, refused) {
			t.Fatalf("open failure: %v %v", server, err)
		}
		if len(opened.Segment) != 16 || !opened.Lifetime || opened.Server != opened.Invocation || segments[opened.Segment] {
			t.Fatalf("fresh lifetime segment: %+v", opened)
		}
		segments[opened.Segment] = true
	}
}
