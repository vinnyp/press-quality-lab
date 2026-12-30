//go:build scripted

package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"

	"github.com/spf13/cobra"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// The scripted build can exercise terminal approval without a real terminal.
var liveTerminalCheck = liveTerminal

func liveApprovalTerminal(f *os.File) bool { return liveTerminalCheck(f) }

func useNamedStanding(commandOptions) bool { return true }

func addTestEntryFlags(command *cobra.Command, options *commandOptions) {
	command.Flags().StringVar(&options.NamedList, "named-list", "", "Named list override (refused)")
	command.Flags().StringVar(&options.Verifier, "verifier", "real", "Network verifier")
	command.Flags().StringVar(&options.Host, "host", "", "Scripted host file")
	command.Flags().StringVar(&options.Behaviour, "behaviour", "", "Scripted recording file")
}

func validateTestEntry(command *cobra.Command, options commandOptions) error {
	return validateScriptedEntry(command, options)
}

func validateScriptedEntry(command *cobra.Command, options commandOptions) error {
	if options.Verifier != "real" && options.Verifier != "scripted" {
		return &usageError{errors.New("unknown verifier")}
	}
	host := command.Flags().Changed("host")
	behaviour := command.Flags().Changed("behaviour")
	if (options.Verifier == "scripted" || host || behaviour) &&
		!(options.Verifier == "scripted" && host && behaviour) {
		return &rejectionError{2, "QT1", "incomplete test entry"}
	}
	return nil
}

// buildScriptedSource owns input and trace file handles. U25 must call closeTrace
// on every pipeline exit, and propagate its error.
func buildScriptedSource(options commandOptions) (*scripted.Source, func() error, error) {
	host, err := openScriptedInput(options.Host)
	if err != nil {
		return nil, nil, err
	}
	recording, err := openScriptedInput(options.Behaviour)
	if err != nil {
		return nil, nil, err
	}
	var writer io.Writer
	closeTrace := func() error { return nil }
	if path := os.Getenv(scripted.TraceEnv); path != "" {
		trace, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
		if err != nil {
			return nil, nil, err
		}
		writer = trace
		closeTrace = trace.Close
	}
	source, err := scripted.Read11(host, recording, writer)
	if err != nil {
		return nil, nil, errors.Join(err, scripted.NewTrace(writer).Required([]any{}), closeTrace())
	}

	return source, func() error { return errors.Join(source.FinishTrace(), closeTrace()) }, nil
}

func openScriptedInput(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, scriptedInputError(err)
	}
	return readScriptedInput(file)
}

func readScriptedInput(file io.ReadCloser) ([]byte, error) {
	data, readErr := io.ReadAll(io.LimitReader(file, (16<<20)+1))
	if err := errors.Join(readErr, file.Close()); err != nil {
		return nil, scriptedInputError(err)
	}
	return data, nil
}

func scriptedInputError(err error) error {
	return errors.Join(&scripted.Error{Code: 2, Rule: "QT1", Detail: "scripted input unreadable"}, err)
}

func buildGradeSource(o commandOptions, p grade.Planned, w *throwaway.Workspace, _ grade.Builder) (observe.Source, func() error, error) {
	if o.Verifier != "scripted" {
		source, err := newOfflineSource(p, w)
		return source, func() error { return nil }, err
	}
	source, close, err := buildScriptedSource(o)
	if err != nil {
		var e *scripted.Error
		if errors.As(err, &e) {
			err = &grade.Error{Code: e.Code, Rule: e.Rule, Cause: e.Detail}
		}
	}
	return source, close, err
}

// setProductionBuilder is called only by main.
func setProductionBuilder() {}

func prepareGradeDependencies(o commandOptions, d *grade.Dependencies) {
	if o.Mode == "offline" || o.Mode == "" {
		d.OfflineApproval = func(p grade.Planned) error { return approveOffline(o, p) }
	}
	if o.Verifier != "scripted" {
		d.BinaryCommit = binaryCommit
		return
	}
	var source *scripted.Source
	d.Prepare = func() (func() error, error) {
		var close func() error
		var err error
		source, close, err = buildScriptedSource(o)
		if err != nil {
			var e *scripted.Error
			if errors.As(err, &e) {
				return close, &grade.Error{Code: e.Code, Rule: e.Rule, Cause: e.Detail}
			}
		}
		return close, err
	}
	d.Host = func() (grade.Host, error) { return grade.HostFromSystem(source.System()), nil }
	d.Source = func(grade.Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
		return source, nil, nil
	}
}

func selectedNamedList() []byte { return scripted.NamedListBytes() }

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
