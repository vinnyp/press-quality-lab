package main

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/standing"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

// commandOptions is the parsed request handed to the pipeline.
type commandOptions struct {
	Agent                              string
	AgentScript                        string
	TrialStore                         string
	SteeringCap                        string
	Mode                               string
	RecordTo                           string
	RecordingLimit                     uint64
	ReplayFrom                         string
	PlanOnly                           bool
	Approve                            string
	ApproveSet                         bool
	ApproveUnconfined                  bool
	Seams                              []string
	Input                              io.Reader
	JSON                               bool
	Result                             *grade.Result
	Masker                             *record.Masker
	Output                             io.Writer
	Diagnostic                         io.Writer
	SubjectFile                        string
	Scope                              []string
	BaselineSet, RetiredSet, AcceptSet bool
	Baseline                           string
	Retired                            string
	Accept                             string
	Verifier                           string
	Host                               string
	Behaviour                          string
	NamedList                          string
	NamedListSet                       bool
	ValidateEntry                      func() error
}

type rejectionError struct {
	code  int
	rule  string
	cause string
}

func (e *rejectionError) Error() string { return "rejected: " + e.rule + ": " + e.cause }

type collectionExit struct {
	code int
	err  error
}

func (e *collectionExit) Error() string {
	if e.err != nil {
		return e.err.Error()
	}
	return ""
}

var productionBuilder grade.Builder

var collectionDependencies = func(o commandOptions) grade.Dependencies {
	d := grade.Dependencies{ReadStoreRoot: store.ApplicationSupportRoot, Builder: productionBuilder}
	d.Source = func(p grade.Planned, w *throwaway.Workspace) (source observe.Source, close func() error, err error) {
		return buildGradeSource(o, p, w, d.Builder)
	}
	if useNamedStanding(o) {
		list, listErr := standing.Parse(selectedNamedList())
		d.WithdrawalNote = func(doc strictjson.Object) []string { return baselineWithdrawal(list, doc) }
		d.Standing = func() (func(grade.Host, observe.Controls) grade.Standing, error) {
			if listErr != nil {
				return nil, listErr
			}
			return standingDecision(list), nil
		}
	}
	prepareGradeDependencies(o, &d)
	prepareLiveDependencies(o, &d)
	d.ConfigureTrials = func(trials *store.TrialStore) { configureTrialSeams(o, trials, o.Diagnostic) }
	d.StopOrphan = func(p store.ProcessRecord) (bool, error) { return unconfined.StopOrphan(p.PGID, p.Start) }
	return d
}

func executeCollection(o commandOptions, anchor bool) error {
	if o.Mode == "live" && slices.Contains(o.Scope, "steering") && o.Agent == "" {
		o.Agent = "claude-code"
	}
	if o.Diagnostic != nil {
		if _, err := io.WriteString(o.Diagnostic, grade.ComputationWarning+"\n"); err != nil {
			return err
		}
		warning := ""
		switch o.Mode {
		case "live":
			warning = grade.LiveWarning
			if slices.Contains(o.Scope, "steering") && o.Agent != "scripted" {
				warning = strings.TrimSuffix(warning, ".") + " and Claude Code runs unconfined with your Claude credential, once for each trial."
			}
		case "replay":
			warning = grade.ReplayWarning
		}
		if warning != "" {
			if _, err := io.WriteString(o.Diagnostic, warning+"\n"); err != nil {
				return err
			}
		}
	}
	d := collectionDependencies(o)
	d.OfflineForeignBaseline = func(p grade.Planned) error {
		diagnostic := o.Diagnostic
		if diagnostic == nil {
			diagnostic = io.Discard
		}
		_, err := io.WriteString(diagnostic, offlineForeignBaselineMessage(offlineEdits(p))+"\n")
		return err
	}
	if o.Result != nil {
		d.Result = o.Result
	}
	prepare := d.Prepare
	if o.ValidateEntry != nil {
		d.Prepare = func() (func() error, error) {
			if err := o.ValidateEntry(); err != nil {
				var e *rejectionError
				if errors.As(err, &e) {
					return nil, &grade.Error{Code: e.code, Rule: e.rule, Cause: e.cause}
				}
				return nil, err
			}
			if prepare != nil {
				return prepare()
			}
			return nil, nil
		}
	}
	if o.Masker != nil {
		d.Masker = o.Masker
	}
	if d.Stderr == nil {
		d.Stderr = o.Diagnostic
	}
	code, err := grade.Run(grade.Options{Agent: o.Agent, AgentScript: o.AgentScript, SteeringCap: o.SteeringCap, TrialStore: o.TrialStore, Mode: plan.Mode(o.Mode), RecordTo: o.RecordTo, ReplayFrom: o.ReplayFrom, PlanOnly: o.PlanOnly, Approve: o.Approve, ApproveSet: o.ApproveSet, SubjectFile: o.SubjectFile, BaselineSet: o.BaselineSet, RetiredSet: o.RetiredSet, AcceptSet: o.AcceptSet, Scope: o.Scope, Baseline: o.Baseline, Retired: o.Retired, Accept: o.Accept, Anchor: anchor, JSON: o.JSON, NamedListSet: o.NamedListSet, Scripted: o.Verifier == "scripted"}, d, o.Output)
	return &collectionExit{code, err}
}

var runGrade = func(o commandOptions) error { return executeCollection(o, false) }
var runAnchor = func(o commandOptions) error { return executeCollection(o, true) }

func newCollectionCommand(name string, maskers ...*record.Masker) *cobra.Command {
	return collectionCommand(name, nil, maskers...)
}

func collectionCommand(name string, result *grade.Result, maskers ...*record.Masker) *cobra.Command {
	return collectionCommandDecision(name, result, nil, maskers...)
}

func collectionCommandDecision(name string, result *grade.Result, jsonDecision *bool, maskers ...*record.Masker) *cobra.Command {
	options := commandOptions{Result: result}
	if len(maskers) > 0 {
		options.Masker = maskers[0]
	}
	var scope string
	command := &cobra.Command{
		Use:   name + " <subject-file>",
		Short: "Collect evidence for " + name,
		Long:  "Collect evidence for " + name + ". The text output is not a stable interface; use --json for scripts and agents.\n\n" + grade.ComputationWarning + "\n\nOffline, live and replay run with your privileges, without confinement.\n\n" + grade.LiveWarning + "\n\n" + grade.ReplayWarning,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return &usageError{errors.New("exactly one subject-file is required")}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if result != nil {
				result.Mode = options.Mode
			}
			if jsonDecision != nil {
				options.JSON = *jsonDecision
			}
			if err := validateLiveFlags(cmd, options, scope, result); err != nil {
				return err
			}
			if options.Mode != "offline" {
				parent, err := throwaway.RunParent()
				if err != nil {
					return err
				}
				if err = recording.Recover(parent, cmd.ErrOrStderr()); err != nil {
					return err
				}
			}
			options.SubjectFile = args[0]
			options.ApproveSet = cmd.Flags().Changed("approve")
			options.NamedListSet = cmd.Flags().Changed("named-list")
			options.BaselineSet = cmd.Flags().Changed("baseline")
			options.RetiredSet = cmd.Flags().Changed("retired")
			options.AcceptSet = cmd.Flags().Changed("accept")
			options.Input = cmd.InOrStdin()
			options.Output = cmd.OutOrStdout()
			options.Diagnostic = cmd.ErrOrStderr()
			if options.Verifier != "real" && options.Verifier != "scripted" {
				return validateTestEntry(cmd, options)
			}
			options.ValidateEntry = func() error { return validateTestEntry(cmd, options) }
			options.Scope = strings.Split(scope, ",")
			if options.Mode != "offline" {
				options.Scope = strings.Split(scope, "+")
			}
			if name == "grade" {
				return runGrade(options)
			}
			return runAnchor(options)
		},
	}
	command.Flags().StringVar(&options.Mode, "mode", "offline", "Collection mode")
	command.Flags().BoolVar(&options.PlanOnly, "plan-only", false, "State the live plan without starting processes")
	command.Flags().StringVar(&options.Approve, "approve", "", "Approve digest:calls:cost:nonce")
	command.Flags().Var(&offlineApprovalFlag{approved: &options.ApproveUnconfined}, "approve-unconfined", "Approve running offline with your privileges")
	command.Flags().Lookup("approve-unconfined").NoOptDefVal = "true"
	command.Flags().StringVar(&options.ReplayFrom, "replay-from", "", "Read a recording set for replay")
	command.Flags().StringVar(&options.RecordTo, "record-to", "", "Write a live recording set")
	addLiveSeamFlag(command, &options)
	command.Flags().StringVar(&options.Agent, "agent", "", "Scripted agent (test builds only)")
	command.Flags().StringVar(&options.AgentScript, "agent-script", "", "Scripted agent input (test builds only)")
	command.Flags().StringVar(&options.TrialStore, "trial-store", "", "Scripted trial store (test builds only)")
	command.Flags().StringVar(&options.SteeringCap, "steering-cap", "", "Dollar cap on steering trials")
	command.Flags().StringVar(&scope, "scope", "conformance", "Comma-separated scope tokens offline; plus-separated tokens in live and replay")
	if name == "grade" {
		command.Flags().StringVar(&options.Baseline, "baseline", "", "Baseline file")
	} else {
		command.Flags().StringVar(&options.Retired, "retired", "", "Retired file")
		command.Flags().StringVar(&options.Accept, "accept", "", "Acceptance file")
	}
	command.Flags().BoolVar(&options.JSON, "json", false, "Print the judge output as one JSON line instead of the scorecard")
	addTestEntryFlags(command, &options)
	return command
}
