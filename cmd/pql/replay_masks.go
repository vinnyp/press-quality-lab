package main

import (
	"time"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
)

func (s *liveCommandSource) replayServedResponses() []decide.ReplayInvocation {
	if s.replay == nil {
		return nil
	}
	var result []decide.ReplayInvocation
	for _, inv := range s.replay.Served() {
		out := decide.ReplayInvocation{Key: observe.Key(inv.Key), Home: inv.Home}
		for _, x := range inv.Exchanges {
			name := decide.ReplayExchangeName(out.Key, observe.Exchange{Method: x.Method, Position: x.Position, Ordinal: x.Ordinal})
			out.Exchanges = append(out.Exchanges, decide.ReplayExchange{Name: name, Started: time.Duration(x.Started), Masked: x.Masked, Broken: x.Broken})
		}
		result = append(result, out)
	}
	return result
}
