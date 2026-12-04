package unconfined

import (
	"encoding/json"
	"fmt"
	"sort"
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
func (c *RelayClient) reduceRawHeaders(raw []byte) []byte {
	lines := strings.Split(string(raw), "\n")
	var out []string
	for i, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		// The first line is the request line, never a recorded header.
		if i == 0 {
			continue
		}
		if line == "" {
			break
		}
		name, _, ok := strings.Cut(line, ":")
		if !ok || !validHeaderName(name) {
			continue
		}
		if !c.maskedHeader(name) {
			line = name + ": pqlheader"
		}
		out = append(out, line)
	}
	if len(out) == 0 {
		return nil
	}
	return []byte(strings.Join(out, "\r\n") + "\r\n")
}
func (c *RelayClient) maskRawHeaders(frame relaywire.Frame) (relaywire.Frame, error) {
	switch f := frame.(type) {
	case *relaywire.Exchange:
		var attribution map[string]json.RawMessage
		if err := json.Unmarshal(f.Attribution, &attribution); err != nil {
			return nil, err
		}
		if err := c.rawHeaderField(attribution, false); err != nil {
			return nil, err
		}
		data, err := json.Marshal(attribution)
		if err != nil {
			return nil, err
		}
		copy := *f
		copy.Attribution = data
		return &copy, nil
	case *relaywire.Refusal:
		var record map[string]json.RawMessage
		if err := json.Unmarshal(f.Record, &record); err != nil {
			return nil, err
		}
		var invocation string
		if data := record["invocation"]; len(data) > 0 {
			if err := json.Unmarshal(data, &invocation); err != nil {
				return nil, err
			}
		}
		nullKey := invocation == ""
		if err := c.rawHeaderField(record, nullKey); err != nil {
			return nil, err
		}
		if nullKey && len(record["request"]) > 0 && string(record["request"]) != "null" {
			var request map[string]json.RawMessage
			if err := json.Unmarshal(record["request"], &request); err != nil {
				return nil, err
			}
			var headers map[string][]string
			if data := request["headers"]; len(data) > 0 {
				if err := json.Unmarshal(data, &headers); err != nil {
					return nil, err
				}
			}
			for name, values := range headers {
				if !c.maskedHeader(name) {
					for i := range values {
						values[i] = "pqlheader"
					}
				}
			}
			data, err := json.Marshal(headers)
			if err != nil {
				return nil, err
			}
			request["headers"] = data
			request["target"] = json.RawMessage("null")
			original := json.RawMessage("null")
			if len(headers["Accept-Encoding"]) > 0 {
				original = json.RawMessage(`"pqlheader"`)
			}
			for name, values := range headers {
				if strings.EqualFold(name, "Accept-Encoding") && len(values) > 0 {
					original = json.RawMessage(`"pqlheader"`)
				}
			}
			request["accept_encoding"], err = json.Marshal(map[string]json.RawMessage{"original": original, "forwarded": json.RawMessage("null")})
			if err != nil {
				return nil, err
			}
			data, err = json.Marshal(request)
			if err != nil {
				return nil, err
			}
			record["request"] = data
		}
		if data := record["request"]; len(data) > 0 && string(data) != "null" {
			var request map[string]json.RawMessage
			if err := json.Unmarshal(data, &request); err != nil {
				return nil, err
			}
			delete(request, "body")
			delete(request, "wire_body")
			data, err := json.Marshal(request)
			if err != nil {
				return nil, err
			}
			record["request"] = data
		}
		if err := boundRefusal(record); err != nil {
			return nil, err
		}
		data, err := json.Marshal(record)
		if err != nil {
			return nil, err
		}
		return &relaywire.Refusal{Record: data}, nil
	}
	return frame, nil
}
func (c *RelayClient) rawHeaderField(object map[string]json.RawMessage, nullKey bool) error {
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
	if nullKey {
		masked = c.reduceRawHeaders(masked)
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

// boundRefusal bounds the encoded record, after masks and null-key reduction.
func boundRefusal(record map[string]json.RawMessage) error {
	data, err := json.Marshal(record)
	if err != nil || len(data) < 65536 {
		return err
	}
	var request map[string]json.RawMessage
	if len(record["request"]) > 0 && string(record["request"]) != "null" {
		if err := json.Unmarshal(record["request"], &request); err != nil {
			return err
		}
	}
	record["headers_truncated"] = json.RawMessage("true")
	delete(record, "raw_headers")
	if request != nil {
		request["headers_truncated"] = json.RawMessage("true")
		var headers map[string]json.RawMessage
		if len(request["headers"]) > 0 {
			if err := json.Unmarshal(request["headers"], &headers); err != nil {
				return err
			}
		}
		names := make([]string, 0, len(headers))
		for name := range headers {
			names = append(names, name)
		}
		sort.Strings(names)
		for {
			request["headers"], err = json.Marshal(headers)
			if err != nil {
				return err
			}
			record["request"], err = json.Marshal(request)
			if err != nil {
				return err
			}
			data, err = json.Marshal(record)
			if err != nil || len(data) < 65536 {
				return err
			}
			if len(names) == 0 {
				request["target"] = json.RawMessage("null")
				record["request"], err = json.Marshal(request)
				if err != nil {
					return err
				}
				break
			}
			delete(headers, names[len(names)-1])
			names = names[:len(names)-1]
		}
	}
	data, err = json.Marshal(record)
	if err == nil && len(data) >= 65536 {
		return fmt.Errorf("refusal metadata exceeds record bound")
	}
	return err
}
