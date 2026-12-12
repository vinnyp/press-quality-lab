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

func parseDecimal(s string) (*big.Rat, bool) {
	if !decimal.MatchString(s) {
		return nil, false
	}
	r, _ := new(big.Rat).SetString(s)
	return r, true
}

func positiveDecimal(s string) (*big.Rat, error) {
	r, ok := parseDecimal(s)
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
	capText := getenv("PQL_PROBE_MAX_BUDGET_USD")
	cap, err := positiveDecimal(capText)
	if err != nil {
		return "", fmt.Errorf("PQL_PROBE_MAX_BUDGET_USD: %w", err)
	}
	if _, err := fmt.Fprintf(out, "PQL_PROBE_TRIALS=%s PQL_PROBE_CEILING_USD=%s PQL_PROBE_MAX_BUDGET_USD=%s\nplanned trials: %q\n", countText, ceilingText, capText, names); err != nil {
		return "", err
	}
	planned := min(count, len(names))
	budget := new(big.Rat).Mul(cap, new(big.Rat).SetInt64(int64(planned)))
	if budget.Cmp(ceiling) > 0 {
		return "", fmt.Errorf("planned trial budgets exceed PQL_PROBE_CEILING_USD")
	}
	sum := new(big.Rat)
	for i, name := range names {
		if i >= count {
			return "trial_count", nil
		}
		if sum.Cmp(ceiling) >= 0 || new(big.Rat).Add(sum, cap).Cmp(ceiling) > 0 {
			return "cost_ceiling", nil
		}
		cost, err := run(name)
		if err != nil {
			return "trial_error", err
		}
		value, ok := parseDecimal(cost)
		if !ok {
			return "cost_unknown", fmt.Errorf("reported cost missing or invalid")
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
