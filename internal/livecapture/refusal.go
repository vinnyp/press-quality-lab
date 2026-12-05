package livecapture

import (
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

type RelayRefusalContext = relaywire.RefusalContext
type RelayFault = relaywire.ClientFault
type RelayEnd = relaywire.ClientEnd
type RelayInvocationFault = relaywire.InvocationFault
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

type relayRefusalRequest struct {
	Method           string      `json:"method"`
	Target           *string     `json:"target"`
	Digest           string      `json:"target_sha256"`
	Headers          [][2]string `json:"headers"`
	BodyBytes        int         `json:"body_bytes"`
	Truncated        bool        `json:"truncated"`
	HeadersTruncated bool        `json:"headers_truncated"`
	Encoding         struct {
		Original  *string `json:"original"`
		Forwarded *string `json:"forwarded"`
	} `json:"accept_encoding"`
}
type relayRefusalRecord struct {
	Part       string               `json:"part"`
	Key        json.RawMessage      `json:"key"`
	Rule       string               `json:"rule"`
	Status     *int                 `json:"status"`
	Request    *relayRefusalRequest `json:"request"`
	Incomplete bool                 `json:"incomplete"`
}

func relayMethod(method string) bool {
	if len(method) < 1 || len(method) > 16 {
		return false
	}
	for i := 0; i < len(method); i++ {
		if method[i] < 'A' || method[i] > 'Z' {
			return false
		}
	}
	return true
}

func validateRefusalFacts(facts *relayRefusalFacts, context RelayRefusalContext) error {
	if facts.rule != "QL29" && facts.rule != "QL34" && facts.rule != "QL44" {
		return fmt.Errorf("invalid refusal rule")
	}
	if facts.incomplete {
		if facts.rule != "QL34" {
			return fmt.Errorf("invalid incomplete refusal")
		}
	} else if facts.status != 0 && (facts.status < 400 || facts.status > 599) {
		return fmt.Errorf("invalid refusal status")
	}
	if facts.invocation != "" && (len(context.Key) == 0 || string(context.Key) == "null") {
		return fmt.Errorf("missing refusal invocation key")
	}
	return nil
}
