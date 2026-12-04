package relay

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// Credential is a declared wire location. Values are already assembled (including
// a scheme or a Basic pair) by the configuration's caller.
type Credential struct {
	Env, Location, Name, Scheme string
	PartOf                      string
	Values, BadValues           []string
	Secret                      bool
	Prefix, Alphabet            string
}

// State is the request's state at one declared credential location.
type State struct {
	Env   string `json:"env"`
	State string `json:"state"`
}

// Request is an unmasked request handed to the engine, never written to a file.
type Request struct {
	Method            string      `json:"method"`
	Target            string      `json:"target"`
	Headers           http.Header `json:"headers"`
	Body              []byte      `json:"body"`
	OriginalEncoding  []string    `json:"accept_encoding"`
	ForwardedEncoding string      `json:"forwarded_accept_encoding"`
}

// Response includes decoded evidence and the original wire body for playback.
type Response struct {
	Status    int         `json:"status"`
	Headers   http.Header `json:"headers"`
	Body      []byte      `json:"body"`
	WireBody  []byte      `json:"-"`
	BodyBytes int64       `json:"body_bytes"`
	Class     string      `json:"class,omitempty"`
}

// Exchange is one observation, without a check outcome or verdict.
type Exchange struct {
	Invocation         string        `json:"invocation"`
	Ordinal            int64         `json:"ordinal"`
	Class              string        `json:"class"`
	Request            Request       `json:"request"`
	Response           *Response     `json:"response"`
	Credentials        []State       `json:"credentials"`
	Start              time.Duration `json:"start"`
	End                time.Duration `json:"end"`
	Own                time.Duration `json:"own"`
	Closed             string        `json:"closed"`
	Cause              string        `json:"cause"`
	TransportCause     string        `json:"transport_cause"`
	MaskingUnconfirmed bool          `json:"masking_unconfirmed"`
	OriginalLocation   string        `json:"original_location"`
	RewrittenLocation  string        `json:"rewritten_location"`
}

// Refusal keeps the whole request in memory for the engine's leak scan.
type Refusal struct {
	Invocation string   `json:"invocation"`
	Rule       string   `json:"rule"`
	Status     int      `json:"status"`
	Incomplete bool     `json:"incomplete"`
	Truncated  bool     `json:"truncated"`
	Request    Request  `json:"request"`
	Running    []string `json:"running"`
	Server     string   `json:"server"`
}

// Sink consumes unmasked observations. Implementations must serialize their output.
type Sink interface {
	Exchange(Exchange) error
	Refusal(Refusal) error
	Interval(invocation string, ordinal int64, open bool, offset time.Duration) error
	Fault(invocation, cause string) error
}

// Playback owns matching outside the relay. No recording package enters this graph.
type Playback interface {
	Match(context.Context, string, Request, []State) (*Response, error)
}

// Config fixes a grade's upstream and bounds. Zero bounds select QL32's limits.
type Config struct {
	Origin, BasePath, Prefix, Address, Mode string
	Credentials                             []Credential
	ResponseHeaders                         []string
	ResponseBodies                          []string
	BodyLimit                               int64
	Whole, Idle, Pacing                     time.Duration
	RequestLimit                            int64
}

// Invocation describes a CLI segment or an MCP window on a shared segment.
type Invocation struct {
	ID, Segment, Server, Stimulus, Command    string
	Given, NotNeeded, Discovery, Tool, Engine bool
}

type segment struct {
	inv     Invocation
	active  bool
	ordinal int64
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

// Handler is a bare HTTP handler: no ServeMux path cleaning precedes vetting.
type Handler struct {
	all           sync.WaitGroup
	stopped       bool
	cfg           Config
	origin        *url.URL
	transport     http.RoundTripper
	sink          Sink
	playback      Playback
	epoch         time.Time
	mu            sync.Mutex
	segments      map[string]*segment
	derived       map[string]bool
	canaries      map[string]int
	canaryPending map[string]chan struct{}
	calls         int64
	paceMu        sync.Mutex
	next          time.Time
	fault         error
}

// RandomPrefix returns QL29's 128-bit per-grade prefix.
func RandomPrefix() (string, error) { return randomHex(16) }

// RandomSegment returns QL29's 64-bit invocation segment.
func RandomSegment() (string, error) { return randomHex(8) }
func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
func hexSize(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// NewHandler validates fixed URL fields before accepting any subject request.
func NewHandler(c Config, tr http.RoundTripper, sink Sink, playback Playback) (*Handler, error) {
	u, err := url.Parse(c.Origin)
	if err != nil || u == nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("invalid relay origin")
	}
	if u.Scheme == "http" && !literalHTTP(u) {
		return nil, errors.New("HTTP origin requires literal loopback with port")
	}
	if c.BasePath == "" {
		c.BasePath = "/"
	}
	if !strings.HasPrefix(c.BasePath, "/") || strings.Contains(c.BasePath, "%") || strings.Contains(c.BasePath, "\\") || (c.BasePath != "/" && (strings.HasSuffix(c.BasePath, "/") || strings.Contains(c.BasePath, "//") || dotPath(c.BasePath))) {
		return nil, errors.New("invalid relay base path")
	}
	if !hexSize(c.Prefix, 32) {
		return nil, errors.New("invalid relay prefix")
	}
	if c.BodyLimit == 0 {
		c.BodyLimit = 8 << 20
	}
	if c.Whole == 0 {
		c.Whole = 120 * time.Second
	}
	if c.Idle == 0 {
		c.Idle = 30 * time.Second
	}
	if c.RequestLimit == 0 {
		c.RequestLimit = 65536
	}
	if c.BodyLimit < 1 || c.Whole < 0 || c.Idle < 0 || c.RequestLimit < 1 || sink == nil || tr == nil {
		return nil, errors.New("invalid relay bounds or dependencies")
	}
	return &Handler{cfg: c, origin: u, transport: tr, sink: sink, playback: playback, epoch: time.Now(), segments: map[string]*segment{}, derived: map[string]bool{}, canaries: map[string]int{}, canaryPending: map[string]chan struct{}{}}, nil
}

// Ready fixes the zero of all reports at the ready report.
func (h *Handler) Ready() { h.mu.Lock(); defer h.mu.Unlock(); h.epoch = time.Now() }

// Open installs a segment, or opens the next window of an idle MCP segment.
func (h *Handler) Open(v Invocation) error {
	if v.ID == "" || !hexSize(v.Segment, 16) || !validStimulus(v.Stimulus) {
		return errors.New("invalid relay invocation")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if old := h.segments[v.Segment]; old != nil && (old.active || old.inv.Server == "" || old.inv.Server != v.Server) {
		return errors.New("relay segment already used")
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.segments[v.Segment] = &segment{inv: v, active: true, ctx: ctx, cancel: cancel}
	return nil
}

// Close cancels CLI work and waits for every observation before the acknowledgement.
// Tool windows retain their upstream lifetime until the response or server end.
func (h *Handler) Close(id, seg string) error {
	h.mu.Lock()
	s := h.segments[seg]
	if s == nil || s.inv.ID != id || !s.active {
		h.mu.Unlock()
		return errors.New("unknown relay invocation")
	}
	s.active = false
	if !s.inv.Tool && !s.inv.Engine {
		s.cancel()
	}
	h.mu.Unlock()
	s.wg.Wait()
	return h.Err()
}

// Stop cancels all outstanding work and waits until every report has been delivered.
func (h *Handler) Stop() error {
	h.mu.Lock()
	h.stopped = true
	all := make([]*segment, 0, len(h.segments))
	for _, s := range h.segments {
		s.active = false
		s.cancel()
		all = append(all, s)
	}
	h.mu.Unlock()
	for _, s := range all {
		s.wg.Wait()
	}
	h.all.Wait()
	return h.Err()
}

// Err returns a sink failure, which is a relay fault rather than a remote failure.
func (h *Handler) Err() error { h.mu.Lock(); defer h.mu.Unlock(); return h.fault }
func (h *Handler) report(err error) {
	if err != nil {
		h.mu.Lock()
		h.fault = errors.Join(h.fault, err)
		h.mu.Unlock()
	}
}
func (h *Handler) reportFor(id string, err error) {
	if err == nil {
		return
	}
	h.report(err)
	h.report(h.sink.Fault(id, err.Error()))
}
func dotPath(p string) bool {
	for _, s := range strings.Split(p, "/") {
		if s == "." || s == ".." {
			return true
		}
	}
	return false
}

func (h *Handler) vet(r *http.Request) (*segment, string, int) {
	raw := r.RequestURI
	path := strings.SplitN(raw, "?", 2)[0]
	if r.URL.IsAbs() {
		path = r.URL.EscapedPath()
	}
	if r.Method == http.MethodConnect {
		return nil, "", 421
	}
	root := "/" + h.cfg.Prefix + "/"
	var s *segment
	if strings.HasPrefix(path, root) {
		part := strings.SplitN(strings.TrimPrefix(path, root), "/", 2)[0]
		s = h.segments[part]
	}
	if r.Host != h.cfg.Address || r.URL.IsAbs() || r.Method == http.MethodConnect {
		return s, "", 421
	}
	if s == nil {
		return nil, "", 400
	}
	decoded, err := url.PathUnescape(path)
	lower := strings.ToLower(path)
	if err != nil || dotPath(decoded) || strings.Contains(decoded, "\\") || strings.Contains(lower, "%252e") || strings.Contains(lower, "%252f") || strings.Contains(lower, "%255c") {
		return s, "", 400
	}
	base := root + s.inv.Segment
	if decoded != base && !strings.HasPrefix(decoded, base+"/") {
		return s, "", 400
	}
	if path != base && !strings.HasPrefix(path, base+"/") {
		return s, "", 400
	}
	return s, strings.TrimPrefix(strings.TrimPrefix(path, base), "/"), 0
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) { h.serveHTTP(w, r, nil) }
func (h *Handler) serveHTTP(w http.ResponseWriter, r *http.Request, started func()) {
	if started != nil {
		defer func() {
			if started != nil {
				started()
			}
		}()
	}
	h.mu.Lock()
	if h.stopped {
		h.mu.Unlock()
		w.WriteHeader(503)
		return
	}
	h.all.Add(1)
	defer h.all.Done()
	s, relative, status := h.vet(r)
	rule := "QL29"
	if status == 0 && !s.active {
		status = 409
		rule = "QL34"
	}
	if status == 0 && s.inv.Discovery {
		status = 503
		rule = "QL44"
	}
	running := []string{}
	for _, v := range h.segments {
		if v.active {
			running = append(running, v.inv.ID)
		}
	}
	sort.Strings(running)
	var id string
	registered := s != nil && s.active
	if s != nil {
		id = s.inv.ID
		if registered {
			s.wg.Add(1)
		}
	}
	start := time.Since(h.epoch)
	var ordinal int64
	if status == 0 {
		s.ordinal++
		ordinal = s.ordinal
	}
	h.mu.Unlock()
	if started != nil {
		started()
		started = nil
	}
	if registered {
		defer s.wg.Done()
	}
	subjectContext := r.Context()
	ctx := subjectContext
	if s != nil && status == 0 {
		var stop func() bool
		merged, cancelSegment := context.WithCancel(ctx)
		stop = context.AfterFunc(s.ctx, cancelSegment)
		defer stop()
		defer cancelSegment()
		ctx = merged
	}
	ctx, cancel := context.WithTimeout(ctx, h.cfg.Whole)
	defer cancel()
	controller := http.NewResponseController(w)
	// A deadline on the actual socket bounds a subject that trickles its request.
	deadline := time.Now().Add(h.cfg.Idle)
	whole := time.Now().Add(h.cfg.Whole)
	if deadline.After(whole) {
		deadline = whole
	}
	if err := controller.SetReadDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		h.reportFor(id, err)
		panic(http.ErrAbortHandler)
	}
	if err := controller.SetWriteDeadline(whole); err != nil && !errors.Is(err, http.ErrNotSupported) {
		h.reportFor(id, err)
		panic(http.ErrAbortHandler)
	}
	interrupt := context.AfterFunc(ctx, func() {
		if err := controller.SetWriteDeadline(time.Now()); err != nil && !errors.Is(err, http.ErrNotSupported) {
			h.reportFor(id, err)
		}
		if err := controller.SetReadDeadline(time.Now()); err != nil && !errors.Is(err, http.ErrNotSupported) {
			h.reportFor(id, err)
		}
	})
	defer interrupt()
	raw, cut, readErr := readLimited(ctx, &deadlineReader{reader: r.Body, controller: controller, idle: h.cfg.Idle, whole: whole}, h.cfg.BodyLimit)
	body, decodeCut, unconfirmed := decodeBody(raw, r.Header.Get("Content-Encoding"), h.cfg.BodyLimit)
	if cut || readErr != nil {
		unconfirmed = false
	}
	cut = cut || decodeCut
	req := Request{Method: r.Method, Target: r.RequestURI, Headers: r.Header.Clone(), Body: body, OriginalEncoding: r.Header.Values("Accept-Encoding")}
	if status != 0 {
		h.reportFor(id, h.sink.Refusal(Refusal{Invocation: id, Rule: rule, Status: status, Truncated: cut || readErr != nil, Request: req, Running: running, Server: serverOf(s)}))
		w.WriteHeader(status)
		if rule == "QL44" {
			if _, err := io.WriteString(w, "pql: discovery makes no API call"); err != nil {
				return
			}
		}
		return
	}
	if readErr != nil {
		h.reportFor(id, h.sink.Refusal(Refusal{Invocation: id, Rule: "QL34", Incomplete: true, Truncated: true, Request: req}))
		panic(http.ErrAbortHandler)
	}
	req.Target = relative
	if r.URL.RawQuery != "" {
		req.Target += "?" + r.URL.RawQuery
	}
	e := Exchange{Invocation: id, Ordinal: ordinal, Request: req, Start: start, MaskingUnconfirmed: unconfirmed, Closed: "completed"}
	h.reportFor(id, h.sink.Interval(id, ordinal, true, start))
	defer func() {
		if e.End == 0 {
			e.End = time.Since(h.epoch)
		}
		h.reportFor(id, h.sink.Exchange(e))
		h.reportFor(id, h.sink.Interval(id, ordinal, false, e.End))
	}()

	states, ci := h.credentials(r, body, s.inv)
	e.Credentials = states
	respond := func(code int, b []byte) {
		e.End = time.Since(h.epoch)
		e.Response = &Response{Status: code, Headers: w.Header().Clone(), Body: b, WireBody: b, BodyBytes: int64(len(b))}
		w.WriteHeader(code)
		if _, err := w.Write(b); err != nil {
			return
		}
	}
	if cut {
		ci.Injected = true
		ci.Status = 413
		e.Class = Classify(ci)
		e.Closed = "bound"
		e.Cause = "exchange_bound"
		respond(413, nil)
		return
	}
	if h.cfg.Mode == "replay" {
		if h.playback == nil {
			h.reportFor(id, errors.New("missing playback hook"))
			w.WriteHeader(502)
			return
		}
		response, err := h.playback.Match(ctx, id, req, states)
		if err != nil {
			if ctx.Err() != nil {
				e.Class = "remote-failed"
				e.Closed = "cut_by_engine"
				w.WriteHeader(504)
				return
			}
			h.reportFor(id, err)
			w.WriteHeader(502)
			return
		}
		if response == nil {
			e.Class = "unmatched"
			respond(503, []byte("pql: not recorded"))
			return
		}
		e.Response = response
		e.Class = response.Class
		if response.Status == 0 {
			e.Response = nil
			panic(http.ErrAbortHandler)
		}
		h.learnResponse(response)
		response.Headers = response.Headers.Clone()
		if response.Headers == nil {
			response.Headers = make(http.Header)
		}
		response.Headers.Del("Content-Encoding")
		response.Headers.Set("Content-Length", fmt.Sprint(len(response.Body)))
		response.WireBody = response.Body
		target := h.target(relative, r.URL.RawQuery)
		h.rewriteResponse(&e, &target, s.inv.Segment)
		e.End = time.Since(h.epoch)
		writeResponse(w, response)
		return
	}
	if ci.Foreign && (s.inv.Stimulus == "" || s.inv.Stimulus == "closed_port" || (s.inv.Stimulus == "canary_bad_key" && ci.Canary)) {
		ci.Status = 403
		e.Class = Classify(ci)
		respond(403, []byte("pql: credential not supplied by the engine"))
		return
	}
	code, claimed, err := h.inject(ctx, s, ordinal, ci.Canary)
	if err != nil {
		e.Class = "remote-failed"
		e.Closed = "cut_by_engine"
		panic(http.ErrAbortHandler)
	}
	var canaryResponse *Response
	if claimed {
		defer func() { h.finishCanary(s.inv, canaryResponse) }()
	}
	if code != 0 {
		ci.Injected = true
		ci.Status = code
		e.Class = Classify(ci)
		if code == 429 || code == 503 {
			w.Header().Set("Retry-After", "1")
		}
		respond(code, nil)
		return
	}
	if ci.Foreign {
		ci.Status = 403
		e.Class = Classify(ci)
		respond(403, []byte("pql: credential not supplied by the engine"))
		return
	}
	h.mu.Lock()
	h.calls++
	over := h.calls > h.cfg.RequestLimit
	h.mu.Unlock()
	if over {
		e.Cause = "recording_bound"
		h.reportFor(id, h.sink.Fault(id, e.Cause))
		e.Class = "injected"
		respond(503, nil)
		return
	}
	target := h.target(relative, r.URL.RawQuery)
	upstream, err := http.NewRequestWithContext(ctx, r.Method, "", bytes.NewReader(raw))
	if err != nil {
		h.reportFor(id, errors.New("cannot build upstream request"))
		e.Class = "remote-failed"
		e.Closed = "failed"
		panic(http.ErrAbortHandler)
	}
	upstream.URL = &target
	upstream.Header = r.Header.Clone()
	if upstream.Header == nil {
		upstream.Header = make(http.Header)
	}
	stripHop(upstream.Header)
	upstream.Header.Set("Accept-Encoding", "gzip, identity")
	upstream.Host = h.origin.Host
	e.Request.ForwardedEncoding = "gzip, identity"
	ownStart := time.Now()
	err = h.pace(ctx)
	e.Own = time.Since(ownStart)
	if err != nil {
		e.Class = "remote-failed"
		h.closeFailure(&e, ctx, subjectContext, s.ctx, err)
		panic(http.ErrAbortHandler)
	}
	// QL32 imposes no concurrency bound. Each outstanding exchange buffers up to
	// its size bound; aggregate memory from concurrent exchanges is a stated limit.
	response, err := h.transport.RoundTrip(upstream)
	if err != nil {
		h.finishUpstream()
		e.Class = "remote-failed"
		e.TransportCause = transportCause(err)
		h.closeFailure(&e, ctx, subjectContext, s.ctx, err)
		panic(http.ErrAbortHandler)
	}
	canaryResponse = &Response{Status: response.StatusCode}
	defer func() { h.reportFor(id, response.Body.Close()) }()
	wire, bound, bodyErr := readLimited(ctx, response.Body, h.cfg.BodyLimit)
	h.finishUpstream()
	decodedBody, decodedBound, uncertain := decodeBody(wire, response.Header.Get("Content-Encoding"), h.cfg.BodyLimit)
	if bound || bodyErr != nil {
		uncertain = false
	}
	e.MaskingUnconfirmed = e.MaskingUnconfirmed || uncertain
	ci.Status = response.StatusCode
	e.Class = Classify(ci)
	if ci.Derived && e.Class == "remote-refused" {
		e.Cause = "derived_credential_refused"
	}
	e.Response = &Response{Status: response.StatusCode, Headers: response.Header.Clone(), Body: decodedBody, WireBody: wire, BodyBytes: int64(len(wire))}
	if bound || decodedBound || (bodyErr != nil && (isTimeout(bodyErr) || errors.Is(ctx.Err(), context.DeadlineExceeded))) {
		e.Closed = "bound"
		e.Cause = "exchange_bound"
		e.Response.Body = nil
		e.Response.WireBody = nil
	} else if bodyErr != nil {
		e.Class = "remote-failed"
		e.Response = nil
		e.TransportCause = transportCause(bodyErr)
		h.closeFailure(&e, ctx, subjectContext, s.ctx, bodyErr)
		panic(http.ErrAbortHandler)
	} else {
		h.learnResponse(e.Response)
	}
	h.rewriteResponse(&e, &target, s.inv.Segment)
	stripHop(e.Response.Headers)
	e.End = time.Since(h.epoch)
	writeResponse(w, e.Response)
}
func serverOf(s *segment) string {
	if s == nil {
		return ""
	}
	return s.inv.Server
}
func writeResponse(w http.ResponseWriter, r *Response) {
	for k, vs := range r.Headers {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(r.Status)
	if _, err := w.Write(r.WireBody); err != nil {
		return
	}
}
func stripHop(h http.Header) {
	for _, v := range h.Values("Connection") {
		for _, name := range strings.Split(v, ",") {
			h.Del(strings.TrimSpace(name))
		}
	}
	for _, name := range []string{"Connection", "Proxy-Connection", "Keep-Alive", "TE", "Transfer-Encoding", "Upgrade"} {
		h.Del(name)
	}
}
func readLimited(ctx context.Context, r io.Reader, limit int64) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if int64(len(b)) > limit {
		return b, true, nil
	}
	return b, false, err
}
func decodeBody(b []byte, coding string, limit int64) ([]byte, bool, bool) {
	if coding == "" || strings.EqualFold(coding, "identity") {
		return b, false, false
	}
	if !strings.EqualFold(coding, "gzip") {
		return b, false, true
	}
	r, err := GzipReader(bytes.NewReader(b))
	if err != nil {
		return b, false, true
	}
	out, cut, err := readLimited(context.Background(), r, limit)
	closeErr := r.Close()
	return out, cut, !cut && (err != nil || closeErr != nil)
}
func (h *Handler) pace(ctx context.Context) error {
	if h.cfg.Pacing == 0 {
		return ctx.Err()
	}
	for {
		h.paceMu.Lock()
		wait := time.Until(h.next)
		h.paceMu.Unlock()
		if wait <= 0 {
			return ctx.Err()
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
func canaryID(v Invocation) string {
	if v.Command != "" {
		return v.Command
	}
	return v.ID
}
func validStimulus(s string) bool {
	switch s {
	case "", "key_unset", "injected_429", "injected_5xx", "canary_bad_key", "closed_port":
		return true
	}
	return false
}
func (h *Handler) inject(ctx context.Context, s *segment, ordinal int64, canary bool) (int, bool, error) {
	switch s.inv.Stimulus {
	case "key_unset":
		return 401, false, nil
	case "injected_429":
		if ordinal == 1 {
			return 429, false, nil
		}
	case "injected_5xx":
		if ordinal == 1 {
			return 503, false, nil
		}
	case "canary_bad_key":
		if !canary {
			return 401, false, nil
		}
		name := h.canaryName(s.inv)
		for {
			h.mu.Lock()
			if code, ok := h.canaries[name]; ok {
				h.mu.Unlock()
				return code, false, nil
			}
			pending := h.canaryPending[name]
			if pending == nil {
				h.canaryPending[name] = make(chan struct{})
				h.mu.Unlock()
				return 0, true, nil
			}
			h.mu.Unlock()
			select {
			case <-ctx.Done():
				return 0, false, ctx.Err()
			case <-pending:
			}
		}
	}
	return 0, false, nil
}
func (h *Handler) finishCanary(v Invocation, response *Response) {
	h.mu.Lock()
	defer h.mu.Unlock()
	name := h.canaryName(v)
	if response != nil {
		h.canaries[name] = response.Status
	}
	if pending := h.canaryPending[name]; pending != nil {
		delete(h.canaryPending, name)
		close(pending)
	}
}
func (h *Handler) rewrite(request *url.URL, seg, location string) string {
	target, err := url.Parse(location)
	if err != nil {
		return location
	}
	if dotPath(target.Path) {
		return location
	}
	target = request.ResolveReference(target)
	if target.Scheme != h.origin.Scheme || !sameOriginHost(target, h.origin) || target.User != nil {
		return location
	}
	base := strings.TrimSuffix(h.cfg.BasePath, "/")
	if target.Path != base && !strings.HasPrefix(target.Path, base+"/") {
		return location
	}
	target.Scheme = "http"
	target.Host = h.cfg.Address
	escaped := "/" + h.cfg.Prefix + "/" + seg + strings.TrimPrefix(target.EscapedPath(), base)
	target.Path = "/" + h.cfg.Prefix + "/" + seg + strings.TrimPrefix(target.Path, base)
	target.RawPath = escaped
	return target.String()
}

type deadlineReader struct {
	reader     io.Reader
	controller *http.ResponseController
	idle       time.Duration
	whole      time.Time
}

func (r *deadlineReader) Read(p []byte) (int, error) {
	deadline := time.Now().Add(r.idle)
	if deadline.After(r.whole) {
		deadline = r.whole
	}
	if err := r.controller.SetReadDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return 0, err
	}
	return r.reader.Read(p)
}

func (h *Handler) canaryName(v Invocation) string {
	for _, c := range h.cfg.Credentials {
		if c.PartOf != "" && strings.EqualFold(c.Name, "Authorization") && c.Scheme == "Basic" {
			return "basic-pair"
		}
	}
	return canaryID(v)
}

func (h *Handler) finishUpstream() {
	if h.cfg.Pacing == 0 {
		return
	}
	h.paceMu.Lock()
	h.next = time.Now().Add(h.cfg.Pacing)
	h.paceMu.Unlock()
}
