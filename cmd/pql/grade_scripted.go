//go:build scripted

package main

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"os"

	"github.com/spf13/cobra"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
)

// The scripted build can exercise terminal approval without a real terminal.
var liveTerminalCheck = liveTerminal

func liveApprovalTerminal(f *os.File) bool { return liveTerminalCheck(f) }

func addTestEntryFlags(command *cobra.Command, options *commandOptions) {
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

func buildGradeSource(o commandOptions, p grade.Planned, w *throwaway.Workspace, builder grade.Builder) (observe.Source, func() error, error) {
	if o.Verifier != "scripted" {
		source, err := confine.NewSource(p, p.Host, w, p.Launcher, builder)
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
func setProductionBuilder() { productionBuilder = confine.ProductionBuilder() }

func prepareGradeDependencies(o commandOptions, d *grade.Dependencies) {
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

func newSteeringAgent(data []byte) (agent.Agent, error) {
	s, e := scripted.ReadAgentScriptBytes(data)
	if e != nil {
		return nil, e
	}
	return scripted.NewAgent(s)
}
func configureSteeringAgent(d *grade.Dependencies) {
	d.SteeringSampling = func(data []byte) (any, error) {
		s, e := scripted.ReadAgentScriptBytes(data)
		if e != nil {
			return nil, e
		}
		v, _ := strictjson.Read(s.Sampling, strictjson.Bounds{Bytes: len(s.Sampling), Depth: 64, NumberChars: 128, ExponentDigits: 8}, nil)
		return v, nil
	}
}
