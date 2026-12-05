package main

import (
	"fmt"
	"github.com/spf13/cobra"
	"github.com/vinnyp/press-quality-lab/internal/grade"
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
	if err := validateLiveSeams(o); err != nil {
		return refuse(2, "QL58", "mode_usage")
	}
	if o.Mode == "offline" {
		if cmd.Flags().Changed("plan-only") || cmd.Flags().Changed("approve") {
			return refuse(2, "QL1", "mode_usage")
		}
		return nil
	}
	if scope != "conformance" && scope != "conformance+destructive" {
		return refuse(2, "QL1", "mode_usage")
	}
	for _, flag := range []string{"verifier", "host", "behaviour", "named-list"} {
		if cmd.Flags().Changed(flag) {
			return refuse(2, "QL1", "mode_usage")
		}
	}
	if o.Mode == "replay" {
		// U13 adds replay collection. Preserve refusal before subject processing.
		return refuse(2, "QL1", "mode_usage")
	}
	if o.PlanOnly {
		for _, flag := range []string{"approve", "baseline", "retired", "accept"} {
			if cmd.Flags().Changed(flag) {
				return refuse(2, "QL1", "mode_usage")
			}
		}
	}
	return nil
}

func prepareLiveDependencies(o commandOptions, d *grade.Dependencies) {
	if o.Mode != "live" {
		return
	}
	if f, ok := o.Input.(*os.File); ok && liveTerminal(f) {
		d.LiveConfirm = func() (bool, error) {
			if _, err := io.WriteString(o.Diagnostic, "Approve this plan? Type yes: "); err != nil {
				return false, err
			}
			var line strings.Builder
			for {
				var b [1]byte
				n, err := f.Read(b[:])
				if n > 0 {
					if b[0] == '\n' {
						break
					}
					line.WriteByte(b[0])
				}
				if err == io.EOF {
					break
				}
				if err != nil {
					return false, err
				}
				if line.Len() > 3 {
					return false, nil
				}
			}
			return line.String() == "yes", nil
		}
	}
	d.LivePreflight = func(w *throwaway.Workspace) (string, func() (bool, error), error) {
		relay, err := unconfined.CheckRelay(w)
		if err != nil {
			return "", nil, &grade.Error{Code: 70, Rule: "QL29", Cause: "relay_unusable"}
		}
		return fmt.Sprintf("%x", relay.Digest()), relay.Changed, nil
	}
	d.LiveGuard = func(s subject.File) error {
		l, ok := s["live"].(strictjson.Object)
		if !ok {
			return &grade.Error{Code: 70, Rule: "QE16", Cause: "live declarations lost"}
		}
		configs := []string{}
		if a, ok := l["config_paths"].(strictjson.Array); ok {
			for _, v := range a {
				if p, ok := v.(string); ok {
					configs = append(configs, p)
				}
			}
		}
		store, ok := s["store"].(string)
		if !ok && s["store"] != nil {
			store = ""
		}
		_, err := unconfined.NewGuard(store, configs, liveAccountHome(o))
		if err != nil {
			return &grade.Error{Code: 70, Rule: "QL22", Cause: "real_home_unreadable"}
		}
		return nil
	}
}
