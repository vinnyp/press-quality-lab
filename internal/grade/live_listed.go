package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func listedFacts(p plan.Plan, mode plan.Mode, subject strictjson.Object, checks []collect.Check, masker *record.Masker) strictjson.Object {
	runs := []observe.Invocation{}
	results := map[string]record.Resolution{}
	for _, ch := range checks {
		runs = append(runs, ch.Invocations...)
		runs = append(runs, ch.Captures...)
		results[ch.Plan.ID] = record.Resolution{Result: ch.Result}
	}
	return record.MaskListed(record.Listed(p, mode, subject, results, runs), masker)
}
