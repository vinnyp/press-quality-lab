package unconfined

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

// RelayRefusalContext supplies the invocation's QL56 key at Open.
// Open derives the private target prefix from the relay configuration and segment.
type RelayRefusalContext struct {
	Key          json.RawMessage
	targetPrefix string
}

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

// relayMethod reports whether a method matches the schema's ^[A-Z]{1,16}$.
// It is a loop, not a package-level regexp, so that this package adds no
// init task to the launcher binary (cmd/pql's Linux init list).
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

// relayToken reports whether a value is a mask token, ^pqlmasked[0-9a-f]{8}$.
func relayToken(value string) bool {
	const prefix = "pqlmasked"
	if len(value) != len(prefix)+8 || value[:len(prefix)] != prefix {
		return false
	}
	for i := len(prefix); i < len(value); i++ {
		c := value[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// encodeOriginalRelayRefusal returns the exact schema-shaped refusals.jsonl line, including
// its newline. original is the untouched observation, masked is Frame's copy.
// U13 writes this output verbatim; no grade outcome is needed to construct it.
func encodeOriginalRelayRefusal(original, masked *relaywire.Refusal, context RelayRefusalContext, masker RelayMasker, credentialHeaders []string) ([]byte, error) {
	facts, err := refusalFacts(original)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, name := range credentialHeaders {
		names[strings.ToLower(name)] = true
	}
	return encodeRelayRefusal(masked, facts, context, masker, func(name string) bool { return alwaysMasked(name) || names[strings.ToLower(name)] })
}

func encodeRelayRefusal(masked *relaywire.Refusal, facts *relayRefusalFacts, context RelayRefusalContext, masker RelayMasker, whole func(string) bool) ([]byte, error) {
	if facts == nil {
		return nil, fmt.Errorf("missing refusal facts")
	}
	var wire struct {
		Invocation       string `json:"invocation"`
		Rule             string `json:"rule"`
		Status           int    `json:"status"`
		Incomplete       bool   `json:"incomplete"`
		Truncated        bool   `json:"truncated"`
		RequestTruncated bool   `json:"request_truncated"`
		HeadersTruncated bool   `json:"headers_truncated"`
		Request          *struct {
			Method   string   `json:"method"`
			Target   *string  `json:"target"`
			Encoding []string `json:"accept_encoding"`
		} `json:"request"`
	}
	if err := json.Unmarshal(masked.Record, &wire); err != nil {
		return nil, err
	}
	wire.Invocation, wire.Rule, wire.Status, wire.Incomplete = facts.invocation, facts.rule, facts.status, facts.incomplete
	wire.Truncated, wire.HeadersTruncated = facts.truncated, facts.headersTruncated
	record := relayRefusalRecord{Part: "refusal", Key: json.RawMessage("null"), Rule: wire.Rule, Incomplete: wire.Incomplete}
	if wire.Rule != "QL29" && wire.Rule != "QL34" && wire.Rule != "QL44" {
		return nil, fmt.Errorf("invalid refusal rule")
	}
	if !wire.Incomplete {
		if wire.Status != 0 && (wire.Status < 400 || wire.Status > 599) {
			return nil, fmt.Errorf("invalid refusal status")
		}
		if wire.Status != 0 {
			record.Status = &wire.Status
		}
	} else if wire.Rule != "QL34" {
		return nil, fmt.Errorf("invalid incomplete refusal")
	}
	keyed := wire.Invocation != ""
	if keyed {
		if len(context.Key) == 0 || string(context.Key) == "null" {
			return nil, fmt.Errorf("missing refusal invocation key")
		}
		record.Key = context.Key
	}
	if wire.Request != nil && !facts.degraded && relayMethod(wire.Request.Method) {
		if wire.Request.Target == nil {
			return nil, fmt.Errorf("masked refusal missing target")
		}
		target := *wire.Request.Target
		request := &relayRefusalRequest{Method: wire.Request.Method, Headers: make([][2]string, 0), BodyBytes: facts.bodyBytes, Truncated: wire.Truncated, HeadersTruncated: wire.HeadersTruncated}
		request.Digest = fmt.Sprintf("%x", sha256.Sum256([]byte(target)))
		if keyed {
			path := target
			if _, rest, ok := strings.Cut(path, "://"); ok && !strings.HasPrefix(path, "/") {
				at := strings.IndexAny(rest, "/?")
				if at < 0 {
					path = "/"
				} else if rest[at] == '?' {
					path = "/" + rest[at:]
				} else {
					path = rest[at:]
				}
			}
			if context.targetPrefix != "" && strings.HasPrefix(path, context.targetPrefix) {
				relative := strings.TrimPrefix(path, context.targetPrefix)
				if relative == "" || relative[0] == '/' || relative[0] == '?' {
					relative = strings.TrimPrefix(relative, "/")
					request.Target = &relative
				}
			}
		}
		// The raw section is authoritative when the relay headers map disagrees.
		// Frame may rebuild typed structs or reorder maps.
		lines := strings.Split(string(facts.raw), "\n")
		terminated := false
		end := len(lines)
		for i := 1; i < len(lines); i++ {
			if strings.TrimSuffix(lines[i], "\r") == "" && i < len(lines)-1 {
				end = i
				terminated = true
				break
			}
		}
		if !terminated {
			end = max(1, len(lines)-1)
			if end > 1 && lines[end] == "" {
				end--
			}
			request.HeadersTruncated = true
		}
		var encodings []string
		for i := 1; i < end; i++ {
			line := strings.TrimSuffix(lines[i], "\r")
			name, value, ok := strings.Cut(line, ":")
			if !ok || !validHeaderName(name) {
				continue
			}
			value = strings.TrimSpace(value)
			for i+1 < end && (strings.HasPrefix(lines[i+1], " ") || strings.HasPrefix(lines[i+1], "\t")) {
				i++
				value += " " + strings.TrimSpace(lines[i])
			}
			isEncoding := strings.EqualFold(name, "Accept-Encoding")
			if len(request.Headers) >= 256 {
				request.HeadersTruncated = true
				if isEncoding {
					encodings = append(encodings, "pqlheader")
				}
				continue
			}
			maskedName, err := masker.RecordedHeader(name)
			if err != nil {
				return nil, err
			}
			if len(maskedName) > 256 {
				request.HeadersTruncated = true
				if isEncoding {
					encodings = append(encodings, "pqlheader")
				}
				continue
			}
			if whole(name) {
				value = masker.Token(value)
				if !relayToken(value) {
					return nil, fmt.Errorf("invalid header mask token")
				}
			} else if !keyed || !keptRefusalHeader(name) {
				value = "pqlheader"
			} else {
				var err error
				value, err = masker.RecordedHeader(value)
				if err != nil {
					return nil, err
				}
			}
			if isEncoding {
				encodings = append(encodings, value)
			}
			request.Headers = append(request.Headers, [2]string{maskedName, value})
		}
		if !terminated && len(encodings) == 0 && len(wire.Request.Encoding) > 0 {
			encodings = append(encodings, "pqlheader")
		}
		if len(encodings) > 0 {
			value := strings.Join(encodings, ", ")
			if !keyed || len(value) > 4096 {
				value = "pqlheader"
			}
			request.Encoding.Original = &value
		}
		record.Request = request
	}
	encode := func() ([]byte, error) { data, err := marshalRelayRecord(record); return append(data, '\n'), err }
	data, err := encode()
	if err != nil {
		return nil, err
	}
	if len(data) <= 65536 {
		return data, nil
	}
	if r := record.Request; r != nil {
		saved := r.Headers
		r.Headers = make([][2]string, 0)
		data, err = encode()
		if err != nil {
			return nil, err
		}
		if len(data) > 65536 {
			r.Target = nil
		}
		r.Headers = saved
		data, err = encode()
		if err != nil {
			return nil, err
		}
		if len(data) <= 65536 {
			return data, nil
		}
		// Find the longest prefix that fits, preserving last-first removal.
		r.HeadersTruncated = r.HeadersTruncated || len(saved) > 0
		low, high := 0, max(0, len(saved)-1)
		for low < high {
			mid := (low + high + 1) / 2
			r.Headers = saved[:mid]
			data, err = encode()
			if err != nil {
				return nil, err
			}
			if len(data) <= 65536 {
				low = mid
			} else {
				high = mid - 1
			}
		}
		r.Headers = saved[:low]
		data, err = encode()
		if err != nil {
			return nil, err
		}
		if len(data) <= 65536 {
			return data, nil
		}
		record.Request = nil
	}
	data, err = encode()
	if err == nil && len(data) > 65536 {
		return nil, &RelayRefusalNotKept{Invocation: facts.invocation, Rule: facts.rule}
	}
	return data, err
}

// RelayRefusalNotKept marks an observed refusal whose line cannot fit even
// with request null. The sink counts it among QL5's refusals not kept.
type RelayRefusalNotKept struct{ Invocation, Rule string }

func (*RelayRefusalNotKept) Error() string { return "refusal not kept: line bound" }

func keptRefusalHeader(name string) bool {
	for _, kept := range []string{"Accept", "Accept-Encoding", "Content-Encoding", "Content-Length", "Content-Type", "User-Agent"} {
		if strings.EqualFold(name, kept) {
			return true
		}
	}
	return false
}
