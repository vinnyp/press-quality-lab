package main

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
)

func TestSteeringMalformedFrameBeforePrompt(t *testing.T) {
	o := loggedTrialOptions(t)
	sends, marks := 0, 0
	o.StorePromptSent = func() error { marks++; return nil }
	a := &loggedTrialAgent{send: func() (agent.Observations, error) {
		sends++
		return agent.Observations{End: "result"}, nil
	}}
	o.BeforeSend = func(agent.SessionReport) error {
		if err := a.connection.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			return err
		}
		if err := gatewaywire.WriteFrame(a.connection, []byte(`bad`), a.options.FrameBytes); err != nil {
			return err
		}
		var b [1]byte
		_, err := a.connection.Read(b[:])
		if !errors.Is(err, io.EOF) {
			t.Errorf("malformed frame not closed: %v", err)
		}
		return nil
	}
	trial, err := runSteeringTrial(context.Background(), a, o)
	var failed *agent.LaunchFailure
	if !errors.As(err, &failed) || failed.Row != "launch_helper" {
		t.Fatalf("malformed launch row: %v", err)
	}
	if sends != 0 || marks != 0 || trial.Snapshot.End != "" || trial.Snapshot.Cost != nil || len(trial.Snapshot.Evidence) != 0 {
		t.Fatalf("failed launch sent prompt: sends=%d marks=%d snapshot=%+v", sends, marks, trial.Snapshot)
	}
}
