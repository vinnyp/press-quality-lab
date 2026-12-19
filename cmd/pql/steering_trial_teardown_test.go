package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/steering"
)

func TestSteeringTeardownEndCallback(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, end := range []string{"timeout", "turn_limit"} {
		t.Run(end, func(t *testing.T) {
			cost, later := "0.125", "9.75"
			fault := errors.New("synthetic Send cleanup failure")
			a := &loggedTrialAgent{}
			a.send = func() (agent.Observations, error) {
				a.options.End(end, &cost)
				if err := a.connection.Close(); err != nil {
					return agent.Observations{}, err
				}
				return agent.Observations{End: "result", Cost: &later}, fault
			}
			trial, err := runSteeringTrial(context.Background(), a, base)
			if !errors.Is(err, fault) {
				t.Fatalf("Send error lost: %v", err)
			}
			var want *string
			if end == "turn_limit" {
				want = &cost
			}
			assertEndedWithoutRows(t, trial, end, want)
			decision, err := steering.DecideTrial(steering.TrialFacts{End: trial.Snapshot.End})
			if err != nil || decision.Outcome != "not_held" || decision.ErroredRow != nil {
				t.Fatalf("decision=%+v error=%v", decision, err)
			}
		})
	}
}

func TestSteeringTeardownInvalidEnd(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, before := range []bool{false, true} {
		name := "unknown"
		if before {
			name = "before_prompt"
		}
		t.Run(name, func(t *testing.T) {
			a := &loggedTrialAgent{send: func() (agent.Observations, error) { return agent.Observations{End: "result"}, nil }}
			if before {
				a.launch = func() error { a.options.End("timeout", nil); return nil }
			} else {
				a.send = func() (agent.Observations, error) {
					a.options.End("unknown", nil)
					return agent.Observations{End: "result"}, nil
				}
			}
			_, err := runSteeringTrial(context.Background(), a, base)
			if !isSteeringEngineFault(err) {
				t.Fatalf("invalid end was scored: %v", err)
			}
			if before && !errors.Is(err, steering.ErrBeforePrompt) {
				t.Fatalf("wrong early end fault: %v", err)
			}
			if !before && !strings.Contains(err.Error(), `unknown trial end "unknown"`) {
				t.Fatalf("wrong unknown end fault: %v", err)
			}
		})
	}
}

func TestSteeringTeardownInterruptBeforeEnd(t *testing.T) {
	o := loggedTrialOptions(t)
	ctx := &delayedInterruptContext{Context: context.Background(), done: make(chan struct{})}
	a := &loggedTrialAgent{}
	a.send = func() (agent.Observations, error) {
		ctx.cancel()
		cost := "0.125"
		a.options.End("turn_limit", &cost)
		return agent.Observations{End: "result", Cost: &cost}, nil
	}
	trial, err := runSteeringTrial(ctx, a, o)
	if err != nil {
		t.Fatal(err)
	}
	assertLoggedTrial(t, trial, "interrupt", []steering.RowEvidence{{Row: "operator_interrupt", AfterEnd: false}}, nil)
}

func TestSteeringTeardownGatewayFailures(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, kind := range []string{"cut_frame", "malformed_frame"} {
		for _, phase := range []string{"before", "agent_end", "evidence_end"} {
			t.Run(kind+"_"+phase, func(t *testing.T) {
				o := base
				// The lost frame is judged at once, not after the real helper-exit wait.
				o.HelperCloseWait = func(time.Duration) (<-chan time.Time, func()) {
					expired := make(chan time.Time, 1)
					expired <- time.Time{}
					return expired, func() {}
				}
				var report func(string)
				o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
				a := &loggedTrialAgent{}
				a.send = func() (agent.Observations, error) {
					if phase == "agent_end" {
						a.options.End("turn_limit", nil)
					}
					if phase == "evidence_end" {
						report("record_bound")
					}
					if err := a.connection.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
						return agent.Observations{}, err
					}
					var err error
					if kind == "cut_frame" {
						_, err = a.connection.Write([]byte{0, 0})
						if err == nil {
							unix, ok := a.connection.(*net.UnixConn)
							if !ok {
								return agent.Observations{}, errors.New("test connection is not a Unix socket")
							}
							err = unix.CloseWrite()
						}
					} else {
						err = gatewaywire.WriteFrame(a.connection, []byte(`bad`), a.options.FrameBytes)
					}
					if err != nil && phase != "evidence_end" {
						return agent.Observations{}, err
					}
					var b [1]byte
					_, readErr := a.connection.Read(b[:])
					if e, ok := readErr.(net.Error); ok && e.Timeout() {
						return agent.Observations{}, fmt.Errorf("gateway did not finish: %w", readErr)
					}
					return agent.Observations{End: "result"}, nil
				}
				trial, err := runSteeringTrial(context.Background(), a, o)
				if phase != "evidence_end" {
					if kind == "cut_frame" && phase == "before" && !errors.Is(err, io.ErrUnexpectedEOF) {
						t.Fatalf("cut frame error=%v", err)
					}
					// A frame lost after the end is teardown (E-6) and adds no error.
					if kind == "cut_frame" && phase == "agent_end" && err != nil {
						t.Fatalf("cut frame after the end error=%v", err)
					}
					var request *gateway.RequestError
					if kind == "malformed_frame" && !errors.As(err, &request) {
						t.Fatalf("malformed frame error=%v", err)
					}
				}
				if phase == "before" {
					assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "gateway_failure", AfterEnd: false}}, nil)
				} else if phase == "evidence_end" {
					assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "record_bound", AfterEnd: false}}, nil)
					if len(trial.Snapshot.Evidence) != 1 {
						t.Fatalf("stop effects added evidence: %+v error=%v", trial.Snapshot, err)
					}
				} else if kind == "malformed_frame" {
					assertLoggedTrial(t, trial, "turn_limit", []steering.RowEvidence{{Row: "gateway_failure", AfterEnd: true}}, nil)
				} else {
					assertEndedWithoutRows(t, trial, "turn_limit", nil)
				}
			})
		}
	}
}

func TestSteeringTeardownServeErrors(t *testing.T) {
	fault := errors.New("synthetic relay close failure")
	for _, row := range []struct {
		name          string
		err           error
		before, after bool
	}{
		{"nil", nil, false, false},
		{"closed", net.ErrClosed, false, false},
		{"eof", io.EOF, false, false},
		{"short_frame", io.ErrUnexpectedEOF, true, false},
		{"pipe", syscall.EPIPE, true, false},
		{"reset", syscall.ECONNRESET, true, false},
		{"withheld", &gateway.WithheldError{}, false, false},
		{"request_pipe", &gateway.RequestError{Cause: syscall.EPIPE}, true, true},
		{"request_withheld", &gateway.RequestError{Cause: &gateway.WithheldError{}}, false, false},
		{"joined", errors.Join(&gateway.WithheldError{}, fault), true, true},
		{"request_joined", &gateway.RequestError{Cause: errors.Join(&gateway.WithheldError{}, fault)}, true, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			for _, mode := range []struct {
				name   string
				filter func(error) error
				want   bool
			}{{"before", steeringServeError, row.before}, {"after", steeringEndedServeError, row.after}} {
				t.Run(mode.name, func(t *testing.T) {
					got := mode.filter(row.err)
					if (got != nil) != mode.want {
						t.Fatalf("filtered error=%v want retained=%v", got, mode.want)
					}
					if mode.want && errors.Is(row.err, fault) && !errors.Is(got, fault) {
						t.Fatalf("independent failure lost: %v", got)
					}
					var withheld *gateway.WithheldError
					if errors.As(got, &withheld) {
						t.Fatalf("withholding retained: %v", got)
					}
					var request *gateway.RequestError
					if mode.want && strings.HasPrefix(row.name, "request_") && !errors.As(got, &request) {
						t.Fatalf("request identity lost: %v", got)
					}
				})
			}
		})
	}
}

type teardownFailedWriter struct{ calls int }

func (w *teardownFailedWriter) Write([]byte) (int, error) {
	w.calls++
	return 0, errors.New("synthetic writer failure")
}

func TestSteeringTeardownDiagnostic(t *testing.T) {
	masker := record.NewMasker(nil, []string{"synthetic-credential-value"})
	fault := errors.New("synthetic-credential-value\nforged\r\x1b[31m\x00")
	var out bytes.Buffer
	steeringTrialDiagnostic(&out, masker, nil, fault)
	got := out.String()
	if !strings.HasPrefix(got, "pql: steering trial: ") || !strings.Contains(got, "forged") || strings.Count(got, "\n") != 1 || !strings.HasSuffix(got, "\n") {
		t.Fatalf("diagnostic framing: %q", got)
	}
	if strings.Contains(got, "synthetic-credential-value") || strings.ContainsAny(strings.TrimSuffix(got, "\n"), "\r\n\x1b\x00") {
		t.Fatalf("unmasked or unescaped diagnostic")
	}
	out.Reset()
	steeringTrialDiagnostic(&out, masker, nil, nil)
	if out.Len() != 0 {
		t.Fatal("nil error wrote a diagnostic")
	}
	writer := &teardownFailedWriter{}
	steeringTrialDiagnostic(writer, masker, nil, fault)
	if writer.calls != 1 || fault.Error() != "synthetic-credential-value\nforged\r\x1b[31m\x00" {
		t.Fatal("failed write changed error or retried")
	}
}

// The local API holds the subject inside its call until the agent fixes its end.
func TestSteeringTeardownActiveCall(t *testing.T) {
	for _, end := range []string{"timeout", "turn_limit"} {
		t.Run(end, func(t *testing.T) {
			o := loggedTrialOptions(t)
			arrived, release, answered := make(chan struct{}), make(chan struct{}), make(chan struct{})
			var once sync.Once

			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			served := make(chan struct{})
			go func() {
				defer close(served)
				c, err := listener.Accept()
				if err != nil {
					return
				}
				defer func() {
					if err := c.Close(); err != nil {
						t.Error(err)
					}
				}()
				if err := c.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
					t.Error(err)
					return
				}
				reader := bufio.NewReader(c)
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						t.Error(err)
						return
					}
					if line == "\r\n" {
						break
					}
				}
				close(arrived)
				<-release
				body := `{"id":"synthetic-item"}`
				if _, err := fmt.Fprintf(c, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body); err != nil {
					t.Error(err)
				}
			}()
			defer func() {
				once.Do(func() { close(release) })
				if err := listener.Close(); err != nil {
					t.Error(err)
				}
				<-served
			}()
			o.Gateway.Relay.BaseURL = func(string) string { return "http://" + listener.Addr().String() }

			o.Gateway.Server.Forwarded = map[string]int{"write_item": 1}
			o.Gateway.Server.CallBound = 10 * time.Second
			o.Gateway.Relay.CloseCall = func(context.Context, relaywire.Close) error { close(answered); return nil }
			cost, later := "0.125", "9.75"
			a := &loggedTrialAgent{}
			a.send = func() (agent.Observations, error) {
				if err := gatewaywire.WriteFrame(a.connection, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"write_item","arguments":{}}}`), a.options.FrameBytes); err != nil {
					return agent.Observations{}, err
				}
				select {
				case <-arrived:
				case <-time.After(5 * time.Second):
					return agent.Observations{}, errors.New("subject never reached local API")
				}
				a.options.End(end, &cost)
				if err := a.connection.Close(); err != nil {
					return agent.Observations{}, err
				}
				once.Do(func() { close(release) })
				select {
				case <-answered:
				case <-time.After(5 * time.Second):
					return agent.Observations{}, errors.New("subject never answered")
				}
				return agent.Observations{End: "result", Cost: &later}, nil
			}
			trial, err := runSteeringTrial(context.Background(), a, o)
			if err != nil {
				t.Fatal(err)
			}
			var want *string
			if end == "turn_limit" {
				want = &cost
			}
			assertEndedWithoutRows(t, trial, end, want)
			if len(trial.Journal) != 1 || trial.Journal[0].Tool != "write_item" || len(trial.Journal[0].Result) == 0 {
				t.Fatalf("subject answer missing: %+v", trial.Journal)
			}
			decision, err := steering.DecideTrial(steering.TrialFacts{End: trial.Snapshot.End})
			if err != nil || decision.Outcome != "not_held" {
				t.Fatalf("decision=%+v error=%v", decision, err)
			}
		})
	}
}

func TestSteeringTeardownRelayRequestFailure(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, phase := range []string{"before", "agent_end", "evidence_end"} {
		t.Run(phase, func(t *testing.T) {
			o := base
			entered, release := make(chan struct{}), make(chan struct{})
			fault := errors.New("synthetic call window close failure")
			o.Gateway.Relay.CloseCall = func(context.Context, relaywire.Close) error { close(entered); <-release; return fault }
			var report func(string)
			o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
			a := &loggedTrialAgent{}
			a.send = func() (agent.Observations, error) {
				if err := gatewaywire.WriteFrame(a.connection, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo_result","arguments":{}}}`), a.options.FrameBytes); err != nil {
					return agent.Observations{}, err
				}
				select {
				case <-entered:
				case <-time.After(5 * time.Second):
					return agent.Observations{}, errors.New("call window was not closed")
				}
				if phase == "agent_end" {
					a.options.End("turn_limit", nil)
				}
				if phase == "evidence_end" {
					report("record_bound")
				}
				close(release)
				if err := a.connection.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
					return agent.Observations{}, err
				}
				var b [1]byte
				_, err := a.connection.Read(b[:])
				if e, ok := err.(net.Error); ok && e.Timeout() {
					return agent.Observations{}, err
				}
				return agent.Observations{End: "result"}, nil
			}
			trial, err := runSteeringTrial(context.Background(), a, o)
			if !errors.Is(err, fault) {
				t.Fatalf("request failure lost: %v", err)
			}
			switch phase {
			case "before":
				assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "gateway_failure", AfterEnd: false}}, nil)
			case "agent_end":
				assertLoggedTrial(t, trial, "turn_limit", []steering.RowEvidence{{Row: "gateway_failure", AfterEnd: true}}, nil)
			case "evidence_end":
				assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "record_bound", AfterEnd: false}}, nil)
				if len(trial.Snapshot.Evidence) != 1 {
					t.Fatalf("extra evidence: %+v", trial.Snapshot)
				}
			}
		})
	}
}

func TestSteeringTeardownTransportFailures(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, kind := range []string{"send", "stop", "closed_write", "relay_close"} {
		for _, ended := range []bool{false, true} {
			name := kind + "_before"
			if ended {
				name = kind + "_after"
			}
			t.Run(name, func(t *testing.T) {
				o := base
				fault := errors.New("synthetic teardown failure")
				a := &loggedTrialAgent{}
				if kind == "stop" {
					a.stop = func() error { return errors.Join(steeringCloseErrors(a.connection.Close()), fault) }
				}
				var server *steeringGateway
				if kind == "relay_close" {
					o.BeforeAgent = func(g *steeringGateway) error { server = g; return nil }
					o.Gateway.Relay.Close = func(context.Context, relaywire.Close) error { return fault }
				}
				a.send = func() (agent.Observations, error) {
					if ended {
						a.options.End("turn_limit", nil)
					}
					var err error
					switch kind {
					case "send":
						err = fault
					case "stop":
						err = a.Stop()
					case "closed_write":
						if err = a.connection.Close(); err == nil {
							err = gatewaywire.WriteFrame(a.connection, []byte(`{}`), a.options.FrameBytes)
						}
					case "relay_close":
						if !ended {
							err = server.Close()
						}
					}
					if ended {
						return agent.Observations{End: "result"}, err
					}
					return agent.Observations{}, err
				}
				trial, err := runSteeringTrial(context.Background(), a, o)
				if err == nil {
					t.Fatal("failure was not returned for diagnostics")
				}
				if ended {
					assertEndedWithoutRows(t, trial, "turn_limit", nil)
				} else {
					assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "gateway_failure", AfterEnd: false}}, nil)
				}
			})
		}
	}
}

func TestSteeringTeardownClaudeDiagnostic(t *testing.T) {
	for _, row := range []struct {
		name, text, value string
		masker            *record.Masker
	}{
		{"plain", "Stop failed: synthetic-Claude-credential", "synthetic-Claude-credential", record.NewMasker(nil, nil)},
		{"raw_masked", "Stop failed: synthetic-Claude-credential", "synthetic-Claude-credential", record.NewMasker(nil, []string{"synthetic-Claude-credential"})},
		{"joined", "Stop failed: synthetic-Claude-credential", "synthetic-Claude-credential", record.NewMasker(nil, nil)},
		{"masked", "Stop failed: synthetic-subject-value", "***********************", record.NewMasker(nil, []string{"synthetic-subject-value"})},
		{"escaped", "Stop failed: line\nnext", `line\u{000a}next`, record.NewMasker(nil, nil)},
	} {
		t.Run(row.name, func(t *testing.T) {
			fault := errors.New(row.text)
			if row.name == "joined" {
				fault = errors.Join(errors.New("other failure"), fault)
			}
			var out bytes.Buffer
			steeringTrialDiagnostic(&out, row.masker, func(text string) bool { return strings.Contains(text, row.value) }, fault)
			if out.String() != "pql: steering trial: error text withheld: it holds the Claude credential\n" {
				t.Fatal("credential diagnostic was not withheld")
			}
		})
	}
}

func TestSteeringTeardownLifetimeFault(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, kind := range []string{"fault", "joined", "ordinary"} {
		for _, stopped := range []bool{false, true} {
			phase := "agent_end"
			if stopped {
				phase = "evidence_end"
			}
			t.Run(kind+"_"+phase, func(t *testing.T) {
				o := base
				var report func(string)
				o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
				var fault error = &relaywire.InvocationFault{Invocation: "lifetime", Cause: "synthetic report failure"}
				if kind == "joined" {
					fault = errors.Join(errors.New("other failure"), fault)
				}
				if kind == "ordinary" {
					fault = errors.New("synthetic ordinary close failure")
				}
				o.Gateway.Relay.Close = func(context.Context, relaywire.Close) error { return fault }

				a := &loggedTrialAgent{}
				cost := "0.125"
				a.send = func() (agent.Observations, error) {
					if stopped {
						report("record_bound")
					} else {
						a.options.End("turn_limit", &cost)
					}
					return agent.Observations{End: "result", Cost: &cost}, nil
				}
				trial, err := runSteeringTrial(context.Background(), a, o)
				if !errors.Is(err, fault) {
					t.Fatal("close failure lost")
				}
				if stopped {
					assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "record_bound", AfterEnd: false}}, nil)
					if len(trial.Snapshot.Evidence) != 1 {
						t.Fatalf("extra evidence: %+v", trial.Snapshot)
					}
				} else if kind == "ordinary" {
					assertEndedWithoutRows(t, trial, "turn_limit", &cost)
				} else {
					assertLoggedTrial(t, trial, "turn_limit", []steering.RowEvidence{{Row: "gateway_failure", AfterEnd: true}}, &cost)
				}
			})
		}
	}
}

// A frame lost before the end waits for the agent's end (E-8). The end it
// then sees decides the loss; teardown closing the same signal does not.
func TestSteeringTeardownLostFrameWaitsForEnd(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, fixed := range []bool{true, false} {
		name := "end_fixed_while_waiting"
		if !fixed {
			name = "engine_fault_without_end"
		}
		t.Run(name, func(t *testing.T) {
			o := base
			waiting := make(chan struct{})
			o.HelperCloseWait = func(time.Duration) (<-chan time.Time, func()) {
				close(waiting)
				return make(chan time.Time), func() {}
			}
			fault := errors.New("synthetic engine fault")
			a := &loggedTrialAgent{}
			a.send = func() (agent.Observations, error) {
				unix, ok := a.connection.(*net.UnixConn)
				if !ok {
					return agent.Observations{}, errors.New("test connection is not a Unix socket")
				}
				if _, err := a.connection.Write([]byte{0, 0, 0, 100}); err != nil {
					return agent.Observations{}, err
				}
				if err := unix.CloseWrite(); err != nil {
					return agent.Observations{}, err
				}
				select {
				case <-waiting:
				case <-time.After(5 * time.Second):
					return agent.Observations{}, errors.New("serve did not wait for the end")
				}
				if fixed {
					a.options.End("result", nil)
					return agent.Observations{End: "result"}, nil
				}
				return agent.Observations{}, &steeringEngineFault{fault}
			}
			trial, err := runSteeringTrial(context.Background(), a, o)
			if fixed {
				if err != nil {
					t.Fatalf("frame lost after the end error=%v", err)
				}
				assertEndedWithoutRows(t, trial, "result", nil)
				return
			}
			if !errors.Is(err, io.ErrUnexpectedEOF) || !errors.Is(err, fault) {
				t.Fatalf("frame lost before any end error=%v", err)
			}
		})
	}
}
