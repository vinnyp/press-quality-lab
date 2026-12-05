package unconfined

import (
	"bytes"
	"crypto/sha256"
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
		// Raw headers and bodies belong only to Observe, never to the record.
		delete(record, "raw_headers")
		if data := record["request"]; len(data) > 0 && string(data) != "null" {
			var request map[string]json.RawMessage
			if err := json.Unmarshal(data, &request); err != nil {
				return nil, err
			}
			var target *string
			if data := request["target"]; len(data) > 0 {
				if err := json.Unmarshal(data, &target); err != nil {
					return nil, err
				}
			}
			if target != nil {
				request["target_sha256"] = json.RawMessage(fmt.Sprintf("\"%x\"", sha256.Sum256([]byte(*target))))
			}
			var body []byte
			if data := request["body"]; len(data) > 0 {
				if err := json.Unmarshal(data, &body); err != nil {
					return nil, err
				}
			}
			if len(request["body_bytes"]) == 0 {
				request["body_bytes"] = json.RawMessage(strconv.Itoa(len(body)))
			}
			delete(request, "body")
			delete(request, "wire_body")
			delete(request, "forwarded_accept_encoding")
			var headers map[string][]string
			if data := request["headers"]; len(data) > 0 {
				if err := json.Unmarshal(data, &headers); err != nil {
					return nil, err
				}
			}
			var original *string
			// The relay sends the original header values as a wire array.
			var encodings []string
			if data := request["accept_encoding"]; len(data) > 0 && string(data) != "null" {
				if err := json.Unmarshal(data, &encodings); err != nil {
					return nil, err
				}
			}
			if len(encodings) > 0 {
				value := strings.Join(encodings, ", ")
				original = &value
			}
			for name, values := range headers {
				if strings.EqualFold(name, "Accept-Encoding") && len(values) > 0 && original == nil {
					value := strings.Join(values, ", ")
					original = &value
				}
				if nullKey && !c.maskedHeader(name) {
					for i := range values {
						values[i] = "pqlheader"
					}
				}
			}
			if nullKey {
				request["target"] = json.RawMessage("null")
				if original != nil {
					value := "pqlheader"
					original = &value
				}
			}
			var err error
			request["headers"], err = marshalRelayRecord(headers)
			if err != nil {
				return nil, err
			}
			request["accept_encoding"], err = marshalRelayRecord(struct {
				Original  *string `json:"original"`
				Forwarded *string `json:"forwarded"`
			}{Original: original})
			if err != nil {
				return nil, err
			}
			record["request"], err = marshalRelayRecord(request)
			if err != nil {
				return nil, err
			}
		}

		if err := boundRefusal(record); err != nil {
			return nil, err
		}
		data, err := marshalRelayRecord(record)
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

// boundRefusal follows QL33's target, headers, request degradation order.
func boundRefusal(record map[string]json.RawMessage) error {
	fits := func() (bool, error) { data, err := marshalRelayRecord(record); return len(data)+1 <= 65536, err }
	if ok, err := fits(); ok || err != nil {
		return err
	}
	var request map[string]json.RawMessage
	if data := record["request"]; len(data) > 0 && string(data) != "null" {
		if err := json.Unmarshal(data, &request); err != nil {
			return err
		}
	}
	if request == nil {
		return nil
	}
	var headers map[string]json.RawMessage
	if data := request["headers"]; len(data) > 0 {
		if err := json.Unmarshal(data, &headers); err != nil {
			return err
		}
	}
	update := func() error {
		var err error
		request["headers"], err = marshalRelayRecord(headers)
		if err != nil {
			return err
		}
		record["request"], err = marshalRelayRecord(request)
		return err
	}
	// Test the target with no headers before leaving any header out.
	saved := headers
	headers = nil
	if err := update(); err != nil {
		return err
	}
	if ok, err := fits(); err != nil {
		return err
	} else if !ok {
		request["target"] = json.RawMessage("null")
	}
	headers = saved
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Strings(names)
	for {
		if err := update(); err != nil {
			return err
		}
		if ok, err := fits(); ok || err != nil {
			return err
		}
		if len(names) == 0 {
			break
		}
		delete(headers, names[len(names)-1])
		names = names[:len(names)-1]
		request["headers_truncated"] = json.RawMessage("true")
		record["headers_truncated"] = json.RawMessage("true")
	}
	record["request"] = json.RawMessage("null")
	return nil
}

func refusalBodyFacts(frame *relaywire.Refusal) (*relaywire.Refusal, error) {
	var record map[string]json.RawMessage
	if err := json.Unmarshal(frame.Record, &record); err != nil {
		return nil, err
	}
	if data := record["request"]; len(data) > 0 && string(data) != "null" {
		var request map[string]json.RawMessage
		if err := json.Unmarshal(data, &request); err != nil {
			return nil, err
		}
		var body []byte
		if data := request["body"]; len(data) > 0 {
			if err := json.Unmarshal(data, &body); err != nil {
				return nil, err
			}
		}
		request["body_bytes"] = json.RawMessage(strconv.Itoa(len(body)))
		data, err := marshalRelayRecord(request)
		if err != nil {
			return nil, err
		}
		record["request"] = data
	}
	data, err := marshalRelayRecord(record)
	return &relaywire.Refusal{Record: data}, err
}
