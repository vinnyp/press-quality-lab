package livemask

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

// FinalPassRequired is returned instead of emitting provisional recording
// masks. The RelayMasker recording methods cannot fulfill their synchronous
// contract during a grade: a later discovery can change an earlier ordinal.
// The client must collect unmasked fields in memory and call Finalize before
// invoking these methods. Text alone is safe for immediate emission.
type FinalPassRequired struct{}

func (FinalPassRequired) Error() string { return "live masking requires the final pass" }

// Adapter has the method set of unconfined.RelayMasker without importing the
// client. It never calls the client. Recording methods are for post-Finalize
// use only. Token cannot return an error in the existing interface; before the
// final pass it returns only stars and latches an error for Err and all later
// recording methods. Such a result must never be recorded as an ordinal mask.
//
// The narrow client change is to retain raw frames in its in-memory sink,
// replace Frame with a collection callback, and mask all retained frames after
// the grade. Headers, RecordedHeader and Token then run only in that pass.
// Received header order must be retained as []Header, since a header map
// cannot recover the order that determines ordinals.
type Adapter struct {
	ResponseParts     []string
	Masker            *Masker
	Request, Response HeaderPolicy
	QueryLocations    []string
	mu                sync.Mutex
	failure           error
}

func (a *Adapter) ready() error {
	a.mu.Lock()
	failure := a.failure
	a.mu.Unlock()
	if failure != nil {
		return failure
	}
	if a.Masker == nil {
		return errors.New("nil live masker")
	}
	a.Masker.mu.Lock()
	defer a.Masker.mu.Unlock()
	if !a.Masker.final {
		return FinalPassRequired{}
	}
	return nil
}

// Err also reports a Token call that the synchronous interface could not serve.
func (a *Adapter) Err() error           { return a.ready() }
func (a *Adapter) Text(p []byte) []byte { return []byte(a.Masker.Live(string(p))) }
func (a *Adapter) record(t Text) (string, error) {
	if err := a.ready(); err != nil {
		return "", err
	}
	m := a.Masker
	m.mu.Lock()
	defer m.mu.Unlock()
	var out string
	var spans []Span
	locations := append([]Location{}, t.Locations...)
	if t.Force && t.Whole != "" {
		locations = append(locations, Location{Start: len(t.Prefix), End: len(t.Raw) - len(t.Suffix), Value: t.Whole, JSON: t.JSON})
	}
	for _, loc := range locations {
		if loc.Value == "" {
			continue
		}
		known := false
		for _, v := range m.values {
			if v.text == loc.Value && v.ordinal != 0 {
				known = true
				break
			}
		}
		if !known {
			return "", errors.New("credential was not collected before final masking")
		}
	}
	for _, c := range resolve(m.candidates(t.Raw)) {
		if c.v.ordinal == 0 {
			return "", errors.New("value was not collected before final masking")
		}
	}
	if t.Placeholder {
		out = t.Raw
		spans = []Span{{0, len(out)}}
	} else {
		out, spans = m.transformLocations(t.Raw, false, locations)
	}

	// Scan while holding the same lock rather than calling back into the masker.
	for _, c := range m.candidates(out) {
		covered := false
		for _, p := range spans {
			if c.start >= p.Start && c.end <= p.End {
				covered = true
				break
			}
		}
		if !covered {
			return "", errors.New("masking unconfirmed: residual value")
		}
	}
	return out, nil
}
func (a *Adapter) RecordedHeader(s string) (string, error) { return a.record(Text{Raw: s}) }
func (a *Adapter) Token(s string) string {
	out, err := a.record(Text{Raw: s, Whole: s, Force: true})
	if err != nil {
		a.mu.Lock()
		a.failure = err
		a.mu.Unlock()
		return strings.Repeat("*", len([]rune(s)))
	}
	return out
}
func (a *Adapter) header(h Header, p HeaderPolicy) (Header, error) {
	// Reuse the collection policy without assigning ordinals in the adapter.
	t := headerText(h, p)
	name, err := a.record(Text{Raw: h.Name})
	if err != nil {
		return Header{}, err
	}
	value, err := a.record(t)
	return Header{name, value}, err
}

// Headers handles a raw request header section, preserving line endings and
// received order. A request line, if present, is its own stored text.
func (a *Adapter) Headers(raw []byte) ([]byte, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	for _, line := range strings.SplitAfter(string(raw), "\n") {
		ending := ""
		text := line
		if strings.HasSuffix(text, "\r\n") {
			text = strings.TrimSuffix(text, "\r\n")
			ending = "\r\n"
		} else if strings.HasSuffix(text, "\n") {
			text = strings.TrimSuffix(text, "\n")
			ending = "\n"
		}
		if i := strings.IndexByte(text, ':'); i >= 0 {
			leading := text[i+1:]
			value := strings.TrimLeft(leading, " \t")
			space := leading[:len(leading)-len(value)]
			h, err := a.header(Header{text[:i], value}, a.Request)
			if err != nil {
				return nil, err
			}
			text = h.Name + ":" + space + h.Value
		} else {
			var err error
			text, err = a.record(Text{Raw: text})
			if err != nil {
				return nil, err
			}
		}
		out.WriteString(text)
		out.WriteString(ending)
	}
	return out.Bytes(), nil
}
func (a *Adapter) Frame(frame relaywire.Frame) (relaywire.Frame, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	switch f := frame.(type) {
	case *relaywire.Exchange:
		copy := *f
		var err error
		copy.Request, err = a.message(f.Request, a.Request, true)
		if err != nil {
			return nil, err
		}
		copy.Response, err = a.message(f.Response, a.Response, false)
		if err != nil {
			return nil, err
		}
		copy.Attribution = bytes.Clone(f.Attribution)
		copy.Timing = bytes.Clone(f.Timing)
		return &copy, nil
	case *relaywire.Refusal:
		var record map[string]json.RawMessage
		if err := json.Unmarshal(f.Record, &record); err != nil {
			return nil, err
		}
		if request, ok := record["request"]; ok {
			data, err := a.message(request, a.Request, true)
			if err != nil {
				return nil, err
			}
			record["request"] = data
		}
		if data, ok := record["raw_headers"]; ok {
			var raw []byte
			if err := json.Unmarshal(data, &raw); err != nil {
				return nil, err
			}
			masked, err := a.Headers(raw)
			if err != nil {
				return nil, err
			}
			encoded, err := json.Marshal(masked)
			if err != nil {
				return nil, err
			}
			record["raw_headers"] = encoded
		}
		data, err := json.Marshal(record)
		return &relaywire.Refusal{Record: data}, err
	case *relaywire.EngineResult:
		copy := *f
		cause, err := a.record(Text{Raw: f.Cause})
		copy.Cause = cause
		return &copy, err
	default:
		return nil, fmt.Errorf("unsupported masking frame %T", frame)
	}
}
func (a *Adapter) message(raw json.RawMessage, p HeaderPolicy, request bool) (json.RawMessage, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return bytes.Clone(raw), nil
	}
	p.Response = !request
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, err
	}
	var headers map[string][]string
	if data, ok := object["headers"]; ok {
		if err := json.Unmarshal(data, &headers); err != nil {
			return nil, err
		}
	}
	encoding := ""
	for n, vs := range headers {
		if strings.EqualFold(n, "Content-Encoding") {
			encoding = strings.Join(vs, ",")
		}
	}
	for _, key := range []string{"target"} {
		if data, ok := object[key]; ok {
			var text string
			if err := json.Unmarshal(data, &text); err != nil {
				return nil, err
			}
			t := Text{Raw: text}
			if request {
				t.Locations = QueryLocationSpans(text, a.QueryLocations)
			}
			masked, err := a.record(t)
			if err != nil {
				return nil, err
			}
			encoded, err := json.Marshal(masked)
			if err != nil {
				return nil, err
			}
			object[key] = encoded
		}
	}
	if data, ok := object["body"]; ok && string(data) != "null" {
		var body []byte
		if err := json.Unmarshal(data, &body); err != nil {
			return nil, err
		}
		decoded, err := DecodeBody(body, encoding)
		if err != nil {
			return nil, err
		}
		t := Text{Raw: string(decoded)}
		if !request && len(a.ResponseParts) > 0 && len(decoded) > 0 {
			locations, e := ResponseLocationSpans(string(decoded), a.ResponseParts)
			if e != nil {
				return nil, e
			}
			t.Locations = locations
		}
		masked, err := a.record(t)
		if err != nil {
			return nil, err
		}
		// The relay wire stores bytes as padded base64; the recording sink later
		// chooses utf8/base64 body_encoding without scanning its JSON envelope.
		encoded, err := json.Marshal(base64.StdEncoding.EncodeToString([]byte(masked)))
		if err != nil {
			return nil, err
		}
		object["body"] = encoded
	}
	if headers != nil {
		names := make([]string, 0, len(headers))
		for n := range headers {
			names = append(names, n)
		}
		sort.Strings(names)
		masked := map[string][]string{}
		for _, n := range names {
			for _, v := range headers[n] {
				h, err := a.header(Header{n, v}, p)
				if err != nil {
					return nil, err
				}
				masked[h.Name] = append(masked[h.Name], h.Value)
			}
		}
		encoded, err := json.Marshal(masked)
		if err != nil {
			return nil, err
		}
		object["headers"] = encoded
	}
	return json.Marshal(object)
}
