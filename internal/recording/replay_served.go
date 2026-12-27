package recording

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// ServedExchange describes a response actually served, in replay coordinates.
// It never carries a check outcome or the response text into a report.
type ServedExchange struct {
	Method            string
	Position, Ordinal int
	Started           int64
	Masked, Broken    bool
}

// ServedInvocation retains an opaque home identity even if it made no request.
type ServedInvocation struct {
	positioned bool
	arrivals   []int
	Key        strictjson.Object
	Home       string
	Exchanges  []ServedExchange
}
type servedMatch struct {
	id       string
	row      strictjson.Object
	observed bool
}

func (r *Replayer) registerServed(key strictjson.Object, home string) *ServedInvocation {
	for _, inv := range r.served {
		if reflect.DeepEqual(inv.Key, key) {
			if home != "" {
				inv.Home = home
			}
			return inv
		}
	}
	inv := &ServedInvocation{Key: key, Home: home}
	r.served = append(r.served, inv)
	return inv
}

// RegisterInvocation records launch order and home sharing, including a launch
// with no exchanges. The home is private context, never a published path.
func (r *Replayer) RegisterInvocation(key strictjson.Object, home string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.registerServed(key, home)
}

// ObserveServed binds matched recording provenance to the relay's actual
// position, ordinal and request-start clock. Completion order is not arrival
// order; the caller orders these facts by the request-start clock.
func (r *Replayer) ObserveServed(frame *relaywire.Exchange) error {
	if frame.Class == "unmatched" {
		r.mu.Lock()
		defer r.mu.Unlock()
		if inv := r.servedByID[frame.Invocation]; inv != nil {
			inv.arrivals = append(inv.arrivals, int(frame.Position))
		}
		return nil
	}
	var request replayRequest
	var timing struct{ Start int64 }
	var attr struct {
		Ordinal     int
		ReplayMatch string `json:"replay_match"`
	}
	if err := json.Unmarshal(frame.Request, &request); err != nil {
		return err
	}
	if err := json.Unmarshal(frame.Timing, &timing); err != nil {
		return err
	}
	if err := json.Unmarshal(frame.Attribution, &attr); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	inv := r.servedByID[frame.Invocation]
	if inv == nil {
		return nil
	} // Identity exchanges have no registered replay invocation.
	inv.arrivals = append(inv.arrivals, int(frame.Position))
	// Refusal frames never reach this method. Unmatched requests are handled
	// above; identity exchanges have no replay invocation. Foreign-credential
	// refusals, locally injected bounds and cancelled matches can have no id.
	if attr.ReplayMatch == "" {
		if frame.Class == "answered" {
			return fmt.Errorf("answered replay exchange has no match id")
		}
		return nil
	}
	for i := range r.pending[frame.Invocation] {
		match := &r.pending[frame.Invocation][i]
		if match.observed || match.id != attr.ReplayMatch {
			continue
		}
		match.observed = true
		masked, broken := ReplayBodyMasks(replayString(r.set.Facts["recording_version"]), match.row)
		ordinal := attr.Ordinal
		if ordinal == 0 {
			ordinal = 1
		}
		inv.Exchanges = append(inv.Exchanges, ServedExchange{Method: request.Method, Position: int(frame.Position), Ordinal: ordinal, Started: timing.Start, Masked: masked, Broken: broken})
		return nil
	}
	return fmt.Errorf("replay exchange has unknown or already observed match id")
}

// Served snapshots all replay invocations after collection has closed them.
func (r *Replayer) Served() []ServedInvocation {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]ServedInvocation, 0, len(r.served))
	for _, inv := range r.served {
		copy := *inv
		copy.Exchanges = append([]ServedExchange(nil), inv.Exchanges...)
		out = append(out, copy)
	}
	return out
}

// PositionServed uses the positions and ordinals already computed by QL37's
// request-chain selector. Its input includes unmatched responses, but refusals
// carry no arrival ordinal and are left out by the caller.
func (r *Replayer) PositionServed(key strictjson.Object, positions [][2]int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, inv := range r.served {
		if !reflect.DeepEqual(inv.Key, key) {
			continue
		}
		// A start can be reached through several calls and then observed itself.
		// Its positions are final after the first successful reconciliation.
		if inv.positioned {
			return nil
		}
		arrivals := append([]int(nil), inv.arrivals...)
		sort.Ints(arrivals)
		if len(arrivals) != len(positions) {
			return fmt.Errorf("replay arrival and position counts differ: %d and %d", len(arrivals), len(positions))
		}
		byArrival := map[int][2]int{}
		for i, arrival := range arrivals {
			byArrival[arrival] = positions[i]
		}
		for i := range inv.Exchanges {
			x := &inv.Exchanges[i]
			if position, ok := byArrival[x.Position]; ok {
				x.Position, x.Ordinal = position[0], position[1]
			}
		}
		inv.positioned = true
		return nil
	}
	if len(positions) != 0 {
		return fmt.Errorf("replay positions have no registered invocation")
	}
	return nil
}
