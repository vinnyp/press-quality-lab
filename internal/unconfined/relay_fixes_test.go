package unconfined

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestRelayNullKeyReductionRows(t *testing.T) {
	for _, raw := range []string{
		"GET /private?q=a:b HTTP/1.1\r\nAuthorization: test-secret\r\nAccept: private\r\n",
		"GET /private?q=a:b HTTP/1.1\nAuthorization: test-secret\nAccept: private\n",
		"\r\nBad Name: private\r\n folded: private\r\nAuthorization: test-secret\r\nAccept: private\r\n",
	} {
		c := &RelayClient{masker: relayTestMask{}}
		object := map[string]json.RawMessage{}
		data, err := json.Marshal([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		object["raw_headers"] = data
		if err := c.rawHeaderField(object, true); err != nil {
			t.Fatal(err)
		}
		var got []byte
		if err := json.Unmarshal(object["raw_headers"], &got); err != nil {
			t.Fatal(err)
		}
		if string(got) != "Authorization: pqlmasked00000001\r\nAccept: pqlheader\r\n" {
			t.Fatalf("reduced headers %q", got)
		}
	}
	for _, record := range []string{`{"request":null}`, `{}`, `{"request":{}}`, `{"invocation":null,"request":{"target":null,"headers":null,"body":null,"accept_encoding":null}}`} {
		sink := &relayMemory{}
		c := &RelayClient{sink: sink, masker: relayTestMask{}}
		if err := c.dispatch(&relaywire.Refusal{Record: json.RawMessage(record)}); err != nil {
			t.Fatal(err)
		}
		if record == `{"request":{}}` {
			var got struct {
				Request struct {
					Encoding struct{ Original *string } `json:"accept_encoding"`
				}
			}
			if err := json.Unmarshal(relayFrameAs[*relaywire.Refusal](t, sink.recorded[0]).Record, &got); err != nil {
				t.Fatal(err)
			}
			if got.Request.Encoding.Original != nil {
				t.Fatal("absent encoding is not null")
			}
		}
	}
}
func TestRelayExchangeRawHeaders(t *testing.T) {
	sink := &relayMemory{}
	c := &RelayClient{sink: sink, masker: relayTestMask{}, clock: time.Now(), facts: map[string]RelayFacts{}}
	c.ready = c.clock
	attribution, err := json.Marshal(map[string]any{"raw_headers": []byte("Authorization: test-secret\r\n")})
	if err != nil {
		t.Fatal(err)
	}
	frame := &relaywire.Exchange{Attribution: attribution, Timing: json.RawMessage(`{"start":0,"end":1}`), Response: json.RawMessage("null")}
	if err := c.dispatch(frame); err != nil {
		t.Fatal(err)
	}
	for i, f := range []relaywire.Frame{sink.raw[0], sink.recorded[0]} {
		var got struct {
			Raw []byte `json:"raw_headers"`
		}
		if err := json.Unmarshal(relayFrameAs[*relaywire.Exchange](t, f).Attribution, &got); err != nil {
			t.Fatal(err)
		}
		want := "test-secret"
		if i == 1 {
			want = "pqlmasked00000001"
		}
		if string(got.Raw) != "Authorization: "+want+"\r\n" {
			t.Fatalf("%d %q", i, got.Raw)
		}
	}
}
func TestRelayFaultReportsContinue(t *testing.T) {
	for _, cause := range []string{"recording_bound", "handover_failed", "test-secret"} {
		sink := &relayMemory{}
		c := &RelayClient{sink: sink, masker: relayTestMask{}}
		if err := c.dispatch(&relaywire.Fault{Invocation: "one", Cause: cause}); err != nil {
			t.Fatal(err)
		}
		if c.Err() != nil || len(sink.raw) != 1 {
			t.Fatal(c.Err(), sink.raw)
		}
		got := relayFrameAs[*relaywire.Fault](t, sink.raw[0])
		if got.Invocation != "one" || got.Cause != strings.ReplaceAll(cause, "test-secret", "***********") {
			t.Fatal(got)
		}
	}
}
func TestRelayExchangeNegativeClock(t *testing.T) {
	clock := time.Now()
	for _, delta := range []time.Duration{0, -time.Second} {
		c := &RelayClient{clock: clock, ready: clock.Add(delta)}
		err := c.exchangeTiming(&relaywire.Exchange{Timing: json.RawMessage(`{"start":0,"end":1}`)})
		if delta == 0 && err != nil || delta < 0 && (err == nil || !strings.Contains(err.Error(), "clock overflow")) {
			t.Fatal(delta, err)
		}
	}
}
func TestRelayBudgetShift(t *testing.T) {
	clock := time.Now()
	c := &RelayClient{clock: clock, facts: map[string]RelayFacts{"one": {
		Outstanding:        []Interval{{Start: time.Second, End: duration(2 * time.Second)}},
		Own:                []Interval{{Start: time.Millisecond, End: duration(time.Second)}},
		RetryAfter:         []Delay{{Start: time.Second, Duration: time.Second}},
		InjectedRetryAfter: &Delay{Start: time.Millisecond, Duration: time.Second},
	}}}
	got, err := c.BudgetIntervals("one", clock.Add(500*time.Millisecond)).Snapshot()
	if err != nil || got.Outstanding[0].Start != 500*time.Millisecond || *got.Outstanding[0].End != 1500*time.Millisecond || got.Own[0].Start != 0 || *got.Own[0].End != 500*time.Millisecond || got.RetryAfter[0].Start != 500*time.Millisecond || got.InjectedRetryAfter.Start != 0 {
		t.Fatal(got, err)
	}
}

func TestRelayStubbornExit(t *testing.T) {
	for _, mode := range []string{"cancel", "abort", "stop", "close", "closetimeout", "wedged"} {
		t.Run(mode, func(t *testing.T) {
			config := relayConfig("stubborn")
			config.BasePath = filepath.Join(t.TempDir(), "descendant")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			c, err := startRelay(ctx, relayStub(t), config, time.Now(), &relayMemory{}, relayTestMask{}, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				defer func() {
					if err := throwaway.EndGroup(c.process.Pid); err != nil {
						t.Error(err)
					}
				}()
				if err := c.Abort(); err != nil {
					t.Error(err)
				}
			})
			data, err := os.ReadFile(config.BasePath)
			if err != nil {
				t.Fatal(err)
			}
			pid, err := strconv.Atoi(string(data))
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "cancel":
				cancel()
				<-c.ended
			case "abort":
				if err := c.Abort(); err != nil {
					t.Fatal(err)
				}
			case "stop", "closetimeout":
				if err := c.Open(relaywire.Open{Invocation: "one"}); err != nil {
					t.Fatal(err)
				}
				end, stop := context.WithTimeout(context.Background(), 100*time.Millisecond)
				defer stop()
				var err error
				if mode == "stop" {
					_, err = c.Stop(end)
				} else {
					err = c.Close(end, relaywire.Close{Invocation: "one"})
				}
				var fault *RelayFault
				if !errors.As(err, &fault) || len(fault.Running) != 1 || fault.Running[0] != "one" {
					t.Fatalf("missing final/barrier: %T %v", err, err)
				}
			case "close":
				end, stop := context.WithCancel(context.Background())
				stop()
				if err := c.Close(end, relaywire.Close{Invocation: "one"}); err == nil {
					t.Fatal("cancelled close accepted")
				}
			case "wedged":
				sent := make(chan error, 1)
				go func() {
					sent <- c.Open(relaywire.Open{Invocation: "one", Stimulus: json.RawMessage(`"` + strings.Repeat("x", 1<<20) + `"`)})
				}()
				// Wait until the sender holds the write lock.
				deadline := time.Now().Add(time.Second)
				for c.writeMu.TryLock() {
					c.writeMu.Unlock()
					if time.Now().After(deadline) {
						t.Fatal("sender did not start")
					}
					time.Sleep(time.Millisecond)
				}
				if err := c.Abort(); err != nil {
					t.Fatal(err)
				}
				if err := <-sent; err == nil {
					t.Fatal("wedged write unexpectedly succeeded")
				}
			}
			if mode == "cancel" || mode == "abort" || mode == "wedged" {
				var end *RelayEnd
				if !errors.As(c.Err(), &end) {
					t.Fatalf("caller end became %T", c.Err())
				}
			}
			requireGroupGone(t, c)
			if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
				t.Fatalf("descendant remains: %v", err)
			}
		})
	}
}

func TestRelayReadyGatedStamp(t *testing.T) {
	config := relayConfig("readygate")
	config.BasePath = filepath.Join(t.TempDir(), "ready")
	checked := relayStub(t)
	type result struct {
		c   *RelayClient
		err error
	}
	done := make(chan result, 1)
	before := time.Now()
	go func() {
		c, err := startRelay(context.Background(), checked, config, before, &relayMemory{}, relayTestMask{}, 5*time.Second)
		done <- result{c, err}
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(config.BasePath + ".waiting"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("relay did not reach ready gate")
		}
		time.Sleep(time.Millisecond)
	}
	gate := time.Now()
	if err := os.WriteFile(config.BasePath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	got := <-done
	if got.err != nil {
		t.Fatal(got.err)
	}
	defer func() {
		if err := got.c.Abort(); err != nil {
			t.Error(err)
		}
	}()
	if got.c.ReadyTime().Before(gate) {
		t.Fatal("ready predates gate")
	}
}

func TestRelayMatchPlayback(t *testing.T) {
	c, sink := startStub(t, "match")
	sink.mu.Lock()
	sink.observed = make(chan struct{})
	seen := sink.observed
	sink.mu.Unlock()
	if err := c.Open(relaywire.Open{Invocation: "one"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-seen:
	case <-time.After(5 * time.Second):
		t.Fatal("no playback acknowledgement")
	}
	sink.mu.Lock()
	got := relayFrameAs[*relaywire.EngineResult](t, sink.raw[0])
	sink.mu.Unlock()
	if got.ID != "m1" || !got.Handled {
		t.Fatal(got)
	}
}

func TestRelayDispatchGuards(t *testing.T) {
	for _, kind := range []string{"final", "closed", "duplicate", "reversed"} {
		t.Run(kind, func(t *testing.T) {
			makeClient := func() *RelayClient {
				return &RelayClient{clock: time.Now(), running: map[string]bool{"one": true}, facts: map[string]RelayFacts{}, intervals: map[relayKey]int{}, barriers: map[relayWindow]chan struct{}{}}
			}
			c := makeClient()
			c.ready = c.clock
			switch kind {
			case "final":
				if err := c.dispatch(&relaywire.Final{}); err == nil || err.Error() != "unsolicited final" {
					t.Fatal(err)
				}
				c.stopping = true
				if err := c.dispatch(&relaywire.Final{}); err != nil {
					t.Fatal(err)
				}
			case "closed":
				frame := &relaywire.Closed{Invocation: "one"}
				if err := c.dispatch(frame); err == nil || err.Error() != "unsolicited closed" {
					t.Fatal(err)
				}
				c.barriers[relayWindow{"one", "", ""}] = make(chan struct{})
				if err := c.dispatch(frame); err != nil {
					t.Fatal(err)
				}
			case "duplicate", "reversed":
				if err := c.dispatch(&relaywire.ExchangeOpen{Invocation: "one", Position: 1, OffsetNanoseconds: 5}); err != nil {
					t.Fatal(err)
				}
				var frame relaywire.Frame
				if kind == "duplicate" {
					frame = &relaywire.ExchangeOpen{Invocation: "one", Position: 1, OffsetNanoseconds: 6}
				} else {
					frame = &relaywire.ExchangeClose{Invocation: "one", Position: 1, OffsetNanoseconds: 4}
				}
				err := c.dispatch(frame)
				if err == nil || !strings.Contains(err.Error(), kind+" relay interval") {
					t.Fatal(err)
				}
				if err := c.dispatch(&relaywire.ExchangeClose{Invocation: "one", Position: 1, OffsetNanoseconds: 6}); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestRelayRetryDateAndRefused(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c := &RelayClient{clock: clock, facts: map[string]RelayFacts{}}
	for _, class := range []string{"remote-failed", "remote-refused"} {
		response, err := json.Marshal(map[string]any{"headers": map[string][]string{"Retry-After": {" " + clock.Add(30*time.Second).Format(time.RFC1123) + " "}}})
		if err != nil {
			t.Fatal(err)
		}
		if err := c.exchangeFacts(&relaywire.Exchange{Invocation: class, Class: class, Timing: json.RawMessage(`{"end":0}`), Response: response}); err != nil {
			t.Fatal(err)
		}
		got := c.facts[class]
		want := time.Duration(0)
		if class == "remote-failed" {
			want = 30 * time.Second
		}
		if got.Calls != 1 || len(got.RetryAfter) != 1 || got.RetryAfter[0].Duration != want {
			t.Fatal(got)
		}
	}
}

func TestRelayRefusalHeaderBound(t *testing.T) {
	for _, n := range []int{8, 70000} {
		raw, err := json.Marshal(map[string]any{"request": map[string]any{"target": "/", "headers": map[string][]string{"Authorization": {strings.Repeat("x", n)}}}, "invocation": "one"})
		if err != nil {
			t.Fatal(err)
		}
		sink := &relayMemory{}
		c := &RelayClient{sink: sink, masker: relayTestMask{}}
		if err := c.dispatch(&relaywire.Refusal{Record: raw}); err != nil {
			t.Fatal(err)
		}
		got := relayFrameAs[*relaywire.Refusal](t, sink.recorded[0]).Record
		if len(got) >= 65536 {
			t.Fatal(len(got))
		}
		var parsed struct {
			Request struct {
				Headers map[string][]string
				Cut     bool `json:"headers_truncated"`
			}
		}
		if err := json.Unmarshal(got, &parsed); err != nil {
			t.Fatal(err)
		}
		if n == 8 && len(parsed.Request.Headers["Authorization"]) != 1 || n == 70000 && !parsed.Request.Cut {
			t.Fatal(string(got))
		}
	}
}

type nilPlaybackSink struct{ relayMemory }

func (*nilPlaybackSink) Match(*relaywire.Match) (*relaywire.Playback, error) { return nil, nil }

func TestRelayMissingPlaybackAndLateMatch(t *testing.T) {
	c := &RelayClient{sink: &nilPlaybackSink{}}
	frame := &relaywire.Match{ID: "m1"}
	if err := c.dispatch(frame); err == nil || err.Error() != "missing playback" {
		t.Fatal(err)
	}
	c.stopping = true
	if err := c.dispatch(frame); err != nil {
		t.Fatal(err)
	}
}

func TestRelayCancelHandshake(t *testing.T) {
	config := relayConfig("handshakecancel")
	config.BasePath = filepath.Join(t.TempDir(), "descendant")
	checked := relayStub(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := startRelay(ctx, checked, config, time.Now(), &relayMemory{}, relayTestMask{}, 5*time.Second)
		done <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	var data []byte
	for {
		var err error
		data, err = os.ReadFile(config.BasePath)
		if err == nil {
			if _, parseErr := strconv.Atoi(string(data)); parseErr == nil {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-done; err == nil {
		t.Fatal("cancelled handshake succeeded")
	}
	pid, err := strconv.Atoi(string(data))
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("handshake descendant remains: %v", err)
	}
}

func TestRelayStderrPartialCredential(t *testing.T) {
	for _, mode := range []string{"stderrpartial", "stderrwhitespace"} {
		t.Run(mode, func(t *testing.T) {
			c, _ := startStub(t, mode)
			if _, err := c.Stop(context.Background()); err != nil {
				t.Fatal(err)
			}
			got := c.Stderr()
			if len(got) != 1<<20 || string(got) != strings.Repeat("x", (1<<20)-4)+"****" {
				t.Fatalf("partial credential retained at stderr cut: %d", len(got))
			}
		})
	}
}
func TestRelayDeclaredHeaderMask(t *testing.T) {
	sink := &relayMemory{}
	c := &RelayClient{sink: sink, masker: relayTestMask{}, credentialHeaders: map[string]bool{"x-api-key": true}}
	record := json.RawMessage(`{"request":{"headers":{"X-Api-Key":["test-secret"],"Other":["private"]}}}`)
	if err := c.dispatch(&relaywire.Refusal{Record: record}); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Request struct{ Headers map[string][]string }
	}
	if err := json.Unmarshal(relayFrameAs[*relaywire.Refusal](t, sink.recorded[0]).Record, &got); err != nil {
		t.Fatal(err)
	}
	if got.Request.Headers["X-Api-Key"][0] != "pqlmasked00000001" || got.Request.Headers["Other"][0] != "pqlheader" {
		t.Fatal(got)
	}
}

func TestRelayFailedSendRollsBack(t *testing.T) {
	c := &RelayClient{failure: &RelayFault{Err: errors.New("synthetic")}, running: map[string]bool{}, barriers: map[relayWindow]chan struct{}{}}
	if err := c.Open(relaywire.Open{Invocation: "one"}); err == nil || len(c.running) != 0 {
		t.Fatal(err, c.running)
	}
	if err := c.Close(context.Background(), relaywire.Close{Invocation: "one"}); err == nil || len(c.barriers) != 0 {
		t.Fatal(err, c.barriers)
	}
}

func relayFrameAs[T relaywire.Frame](t *testing.T, frame relaywire.Frame) T {
	t.Helper()
	got, ok := frame.(T)
	if !ok {
		t.Fatalf("unexpected frame %T", frame)
	}
	return got
}

func TestRelayOwnIntervalDispatch(t *testing.T) {
	clock := time.Now()
	c := &RelayClient{clock: clock, ready: clock, facts: map[string]RelayFacts{}, intervals: map[relayKey]int{}}
	for _, own := range []bool{false, true} {
		if err := c.dispatch(&relaywire.ExchangeOpen{Invocation: "one", Position: 1, Own: own, OffsetNanoseconds: 2}); err != nil {
			t.Fatal(err)
		}
		if err := c.dispatch(&relaywire.ExchangeClose{Invocation: "one", Position: 1, Own: own, OffsetNanoseconds: 5}); err != nil {
			t.Fatal(err)
		}
	}
	got := c.facts["one"]
	if len(got.Own) != 1 || len(got.Outstanding) != 1 || got.Own[0].Start != 2 || *got.Own[0].End != 5 || got.Outstanding[0].Start != 2 || *got.Outstanding[0].End != 5 {
		t.Fatal(got)
	}
}

type largePlaybackSink struct {
	relayMemory
	ack chan struct{}
}

func (s *largePlaybackSink) Match(f *relaywire.Match) (*relaywire.Playback, error) {
	return &relaywire.Playback{ID: f.ID, Unmatched: true, Response: json.RawMessage(`"` + strings.Repeat("x", 1<<20) + `"`)}, nil
}
func (s *largePlaybackSink) Observe(f relaywire.Frame) error {
	if err := s.relayMemory.Observe(f); err != nil {
		return err
	}
	if result, ok := f.(*relaywire.EngineResult); ok && result.ID == "m1" {
		close(s.ack)
	}
	return nil
}
func TestRelayPlaybackReaderDrain(t *testing.T) {
	sink := &largePlaybackSink{ack: make(chan struct{})}
	c, err := startRelay(context.Background(), relayStub(t), relayConfig("matchflood"), time.Now(), sink, relayTestMask{}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.Abort(); err != nil {
			t.Error(err)
		}
	})
	if err := c.Open(relaywire.Open{Invocation: "one"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sink.ack:
	case <-time.After(5 * time.Second):
		t.Fatal("playback blocked reader")
	}
}

type blockingRelaySink struct {
	relayMemory
	entered, release chan struct{}
}

func (s *blockingRelaySink) Observe(f relaywire.Frame) error {
	close(s.entered)
	<-s.release
	return s.relayMemory.Observe(f)
}
func TestRelayAbortWaitsForSink(t *testing.T) {
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	sink := &blockingRelaySink{entered: make(chan struct{}), release: release}
	c, err := startRelay(context.Background(), relayStub(t), relayConfig("good"), time.Now(), sink, relayTestMask{}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		unblock()
		if err := c.Abort(); err != nil {
			t.Error(err)
		}
	})
	if err := c.send(&relaywire.Close{Invocation: "one"}); err != nil {
		t.Fatal(err)
	}
	<-sink.entered
	aborted := make(chan error, 1)
	go func() { aborted <- c.Abort() }()
	select {
	case err := <-aborted:
		t.Fatalf("Abort returned before sink completed: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	unblock()
	if err := <-aborted; err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.done:
	default:
		t.Fatal("reader still active after Abort")
	}
}

type relayCallbackWriter struct{ callback func() }

func (w relayCallbackWriter) Write(data []byte) (int, error) { w.callback(); return len(data), nil }
func TestRelayCompletedBarrierWinsEnd(t *testing.T) {
	for range 100 {
		c := &RelayClient{running: map[string]bool{"one": true}, barriers: map[relayWindow]chan struct{}{}, done: make(chan struct{})}
		var once sync.Once
		c.writer = relaywire.NewWriter(relayCallbackWriter{func() {
			once.Do(func() {
				if err := c.dispatch(&relaywire.Closed{Invocation: "one"}); err != nil {
					t.Fatal(err)
				}
				c.failure = &RelayFault{Err: errors.New("later failure")}
				close(c.done)
			})
		}}, 8)
		if err := c.Close(context.Background(), relaywire.Close{Invocation: "one"}); err != nil {
			t.Fatal(err)
		}
	}
}
