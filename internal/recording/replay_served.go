package recording

import (
	"bytes"
	"encoding/json"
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
	arrivals  []int
	Key       strictjson.Object
	Home      string
	Exchanges []ServedExchange
}
type servedResponse struct {
	Status int
	Body   []byte
}
type servedMatch struct {
	id       string
	request  replayRequest
	response servedResponse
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
	var response servedResponse
	var timing struct{ Start int64 }
	var attr struct {
		Ordinal     int
		ReplayMatch string `json:"replay_match"`
	}
	if err := json.Unmarshal(frame.Request, &request); err != nil {
		return err
	}
	if err := json.Unmarshal(frame.Response, &response); err != nil {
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
	} // A refusal or identity exchange was never replayed.
	inv.arrivals = append(inv.arrivals, int(frame.Position))
	for i := range r.pending[frame.Invocation] {
		match := &r.pending[frame.Invocation][i]
		if match.observed || attr.ReplayMatch != "" && match.id != attr.ReplayMatch || match.request.Method != request.Method || match.request.Target != request.Target || !bytes.Equal(match.request.Body, request.Body) || match.response.Status != response.Status || !bytes.Equal(match.response.Body, response.Body) {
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
	// A match may be discarded by the relay before it serves the body,
	// for example when the invocation ends or a foreign credential is refused.
	return nil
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
func (r *Replayer) PositionServed(key strictjson.Object, positions [][2]int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, inv := range r.served {
		if !reflect.DeepEqual(inv.Key, key) {
			continue
		}
		arrivals := append([]int(nil), inv.arrivals...)
		sort.Ints(arrivals)
		if len(arrivals) != len(positions) {
			return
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
		return
	}
}
