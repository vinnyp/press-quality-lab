package main

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/spf13/cobra"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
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
	if o.Mode == "live" && steering && o.Agent != "scripted" && (!scriptedSteeringFlags() || slices.Contains(o.Seams, "live-agent=none")) {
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
		return runSteering(o, p, w, command, trials, path, recovery, func() (grade.LiveHomeGuard, error) { return d.LiveGuard(p.Subject) }, liveAgent)
	}
	var replaySet *recording.ReplaySet
	d.ReadReplay = func(path, origin, base string) (*grade.ReplaySet, error) {
		set, err := recording.ReadReplay(path, origin, base)
		if err != nil {
			return nil, err
		}
		replaySet = set
		return &grade.ReplaySet{Digest: set.Digest, Unusable: set.Unusable, Facts: set.Facts, Outcomes: set.Outcomes}, nil
	}
	d.ReplaySetRemoved = replaySetRemoved
	var checkedRelay *unconfined.CheckedRelay
	d.LiveSource = func(p grade.Planned, w *throwaway.Workspace, masker *record.Masker) (observe.LiveSource, func() error, error) {
		o.RecordTo = p.RecordTo
		if o.Mode == "replay" {
			source, close, err := newReplayCommandSource(o, p, w, masker, checkedRelay, replaySet)
			var refusal *unconfined.RelayRefusal
			if errors.As(err, &refusal) {
				err = errors.Join(&grade.Error{Code: 70, Rule: "QL29", Cause: refusal.Cause}, err)
			}
			return source, close, err
		}
		return newLiveCommandSource(o, p, w, masker, checkedRelay)
	}
	if f, ok := o.Input.(*os.File); ok && liveApprovalTerminal(f) {
		d.LiveConfirm = func() (bool, error) {
			if _, err := io.WriteString(record.RawWriter(o.Diagnostic), "Approve this plan? Type yes: "); err != nil {
				return false, err
			}
			return liveYes(f)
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
func liveYes(r io.Reader) (bool, error) {
	var line strings.Builder
	for {
		var b [1]byte
		n, err := r.Read(b[:])
		if n > 0 {
			if b[0] == '\n' {
				return line.String() == "yes", nil
			}
			line.WriteByte(b[0])
		}
		if err == io.EOF {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if line.Len() > 3 {
			return false, nil
		}
	}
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

// machineClaudePolicy obtains the account name from the system, never USER.
func machineClaudePolicy() (bool, error) {
	username := ""
	if runtime.GOOS == "darwin" {
		output, err := boundedClaudeCommand("/usr/bin/id", []string{"-un"})
		if err != nil {
			return false, err
		}
		username = strings.TrimSpace(string(output))
	}
	present, _, err := throwaway.ClaudeManagedPolicy(runtime.GOOS, "/", username)
	return present, err
}

// checkClaudeCode applies the machine-dependent LS37 conditions in order.
func checkClaudeCode(path string, policy func() (bool, error)) (plan.Object, error) {
	present, err := policy()
	if err != nil {
		return nil, err
	}
	if present {
		return nil, &grade.Error{Code: 2, Rule: "LS37", Cause: "agent_policy_managed"}
	}
	unavailable := func() (plan.Object, error) {
		return nil, &grade.Error{Code: 2, Rule: "LS37", Cause: "agent_unavailable"}
	}
	executable, err := throwaway.FindClaude(path)
	if err != nil {
		return unavailable()
	}
	sum, err := throwaway.DigestClaude(executable)
	if err != nil {
		return unavailable()
	}
	output, err := boundedClaudeCommand(executable, []string{"--version"})
	if err != nil {
		return unavailable()
	}
	line := strings.TrimSpace(strings.SplitN(string(output), "\n", 2)[0])
	if line == "" || !utf8.ValidString(line) || utf8.RuneCountInString(line) > 256 {
		return unavailable()
	}
	return plan.Object{"path": executable, "digest": fmt.Sprintf("%x", sum), "version": line}, nil
}

// boundedClaudeCommand owns the process through Wait, including on output overflow.
// Both streams count toward LS15's 4 KiB bound; only stdout supplies the version.
func boundedClaudeCommand(path string, arguments []string) (output []byte, err error) {
	directory, err := os.MkdirTemp("", "pql-version-")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(directory)) }()
	environment, err := steering.VersionEnvironment(directory)
	if err != nil {
		return nil, err
	}
	var mu sync.Mutex
	var stdout bytes.Buffer
	total := 0
	overflow := make(chan struct{}, 1)
	process, err := unconfined.StartClaude(unconfined.ClaudeOptions{
		Path: path, Directory: directory, Args: arguments, Environment: environment,
		ScanOverlap: 1, LineLimit: 4096, StderrLimit: 0,
		Chunk: func(channel string, data []byte) {
			mu.Lock()
			defer mu.Unlock()
			total += len(data)
			if total > 4096 {
				select {
				case overflow <- struct{}{}:
				default:
				}
				return
			}
			if channel == "stdout" {
				stdout.Write(data)
			}
		},
	})
	if err != nil {
		return nil, err
	}
	closeErr := process.CloseInput()
	done := make(chan unconfined.ClaudeResult, 1)
	go func() { done <- process.Wait() }()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	var result unconfined.ClaudeResult
	select {
	case result = <-done:
	case <-overflow:
		process.Stop()
		result = <-done
	case <-timer.C:
		process.Stop()
		result = <-done
	}
	mu.Lock()
	defer mu.Unlock()
	if closeErr != nil || result.Err != nil || result.State == nil || !result.State.Success() || result.StopRequested || total > 4096 {
		return nil, fmt.Errorf("bounded command failed")
	}
	return append([]byte(nil), stdout.Bytes()...), nil
}
