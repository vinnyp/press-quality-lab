package unconfined

import (
	"encoding/json"
	"fmt"

	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

var _ RelaySink = (*livecapture.RelayStore)(nil)
var _ RelayMasker = (*livemask.Adapter)(nil)

type legacyRecordingMasker = RelayMasker

// Legacy client tests now encode through the production final-pass store.
// Their retired frame masker is deliberately never called.
func encodeOriginalRelayRefusal(original, _ *relaywire.Refusal, context RelayRefusalContext, _ legacyRecordingMasker, credentials []string) ([]byte, error) {
	m := livemask.New([]livemask.Credential{{Value: "test-secret"}}, nil)
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: m, Request: livemask.HeaderPolicy{Declared: credentials}})
	if err != nil {
		return nil, err
	}
	if err := store.Observe(original); err != nil {
		return nil, err
	}
	if err := store.Refusal(original, context); err != nil {
		return nil, err
	}
	result, err := store.Finalize()
	if err != nil {
		return nil, err
	}
	if len(result.Refusals) != 1 {
		return nil, fmt.Errorf("refusal not kept: line bound")
	}
	return result.Refusals[0], nil
}
func finalTestRefusal(s *relayMemory, index int, masker legacyRecordingMasker, credentials ...string) *relaywire.Refusal {
	original, ok := s.recorded[index].(*relaywire.Refusal)
	if !ok {
		panic("expected refusal")
	}
	line, err := encodeOriginalRelayRefusal(original, nil, s.refusalContexts[index], masker, credentials)
	if err != nil {
		panic(err)
	}
	return &relaywire.Refusal{Record: line}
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
