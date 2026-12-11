//go:build steering_probe

// Package steeringprobe collects observations from explicitly approved exploratory trials.
package steeringprobe

import (
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strconv"
)

var decimal = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

func positiveDecimal(s string) (*big.Rat, error) {
	if !decimal.MatchString(s) {
		return nil, fmt.Errorf("positive decimal required")
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok || r.Sign() <= 0 {
		return nil, fmt.Errorf("positive decimal required")
	}
	return r, nil
}

// RunApproved prints the approvals and complete plan before invoking any trial.
// The callback returns the trial's reported dollar cost; absent costs stop the run.
func RunApproved(getenv func(string) string, out io.Writer, names []string, run func(string) (string, error)) (string, error) {
	countText, ceilingText := getenv("PQL_PROBE_TRIALS"), getenv("PQL_PROBE_CEILING_USD")
	count, err := strconv.Atoi(countText)
	if err != nil || count <= 0 {
		return "", fmt.Errorf("PQL_PROBE_TRIALS must be a positive integer")
	}
	ceiling, err := positiveDecimal(ceilingText)
	if err != nil {
		return "", fmt.Errorf("PQL_PROBE_CEILING_USD: %w", err)
	}
	if _, err := fmt.Fprintf(out, "PQL_PROBE_TRIALS=%s PQL_PROBE_CEILING_USD=%s\nplanned trials: %q\n", countText, ceilingText, names); err != nil {
		return "", err
	}
	sum := new(big.Rat)
	for i, name := range names {
		if i >= count {
			return "trial_count", nil
		}
		if sum.Cmp(ceiling) >= 0 {
			return "cost_ceiling", nil
		}
		cost, err := run(name)
		if err != nil {
			return "trial_error", err
		}
		if !decimal.MatchString(cost) {
			return "cost_unknown", fmt.Errorf("reported cost missing or invalid")
		}
		value, ok := new(big.Rat).SetString(cost)
		if !ok {
			return "cost_unknown", fmt.Errorf("invalid reported cost")
		}
		sum.Add(sum, value)
	}
	if sum.Cmp(ceiling) >= 0 {
		return "cost_ceiling", nil
	}
	if len(names) >= count {
		return "trial_count", nil
	}
	return "plan_complete", nil
}
