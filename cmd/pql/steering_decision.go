package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// steeringTrialFacts adapts a completed trial after the final relay report and
// credential learning barrier. The caller supplies the final trial masker.
func steeringTrialFacts(t steeringTrial, served, acceptable, forbidden []string, masker *livemask.Masker, argumentMaskers ...func(json.RawMessage) ([]byte, error)) (steering.TrialFacts, error) {
	maskArguments := func(raw json.RawMessage) ([]byte, error) { return store.MaskTrialArguments(masker, raw) }
	if len(argumentMaskers) > 0 {
		maskArguments = argumentMaskers[0]
	}
	f := steering.TrialFacts{Served: served, Acceptable: acceptable, Forbidden: forbidden, End: t.Snapshot.End, Evidence: t.Snapshot.Evidence, Models: steeringModels(t.Observations.Models), ModelRefusals: len(t.Observations.Refusals)}
	for _, c := range t.Observations.Calls {
		args, err := steeringArguments(c.Arguments, maskArguments)
		if err != nil {
			return f, err
		}
		name := strings.TrimPrefix(c.Name, steering.ServiceToolPrefix)
		f.Calls = append(f.Calls, steering.Emission{Message: uint64(c.Message), Name: name, Arguments: args, Rejected: c.Rejected, Unsent: c.Unsent})
	}
	// Window ordinals count only calls actually sent to the subject. A refusal
	// or a call after subject exit opens no tool-call window.
	windows := map[uint64]uint64{}
	var window uint64
	gone := false
	for i, a := range t.Journal {
		args, err := steeringArguments(a.Arguments, maskArguments)
		if err != nil {
			return f, err
		}
		fate := a.Outcome
		switch fate {
		case gateway.OutcomeRefusedOutsideForwardedSet:
			fate = "undeclared"
		case gateway.OutcomeRefusedAtCap:
			fate = "cap"
		}
		if fate != "undeclared" && fate != "cap" && !gone {
			window++
			windows[window] = uint64(i)
		}
		gone = gone || a.SubjectExited
		var result struct {
			IsError bool `json:"isError"`
		}
		if len(a.Result) > 0 {
			if err := json.Unmarshal(a.Result, &result); err != nil {
				return f, err
			}
		}

		f.Journal = append(f.Journal, steering.Arrival{Name: a.Tool, Arguments: args, Fate: fate, SubjectError: (fate == "forwarded" && result.IsError) || len(a.RPCError) > 0, SubjectExited: a.SubjectExited, CredentialSeen: a.CredentialSeen})
	}
	if err := steeringEventCalls(t, &f, maskArguments); err != nil {
		return f, err
	}
	owner := func(invocation string) *uint64 {
		_, n, ok := strings.Cut(invocation, ":call:")
		if !ok {
			return nil
		}
		ordinal, err := strconv.ParseUint(n, 10, 64)
		if err != nil {
			return nil
		}
		if index, ok := windows[ordinal]; ok {
			return &index
		}
		return nil
	}
	for _, x := range t.Exchanges {
		var response struct {
			Status  *uint64
			Headers map[string][]string
			Body    []byte
		}
		if len(x.Response) > 0 {
			if err := json.Unmarshal(x.Response, &response); err != nil {
				return f, err
			}
		}
		var attr struct{ Closed string }
		if err := json.Unmarshal(x.Attribution, &attr); err != nil {
			return f, err
		}
		seen := x.CredentialSeen || masker.ContainsCredential(string(response.Body))
		for name, values := range response.Headers {
			seen = seen || masker.ContainsCredential(name)
			for _, value := range values {
				seen = seen || masker.ContainsCredential(value)
			}
		}
		f.Traffic = append(f.Traffic, steering.Traffic{CredentialSeen: seen, Journal: owner(x.Invocation), Class: x.Class, Status: response.Status, Bound: attr.Closed == "bound"})
	}
	for _, r := range t.Refusals {
		var record struct {
			Invocation, Rule string
			Status           int
		}
		if err := json.Unmarshal(r.Record, &record); err != nil {
			return f, err
		}
		f.Traffic = append(f.Traffic, steering.Traffic{Journal: owner(record.Invocation), Refused: true, Bound: record.Rule == "QL32" || record.Status == 413})
	}
	// Rejoin the two typed report slices in relay arrival order.
	if len(t.ReportOrder) > 0 {
		traffic := make([]steering.Traffic, 0, len(f.Traffic))
		xi, ri := 0, len(t.Exchanges)
		for _, refused := range t.ReportOrder {
			if refused {
				traffic = append(traffic, f.Traffic[ri])
				ri++
			} else {
				traffic = append(traffic, f.Traffic[xi])
				xi++
			}
		}
		f.Traffic = traffic
	}
	for i := max(0, len(f.Traffic)-t.LateReports); i < len(f.Traffic); i++ {
		f.Traffic[i].AfterEnd = true
	}

	return f, nil
}

func steeringArguments(raw json.RawMessage, masker func(json.RawMessage) ([]byte, error)) (any, error) {
	masked, err := masker(raw)
	if err != nil {
		return nil, err
	}
	raw = masked
	v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: len(raw), Depth: len(raw), NumberChars: len(raw), ExponentDigits: len(raw)}, nil)
	if !ok {
		return nil, fmt.Errorf("invalid steering arguments")
	}
	return v, nil
}

func steeringModels(models []string) []string {
	out := make([]string, len(models))
	for i, model := range models {
		valid := model == "<synthetic>"
		if !valid && len(model) > 0 && len(model) <= 64 {
			valid = true
			for _, c := range model {
				if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.ContainsRune("._:-", c)) {
					valid = false
					break
				}
			}
		}
		if !valid {
			model = "unrecognised"
		}
		out[i] = model
	}
	return out
}
