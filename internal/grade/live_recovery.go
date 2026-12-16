package grade

import (
	"fmt"
	"io"
	"math/big"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/scorecard"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func (r Result) recoveryReport() strictjson.Object {
	if r.statedPlan == nil && len(r.recovery.Trials) == 0 && len(r.recovery.LaunchFailures) == 0 {
		return nil
	}
	spent := new(big.Rat)
	precision := 0
	for _, trial := range r.recovery.Trials {
		if _, frac, ok := strings.Cut(trial.CostCharged, "."); ok && len(frac) > precision {
			precision = len(frac)
		}
		charge, ok := new(big.Rat).SetString(trial.CostCharged)
		if ok {
			spent.Add(spent, charge)
		}
	}
	// Stored charges are terminating decimals. Keep their exact shortest spelling.
	cost := spent.FloatString(precision)
	for strings.Contains(cost, ".") && cost[len(cost)-1] == '0' {
		cost = cost[:len(cost)-1]
	}
	if cost[len(cost)-1] == '.' {
		cost = cost[:len(cost)-1]
	}
	return strictjson.Object{"stop": nil, "trials": strictjson.Number(fmt.Sprint(len(r.recovery.Trials))), "launch_failures": strictjson.Number(fmt.Sprint(len(r.recovery.LaunchFailures))), "errored": strictjson.Number(fmt.Sprint(len(r.recovery.Trials))), "spent": cost, "complete": false}
}

func (r Result) recoveryLines(out io.Writer, json bool) error {
	if json {
		return nil
	}
	recovered := []int{}
	for _, trial := range r.recovery.Trials {
		recovered = append(recovered, int(trial.Launch))
	}
	failures := strictjson.Array{}
	for _, launch := range r.recovery.LaunchFailures {
		if !r.SteeringRequested {
			recovered = append(recovered, int(launch.Launch))
			continue
		}
		if launch.Row != nil {
			failures = append(failures, strictjson.Object{"row": *launch.Row})
		}
	}
	lines, err := scorecard.SteeringLines(scorecard.SteeringLinesInput{Record: strictjson.Object{"launch_failures": failures}, Recovered: recovered})
	if err != nil {
		return err
	}
	for _, line := range lines {
		if _, err := fmt.Fprintln(out, Escape(line)); err != nil {
			return err
		}
	}
	return nil
}
