package main

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func (s *liveCommandSource) replayServedResponses() []decide.ReplayInvocation {
	if s.replay == nil {
		return nil
	}
	result := make([]decide.ReplayInvocation, 0)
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

// positionReplayServed reconciles arrival ordinals only after the invocation's
// request-chain selector has finished. A mismatch is a relay handover fault.
func (s *liveCommandSource) positionReplayServed(key observe.Key, result observe.Run) error {
	if s.replay == nil || result.Live == nil {
		return nil
	}
	// QL32's learned-value end removes raw exchanges before this point. Keep
	// that explicit early end instead of treating its absent positions as a
	// second fault. Earlier invocations have already been positioned.
	if err := s.store.LearnedEnd(); err != nil {
		return err
	}
	var positions [][2]int
	for _, x := range result.Live.Exchanges {
		if x.Refusal == "" {
			positions = append(positions, [2]int{x.Position, x.Ordinal})
		}
	}
	if err := s.replay.PositionServed(strictjson.Object(key), positions); err != nil {
		sum := sha256.Sum256(strictjson.Write(strictjson.Object(key)))
		fault := &relaywire.ClientFault{Running: []string{hex.EncodeToString(sum[:])}, Err: err}
		s.store.End(fault)
		return fault
	}
	return nil
}
