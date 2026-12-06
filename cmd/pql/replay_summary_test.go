package main

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestReplaySummaryCompleteness(t *testing.T) {
	for _, row := range []struct {
		name     string
		inputs   livecapture.RelayDecisionInputs
		err      error
		complete bool
	}{
		{"normal", livecapture.RelayDecisionInputs{Complete: true}, nil, true},
		{"non-ending-fault", livecapture.RelayDecisionInputs{AnyRelayFault: true}, nil, true},
		{"relay-end", livecapture.RelayDecisionInputs{RelayFault: true}, nil, false},
		{"caller-end", livecapture.RelayDecisionInputs{CallerEnd: true}, nil, false},
		{"learned-end", livecapture.RelayDecisionInputs{LearnedBound: true}, nil, false},
		{"engine-end", livecapture.RelayDecisionInputs{}, errors.New("engine end"), false},
	} {
		t.Run(row.name, func(t *testing.T) {
			summary := replayStoreSummary(livecapture.RelayStoreResult{Inputs: row.inputs, Unusable: true, MaskingUnconfirmed: true, ClassCounts: map[string]uint64{"answered": 1, "unmatched": 2}, RuleCounts: map[string]uint64{"QL29": 1}}, row.err)
			if summary["complete"] != row.complete {
				t.Fatal(summary)
			}
			if string(strictjson.Write(summary["exchanges"])) != "[{\"class\":\"unmatched\",\"count\":2},{\"class\":\"answered\",\"count\":1}]\n" {
				t.Fatal(summary)
			}
		})
	}
}
