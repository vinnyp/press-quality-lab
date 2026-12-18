//go:build scripted

package main

import (
	"context"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"os"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
)

type descriptionTestAgent struct {
	agent.Agent
	identity      string
	lateInterrupt bool
	mu            sync.Mutex
	trialContext  context.Context
	completed     bool
	launchObserve func([]byte)
}

func (a *descriptionTestAgent) Launch(ctx context.Context, o agent.LaunchOptions) (agent.SessionReport, error) {
	if o.BuildID != a.identity {
		return agent.SessionReport{}, &agent.LaunchFailure{Row: "launch_helper", Cause: errors.New("description build identity was not passed to listener")}
	}
	report, err := a.Agent.Launch(ctx, o)
	if err == nil && os.Getenv("PQL_TEST_LAUNCH_PRECEDENCE") == "1" {
		// Model discovery stops the launch; shutdown then reveals a credential.
		report.Models = []string{"other-model"}
		a.launchObserve = o.Observe
	}
	return report, err
}

func (a *descriptionTestAgent) Send(ctx context.Context, text string) (agent.Observations, error) {
	observation, err := a.Agent.Send(ctx, text)
	a.mu.Lock()
	a.trialContext = ctx
	a.completed = observation.End == "result"
	a.mu.Unlock()
	return observation, err
}
func (a *descriptionTestAgent) Stop() error {
	a.mu.Lock()
	ctx, completed := a.trialContext, a.completed
	a.completed = false
	a.mu.Unlock()
	err := a.Agent.Stop()
	if a.launchObserve != nil {
		a.launchObserve([]byte("synthetic-Claude-credential"))
	}
	if a.lateInterrupt && completed {
		signalErr := syscall.Kill(os.Getpid(), syscall.SIGINT)
		err = errors.Join(err, signalErr)
		if signalErr == nil {
			<-ctx.Done()
		}
	}
	if os.Getenv("PQL_TEST_STOP_CREDENTIAL") == "1" && completed {
		return errors.Join(err, errors.New("synthetic-Claude-credential"))
	}
	if os.Getenv("PQL_TEST_STOP_ORDINARY") == "1" && completed {
		return errors.Join(err, errors.New("synthetic ordinary stop failure"))
	}
	if os.Getenv("PQL_TEST_STOP_UNCERTAIN") == "1" && completed {
		return errors.Join(err, &agent.StopError{Cause: errors.New("synthetic stop unconfirmed")})
	}
	return err
}

func (a *descriptionTestAgent) ContainsClaudeCredential(text string) bool {
	return (os.Getenv("PQL_TEST_STOP_CREDENTIAL") == "1" || os.Getenv("PQL_TEST_LAUNCH_PRECEDENCE") == "1") && strings.Contains(text, "synthetic-Claude-credential") || os.Getenv("PQL_TEST_CHANGED_LIST_FAILURE") == "1" && strings.Contains(text, `"late_tool"`)
}

func TestSteeringDescriptionProcess(t *testing.T) {
	separator := slices.Index(os.Args, "--")
	if separator < 0 {
		return
	}
	steeringAgentFactory = func(data []byte) (steeringAgentDescription, error) {
		description, err := newSteeringAgent(data)
		if err != nil {
			return description, err
		}
		description.Name = "claude-code"
		description.Tier = "live"
		description.BuildID, err = steeringHelperIdentity()
		if err != nil {
			return description, err
		}
		description.Agent = &descriptionTestAgent{Agent: description.Agent, identity: description.BuildID, lateInterrupt: os.Getenv("PQL_TEST_LATE_INTERRUPT") == "1"}
		version := "2.1.346 (Claude Code)"
		description.ClaudeCodeVersion = &version
		description.ClaudeCode = &store.ClaudeCodeCopy{Path: "/synthetic/claude", Digest: strings.Repeat("a", 64)}
		return description, nil
	}
	os.Exit(run(os.Args[separator+1:], os.Stdin, os.Stdout, os.Stderr))
}
