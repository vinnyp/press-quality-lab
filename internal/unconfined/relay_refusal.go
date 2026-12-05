package unconfined

import (
	"encoding/json"
	"fmt"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

// RelayRefusalContext supplies the invocation's recording key at Open.
type RelayRefusalContext = relaywire.RefusalContext

type relayRefusalFacts struct {
	invocation       string
	rule             string
	status           int
	incomplete       bool
	truncated        bool
	headersTruncated bool
	bodyBytes        int
	raw              []byte
	degraded         bool
}

func refusalFacts(frame *relaywire.Refusal) (*relayRefusalFacts, error) {
	var record struct {
		Invocation       string
		Rule             string
		Status           int
		Incomplete       bool
		Truncated        bool
		HeadersTruncated bool                       `json:"headers_truncated"`
		Raw              []byte                     `json:"raw_headers"`
		RequestTruncated bool                       `json:"request_truncated"`
		Request          map[string]json.RawMessage `json:"request"`
	}
	if err := json.Unmarshal(frame.Record, &record); err != nil {
		return nil, err
	}
	facts := &relayRefusalFacts{raw: record.Raw, invocation: record.Invocation, rule: record.Rule, status: record.Status, incomplete: record.Incomplete, truncated: record.Truncated, headersTruncated: record.HeadersTruncated}
	if record.Request == nil {
		facts.degraded = true
		return facts, nil
	}
	_, target := record.Request["target"]
	_, body := record.Request["body"]
	facts.degraded = record.RequestTruncated && record.Truncated && record.HeadersTruncated && len(record.Raw) == 0
	if facts.degraded {
		return facts, nil
	}
	if !target || !body {
		return nil, fmt.Errorf("refusal missing target or body")
	}
	var value []byte
	if err := json.Unmarshal(record.Request["body"], &value); err != nil {
		return nil, err
	}
	facts.bodyBytes = len(value)
	return facts, nil
}
