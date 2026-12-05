package unconfined

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func (c *RelayClient) exchangeTiming(f *relaywire.Exchange) error {
	var timing struct {
		Start int64 `json:"start"`
		End   int64 `json:"end"`
		Own   int64 `json:"own"`
	}
	if err := json.Unmarshal(f.Timing, &timing); err != nil {
		return err
	}
	if timing.Start < 0 || timing.End < timing.Start || timing.Own < 0 {
		return fmt.Errorf("invalid exchange timing")
	}
	base := int64(c.ready.Sub(c.clock))
	if base < 0 || timing.End > int64(time.Duration(1<<63-1))-base {
		return fmt.Errorf("relay clock overflow")
	}
	timing.Start += base
	timing.End += base
	data, err := json.Marshal(timing)
	if err == nil {
		f.Timing = data
	}
	return err
}
func alwaysMasked(name string) bool {
	return strings.EqualFold(name, "Authorization") || strings.EqualFold(name, "Proxy-Authorization") || strings.EqualFold(name, "Cookie")
}

func validHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for _, ch := range name {
		if ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", ch) {
			continue
		}
		return false
	}
	return true
}
func (c *RelayClient) maskedHeader(name string) bool {
	return alwaysMasked(name) || c.credentialHeaders[strings.ToLower(name)]
}
func (c *RelayClient) maskRawHeaders(frame relaywire.Frame) (relaywire.Frame, error) {
	if f, ok := frame.(*relaywire.Exchange); ok {
		var attribution map[string]json.RawMessage
		if err := json.Unmarshal(f.Attribution, &attribution); err != nil {
			return nil, err
		}
		if err := c.rawHeaderField(attribution); err != nil {
			return nil, err
		}
		data, err := json.Marshal(attribution)
		if err != nil {
			return nil, err
		}
		copy := *f
		copy.Attribution = data
		// QL30 bounds an original after masking, in exchanges as well as refusals.
		var request map[string]json.RawMessage
		if err := json.Unmarshal(copy.Request, &request); err != nil {
			return nil, err
		}
		if data := request["accept_encoding"]; len(data) > 0 && string(data) != "null" {
			var values []string
			if err := json.Unmarshal(data, &values); err != nil {
				return nil, err
			}
			if len(strings.Join(values, ", ")) > 4096 {
				request["accept_encoding"] = json.RawMessage(`["pqlheader"]`)
				copy.Request, err = marshalRelayRecord(request)
				if err != nil {
					return nil, err
				}
			}
		}
		return &copy, err
	}
	return frame, nil
}
func (c *RelayClient) rawHeaderField(object map[string]json.RawMessage) error {
	data, ok := object["raw_headers"]
	if !ok {
		return nil
	}
	var raw []byte
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	masked, err := c.masker.Headers(raw)
	if err != nil {
		return err
	}
	data, err = json.Marshal(masked)
	if err != nil {
		return err
	}
	object["raw_headers"] = data
	return nil
}

func (c *RelayClient) exchangeFacts(f *relaywire.Exchange) error {
	var response struct {
		Headers map[string][]string `json:"headers"`
	}
	if err := json.Unmarshal(f.Response, &response); err != nil {
		return err
	}
	var timing struct {
		End int64 `json:"end"`
	}
	if err := json.Unmarshal(f.Timing, &timing); err != nil {
		return err
	}
	var retry string
	for name, values := range response.Headers {
		if strings.EqualFold(name, "Retry-After") && len(values) > 0 {
			retry = strings.TrimSpace(values[0])
			break
		}
	}
	var delay time.Duration
	if f.Class == "remote-failed" || f.Class == "injected" {
		if seconds, err := strconv.ParseUint(strings.TrimSpace(retry), 10, 64); err == nil {
			delay = time.Duration(min(seconds, 60)) * time.Second
		} else {
			for _, layout := range []string{time.RFC1123, "Monday, 02-Jan-06 15:04:05 MST", "Mon Jan _2 15:04:05 2006"} {
				if date, err := time.Parse(layout, retry); err == nil {
					delay = max(0, min(time.Minute, date.Sub(c.clock.Add(time.Duration(timing.End)))))
					break
				}
			}
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	facts := c.facts[f.Invocation]
	d := Delay{Start: time.Duration(timing.End), Duration: delay}
	if f.Class == "answered" || f.Class == "remote-failed" || f.Class == "remote-refused" {
		facts.Calls++
		facts.RetryAfter = append(facts.RetryAfter, d)
	}
	if f.Class == "injected" && delay > 0 {
		facts.InjectedRetryAfter = &d
	}
	facts.RemoteFailed = facts.RemoteFailed || f.Class == "remote-failed"
	c.facts[f.Invocation] = facts
	return nil
}

// marshalRelayRecord measures exactly the non-HTML-escaped JSON written to disk.
func marshalRelayRecord(value any) ([]byte, error) {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}
