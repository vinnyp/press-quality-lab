package main

import (
	"errors"
	"fmt"
	"github.com/spf13/cobra"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
	"io"
	"os"
	"strings"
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
	if o.Mode == "offline" {
		if cmd.Flags().Changed("plan-only") || cmd.Flags().Changed("approve") || cmd.Flags().Changed("seam") || cmd.Flags().Changed("record-to") || cmd.Flags().Changed("replay-from") {
			return refuse(2, "QL1", "mode_usage")
		}
		return validateLiveSeams(o)
	}
	if scope != "conformance" && scope != "conformance+destructive" {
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
