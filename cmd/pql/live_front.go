package main

import (
	"errors"
	"fmt"
	"github.com/spf13/cobra"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
)

func validateLiveFlags(cmd *cobra.Command, o commandOptions, scope string, result *grade.Result) error {
	refuse := func(code int, rule, cause string) error {
		if result != nil {
			result.Refusal = strictjson.Object{"rule": rule, "cause": cause}
		}
		return &rejectionError{code, rule, cause}
	}
	if o.Mode != "offline" && o.Mode != "live" && o.Mode != "replay" {
		if result != nil {
			result.Mode = "not_determined"
		}
		return refuse(64, "QL1", "unknown_mode")
	}
	if o.Mode != "offline" && cmd.Flags().Changed("approve-unconfined") {
		if _, err := io.WriteString(cmd.ErrOrStderr(), "Use --approve for this mode.\n"); err != nil {
			return err
		}
		return refuse(2, "QL1", "mode_usage")
	}
	if o.Mode == "offline" && cmd.Flags().Changed("approve") {
		if _, err := io.WriteString(cmd.ErrOrStderr(), "Use --approve-unconfined for offline mode.\n"); err != nil {
			return err
		}
		return refuse(2, "QL1", "mode_usage")
	}
	steering := slices.Contains(strings.FieldsFunc(scope, func(r rune) bool { return r == '+' || r == ',' }), "steering")
	if result != nil {
		result.SteeringRequested = o.Mode == "live" && steering
	}
	if (o.Mode == "offline" || o.Mode == "replay") && cmd.Flags().Changed("steering-cap") {
		return refuse(2, "QL1", "mode_usage")
	}
	if o.Mode == "offline" {
		if scriptedSteeringFlags() {
			for _, flag := range []string{"agent", "agent-script", "trial-store"} {
				if cmd.Flags().Changed(flag) {
					return refuse(2, "QL1", "mode_usage")
				}
			}
		}
		if steering {
			return refuse(2, "QL1", "mode_usage")
		}
		if cmd.Flags().Changed("plan-only") || cmd.Flags().Changed("approve") || cmd.Flags().Changed("seam") || cmd.Flags().Changed("record-to") || cmd.Flags().Changed("replay-from") {
			return refuse(2, "QL1", "mode_usage")
		}
		if err := validateSteeringFlags(cmd, o, steering); err != nil {
			return refuse(2, "QL58", "mode_usage")
		}
		return validateLiveSeams(o)
	}
	if scope != "conformance" && scope != "conformance+destructive" && !(o.Mode == "live" && (scope == "steering" || scope == "conformance+steering" || scope == "conformance+destructive+steering")) {
		return refuse(2, "QL1", "mode_usage")
	}
	for _, flag := range []string{"verifier", "host", "behaviour", "named-list"} {
		if cmd.Flags().Changed(flag) {
			return refuse(2, "QL1", "mode_usage")
		}
	}
	if o.Mode == "live" && cmd.Flags().Changed("replay-from") {
		return refuse(2, "QL1", "mode_usage")
	}
	if scriptedSteeringFlags() && o.Mode == "replay" {
		for _, flag := range []string{"agent", "agent-script", "trial-store"} {
			if cmd.Flags().Changed(flag) {
				return refuse(2, "QL1", "mode_usage")
			}
		}
	}
	if o.Mode == "replay" {
		for _, flag := range []string{"plan-only", "approve", "record-to"} {
			if cmd.Flags().Changed(flag) {
				return refuse(2, "QL1", "mode_usage")
			}
		}
	}
	if o.PlanOnly {
		for _, flag := range []string{"approve", "baseline", "retired", "accept"} {
			if cmd.Flags().Changed(flag) {
				return refuse(2, "QL1", "mode_usage")
			}
		}
	}
	if err := validateLiveSeams(o); err != nil {
		return refuse(2, "QL58", "mode_usage")
	}
	if err := validateSteeringFlags(cmd, o, steering); err != nil {
		return refuse(2, "QL58", "mode_usage")
	}
	if o.Mode == "live" && steering && o.Agent != "scripted" && scriptedSteeringFlags() && slices.Contains(o.Seams, "live-agent=none") {
		return refuse(2, "QL1", "mode_usage")
	}
	validCap, capErr := regexp.MatchString(`^(0|[1-9][0-9]*)(\.[0-9]*[1-9])?$`, o.SteeringCap)
	if cmd.Flags().Changed("steering-cap") && (!steering || capErr != nil || !validCap) {
		return refuse(2, "QL58", "mode_usage")
	}
	if scope == "steering" && cmd.Flags().Changed("record-to") {
		return refuse(2, "QL58", "mode_usage")
	}
	if o.Mode == "replay" && o.ReplayFrom == "" {
		return refuse(2, "QL1", "mode_usage")
	}
	return nil
}

func prepareLiveDependencies(o commandOptions, d *grade.Dependencies) {
	if o.Mode != "live" && o.Mode != "replay" {
		return
	}
	d.LiveRecordingLocation = func(target string, s subject.File, bindings map[string]string) error {
		if target == "" {
			return nil
		}
		if err := recording.CheckLocation(target, liveSyntheticEligible(s, bindings)); err != nil {
			return &grade.Error{Code: 2, Rule: "QL24", Cause: "recording_location"}
		}
		return nil
	}
	d.SteeringPreflight = func() (plan.Object, error) {
		return checkClaudeCode(os.Getenv("PATH"), machineClaudePolicy)
	}
	configureSteeringAgent(d)
	var liveAgent steeringLiveAgent
	d.SteeringCredential = func(value string) { liveAgent.credential = value }
	d.SteeringCopy = func(copy store.ClaudeCodeCopy) { liveAgent.copy = copy }
	configureSteeringClock(o, d)
	d.SteeringRun = func(p grade.Planned, w *throwaway.Workspace, source observe.LiveSource, trials *store.TrialStore, path string, recovery store.Recovery) (record.SteeringInput, error) {
		command, ok := source.(*liveCommandSource)
		if !ok {
			return record.SteeringInput{}, fmt.Errorf("steering source required")
		}
		return runSteering(o, p, w, command, trials, path, recovery, func() (grade.LiveHomeGuard, error) { return d.LiveGuard(p.Subject) }, &liveAgent)
	}
	var replaySet *recording.ReplaySet
	var replayServed func() []decide.ReplayInvocation
	d.ReadReplay = func(path, origin, base string) (*grade.ReplaySet, error) {
		set, err := recording.ReadReplay(path, origin, base)
		if err != nil {
			return nil, err
		}
		replaySet = set
		replayServed = nil
		return &grade.ReplaySet{Digest: set.Digest, Unusable: set.Unusable, Facts: set.Facts, Outcomes: set.Outcomes, Served: func() []decide.ReplayInvocation {
			if replayServed == nil {
				return nil
			}
			return replayServed()
		}}, nil
	}
	d.ReplaySetRemoved = replaySetRemoved
	var checkedRelay *unconfined.CheckedRelay
	d.LiveSource = func(p grade.Planned, w *throwaway.Workspace, masker *record.Masker) (observe.LiveSource, func() error, error) {
		o.RecordTo = p.RecordTo
		if o.Mode == "replay" {
			source, close, err := newReplaySource(o, p, w, masker, checkedRelay, replaySet)
			if command, ok := source.(*liveCommandSource); ok {
				replayServed = command.replayServedResponses
			}
			return source, close, classifyRelayRefusal(err)
		}
		source, close, err := newLiveSource(o, p, w, masker, checkedRelay)
		return source, close, classifyRelayRefusal(err)
	}
	if f, ok := o.Input.(*os.File); ok && liveApprovalTerminal(f) {
		d.LiveConfirm = func() (bool, error) {
			return liveYesPrompt(f, record.RawWriter(o.Diagnostic), "Approve this plan? Type yes: ")
		}
	}
	d.LivePreflight = func(w *throwaway.Workspace) (string, func() (bool, error), error) {
		relay, err := unconfined.CheckRelay(w)
		if err != nil {
			return "", nil, livePreflightError(err)
		}
		checkedRelay = relay
		return fmt.Sprintf("%x", relay.Digest()), relay.Changed, nil
	}
	d.LiveGuard = func(s subject.File) (grade.LiveHomeGuard, error) {
		l, ok := s["live"].(strictjson.Object)
		if !ok {
			return nil, &grade.Error{Code: 70, Rule: "QE16", Cause: "live declarations lost"}
		}
		configs := []string{}
		if a, ok := l["config_paths"].(strictjson.Array); ok {
			for _, v := range a {
				if p, ok := v.(string); ok {
					configs = append(configs, p)
				}
			}
		}
		var store string
		if value, ok := s["store"].(string); ok {
			store = value
		}
		guard, err := unconfined.NewGuard(store, configs, liveAccountHome(o))
		if err != nil {
			return nil, errors.Join(&grade.Error{Code: 70, Rule: "QL22", Cause: "real_home_unreadable"}, err)
		}
		return guard, nil
	}
}

// liveYes accepts the terminal answer verbatim, without trimming whitespace.
func liveYes(r io.Reader) (bool, error) { return liveYesPrompt(r, nil, "") }

func liveYesPrompt(r io.Reader, diagnostic io.Writer, prompt string) (bool, error) {
	var signals chan os.Signal
	f, terminal := r.(*os.File)
	if terminal {
		signals = make(chan os.Signal, 4)
		for _, sig := range []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT} {
			if !signal.Ignored(sig) {
				signal.Notify(signals, sig)
			}
		}
		defer signal.Stop(signals)
	}
	if diagnostic != nil {
		if _, err := io.WriteString(diagnostic, prompt); err != nil {
			return false, err
		}
	}
	var answer [4]byte
	length := 0
	for {
		if terminal {
			select {
			case sig := <-signals:
				return false, &grade.Error{Code: 70, Rule: "QE16", Cause: fmt.Sprintf("interrupted by %s", sig)}
			default:
			}
			ready, e := approvalInputReady(f)
			if errors.Is(e, syscall.EINTR) {
				continue
			}
			if e != nil {
				return false, e
			}
			if !ready {
				continue
			}
		}
		var b [1]byte
		n, err := r.Read(b[:])
		if n > 0 {
			if b[0] == 3 {
				return false, &grade.Error{Code: 70, Rule: "QE16", Cause: "interrupted by interrupt"}
			}
			if b[0] == '\n' || b[0] == '\r' {
				return length == 3 && string(answer[:3]) == "yes", nil
			}
			if length < len(answer) {
				answer[length] = b[0]
				length++
			}
		}
		if err == io.EOF {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}

}

// newLiveSource and newReplaySource are the seams tests replace to inject a
// relay failure.
var (
	newLiveSource   = newLiveCommandSource
	newReplaySource = newReplayCommandSource
)

// classifyRelayRefusal gives a relay refusal its QL29 report in every mode
// (QL59): without it a refusal from the relay start in a live grade is an
// engine fault and loses its LS34 lines.
func classifyRelayRefusal(err error) error {
	var refusal *unconfined.RelayRefusal
	if errors.As(err, &refusal) {
		return errors.Join(&grade.Error{Code: 70, Rule: "QL29", Cause: refusal.Cause}, err)
	}
	return err
}

func livePreflightError(err error) error {
	var refusal *unconfined.RelayRefusal
	if errors.As(err, &refusal) && refusal.Cause == "relay_unusable" {
		return errors.Join(&grade.Error{Code: 70, Rule: "QL29", Cause: "relay_unusable"}, err)
	}
	return err
}

// validateSteeringFlags applies the first three numbered usage conditions.
func validateSteeringFlags(cmd *cobra.Command, o commandOptions, steering bool) error {
	agent, script, trials := cmd.Flags().Changed("agent"), cmd.Flags().Changed("agent-script"), cmd.Flags().Changed("trial-store")
	if !scriptedSteeringFlags() {
		if agent || script || trials {
			return errors.New("scripted flags unavailable")
		}
		return nil
	}
	if agent || script || trials {
		if !steering || !agent || o.Agent != "scripted" || !script || !trials {
			return errors.New("incomplete scripted entry")
		}
		root, err := store.ApplicationSupportRoot()
		if err != nil {
			return err
		}
		live, err := resolveSteeringPath(filepath.Join(root, "steering"))
		if err != nil {
			return err
		}
		target, err := resolveSteeringPath(o.TrialStore)
		if err != nil {
			return err
		}
		inside, err := store.SteeringPathInside(live, target)
		if err != nil {
			return err
		}
		if inside {
			return errors.New("scripted store overlaps live store")
		}
	}
	return nil
}

// Resolve the entire path as an ancestor, so final links and link/.. keep
// their filesystem meaning before the missing suffix is normalized.
func resolveSteeringPath(path string) (string, error) {
	return store.ResolveSteeringPath(path)
}
