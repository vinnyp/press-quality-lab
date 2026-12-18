package main

import (
	"encoding/json"
	"errors"
	"os"
	"runtime/debug"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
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

// steeringLiveAgent retains the private binding and approved copy for this run.
type steeringLiveAgent struct {
	credential string
	copy       store.ClaudeCodeCopy
}

func (a steeringLiveAgent) description(o commandOptions, p grade.Planned, w *throwaway.Workspace, trials *store.TrialStore) (steeringAgentDescription, error) {
	command, err := os.Executable()
	if err != nil {
		return steeringAgentDescription{}, err
	}
	identity, err := steeringHelperIdentity()
	if err != nil {
		return steeringAgentDescription{}, err
	}
	section := liveObject(p.StatedPlan["steering"])
	version := liveString(liveObject(section["claude_code"])["version"])
	driver := newSteeringClaude(a.copy, liveString(section["model"]), command, []string{"__pql_gateway"}, a.credential, liveString(liveObject(section["credential"])["env"]), w, trials.ContainsCredential, steeringTrialTimeout(o))
	return steeringAgentDescription{Agent: driver, Name: "claude-code", Tier: "live", RawSampling: json.RawMessage("null"), ClaudeCodeVersion: &version, ClaudeCode: &a.copy, BuildID: identity, Transcript: liveSteeringTranscript}, nil
}

func liveSteeringTranscript(_ int, trial steeringTrial) ([]store.TranscriptLine, error) {
	prompt, err := json.Marshal(struct {
		Text string `json:"text"`
	}{trial.Observations.Text})
	if err != nil {
		return nil, err
	}
	lines := []store.TranscriptLine{}
	var streamBytes uint64
	dropped := false
	window := 0
	gone := false
	windows := make(map[uint64]any)
	for _, call := range trial.Journal {
		if call.Outcome != "refused_outside_forwarded_set" && call.Outcome != "refused_at_cap" && !gone {
			window++
			windows[call.Order] = window
		}
		gone = gone || call.SubjectExited
	}
	for _, arrival := range trial.Arrivals {
		if arrival.Channel == "stdout" {
			if dropped || arrival.Bytes > 67108864-streamBytes {
				dropped = true
				continue
			}
			streamBytes += arrival.Bytes
		}
		line := store.TranscriptLine{Seq: uint64(len(lines)), Channel: arrival.Channel}
		if arrival.Channel == "stdin" {
			line.Value = prompt
		} else if arrival.Channel == "journal" {
			for _, call := range trial.Journal {
				if call.Order != arrival.Order {
					continue
				}
				fate := call.Outcome
				switch fate {
				case "refused_outside_forwarded_set":
					fate = "undeclared"
				case "refused_at_cap":
					fate = "cap"
				}
				line.Value, err = json.Marshal(struct {
					Order      uint64          `json:"order"`
					Connection int             `json:"connection"`
					Name       string          `json:"name"`
					Arguments  json.RawMessage `json:"arguments"`
					Outcome    string          `json:"outcome"`
					Window     any             `json:"window"`
				}{call.Order - 1, 0, call.Tool, call.Arguments, fate, windows[call.Order]})
				if err != nil {
					return nil, err
				}
				break
			}
			if line.Value == nil {
				continue
			}
		} else if arrival.Channel == "stdout" && json.Valid([]byte(arrival.Text)) {
			line.Value = json.RawMessage(arrival.Text)
		} else {
			text := arrival.Text
			line.Raw = &text
		}
		lines = append(lines, line)
	}
	return lines, nil
}
