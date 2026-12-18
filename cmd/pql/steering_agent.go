package main

import (
	"encoding/json"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"runtime/debug"
)

type steeringAgentDescription struct {
	Agent             agent.Agent
	Name, Tier        string
	RawSampling       json.RawMessage
	Sampling          any
	ClaudeCodeVersion *string
	ClaudeCode        *store.ClaudeCodeCopy
	BuildID           string
	Transcript        func(int, steeringTrial) ([]store.TranscriptLine, error)
}

func steeringHelperIdentity() (string, error) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "", errors.New("helper build metadata unavailable")
	}
	return gatewaywire.BuildIdentity(info)
}
