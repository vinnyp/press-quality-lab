package unconfined

import (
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
	if timing.End > int64(time.Duration(1<<63-1))-base {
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

// reduceHeaders is used only after QL23 masking. Always-masked values retain
// their masks; every other null-key value loses its content.
func reduceHeaders(headers map[string][]string) {
	for name, values := range headers {
		if !alwaysMasked(name) {
			for i := range values {
				values[i] = "pqlheader"
			}
		}
	}
}
func reduceRawHeaders(raw []byte) []byte {
	lines := strings.Split(string(raw), "\r\n")
	for i, line := range lines {
		name, _, ok := strings.Cut(line, ":")
		if !ok {
			if line != "" {
				lines[i] = ""
			}
			continue
		}
		if !alwaysMasked(name) {
			lines[i] = name + ": pqlheader"
		}
	}
	return []byte(strings.Join(lines, "\r\n"))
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
		if err := json.Unmarshal(record["invocation"], &invocation); err != nil {
			return nil, err
		}
		nullKey := invocation == ""
		if err := c.rawHeaderField(record, nullKey); err != nil {
			return nil, err
		}
		if nullKey {
			var request map[string]json.RawMessage
			if err := json.Unmarshal(record["request"], &request); err != nil {
				return nil, err
			}
			var headers map[string][]string
			if err := json.Unmarshal(request["headers"], &headers); err != nil {
				return nil, err
			}
			reduceHeaders(headers)
			data, err := json.Marshal(headers)
			if err != nil {
				return nil, err
			}
			request["headers"] = data
			data, err = json.Marshal(request)
			if err != nil {
				return nil, err
			}
			record["request"] = data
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
		masked = reduceRawHeaders(masked)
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
			retry = values[0]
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
