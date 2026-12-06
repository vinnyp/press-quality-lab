package relaywire

import (
	"encoding/json"
	"fmt"
)

// RefusalFacts describes the received refusal before recording policy is applied.
type RefusalFacts struct {
	Invocation       string
	Rule             string
	Status           int
	Incomplete       bool
	Truncated        bool
	HeadersTruncated bool
	BodyBytes        int
	Raw              []byte
	Degraded         bool
}

// ParseRefusalFacts validates the wire fields needed by refusal consumers.
func ParseRefusalFacts(frame *Refusal) (*RefusalFacts, error) {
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
	facts := &RefusalFacts{Raw: record.Raw, Invocation: record.Invocation, Rule: record.Rule, Status: record.Status, Incomplete: record.Incomplete, Truncated: record.Truncated, HeadersTruncated: record.HeadersTruncated}
	if record.Request == nil {
		facts.Degraded = true
		return facts, nil
	}
	_, target := record.Request["target"]
	_, body := record.Request["body"]
	facts.Degraded = record.RequestTruncated && record.Truncated && record.HeadersTruncated && len(record.Raw) == 0
	if facts.Degraded {
		return facts, nil
	}
	if !target || !body {
		return nil, fmt.Errorf("refusal missing target or body")
	}
	var value []byte
	if err := json.Unmarshal(record.Request["body"], &value); err != nil {
		return nil, err
	}
	facts.BodyBytes = len(value)
	return facts, nil
}
