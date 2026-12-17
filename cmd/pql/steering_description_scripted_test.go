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
	"testing"
)

type descriptionTestAgent struct {
	agent.Agent
	identity string
}

func (a *descriptionTestAgent) Launch(ctx context.Context, o agent.LaunchOptions) (agent.SessionReport, error) {
	if o.BuildID != a.identity {
		return agent.SessionReport{}, &agent.LaunchFailure{Row: "launch_helper", Cause: errors.New("description build identity was not passed to listener")}
	}
	return a.Agent.Launch(ctx, o)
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
		description.Agent = &descriptionTestAgent{Agent: description.Agent, identity: description.BuildID}
		version := "2.1.346 (Claude Code)"
		description.ClaudeCodeVersion = &version
		description.ClaudeCode = &store.ClaudeCodeCopy{Path: "/synthetic/claude", Digest: strings.Repeat("a", 64)}
		return description, nil
	}
	os.Exit(run(os.Args[separator+1:], os.Stdin, os.Stdout, os.Stderr))
}
