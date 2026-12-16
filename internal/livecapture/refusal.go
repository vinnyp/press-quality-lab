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
type relayRefusalFacts = relaywire.RefusalFacts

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

func validateRefusalFacts(facts *relayRefusalFacts, context RelayRefusalContext, transient bool) error {
	if facts.Rule != "QL29" && facts.Rule != "QL34" && facts.Rule != "QL44" && !(transient && facts.Rule == "LS25") {
		return fmt.Errorf("invalid refusal rule")
	}
	if facts.Incomplete {
		if facts.Rule != "QL34" {
			return fmt.Errorf("invalid incomplete refusal")
		}
	} else if facts.Status != 0 && (facts.Status < 400 || facts.Status > 599) {
		return fmt.Errorf("invalid refusal status")
	}
	if facts.Invocation != "" && (len(context.Key) == 0 || string(context.Key) == "null") {
		return fmt.Errorf("missing refusal invocation key")
	}
	return nil
}
