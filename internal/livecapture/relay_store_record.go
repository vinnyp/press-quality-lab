package livecapture

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

type relayStoreAttribution struct {
	RawHeaders                []byte          `json:"raw_headers"`
	Credentials               json.RawMessage `json:"credentials"`
	Closed, Cause             string
	RequestTruncated          bool   `json:"request_truncated"`
	MaskingUnconfirmed        bool   `json:"masking_unconfirmed"`
	RequestMaskingUnconfirmed bool   `json:"request_masking_unconfirmed"`
	OriginalLocation          string `json:"original_location"`
	RewrittenLocation         string `json:"rewritten_location"`
}
type relayStoreMessage struct {
	Method, Target    string
	Headers           map[string][]string
	Body              []byte
	Status            int
	BodyBytes         int64    `json:"body_bytes"`
	OriginalEncoding  []string `json:"accept_encoding"`
	ForwardedEncoding string   `json:"forwarded_accept_encoding"`
}

type relayStoredText struct {
	raw string
	ref int
}

func collectRelayText(m *livemask.Masker, t livemask.Text) relayStoredText {
	r := relayStoredText{raw: t.Raw, ref: -1}
	if m != nil {
		r.ref = m.Collect(t)
	}
	return r
}
func (t relayStoredText) text(r livemask.Result) string {
	if t.ref < 0 {
		return t.raw
	}
	return r.Texts[t.ref]
}
func (t relayStoredText) replace(m *livemask.Masker, r *livemask.Result, value string) {
	if t.ref >= 0 {
		m.ReplaceCollected(t.ref, value)
		r.Texts[t.ref] = value
	}
}

type relayStoredHeader struct{ name, value relayStoredText }

func collectRelayHeaders(m *livemask.Masker, headers []livemask.Header, policy livemask.HeaderPolicy) []relayStoredHeader {
	out := make([]relayStoredHeader, 0, len(headers))
	for _, h := range headers {
		n, v := relayStoredText{h.Name, -1}, relayStoredText{h.Value, -1}
		if m != nil {
			n.ref, v.ref = m.CollectHeader(h, policy)
		}
		out = append(out, relayStoredHeader{n, v})
	}
	return out
}
func relayHeaders(headers []relayStoredHeader, r livemask.Result) [][2]string {
	out := make([][2]string, 0, len(headers))
	for _, h := range headers {
		out = append(out, [2]string{h.name.text(r), h.value.text(r)})
	}
	return out
}
func boundRelayHeaders(headers []relayStoredHeader, m *livemask.Masker, r *livemask.Result) bool {
	changed := false
	for _, h := range headers {
		for _, v := range []struct {
			t     relayStoredText
			limit int
		}{{h.name, 256}, {h.value, 65536}} {
			text := v.t.text(*r)
			size := len(text)
			if v.limit == 65536 {
				size = utf8.RuneCountInString(text)
			}
			if size > v.limit || !utf8.ValidString(text) {
				v.t.replace(m, r, "pqlheader")
				changed = true
			}
		}
	}
	return changed
}

// requestRelayHeaders reads names and values from the raw section, preserving
// duplicates, case and received order, including folded values. The map is a
// fallback only for a transport that explicitly supplied no raw section.
func requestRelayHeaders(raw []byte, fallback map[string][]string) []livemask.Header {
	if len(raw) == 0 {
		return responseRelayHeaders(fallback, false)
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	var out []livemask.Header
	for i, line := range lines {
		if i == len(lines)-1 && !strings.HasSuffix(string(raw), "\n") {
			break
		}
		if line == "" {
			if len(out) > 0 {
				break
			}
			continue
		}
		if (line[0] == ' ' || line[0] == '\t') && len(out) > 0 {
			out[len(out)-1].Value += " " + strings.Trim(line, " \t")
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok || !validHeaderName(name) {
			continue
		}
		out = append(out, livemask.Header{Name: name, Value: strings.Trim(value, " \t")})
	}
	return out
}
func responseRelayHeaders(headers map[string][]string, lower bool) []livemask.Header {
	names := make([]string, 0, len(headers))
	for n := range headers {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := strings.ToLower(names[i]), strings.ToLower(names[j])
		if a == b {
			return names[i] < names[j]
		}
		return a < b
	})
	var out []livemask.Header
	for _, n := range names {
		name := n
		if lower {
			name = strings.ToLower(n)
		}
		for _, v := range headers[n] {
			out = append(out, livemask.Header{Name: name, Value: v})
		}
	}
	return out
}

type relayExchangePlan struct {
	frame                                                 *relaywire.Exchange
	context                                               RelayRefusalContext
	request                                               relayStoreMessage
	response                                              *relayStoreMessage
	attr                                                  relayStoreAttribution
	method, target, requestBody, responseBody             relayStoredText
	requestHeaders, responseHeaders                       []relayStoredHeader
	originalEncoding, originalLocation, rewrittenLocation relayStoredText
	start, end                                            int64
	cut                                                   bool
	recordMasks                                           bool
}

func planRelayExchange(f *relaywire.Exchange, context RelayRefusalContext, cfg RelayStoreConfig, m *livemask.Masker) (*relayExchangePlan, error) {
	p := &relayExchangePlan{frame: f, context: context, recordMasks: m != nil && !cfg.DisableSetBound}
	if err := json.Unmarshal(f.Request, &p.request); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(f.Response, &p.response); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(f.Attribution, &p.attr); err != nil {
		return nil, err
	}
	var timing struct{ Start, End int64 }
	if err := json.Unmarshal(f.Timing, &timing); err != nil {
		return nil, err
	}
	p.start, p.end = timing.Start, timing.End
	p.cut = p.attr.Closed == "bound"
	rh := []livemask.Header{}
	if p.response != nil {
		all := responseRelayHeaders(p.response.Headers, true)
		for _, h := range all {
			if len(h.Name) > 256 || len(rh) >= 256 {
				p.cut = true
				continue
			}
			rh = append(rh, h)
		}
		if p.response.Status < 100 || p.response.Status > 599 {
			p.cut = true
			p.response = nil
			rh = nil
		}
	}
	p.method = collectRelayText(m, livemask.Text{Raw: p.request.Method, Method: true})
	p.target = collectRelayText(m, livemask.Text{Raw: p.request.Target, Target: p.recordMasks, Locations: livemask.QueryLocationSpans(p.request.Target, cfg.QueryLocations)})
	p.requestHeaders = collectRelayHeaders(m, requestRelayHeaders(p.attr.RawHeaders, p.request.Headers), cfg.Request)
	p.requestBody = relayStoredText{ref: -1}
	if !p.cut {
		p.requestBody = collectRelayText(m, livemask.Text{Raw: string(p.request.Body), Body: p.recordMasks})
	}
	policy := cfg.Response
	policy.Response = true
	p.responseHeaders = collectRelayHeaders(m, rh, policy)
	p.responseBody = relayStoredText{ref: -1}
	if !p.cut && p.response != nil {
		locations, err := livemask.ResponseLocationSpans(string(p.response.Body), cfg.ResponseParts)
		if len(cfg.ResponseParts) == 0 {
			locations = nil
			err = nil
		}
		if err != nil {
			return nil, err
		}
		p.responseBody = collectRelayText(m, livemask.Text{Raw: string(p.response.Body), Body: p.recordMasks, Locations: locations})
	}
	// Metadata repeats actual received texts; QL23's defined occurrence order
	// has already seen their first occurrence in the message fields above.
	p.originalEncoding = collectRelayText(m, livemask.Text{Raw: strings.Join(p.request.OriginalEncoding, ", ")})
	p.originalLocation = collectRelayText(m, livemask.Text{Raw: p.attr.OriginalLocation, Target: p.recordMasks})
	p.rewrittenLocation = collectRelayText(m, livemask.Text{Raw: p.attr.RewrittenLocation, Target: p.recordMasks})
	return p, nil
}

// The schema bounds the stored string, not decoded bytes: UTF-8 bodies use
// Unicode characters and binary bodies use their padded base64 length.
func relayBodyFits(text string) bool {
	if utf8.ValidString(text) {
		return utf8.RuneCountInString(text) <= 16777216
	}
	return base64.StdEncoding.EncodedLen(len(text)) <= 16777216
}

func encodedRelayBody(s string) (any, any) {
	if s == "" {
		return nil, nil
	}
	if utf8.ValidString(s) {
		return s, "utf8"
	}
	return base64.StdEncoding.EncodeToString([]byte(s)), "base64"
}
func (p *relayExchangePlan) line(r livemask.Result) ([]byte, error) {
	body, encoding := encodedRelayBody(p.requestBody.text(r))
	if p.cut {
		body, encoding = nil, nil
	}
	var original any
	if len(p.request.OriginalEncoding) > 0 {
		original = p.originalEncoding.text(r)
	}
	var forwarded any
	if p.request.ForwardedEncoding != "" {
		forwarded = p.request.ForwardedEncoding
	}
	request := map[string]any{"method": p.method.text(r), "target": p.target.text(r), "headers": relayHeaders(p.requestHeaders, r), "body": body, "body_encoding": encoding, "accept_encoding": map[string]any{"original": original, "forwarded": forwarded}}
	var response any
	if p.response != nil {
		b, e := encodedRelayBody(p.responseBody.text(r))
		if p.cut {
			b, e = nil, nil
		}
		resp := map[string]any{"status": p.response.Status, "headers": relayHeaders(p.responseHeaders, r), "body": b, "body_encoding": e}
		if p.cut {
			resp["body_bytes"] = p.response.BodyBytes
		}
		response = resp
	}
	var location any
	if p.attr.OriginalLocation != "" {
		var rewritten any
		if p.attr.RewrittenLocation != "" {
			rewritten = p.rewrittenLocation.text(r)
		}
		location = map[string]any{"original": p.originalLocation.text(r), "rewritten": rewritten}
	}
	credentials := p.attr.Credentials
	if len(credentials) == 0 || string(credentials) == "null" {
		credentials = json.RawMessage(`[]`)
	}
	closed := p.attr.Closed
	if closed == "" {
		closed = "completed"
	}
	if p.cut {
		closed = "bound"
	}
	key := p.context.Key
	if len(key) == 0 {
		return nil, fmt.Errorf("missing exchange invocation key")
	}
	document := map[string]any{"part": "exchange", "key": key, "position": p.frame.Position, "class": p.frame.Class, "request": request, "response": response, "credentials": credentials, "location": location, "interval": map[string]any{"start_ms": p.start / 1000000, "end_ms": p.end / 1000000}, "closed": closed}
	if p.recordMasks {
		document["masks"] = p.maskLists(r)
	}
	line, err := marshalRelayRecord(document)
	return append(line, '\n'), err
}
func rawRelayExchangeLine(f *relaywire.Exchange, context RelayRefusalContext, cfg RelayStoreConfig) ([]byte, error) {
	p, err := planRelayExchange(f, context, cfg, nil)
	if err != nil {
		return nil, err
	}
	return p.line(livemask.Result{})
}

// RelayStoreResult is ready for U13's scan/write/read-back protocol. Exchanges
// and Refusals are schema-shaped JSONL lines; Observed is raw, in arrival order,
// and stays in memory for predicates and QL47. These buffers must not be logged.
type RelayStoreResult struct {
	// Scan rechecks only the finalized masked traffic texts and replacement spans.
	Scan                                           func() bool
	ClassCounts, RuleCounts                        map[string]uint64
	Exchanges, Refusals                            [][]byte
	Observed                                       []relaywire.Frame
	Inputs                                         RelayDecisionInputs
	ExchangesCount, RefusalsCount, RefusalsNotKept uint64          // QL5
	ReceivedBytes, MaskedBytes                     uint64          // QL32, excluding refusal lines
	Unusable, MaskingUnconfirmed                   bool            // QL55; no COMPLETE when either is true
	RequestLeak, ScanBound                         bool            // QL47 evidence, never an outcome
	FinalExchangeBounds                            map[string]bool // final fallback; never revises decided checks
}

// Finalize runs once, after the last exchange and final relay report (or end).
// It first collects in request order, learns every credential, then masks the
// whole set. A bounded-field fallback removes its matches from ordinal
// allocation and repeats the pass. No decided check is changed by this pass.
func (s *RelayStore) Finalize() (RelayStoreResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finalized {
		return RelayStoreResult{}, fmt.Errorf("relay store already finalized")
	}
	s.syncLearnedBound()
	s.finalized = true
	defer func() {
		s.observed = nil
		s.exchanges = nil
		s.refusals = nil
		s.pendingRefusals = nil
		s.starts = nil
		s.config.Masker.ReleaseCollected()
	}()
	out := RelayStoreResult{ClassCounts: s.classCounts, RuleCounts: s.ruleCounts, ExchangesCount: s.exchangeCount, RefusalsNotKept: s.refusalsNotKept, RefusalsCount: s.refusalCount, ReceivedBytes: s.receivedBytes, FinalExchangeBounds: map[string]bool{}}
	out.MaskingUnconfirmed = s.transientUnconfirmed
	out.Observed = s.observed
	out.RequestLeak, out.ScanBound = s.requestLeak, s.scanBound
	m := s.config.Masker
	// Merge refusals at their observed place among request openings. A full
	// exchange can arrive much later than both its opening and a refusal.
	type event struct {
		arrival  int
		exchange *relaywire.Exchange
		refusal  *relayStoredRefusal
	}
	events := make([]event, 0, len(s.exchanges)+len(s.refusals))
	for _, f := range s.exchanges {
		arrival, ok := s.starts[relayKey{invocation: f.Invocation, position: f.Position}]
		if !ok {
			return out, fmt.Errorf("missing ExchangeOpen for invocation %q position %d", f.Invocation, f.Position)
		}
		events = append(events, event{arrival: arrival, exchange: f})
	}
	for i := range s.refusals {
		f := &s.refusals[i]
		events = append(events, event{arrival: f.arrival, refusal: f})
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].arrival < events[j].arrival })
	var plans []*relayExchangePlan
	var refusals []*relayRefusalPlan
	for _, event := range events {
		if event.exchange != nil {
			f := event.exchange
			cfg := s.config
			cfg.DisableSetBound = !s.enforcingSet()
			p, err := planRelayExchange(f, s.contexts[f.Invocation], cfg, m)
			if err != nil {
				return out, err
			}
			plans = append(plans, p)
			if p.cut {
				s.inputs.ExchangeBounds[f.Invocation] = true
			}
			if p.attr.MaskingUnconfirmed {
				out.MaskingUnconfirmed = true
			}
		} else {
			p, err := planRelayRefusal(*event.refusal, s.config, m)
			if err != nil {
				return out, err
			}
			refusals = append(refusals, p)
		}
	}
	for {
		r := m.Finalize()
		changed := false
		for _, p := range plans {
			if p.boundMaskLists(m, &r, recordingMaskListLimit) {
				changed = true
				if p.cut {
					out.FinalExchangeBounds[p.frame.Invocation] = true
				}
			}
			changed = boundRelayHeaders(p.requestHeaders, m, &r) || changed
			changed = boundRelayHeaders(p.responseHeaders, m, &r) || changed
			for _, t := range []relayStoredText{p.originalLocation, p.rewrittenLocation} {
				if utf8.RuneCountInString(t.text(r)) > 65536 {
					t.replace(m, &r, "pqlheader")
					changed = true
				}
			}
			if len(p.originalEncoding.text(r)) > 4096 {
				p.originalEncoding.replace(m, &r, "pqlheader")
				changed = true
			}
			if !p.cut && (utf8.RuneCountInString(p.target.text(r)) > 65536 || !relayBodyFits(p.requestBody.text(r)) || !relayBodyFits(p.responseBody.text(r))) {
				p.cut = true
				out.FinalExchangeBounds[p.frame.Invocation] = true
				p.target.replace(m, &r, "pqlheader")
				p.requestBody.replace(m, &r, "")
				p.responseBody.replace(m, &r, "")
				changed = true
			}
		}
		// Line bounds and the first-1000 bound select kept texts before ordinals
		// become final. A too-long record never consumes a first-1000 slot.
		kept := 0
		for _, p := range refusals {
			c, err := p.fit(m, &r, kept >= 1000)
			if err != nil {
				return out, err
			}
			changed = c || changed
			if !p.dropped {
				kept++
			}
		}
		if changed {
			continue
		}
		out.Scan = func() bool { return m.Scan(r) }
		out.MaskingUnconfirmed = out.MaskingUnconfirmed || r.Unconfirmed || out.Scan()
		out.MaskedBytes = s.receivedBytes
		for _, p := range plans {
			line, err := p.line(r)
			if err != nil {
				return out, err
			}
			out.Exchanges = append(out.Exchanges, line)
		}
		// Non-exchange files were accounted separately during collection.
		var rawExchangeBytes uint64
		for _, f := range s.exchanges {
			line, err := rawRelayExchangeLine(f, s.contexts[f.Invocation], s.config)
			if err != nil {
				return out, err
			}
			rawExchangeBytes += uint64(len(line))
		}
		out.MaskedBytes = s.receivedBytes - rawExchangeBytes
		for _, line := range out.Exchanges {
			out.MaskedBytes += uint64(len(line))
		}
		for _, p := range refusals {
			if p.dropped {
				out.RefusalsNotKept++
				continue
			}
			line, err := p.line(r)
			if err != nil {
				return out, err
			}
			out.Refusals = append(out.Refusals, line)
		}
		break
	}
	out.Unusable = out.MaskingUnconfirmed || s.inputs.RecordingBound || (s.enforcingSet() && out.MaskedBytes > s.setLimit()) || !s.inputs.Complete
	if out.Unusable {
		s.inputs.Complete = false
	}
	if out.MaskingUnconfirmed {
		out.Exchanges = nil
		out.Refusals = nil
	}
	out.Inputs = s.maskedInputs()
	return out, nil
}

type relayEncodingPart struct {
	text   relayStoredText
	header int
}

type relayRefusalPlan struct {
	record              relayRefusalRecord
	method              relayStoredText
	target              relayStoredText
	relativeTarget      *relayStoredText
	relative            bool
	prefix              string
	headers             []relayStoredHeader
	encoding            []relayEncodingPart
	encodingPlaceholder bool
	dropped             bool
}

func planRelayRefusal(f relayStoredRefusal, cfg RelayStoreConfig, m *livemask.Masker) (*relayRefusalPlan, error) {
	facts, err := relaywire.ParseRefusalFacts(f.frame)
	if err != nil {
		return nil, err
	}
	var wire struct {
		Request          *relayStoreMessage
		ScannedBodyBytes *int `json:"scanned_body_bytes"`
	}
	if err := json.Unmarshal(f.frame.Record, &wire); err != nil {
		return nil, err
	}
	if wire.ScannedBodyBytes != nil {
		facts.BodyBytes = *wire.ScannedBodyBytes
	}
	p := &relayRefusalPlan{record: relayRefusalRecord{Part: "refusal", Key: json.RawMessage("null"), Rule: facts.Rule, Incomplete: facts.Incomplete}, target: relayStoredText{ref: -1}, prefix: f.context.TargetPrefix}

	if !facts.Incomplete && facts.Status != 0 {
		v := facts.Status
		p.record.Status = &v
	}
	keyed := facts.Invocation != ""
	if keyed {
		if len(f.context.Key) == 0 {
			return nil, fmt.Errorf("missing refusal invocation key")
		}
		p.record.Key = f.context.Key
	}
	if wire.Request == nil || facts.Degraded || !relayMethod(wire.Request.Method) {
		return p, nil
	}
	p.method = collectRelayText(m, livemask.Text{Raw: wire.Request.Method, Method: true})
	p.record.Request = &relayRefusalRequest{Method: wire.Request.Method, BodyBytes: facts.BodyBytes, Truncated: facts.Truncated, HeadersTruncated: facts.HeadersTruncated, Headers: make([][2]string, 0)}
	p.target = collectRelayText(m, livemask.Text{Raw: wire.Request.Target, Target: !cfg.DisableSetBound, Locations: livemask.QueryLocationSpans(wire.Request.Target, cfg.QueryLocations)})
	p.relative = keyed
	if keyed {
		if relative := relayRelativeTarget(wire.Request.Target, p.prefix); relative != nil {
			t := collectRelayText(m, livemask.Text{Raw: *relative, Target: !cfg.DisableSetBound, Locations: livemask.QueryLocationSpans(*relative, cfg.QueryLocations)})
			p.relativeTarget = &t
		}
	}
	rawHeaders := requestRelayHeaders(facts.Raw, wire.Request.Headers)
	policy := cfg.Request
	// Null-key headers keep only names and always-masked values (QL33).
	terminated := strings.HasSuffix(string(facts.Raw), "\r\n\r\n") || strings.HasSuffix(string(facts.Raw), "\n\n")
	if !terminated {
		p.record.Request.HeadersTruncated = true
		// The last header can still receive a folded continuation. Keep it
		// for the raw leak scan, but do not record a partial field.
		lastLine := string(facts.Raw[strings.LastIndexByte(string(facts.Raw), '\n')+1:])
		if len(rawHeaders) > 0 && (lastLine == "" || lastLine[0] == ' ' || lastLine[0] == '\t') {
			rawHeaders = rawHeaders[:len(rawHeaders)-1]
		}
	}
	placeholder := func() relayStoredText { return collectRelayText(m, livemask.Text{Raw: "pqlheader", Placeholder: true}) }
	for _, h := range rawHeaders {
		encoding := strings.EqualFold(h.Name, "Accept-Encoding")
		if encoding && !keyed {
			p.encodingPlaceholder = true
		}
		if len(h.Name) > 256 || len(p.headers) >= 256 {
			p.record.Request.HeadersTruncated = true
			if encoding {
				p.encoding = append(p.encoding, relayEncodingPart{placeholder(), -1})
			}
			continue
		}
		headerIndex := len(p.headers)
		isAlways := alwaysMasked(h.Name)
		for _, n := range cfg.Request.Declared {
			isAlways = isAlways || strings.EqualFold(n, h.Name)
		}
		if !keyed && !isAlways {
			p.headers = append(p.headers, relayStoredHeader{collectRelayText(m, livemask.Text{Raw: h.Name}), placeholder()})
		} else {
			p.headers = append(p.headers, collectRelayHeaders(m, []livemask.Header{h}, policy)...)
		}
		if encoding {
			text := placeholder()
			if keyed {
				text = collectRelayText(m, livemask.Text{Raw: h.Value})
			}
			p.encoding = append(p.encoding, relayEncodingPart{text, headerIndex})
		}
	}
	if len(p.encoding) == 0 && !terminated && len(wire.Request.OriginalEncoding) > 0 {
		p.encoding = append(p.encoding, relayEncodingPart{placeholder(), -1})
	}

	return p, nil
}
func relayRelativeTarget(target, prefix string) *string {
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
	if prefix != "" && strings.HasPrefix(path, prefix) {
		relative := strings.TrimPrefix(path, prefix)
		if relative == "" || relative[0] == '/' || relative[0] == '?' {
			relative = strings.TrimPrefix(relative, "/")
			return &relative
		}
	}
	return nil
}
func (p *relayRefusalPlan) originalEncoding(r livemask.Result) *string {
	if len(p.encoding) == 0 {
		return nil
	}
	text := "pqlheader"
	if !p.encodingPlaceholder {
		values := make([]string, 0, len(p.encoding))
		for _, part := range p.encoding {
			v := "pqlheader"
			if part.header < 0 || part.header < len(p.headers) {
				v = part.text.text(r)
			}
			values = append(values, v)
		}
		text = strings.Join(values, ", ")
	}
	return &text
}

func (p *relayRefusalPlan) line(r livemask.Result) ([]byte, error) {
	record := p.record
	if record.Request != nil {
		request := *record.Request
		request.Method = p.method.text(r)
		target := p.target.text(r)
		request.Digest = fmt.Sprintf("%x", sha256.Sum256([]byte(target)))
		if p.relative {
			if p.relativeTarget != nil {
				v := p.relativeTarget.text(r)
				request.Target = &v
			}
		}
		request.Headers = relayHeaders(p.headers, r)
		request.Encoding.Original = p.originalEncoding(r)
		record.Request = &request
	}
	b, err := marshalRelayRecord(record)
	return append(b, '\n'), err
}
func (p *relayRefusalPlan) discard(m *livemask.Masker, r *livemask.Result) {
	p.target.replace(m, r, "")
	if p.relativeTarget != nil {
		p.relativeTarget.replace(m, r, "")
	}
	for _, h := range p.headers {
		h.name.replace(m, r, "")
		h.value.replace(m, r, "")
	}
	for _, part := range p.encoding {
		part.text.replace(m, r, "")
	}
}
func (p *relayRefusalPlan) fit(m *livemask.Masker, r *livemask.Result, over bool) (bool, error) {
	if p.dropped {
		return false, nil
	}
	if over {
		p.discard(m, r)
		p.dropped = true
		return true, nil
	}
	changed := boundRelayHeaders(p.headers, m, r)
	if original := p.originalEncoding(*r); original != nil && len(*original) > 4096 {
		p.encodingPlaceholder = true
		for _, part := range p.encoding {
			part.text.replace(m, r, "")
		}
		changed = true
	}
	line, err := p.line(*r)
	if err != nil {
		return false, err
	}
	if len(line) <= 65536 {
		return changed, nil
	}
	if p.record.Request != nil {
		// Test target with no headers first; drop target only when it alone
		// cannot fit. Headers are then removed last first.
		saved := p.headers
		p.headers = nil
		noHeaders, err := p.line(*r)
		p.headers = saved
		if err != nil {
			return false, err
		}
		if len(noHeaders) > 65536 {
			p.relative = false
			if p.relativeTarget != nil {
				p.relativeTarget.replace(m, r, "")
			}
			p.record.Request.Target = nil
			changed = true
		}
		line, err = p.line(*r)
		if err != nil {
			return false, err
		}
		if len(line) <= 65536 {
			return true, nil
		}

		p.record.Request.HeadersTruncated = p.record.Request.HeadersTruncated || len(saved) > 0
		low, high := 0, max(0, len(saved)-1)
		for low < high {
			mid := (low + high + 1) / 2
			p.headers = saved[:mid]
			trial, err := p.line(*r)
			if err != nil {
				return false, err
			}
			if len(trial) <= 65536 {
				low = mid
			} else {
				high = mid - 1
			}
		}
		p.headers = saved[:low]
		for _, h := range saved[low:] {
			h.name.replace(m, r, "")
			h.value.replace(m, r, "")
		}
		for _, part := range p.encoding {
			if part.header >= low {
				part.text.replace(m, r, "")
			}
		}
		line, err = p.line(*r)
		if err != nil {
			return false, err
		}
		if len(line) <= 65536 {
			return true, nil
		}
		p.discard(m, r)
		p.record.Request = nil
		changed = true
	}
	line, err = p.line(*r)
	if err != nil {
		return false, err
	}
	if len(line) > 65536 {
		p.discard(m, r)
		p.dropped = true
		changed = true
	}
	return changed, nil
}

func (s *RelayStore) scanFrame(frame relaywire.Frame) {
	leak, bound := s.requestLeak, s.scanBound
	defer func() { s.requestLeak, s.scanBound = leak, bound }()
	scan := func(id, field, text string) {
		if s.config.LeakMasker == nil {
			return
		}
		var locations []livemask.ValueSpan
		if s.config.Locations != nil {
			locations = s.config.Locations(id, field, text)
		}
		leak = s.config.LeakMasker.ScanValuesOutsideText(text, locations) || leak
	}
	var id string
	var request relayStoreMessage
	var raw []byte
	switch f := frame.(type) {
	case *relaywire.Final:
		bound = bound || f.UnreadableHeaders > 0
		return
	case *relaywire.Exchange:
		id = f.Invocation
		var a relayStoreAttribution
		if json.Unmarshal(f.Attribution, &a) != nil || json.Unmarshal(f.Request, &request) != nil {
			bound = true
			return
		}
		raw = a.RawHeaders
		bound = bound || a.RequestTruncated || a.RequestMaskingUnconfirmed
	case *relaywire.Refusal:
		var r struct {
			Invocation         string
			Request            relayStoreMessage
			Raw                []byte `json:"raw_headers"`
			Truncated          bool
			RequestTruncated   bool `json:"request_truncated"`
			HeadersTruncated   bool `json:"headers_truncated"`
			MaskingUnconfirmed bool `json:"masking_unconfirmed"`
		}
		if json.Unmarshal(f.Record, &r) != nil {
			bound = true
			return
		}
		id, request, raw = r.Invocation, r.Request, r.Raw
		bound = bound || r.Truncated || r.RequestTruncated || r.HeadersTruncated || r.MaskingUnconfirmed
	default:
		return
	}
	scan(id, "method", request.Method)
	target := request.Target
	if line, _, ok := strings.Cut(string(raw), "\n"); ok {
		if _, rest, ok := strings.Cut(line, " "); ok {
			if received, _, ok := strings.Cut(rest, " "); ok {
				target = received
			}
		}
	}
	scan(id, "target", target)
	for _, h := range requestRelayHeaders(raw, request.Headers) {
		scan(id, "header_name", h.Name)
		scan(id, "header:"+strings.ToLower(h.Name), h.Value)
	}
	// The parsed header view omits malformed lines and an incomplete tail.
	// Scan omitted bytes too; only a valid header name grants a location.
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	previousHeader, endedHeaders := false, false
	for i, line := range lines {
		if i == 0 {
			if method, rest, ok := strings.Cut(line, " "); ok {
				if _, protocol, ok := strings.Cut(rest, " "); ok && strings.HasPrefix(protocol, "HTTP/") {
					scan(id, "raw_line", method)
					scan(id, "raw_line", protocol)
					continue
				}
			}
		}
		if line == "" {
			previousHeader = false
			endedHeaders = endedHeaders || i > 0
			continue
		}
		if endedHeaders {
			scan(id, "raw_line", line)
			continue
		}
		if (line[0] == ' ' || line[0] == '\t') && previousHeader {
			// Complete folded lines are already in requestRelayHeaders.
			if i == len(lines)-1 && !strings.HasSuffix(string(raw), "\n") {
				scan(id, "raw_tail", line)
			}
			continue
		}
		name, value, valid := strings.Cut(line, ":")
		previousHeader = valid && validHeaderName(name)
		if !previousHeader {
			scan(id, "raw_line", line)
		} else if i == len(lines)-1 && !strings.HasSuffix(string(raw), "\n") {
			scan(id, "header_name", name)
			scan(id, "header:"+strings.ToLower(name), strings.Trim(value, " \t"))
		}
	}
	scan(id, "body", string(request.Body))
}
