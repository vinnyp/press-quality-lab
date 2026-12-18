package main

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/steering"
)

func TestSteeringHelperExitWait(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, kind := range []string{"no_result", "result", "callback", "timeout", "interrupt", "other_stop"} {
		t.Run(kind, func(t *testing.T) {
			o := base
			waiting, expired, stopped := make(chan struct{}), make(chan time.Time, 1), make(chan struct{})
			waitDone := make(chan struct{})
			var once sync.Once
			o.HelperCloseWait = func(d time.Duration) (<-chan time.Time, func()) {
				if d != 5*time.Second {
					t.Errorf("wait=%v", d)
				}
				close(waiting)
				return expired, func() { close(waitDone) }
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var report func(string)
			o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
			a := &loggedTrialAgent{}
			a.stop = func() error { once.Do(func() { close(stopped) }); return steeringCloseErrors(a.connection.Close()) }
			a.send = func() (agent.Observations, error) {
				connection, ok := a.connection.(*net.UnixConn)
				if !ok {
					return agent.Observations{}, errors.New("helper is not a Unix connection")
				}
				if err := connection.CloseWrite(); err != nil {
					return agent.Observations{}, err
				}
				select {
				case <-waiting:
				case <-time.After(time.Second):
					t.Error("helper close did not enter the exit wait")
				}
				switch kind {
				case "timeout":
					expired <- time.Now()
					select {
					case <-stopped:
					case <-time.After(time.Second):
						t.Error("trial evidence did not stop the agent")
					}
				case "interrupt":
					cancel()
					select {
					case <-stopped:
					case <-time.After(time.Second):
						t.Error("trial evidence did not stop the agent")
					}
				case "other_stop":
					report("request_bound")
					select {
					case <-stopped:
					case <-time.After(time.Second):
						t.Error("trial evidence did not stop the agent")
					}
				case "callback":
					a.options.End("result", nil)
				}
				if kind == "callback" || kind == "interrupt" || kind == "other_stop" {
					select {
					case <-waitDone:
					case <-time.After(time.Second):
						t.Error("exit wait continued after the trial ended")
						expired <- time.Now()
					}
				}
				end := "result"
				if kind == "no_result" {
					end = "no_result"
				}
				return agent.Observations{End: end}, nil
			}
			trial, err := runSteeringTrial(ctx, a, o)
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "timeout":
				assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "gateway_failure"}}, nil)
			case "interrupt":
				assertLoggedTrial(t, trial, "interrupt", []steering.RowEvidence{{Row: "operator_interrupt"}}, nil)
			case "other_stop":
				assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "request_bound"}}, nil)
			case "no_result":
				assertLoggedTrial(t, trial, "no_result", []steering.RowEvidence{{Row: "transcript_truncated", AfterEnd: true}}, nil)
			default:
				assertEndedWithoutRows(t, trial, "result", nil)
			}
			if kind == "timeout" && a.evidenceStops.Load() != 1 {
				t.Error("expired wait did not stop agent")
			}
		})
	}
}

func TestSteeringHelperLaunchClose(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, order := range []string{"before_check", "after_check"} {
		t.Run(order, func(t *testing.T) {
			o := base
			a := &loggedTrialAgent{send: func() (agent.Observations, error) {
				t.Error("prompt was sent")
				return agent.Observations{End: "result"}, nil
			}}
			closeHelper := func() error {
				connection, ok := a.connection.(*net.UnixConn)
				if !ok {
					return errors.New("helper is not a Unix connection")
				}
				if err := connection.CloseWrite(); err != nil {
					return err
				}
				if err := a.connection.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
					return err
				}
				var b [1]byte
				_, err := a.connection.Read(b[:])
				if !errors.Is(err, io.EOF) {
					t.Errorf("helper close not observed: %v", err)
				}
				return nil
			}
			if order == "before_check" {
				o.ReportBarrier = func(context.Context, string) error { return closeHelper() }
			} else {
				o.BeforeSend = func(agent.SessionReport) error { return closeHelper() }
			}
			marked := false
			o.StorePromptSent = func() error { marked = true; return nil }
			trial, err := runSteeringTrial(context.Background(), a, o)
			if marked {
				t.Error("failed launch wrote the prompt mark")
			}
			var failure *agent.LaunchFailure
			if !errors.As(err, &failure) || failure.Row != "launch_helper" || trial.Snapshot.End != "" {
				t.Fatalf("launch=%+v err=%v snapshot=%+v", failure, err, trial.Snapshot)
			}
		})
	}
}

type helperLaunchFailureAgent struct{ *loggedTrialAgent }

func (a *helperLaunchFailureAgent) Launch(ctx context.Context, o agent.LaunchOptions) (agent.SessionReport, error) {
	report, err := a.loggedTrialAgent.Launch(ctx, o)
	if err != nil {
		return report, err
	}
	failure := &agent.LaunchFailure{Row: "launch_isolation", Step: 8, Cause: errors.New("synthetic isolation failure")}
	connection, ok := a.connection.(*net.UnixConn)
	if !ok {
		return report, errors.New("helper is not a Unix connection")
	}
	if err := connection.CloseWrite(); err != nil {
		return report, err
	}
	if err := connection.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		return report, err
	}
	var b [1]byte
	if _, err := connection.Read(b[:]); !errors.Is(err, io.EOF) {
		return report, err
	}
	return report, failure
}

func TestSteeringHelperLaunchFailureClose(t *testing.T) {
	o := loggedTrialOptions(t)
	a := &helperLaunchFailureAgent{&loggedTrialAgent{send: func() (agent.Observations, error) {
		t.Error("prompt was sent")
		return agent.Observations{End: "result"}, nil
	}}}
	trial, err := runSteeringTrial(context.Background(), a, o)
	var failure *agent.LaunchFailure
	if !errors.As(err, &failure) || failure.Row != "launch_isolation" || trial.Snapshot.End != "" {
		t.Fatalf("launch=%+v err=%v snapshot=%+v", failure, err, trial.Snapshot)
	}
}
