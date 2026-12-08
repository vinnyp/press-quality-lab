package livecapture

import (
	"encoding/json"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

// Discover as reports arrive, but retain no recording occurrence. A diagnostic
// emitted after this callback knows about a newly issued or foreign value.
func (s *RelayStore) learn(frame relaywire.Frame) error {
	m := s.config.Masker
	request := func(r relayStoreMessage, raw []byte) {
		// Methods are traffic under QL23; configured shapes can match capital letters.
		m.LearnFrameText(r.Method)
		m.LearnFrameText(r.Target)
		m.Learn(livemask.Text{Raw: r.Target, Locations: livemask.QueryLocationSpans(r.Target, s.config.QueryLocations)})
		for _, h := range requestRelayHeaders(raw, r.Headers) {
			// Shape discovery also reads headers the recording does not keep.
			m.LearnHeader(h, s.config.Request)
			m.LearnFrameText(h.Name)
			m.LearnFrameText(h.Value)
		}
	}
	switch f := frame.(type) {
	case *relaywire.Exchange:
		var r relayStoreMessage
		var a relayStoreAttribution
		var response *relayStoreMessage
		if err := json.Unmarshal(f.Request, &r); err != nil {
			return err
		}
		if err := json.Unmarshal(f.Attribution, &a); err != nil {
			return err
		}
		if err := json.Unmarshal(f.Response, &response); err != nil {
			return err
		}
		request(r, a.RawHeaders)
		m.LearnFrameText(a.OriginalLocation)
		m.LearnFrameText(a.RewrittenLocation)
		if response != nil {
			policy := s.config.Response
			policy.Response = true
			for _, h := range responseRelayHeaders(response.Headers, true) {
				m.LearnHeader(h, policy)
				m.LearnFrameText(h.Name)
				m.LearnFrameText(h.Value)
			}
		}
		m.LearnText(string(r.Body))
		if response != nil && a.Closed != "bound" && !m.LearnedBound() {
			locations, err := livemask.ResponseLocationSpans(string(response.Body), s.config.ResponseParts)
			if err != nil {
				return err
			}
			m.LearnBody(string(response.Body), locations)
		}

	case *relaywire.Refusal:
		var r struct {
			Request relayStoreMessage
			Raw     []byte `json:"raw_headers"`
		}
		if err := json.Unmarshal(f.Record, &r); err != nil {
			return err
		}
		request(r.Request, r.Raw)
		m.LearnText(string(r.Request.Body))
	case *relaywire.Fault:
		m.LearnText(f.Cause)
	case *relaywire.EngineResult:
		m.LearnText(f.Cause)
	case *relaywire.Closed:
		m.LearnText(f.Error)
	}
	return nil
}
