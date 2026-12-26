package decide

import (
	"reflect"
	"sort"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

type ReplayExchange struct {
	Name           string
	Started        time.Duration
	Masked, Broken bool
}
type ReplayInvocation struct {
	Key       observe.Key
	Home      string
	Exchanges []ReplayExchange
}

// ReplayDependencies selects only served response bodies, preserving request order.
// Homes are opaque identities supplied by the replay source, never published.
func ReplayDependencies(ch plan.Check, p plan.Plan, served []ReplayInvocation, guard bool) []ReplayExchange {
	if ch.Subject == nil {
		for _, planned := range p.Checks {
			if planned.ID == ch.ID {
				ch.Subject = planned.Subject
				break
			}
		}
	}
	keys := ch.Keys
	e := Evidence{}
	var owning []int
	for i, inv := range served {
		own := false
		for _, key := range keys {
			own = own || reflect.DeepEqual(inv.Key, observe.Key(key))
		}
		observation := observe.Invocation{Key: inv.Key}
		if own {
			owning = append(owning, i)
			e.Invocations = append(e.Invocations, observation)
		} else {
			e.Captures = append(e.Captures, observation)
		}
	}

	explicit := append(comparedInvocations(ch, e), computationReads(ch, e)...)
	var out []ReplayExchange
	for i, inv := range served {
		selected := false
		// Responses of invocations the check judges.
		for _, key := range keys {
			if reflect.DeepEqual(inv.Key, observe.Key(key)) {
				selected = true
			}
		}
		// Responses read or compared explicitly, including an earlier tool call.
		for _, read := range explicit {
			if reflect.DeepEqual(inv.Key, read.Key) {
				selected = true
			}
		}
		// Earlier invocations of a home the check uses. Server starts count too.
		for _, j := range owning {
			later := served[j]
			if j <= i || inv.Home == "" || inv.Home != later.Home {
				continue
			}
			if guard && later.Key["kind"] == "tool_call" && inv.Key["kind"] == "tool_call" && reflect.DeepEqual(inv.Key["start"], later.Key["start"]) {
				continue
			}
			selected = true
		}
		if selected {
			out = append(out, inv.Exchanges...)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Started < out[j].Started })
	return out
}

// ReplayExchangeName uses the same canonical QL40 name as other causes.
func ReplayExchangeName(key observe.Key, x observe.Exchange) string { return exchangeName(key, x) }
