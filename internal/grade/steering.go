package grade

import (
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// SteeringReport builds the report member from this run's observations. Stop is
// empty for planning and refused runs; beforePlan permits null only when
// recovery wrote nothing. Spent is the caller's exact decimal sum of charges.
func SteeringReport(in record.SteeringInput, beforePlan bool) strictjson.Object {
	if beforePlan && len(in.Added) == 0 && len(in.Failures) == 0 {
		return nil
	}
	errors := 0
	for _, trial := range in.Added {
		if trial.Observation.ErroredRow != "" {
			errors++
		}
	}
	var stop any
	if in.Stop.Kind != "" {
		stop = in.Stop.Kind
	}
	return strictjson.Object{"stop": stop, "trials": strictjson.Number(strconv.Itoa(len(in.Added))), "launch_failures": strictjson.Number(strconv.Itoa(len(in.Failures))), "errored": strictjson.Number(strconv.Itoa(errors)), "spent": in.Spent, "complete": in.Stop.Kind == "completed"}
}
