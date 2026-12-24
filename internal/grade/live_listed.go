package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func liveListed(p plan.Plan, checks []collect.Check, masker *record.Masker) strictjson.Object {
	if len(p.Checks) == 0 || !p.Checks[0].Mode.IsLive() {
		return nil
	}
	runs := []observe.Invocation{}
	for _, ch := range checks {
		runs = append(runs, ch.Invocations...)
	}
	return record.MaskListed(record.LiveListed(p, runs), masker)
}
