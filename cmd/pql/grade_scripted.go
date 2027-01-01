//go:build scripted

package main

import (
	"encoding/json"
	"errors"
	"os"
	"slices"

	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// The scripted build can exercise terminal approval without a real terminal.
var liveTerminalCheck = liveTerminal

func liveApprovalTerminal(f *os.File) bool { return liveTerminalCheck(f) }

func newSteeringAgent(data []byte) (steeringAgentDescription, error) {
	s, err := scripted.ReadAgentScriptBytes(data)
	if err != nil {
		return steeringAgentDescription{}, err
	}
	a, err := scripted.NewAgent(s)
	if err != nil {
		return steeringAgentDescription{}, err
	}
	sampling, ok := readScriptedSampling(s)
	if !ok {
		return steeringAgentDescription{}, errors.New("invalid sampling")
	}
	description := steeringAgentDescription{Agent: a, Name: "scripted", Tier: "scripted", RawSampling: s.Sampling, Sampling: sampling, BuildID: "pql", Transcript: func(ordinal int, trial steeringTrial) ([]store.TranscriptLine, error) {
		return scriptedSteeringTranscript(s, ordinal, trial)
	}}
	return description, nil
}

func readScriptedSampling(s *scripted.AgentScript) (any, bool) {
	return strictjson.Read(s.Sampling, strictjson.Bounds{Bytes: len(s.Sampling), Depth: 64, NumberChars: 128, ExponentDigits: 8}, nil)
}

func configureSteeringAgent(d *grade.Dependencies) {
	d.SteeringSampling = func(data []byte) (any, error) {
		s, e := scripted.ReadAgentScriptBytes(data)
		if e != nil {
			return nil, e
		}
		v, _ := readScriptedSampling(s)
		return v, nil
	}
}

func scriptedSteeringTranscript(script *scripted.AgentScript, trialOrdinal int, trial steeringTrial) ([]store.TranscriptLine, error) {
	text, e := json.Marshal(struct {
		Text string `json:"text"`
	}{trial.Observations.Text})
	if e != nil {
		return nil, e
	}
	lines := []store.TranscriptLine{{Seq: 0, Channel: "stdin", Value: text}}
	journalIndex := 0
	window := 0
	gone := false
	for mi, message := range trial.Observations.Messages {
		lines = append(lines, store.TranscriptLine{Seq: uint64(len(lines)), Channel: "stdout", Value: message.Value})
		input := script.Launches[trialOrdinal].Messages[mi]
		for ci := range input.Calls {
			if slices.Contains(input.Rejected, ci) || slices.Contains(input.Unsent, ci) || journalIndex >= len(trial.Journal) {
				continue
			}
			arrival := trial.Journal[journalIndex]
			fate := arrival.Outcome
			switch fate {
			case gateway.OutcomeRefusedOutsideForwardedSet:
				fate = "undeclared"
			case gateway.OutcomeRefusedAtCap:
				fate = "cap"
			}
			var ordinal any
			if fate != "undeclared" && fate != "cap" && !gone {
				window++
				ordinal = window
			}
			gone = gone || arrival.SubjectExited
			raw, e := json.Marshal(struct {
				Order      int             `json:"order"`
				Connection int             `json:"connection"`
				Name       string          `json:"name"`
				Arguments  json.RawMessage `json:"arguments"`
				Outcome    string          `json:"outcome"`
				Window     any             `json:"window"`
			}{journalIndex, 0, arrival.Tool, arrival.Arguments, fate, ordinal})
			if e != nil {
				return nil, e
			}
			lines = append(lines, store.TranscriptLine{Seq: uint64(len(lines)), Channel: "journal", Value: raw})
			journalIndex++
		}
	}

	return lines, nil
}
