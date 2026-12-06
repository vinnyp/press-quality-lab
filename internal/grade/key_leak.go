package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
)

// resolveEndedKeyLeak reads the final relay scan even when collection ended
// before reaching the deferred probe. QL42 step 1 still precedes the relay end.
func resolveEndedKeyLeak(checks []collect.Check, source observe.LiveSource, controls observe.Controls) error {
	scanner, ok := source.(interface {
		KeyLeakEvidence() (observe.KeyLeakFacts, error)
	})
	if !ok {
		return nil
	}
	facts, err := scanner.KeyLeakEvidence()
	if err != nil {
		return err
	}
	discovery := &decide.Discovery{}
	for _, ch := range checks {
		if ch.Discovery != nil {
			discovery = ch.Discovery
			break
		}
	}
	for i := range checks {
		ch := &checks[i]
		if ch.Plan.Preimage["family"] != "key_leak" {
			continue
		}
		result := decide.Resolve(ch.Plan, controls, decide.Evidence{Discovery: discovery, KeyLeak: &facts})
		if result.Fault != nil {
			return result.Fault
		}
		ch.KeyLeak = &facts
		ch.BeforeOverride = result
		ch.Result = decide.DiscoveryOverride(ch.Plan, decide.FinalOverride(ch.Plan, result), discovery)
	}
	return nil
}
