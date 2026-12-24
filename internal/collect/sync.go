package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

type syncCollection struct {
	run          *observe.Invocation
	enumerations []observe.Invocation
	list         *observe.Invocation
	seed         *observe.Invocation
}

func collectEnumeration(ch plan.Check, when string, serve func(plan.Object, plan.Check) (observe.Invocation, error)) ([]observe.Invocation, error) {
	declaration := discoveryObject(discoveryObject(ch.Preimage["parameters"])["enumeration"])
	request := discoveryObject(declaration["request"])
	var runs []observe.Invocation
	for page := 1; request != nil; page++ {
		own := ch
		own.Preimage = plan.Object{}
		for k, v := range ch.Preimage {
			own.Preimage[k] = v
		}
		own.Preimage["engine_request"] = request
		inv, err := serve(plan.EnumerationKey(when, page), own)
		if err != nil {
			return nil, err
		}
		runs = append(runs, inv)
		request, _ = decide.SyncEnumerationNext(ch, page, inv.Run)
	}
	return runs, nil
}

func syncEnumerationRunnable(ch plan.Check, c observe.Controls, e decide.Evidence) bool {
	own := ch
	own.Preimage = plan.Object{}
	for k, v := range ch.Preimage {
		own.Preimage[k] = v
	}
	own.Preimage["probe"] = "enumeration"
	return mayInvoke(own, c, e)
}

func hasSyncEnumeration(p plan.Plan) bool {
	for _, ch := range p.Checks {
		if ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == "enumeration" {
			return true
		}
	}
	return false
}
