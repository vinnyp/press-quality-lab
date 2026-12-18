package main

import (
	"encoding/json"
	"errors"
	"os"
	"runtime/debug"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"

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
	driver := newSteeringClaude(a.copy, liveString(section["model"]), command, []string{"__pql_gateway"}, a.credential, liveString(liveObject(section["credential"])["env"]), w, nil, steeringTrialTimeout(o))
	return steeringAgentDescription{Agent: driver, Name: "claude-code", Tier: "live", RawSampling: json.RawMessage("null"), ClaudeCodeVersion: &version, ClaudeCode: &a.copy, BuildID: identity, Transcript: liveSteeringTranscript}, nil
}

func liveSteeringTranscript(_ int, trial steeringTrial) ([]store.TranscriptLine, error) {
	// Match encoding/json's nesting limit and bound recursive parsing of stream lines.
	const transcriptJSONDepth = 10000
	prompt, err := json.Marshal(struct {
		Text string `json:"text"`
	}{trial.Observations.Text})
	if err != nil {
		return nil, err
	}
	lines := []store.TranscriptLine{}
	var streamBytes uint64
	dropped := false
	promptSent := false
	window := 0
	gone := false
	windows := make(map[uint64]any)
	first := make(map[uint64]int)
	for i, call := range trial.Journal {
		if _, ok := first[call.Order]; !ok {
			first[call.Order] = i
		}
		if call.Outcome != "refused_outside_forwarded_set" && call.Outcome != "refused_at_cap" && !gone {
			window++
			windows[call.Order] = window
		}
		gone = gone || call.SubjectExited
	}
	for _, arrival := range trial.Arrivals {
		if arrival.Channel == "stdin" {
			promptSent = true
		}
		if arrival.Channel == "stdout" && promptSent {
			if dropped || arrival.Bytes > steering.StreamMaxBytes-streamBytes {
				dropped = true
				continue
			}
			streamBytes += arrival.Bytes
		}
		line := store.TranscriptLine{Seq: uint64(len(lines)), Channel: arrival.Channel}
		if arrival.Channel == "stdin" {
			line.Value = prompt
		} else if arrival.Channel == "journal" {
			if i, ok := first[arrival.Order]; ok {
				call := trial.Journal[i]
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
			}
			if line.Value == nil {
				continue
			}
		} else {
			data := []byte(arrival.Text)
			value, valid := strictjson.Read(data, strictjson.Bounds{Bytes: len(data), Depth: transcriptJSONDepth, NumberChars: len(data), ExponentDigits: len(data)}, nil)
			if valid {
				_, canonicalErr := jcs.Canonical(value)
				valid = canonicalErr == nil
			}
			if arrival.Channel == "stdout" && valid {
				line.Value = json.RawMessage(data)
			} else {
				text := arrival.Text
				line.Raw = &text
			}
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// steeringEventCalls uses tool-result identities to attach journal evidence to
// the emission that received it. LS27 fate pairing remains a separate multiset
// operation, including client-rejected emissions.
func steeringEventCalls(trial steeringTrial, facts *steering.TrialFacts, masker func(json.RawMessage) ([]byte, error)) error {
	type block struct {
		Type      string          `json:"type"`
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		ToolUseID string          `json:"tool_use_id"`
		Content   json.RawMessage `json:"content"`
		IsError   bool            `json:"is_error"`
	}
	type message struct {
		Content []block `json:"content"`
	}
	served := make(map[string]bool, len(facts.Served))
	for _, name := range facts.Served {
		served[name] = true
	}
	positions := map[string]uint64{}
	var position uint64
	for _, m := range trial.Observations.Messages {
		var value message
		if json.Unmarshal(m.Value, &value) != nil {
			continue
		}
		for _, b := range value.Content {
			if b.Type != "tool_use" {
				continue
			}
			if name, ok := strings.CutPrefix(b.Name, steering.ServiceToolPrefix); ok && served[name] {
				positions[b.ID] = position
				position++
			}
		}
	}
	key := func(call steering.Emission, content json.RawMessage, isError bool) (string, error) {
		if len(content) == 0 {
			content = json.RawMessage("null")
		}
		value, err := steeringArguments(content, masker)
		if err != nil {
			return "", err
		}
		return jcs.Digest(strictjson.Array{call.Name, call.Arguments, value, isError})
	}
	replies := map[string][]uint64{}
	if len(positions) != 0 {
		for _, arrival := range trial.Arrivals {
			if arrival.Channel != "stdout" {
				continue
			}
			var event struct {
				Type    string  `json:"type"`
				Message message `json:"message"`
			}
			if json.Unmarshal([]byte(arrival.Text), &event) != nil || event.Type != "user" {
				continue
			}
			for _, b := range event.Message.Content {
				index, ok := positions[b.ToolUseID]
				if b.Type != "tool_result" || !ok || index >= uint64(len(facts.Calls)) {
					continue
				}
				digest, err := key(facts.Calls[index], b.Content, b.IsError)
				if err != nil {
					return err
				}
				replies[digest] = append(replies[digest], index)
			}
		}
	}
	for i, entry := range trial.Journal {
		if len(entry.Result) == 0 {
			continue
		}
		var result struct {
			Content json.RawMessage `json:"content"`
			IsError bool            `json:"isError"`
		}
		if err := json.Unmarshal(entry.Result, &result); err != nil {
			return err
		}
		digest, err := key(steering.Emission{Name: entry.Tool, Arguments: facts.Journal[i].Arguments}, result.Content, result.IsError)
		if err != nil {
			return err
		}
		if queue := replies[digest]; len(queue) > 0 {
			index := queue[0]
			facts.Journal[i].EventCall = &index
			replies[digest] = queue[1:]
		}
	}
	return nil
}
