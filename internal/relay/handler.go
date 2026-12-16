package relay

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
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
	Closed    string      `json:"closed,omitempty"`
	Cause     string      `json:"cause,omitempty"`
}

// Exchange is one observation, without a check outcome or verdict.
type Exchange struct {
	Canary                    bool          `json:"-"`
	RawHeaders                []byte        `json:"raw_headers,omitempty"`
	Invocation                string        `json:"invocation"`
	Ordinal                   int64         `json:"ordinal"`
	Class                     string        `json:"class"`
	RequestTruncated          bool          `json:"request_truncated"`
	Request                   Request       `json:"request"`
	Response                  *Response     `json:"response"`
	Credentials               []State       `json:"credentials"`
	Start                     time.Duration `json:"start"`
	End                       time.Duration `json:"end"`
	Own                       time.Duration `json:"own"`
	Closed                    string        `json:"closed"`
	Cause                     string        `json:"cause"`
	TransportCause            string        `json:"transport_cause"`
	MaskingUnconfirmed        bool          `json:"masking_unconfirmed"`
	RequestMaskingUnconfirmed bool          `json:"request_masking_unconfirmed"`
	OriginalLocation          string        `json:"original_location"`
	RewrittenLocation         string        `json:"rewritten_location"`
}

// Refusal keeps the whole request in memory for the engine's leak scan.
type Refusal struct {
	MaskingUnconfirmed bool     `json:"masking_unconfirmed"`
	RequestTruncated   bool     `json:"request_truncated"`
	RawHeaders         []byte   `json:"raw_headers,omitempty"`
	Invocation         string   `json:"invocation"`
	Rule               string   `json:"rule"`
	Status             int      `json:"status"`
	HeadersTruncated   bool     `json:"headers_truncated"`
	Incomplete         bool     `json:"incomplete"`
	Truncated          bool     `json:"truncated"`
	Request            Request  `json:"request"`
	Running            []string `json:"running"`
	Server             string   `json:"server"`
}

// Sink consumes unmasked observations. Implementations must serialize their output.
type Sink interface {
	Exchange(Exchange) error
	Refusal(Refusal) error
	Interval(invocation string, ordinal int64, open bool, offset time.Duration) error
	OwnInterval(invocation string, ordinal int64, open bool, offset time.Duration) error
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
	Lifetime, SteeringTool                    bool
	CallLimit                                 int
}

type segment struct {
	parent   *segment
	children []*segment
	calls    int
	fault    error
	inv      Invocation
	active   bool
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	reads    []*subjectRead
	pending  map[chan struct{}]struct{}
}

// Handler is a bare HTTP handler: no ServeMux path cleaning precedes vetting.
type Handler struct {
	activeRequests int
	drained        *sync.Cond
	sinkFault      error
	all            sync.WaitGroup
	stopped        bool
	cfg            Config
	origin         *url.URL
	transport      http.RoundTripper
	sink           Sink
	playback       Playback
	epoch          time.Time
	mu             sync.Mutex
	segments       map[string]*segment
	ordinals       map[string]int64
	refusalOrdinal int64
	refusalTail    chan struct{}
	derived        map[string]bool
	canaries       map[string]int
	canaryWaitHook func()
	canaryPending  map[string]chan struct{}
	calls          int64
	paceMu         sync.Mutex
	paceSlot       chan struct{}
	identified     bool
	badForms       []string
	wholeForms     []string
	unreadable     uint64
	next           time.Time
	gradeCtx       context.Context
	gradeCancel    context.CancelFunc
	fault          error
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
	if c.BodyLimit < 1 || c.Whole < 0 || c.Idle < 0 || c.Pacing < 0 || c.RequestLimit < 1 || sink == nil || tr == nil {
		return nil, errors.New("invalid relay bounds or dependencies")
	}
	gradeCtx, gradeCancel := context.WithCancel(context.Background())
	h := &Handler{gradeCtx: gradeCtx, gradeCancel: gradeCancel, cfg: c, origin: u, transport: tr, sink: sink, playback: playback, epoch: time.Now(), segments: map[string]*segment{}, derived: map[string]bool{}, canaries: map[string]int{}, canaryPending: map[string]chan struct{}{}, paceSlot: make(chan struct{}, 1), badForms: credentialForms(c.Credentials, true), wholeForms: wholeCredentialForms(c.Credentials)}
	h.drained = sync.NewCond(&h.mu)
	return h, nil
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
	old := h.segments[v.Segment]
	if v.Lifetime && (v.Server == "" || v.Tool || v.SteeringTool || v.CallLimit < 0) {
		return errors.New("invalid lifetime window")
	}
	if v.SteeringTool && (old == nil || !old.active || !old.inv.Lifetime || old.inv.Server != v.Server || v.CallLimit < 0) {
		return errors.New("tool window requires active lifetime of same server")
	}
	if !v.SteeringTool && old != nil && (old.inv.Lifetime || old.parent != nil || old.active || old.inv.Server == "" || old.inv.Server != v.Server) {
		return errors.New("relay segment already used")
	}
	if h.ordinals == nil {
		h.ordinals = map[string]int64{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	next := &segment{inv: v, active: true, ctx: ctx, cancel: cancel}
	if v.SteeringTool {
		next.parent = old
		old.children = append(old.children, next)
	}
	h.segments[v.Segment] = next
	return nil
}

// Close cancels CLI work and waits for every observation before the acknowledgement.
// Tool windows retain their upstream lifetime until the response or server end.
func (h *Handler) Close(id, seg string) error {
	h.mu.Lock()
	s := h.segments[seg]
	if s != nil && s.parent != nil && s.parent.inv.ID == id {
		s = s.parent
		h.segments[seg] = s
	}
	if s == nil || s.inv.ID != id || !s.active {
		h.mu.Unlock()
		return errors.New("unknown relay invocation")
	}
	var lifetimePending []chan struct{}
	if s.inv.SteeringTool {
		for done := range s.parent.pending {
			lifetimePending = append(lifetimePending, done)
		}
	}
	s.active = false
	if s.inv.SteeringTool {
		h.segments[seg] = s.parent
	}
	h.closeReads(s)
	if s.inv.Lifetime {
		for _, child := range s.children {
			child.active = false
			child.cancel()
		}
	}
	if !s.inv.Tool && !s.inv.Engine && !s.inv.SteeringTool {
		s.cancel()
	}
	h.mu.Unlock()
	s.wg.Wait()
	for _, done := range lifetimePending {
		<-done
	}
	if s.inv.Lifetime {
		for _, child := range s.children {
			child.wg.Wait()
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return errors.Join(s.fault, h.sinkFault)
}

// Stop cancels all outstanding work and waits until every report has been delivered.
func (h *Handler) Stop() error {
	h.mu.Lock()
	h.stopped = true
	h.gradeCancel()
	all := make([]*segment, 0, len(h.segments))
	for _, s := range h.segments {
		if s.parent != nil {
			s = s.parent
		}
		s.active = false
		h.closeReads(s)
		s.cancel()
		for _, child := range s.children {
			child.cancel()
			all = append(all, child)
		}
		all = append(all, s)
	}
	h.mu.Unlock()
	for _, s := range all {
		s.wg.Wait()
	}
	h.all.Wait()
	return h.Err()
}

// Err returns the grade fault history, including reported invocation faults.
func (h *Handler) Err() error { h.mu.Lock(); defer h.mu.Unlock(); return h.fault }

// FatalErr returns an error delivering fault reports. Reported invocation
// faults remain in Err for grade completeness, but do not end the relay.
func (h *Handler) FatalErr() error { h.mu.Lock(); defer h.mu.Unlock(); return h.sinkFault }

func (h *Handler) report(err error) {
	if err != nil {
		h.mu.Lock()
		h.fault = errors.Join(h.fault, err)
		h.sinkFault = errors.Join(h.sinkFault, err)
		h.mu.Unlock()
	}
}
func (h *Handler) reportFor(id string, err error) {
	if err == nil {
		return
	}
	h.mu.Lock()
	h.fault = errors.Join(h.fault, err)
	for _, s := range h.segments {
		if s.parent != nil {
			s = s.parent
		}
		if s.inv.ID == id {
			s.fault = errors.Join(s.fault, err)
		}
		for _, child := range s.children {
			if child.inv.ID == id {
				child.fault = errors.Join(child.fault, err)
			}
		}
	}
	h.mu.Unlock()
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
	h.activeRequests++
	defer func() {
		h.mu.Lock()
		h.activeRequests--
		h.drained.Broadcast()
		h.mu.Unlock()
		h.all.Done()
	}()
	s, relative, status := h.vet(r)
	rule := "QL29"
	if s != nil && s.inv.Discovery {
		status = 503
		rule = "QL44"
	} else if status == 0 && !s.active {
		status = 409
		rule = "QL34"
	}

	// The schema's request bounds are refusal rules, after discovery/late
	// attribution and before an ordinal or upstream interval is allocated.
	if status == 0 {
		if !recordingMethod(r.Method) {
			status = 501
		} else if !recordingHeadersFit(r.Header, rawHeader(r)) {
			status = 431
		}
	}

	running := []string{}
	for _, v := range h.segments {
		if v.parent != nil && v.parent.active {
			running = append(running, v.parent.inv.ID)
		}
		if v.active {
			running = append(running, v.inv.ID)
		}
	}
	sort.Strings(running)
	var id string
	var reported chan struct{}
	registered := s != nil && s.active
	if s != nil {
		id = s.inv.ID
		if registered {
			s.wg.Add(1)
			reported = make(chan struct{})
			if s.pending == nil {
				s.pending = map[chan struct{}]struct{}{}
			}
			s.pending[reported] = struct{}{}
		}
	}
	start := time.Since(h.epoch)
	var ordinal int64
	var openErr error
	if status == 0 {
		h.ordinals[id]++
		ordinal = h.ordinals[id]
		openErr = h.sink.Interval(id, ordinal, true, start)
	} else if registered {
		// Refusals have no exchange ordinal. Negative ids keep their own-time
		// intervals distinct from pacing intervals on relayed exchanges.
		h.refusalOrdinal++
		ordinal = -h.refusalOrdinal
		openErr = h.sink.OwnInterval(id, ordinal, true, start)
	}
	reading := &subjectRead{}
	if registered && status == 0 && !s.inv.Tool && !s.inv.Engine && !s.inv.SteeringTool {
		s.reads = append(s.reads, reading)
	}
	defer func() {
		h.mu.Lock()
		reading.finished = true
		h.mu.Unlock()
		reading.release()
	}()
	if status != 0 {
		h.reserveRefusal(reading)
	}
	h.mu.Unlock()
	if started != nil {
		started()
		started = nil
	}
	if registered {
		defer func() {
			h.mu.Lock()
			delete(s.pending, reported)
			close(reported)
			h.mu.Unlock()
			s.wg.Done()
		}()
	}
	setHeaderBody(r)
	if status == 0 || registered {
		h.reportFor(id, openErr)
	}
	if status != 0 && registered {
		defer func() { h.reportFor(id, h.sink.OwnInterval(id, ordinal, false, time.Since(h.epoch))) }()
	}
	intervalClosed := false
	closeInterval := func(at time.Duration) {
		if status == 0 && !intervalClosed {
			intervalClosed = true
			h.reportFor(id, h.sink.Interval(id, ordinal, false, at))
		}
	}
	defer func() { closeInterval(time.Since(h.epoch)) }()
	subjectContext := r.Context()
	ctx, gradeCancel := context.WithCancel(subjectContext)
	stopGrade := context.AfterFunc(h.gradeCtx, gradeCancel)
	defer stopGrade()
	defer gradeCancel()
	matchParent := ctx
	if registered {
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
	whole := time.Now().Add(h.cfg.Whole)
	if err := controller.SetWriteDeadline(whole); !benignDeadline(err) {
		h.reportFor(id, err)
		panic(http.ErrAbortHandler)
	}
	interrupted := make(chan struct{})
	interrupt := context.AfterFunc(ctx, func() {
		defer close(interrupted)
		if err := controller.SetWriteDeadline(time.Now()); !benignDeadline(err) {
			h.reportFor(id, err)
		}
	})
	var deadlineOnce sync.Once
	stopDeadlines := func() {
		deadlineOnce.Do(func() {
			if !interrupt() {
				<-interrupted
			}
		})
	}
	defer func() {
		stopDeadlines()
		if err := controller.SetWriteDeadline(time.Time{}); !benignDeadline(err) {
			h.reportFor(id, err)
		}
	}()
	headerCut := requestHeaderSize(r) > HeaderLimit
	var raw []byte
	var cut bool
	var readErr error
	if !headerCut || status != 0 {
		if s != nil && s.inv.Lifetime {
			reading.ctx = s.ctx
		} else if s != nil && s.inv.SteeringTool {
			reading.ctx = s.parent.ctx
		}
		raw, cut, readErr = h.readSubject(controller, r.Body, whole, reading)
	}
	h.mu.Lock()
	reading.finished = true
	serverIncomplete := s != nil && s.inv.Server != "" && !s.inv.Tool && !s.inv.Engine && !s.inv.SteeringTool && reading.closed && !reading.cleanBeforeClose
	if status == 0 && (readErr != nil || serverIncomplete) {
		h.reserveRefusal(reading)
	}
	h.mu.Unlock()
	body, decodeCut, unconfirmed := decodeBody(raw, r.Header.Get("Content-Encoding"), h.cfg.BodyLimit)
	if cut || readErr != nil {
		unconfirmed = false
	}
	cut = cut || decodeCut
	req := Request{Method: r.Method, Target: r.RequestURI, Headers: r.Header.Clone(), Body: body, OriginalEncoding: r.Header.Values("Accept-Encoding")}

	if status != 0 {
		stopDeadlines()
		lineCut := len(req.Method) > HeaderLimit || len(req.Target) > HeaderLimit
		if len(req.Method) > HeaderLimit {
			req.Method = req.Method[:HeaderLimit]
		}
		if headerCut {
			req.Headers = boundedHeaders(req.Headers, HeaderLimit-2)
			req.OriginalEncoding = req.Headers.Values("Accept-Encoding")
		}
		reading.wait()
		h.reportFor(id, h.sink.Refusal(Refusal{Invocation: id, Rule: rule, Status: status, Truncated: cut, Request: req, Running: running, Server: serverOf(s), RequestTruncated: lineCut, RawHeaders: limitedHeader(rawHeader(r)), HeadersTruncated: headerCut || status == 431, MaskingUnconfirmed: unconfirmed}))
		w.WriteHeader(status)
		if rule == "QL44" {
			if _, err := io.WriteString(w, "pql: discovery makes no API call"); err != nil {
				return
			}
		}
		return
	}
	if readErr != nil || serverIncomplete {
		stopDeadlines()
		reading.wait()
		h.reportFor(id, h.sink.Refusal(Refusal{Invocation: id, Rule: "QL34", Incomplete: true, Truncated: cut, RawHeaders: limitedHeader(rawHeader(r)), Request: req}))
		panic(http.ErrAbortHandler)
	}
	reading.release()
	req.Target = relative
	if r.URL.RawQuery != "" {
		req.Target += "?" + r.URL.RawQuery
	}
	e := Exchange{RawHeaders: limitedHeader(rawHeader(r)), Invocation: id, Ordinal: ordinal, Request: req, Start: start, MaskingUnconfirmed: unconfirmed, RequestMaskingUnconfirmed: unconfirmed, Closed: "completed", Class: "remote-failed"}
	suppressExchange := false
	defer func() {
		stopDeadlines()
		if e.End == 0 {
			e.End = time.Since(h.epoch)
		}
		closeInterval(e.End)
		if !suppressExchange {
			h.reportFor(id, h.sink.Exchange(e))
		}
	}()
	// A 431 never reads the body; credential evidence therefore covers headers and target only.
	states, ci := h.credentials(r, body, s.inv)
	e.Credentials = states
	e.Canary = ci.Canary

	respond := func(code int, b []byte) {
		e.End = time.Since(h.epoch)
		e.Response = &Response{Status: code, Headers: w.Header().Clone(), Body: b, WireBody: b, BodyBytes: int64(len(b))}
		w.WriteHeader(code)
		if _, err := w.Write(b); err != nil {
			return
		}
	}
	if headerCut {
		e.Request.Body = nil
		e.RequestTruncated = true
		if len(e.Request.Target) > HeaderLimit {
			e.Request.Target = e.Request.Target[:HeaderLimit]
		}
		if len(e.Request.Method) > HeaderLimit {
			e.Request.Method = e.Request.Method[:HeaderLimit]
		}
		e.Request.Headers = boundedHeaders(e.Request.Headers, HeaderLimit-2)
		e.Request.OriginalEncoding = e.Request.Headers.Values("Accept-Encoding")
		e.Class, e.Closed, e.Cause = "injected", "bound", "exchange_bound"
		respond(431, nil)
		return
	}
	if cut {
		e.RequestTruncated = true
		ci.Injected = true
		ci.Status = 413
		e.Class = Classify(ci)
		e.Closed = "bound"
		e.Cause = "exchange_bound"
		respond(413, nil)
		return
	}
	if h.cfg.Mode == "replay" {
		parent := ctx
		if reading.closed {
			parent = matchParent
		}
		matchCtx, matchCancel := context.WithDeadline(parent, whole)
		defer matchCancel()
		if h.playback == nil {
			e.Closed, e.Cause = "failed", "remote_failed"
			h.reportFor(id, errors.New("missing playback hook"))
			w.WriteHeader(502)
			return
		}
		response, err := h.playback.Match(matchCtx, id, req, states)
		if err != nil {
			if ctx.Err() != nil || matchCtx.Err() != nil || s.ctx.Err() != nil {
				if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
					h.reportFor(id, err)
				}
				e.Class = "remote-failed"
				h.closeFailure(&e, matchCtx, subjectContext, s.ctx, err)
				panic(http.ErrAbortHandler)
			}
			e.Closed, e.Cause = "failed", "remote_failed"
			h.reportFor(id, err)
			w.WriteHeader(502)
			return
		}
		if response == nil {
			e.Class = "unmatched"
			respond(503, []byte("pql: not recorded"))
			return
		}
		if response.Class == "" {
			e.Closed, e.Cause = "failed", "remote_failed"
			h.reportFor(id, errors.New("empty playback class"))
			w.WriteHeader(502)
			return
		}
		if ci.Foreign && response.Class != "injected" {
			e.Class, e.Cause = "foreign", "foreign_credential"
			respond(403, []byte("pql: credential not supplied by the engine"))
			return
		}
		if response.Class != "injected" && (ctx.Err() != nil || s.ctx.Err() != nil) {
			h.closeFailure(&e, ctx, subjectContext, s.ctx, context.Canceled)
			panic(http.ErrAbortHandler)
		}
		e.End = time.Since(h.epoch)
		closeInterval(e.End)
		e.Response = response
		e.Class = response.Class
		if response.Closed != "" {
			e.Closed, e.Cause = response.Closed, response.Cause
		}
		if response.Status == 0 {
			e.Response = nil
			if e.Closed == "completed" {
				e.Closed, e.Cause = "failed", "remote_failed"
			}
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
		h.closeFailure(&e, ctx, subjectContext, s.ctx, err)
		panic(http.ErrAbortHandler)
	}
	var canaryResponse *Response
	attempted := false
	if claimed {
		defer func() { h.finishCanary(s.inv, canaryResponse, attempted) }()
	}
	if code != 0 {
		ci.Injected = true
		ci.Status = code
		e.Class = Classify(ci)
		if code == 429 || code == 503 {
			w.Header().Set("Retry-After", "1")
		}
		w.Header().Set("Content-Type", "text/plain")
		respond(code, []byte("pql: injected error"))
		return
	}
	if ci.Foreign {
		ci.Status = 403
		e.Class = Classify(ci)
		respond(403, []byte("pql: credential not supplied by the engine"))
		return
	}
	if s.inv.Lifetime || s.inv.SteeringTool {
		h.mu.Lock()
		s.calls++
		over := s.calls > s.inv.CallLimit
		h.mu.Unlock()
		if over {
			suppressExchange = true
			req.Target = r.RequestURI
			h.reportFor(id, h.sink.Refusal(Refusal{Invocation: id, Rule: "LS25", Status: 409, Request: req, Server: s.inv.Server}))
			w.WriteHeader(409)
			return
		}
	}
	h.mu.Lock()
	identified := h.identified
	h.mu.Unlock()
	if h.origin.Scheme == "http" && !identified {
		suppressExchange = true
		h.reportFor(id, errors.New("plain HTTP requires verified identity"))
		w.WriteHeader(503)
		return
	}
	if ctx.Err() != nil || s.ctx.Err() != nil {
		h.closeFailure(&e, ctx, subjectContext, s.ctx, context.Canceled)
		panic(http.ErrAbortHandler)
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
	err = h.paceExchange(ctx, &e)
	if err != nil {
		e.Class = "remote-failed"
		h.closeFailure(&e, ctx, subjectContext, s.ctx, err)
		panic(http.ErrAbortHandler)
	}
	// QL32 imposes no concurrency bound. Each outstanding exchange buffers up to
	// its size bound; aggregate memory from concurrent exchanges is a stated limit.
	attempted = true
	if sink, ok := h.sink.(interface{ Call(string) error }); ok {
		h.report(sink.Call(e.Invocation))
	}
	response, err := h.transport.RoundTrip(upstream)
	if err != nil {
		h.finishUpstream()
		e.Class = "remote-failed"
		e.TransportCause = transportCause(err)
		h.closeFailure(&e, ctx, subjectContext, s.ctx, err)
		panic(http.ErrAbortHandler)
	}
	canaryResponse = &Response{Status: response.StatusCode}
	sectionBound := responseHeaderSize(response) > HeaderLimit
	if sectionBound || !recordingHeadersFit(response.Header, nil) || response.StatusCode < 100 || response.StatusCode > 599 {
		h.reportFor(id, response.Body.Close())
		h.finishUpstream()
		e.End = time.Since(h.epoch)
		closeInterval(e.End)
		e.Closed, e.Cause = "bound", "exchange_bound"
		if sectionBound {
			e.Class = "remote-failed"
			panic(http.ErrAbortHandler)
		}
		ci.Status = response.StatusCode
		if sectionBound || ci.Status < 100 || ci.Status > 599 {
			ci.Status = 0
		}
		e.Class = Classify(ci)
		if !sectionBound && response.StatusCode >= 100 && response.StatusCode <= 599 {
			e.Response = &Response{Status: response.StatusCode, Headers: response.Header.Clone()}
			h.learnResponse(e.Response)
			h.rewriteResponse(&e, &target, s.inv.Segment)
			stripHop(e.Response.Headers)
			e.Response.Headers.Del("Content-Length")
			e.Response.Headers = recordingResponseHeaders(e.Response.Headers)
			writeResponse(w, e.Response)
		} else {
			w.WriteHeader(502)
		}
		return
	}
	canaryResponse = &Response{Status: response.StatusCode}
	defer func() { h.reportFor(id, response.Body.Close()) }()
	wire, bound, bodyErr := readLimited(ctx, response.Body, h.cfg.BodyLimit)
	h.finishUpstream()
	e.End = time.Since(h.epoch)
	closeInterval(e.End)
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
	// Cancellation may make the peer close cleanly, so EOF alone does not
	// prove the body finished within the exchange deadline.
	if err == nil {
		err = ctx.Err()
	}
	if int64(len(b)) > limit {
		return b[:limit], true, nil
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
	if h.cfg.Pacing <= 0 {
		return ctx.Err()
	}
	select {
	case h.paceSlot <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	h.paceMu.Lock()
	wait := time.Until(h.next)
	h.paceMu.Unlock()
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			<-h.paceSlot
			return ctx.Err()
		case <-timer.C:
		}
	}
	if err := ctx.Err(); err != nil {
		<-h.paceSlot
		return err
	}
	return nil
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
			if h.canaryWaitHook != nil {
				h.canaryWaitHook()
			}
			select {
			case <-ctx.Done():
				return 0, false, ctx.Err()
			case <-pending:
			}
		}
	}
	return 0, false, nil
}
func (h *Handler) finishCanary(v Invocation, response *Response, attempted bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	name := h.canaryName(v)
	code := 401
	if response != nil && (response.Status == 401 || response.Status == 403) {
		code = response.Status
	}
	if attempted {
		h.canaries[name] = code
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
	if (target.Path != base && !strings.HasPrefix(target.Path, base+"/")) || (target.EscapedPath() != base && !strings.HasPrefix(target.EscapedPath(), base+"/")) {
		return location
	}
	target.Scheme = "http"
	target.Host = h.cfg.Address
	escaped := "/" + h.cfg.Prefix + "/" + seg + strings.TrimPrefix(target.EscapedPath(), base)
	target.Path = "/" + h.cfg.Prefix + "/" + seg + strings.TrimPrefix(target.Path, base)
	target.RawPath = escaped
	return target.String()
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
	if h.cfg.Pacing <= 0 {
		return
	}
	h.paceMu.Lock()
	h.next = time.Now().Add(h.cfg.Pacing)
	h.paceMu.Unlock()
	<-h.paceSlot
}

func benignDeadline(err error) bool {
	return err == nil || errors.Is(err, net.ErrClosed) || errors.Is(err, http.ErrNotSupported)
}

// Pacing is own time within the outstanding interval; consumers union both.
func (h *Handler) paceExchange(ctx context.Context, e *Exchange) error {
	if h.cfg.Pacing <= 0 {
		return ctx.Err()
	}
	start := time.Since(h.epoch)
	h.reportFor(e.Invocation, h.sink.OwnInterval(e.Invocation, e.Ordinal, true, start))
	err := h.pace(ctx)
	end := time.Since(h.epoch)
	e.Own = end - start
	h.reportFor(e.Invocation, h.sink.OwnInterval(e.Invocation, e.Ordinal, false, end))
	return err
}

// Checkpoint cuts pending request reads and acknowledges after their reports.
// Requests admitted while it drains see the cancelled read context too.
func (h *Handler) Checkpoint(acknowledge func(uint64) error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.gradeCancel()
	for h.activeRequests != 0 {
		h.drained.Wait()
	}
	h.gradeCtx, h.gradeCancel = context.WithCancel(context.Background())
	if h.sinkFault != nil {
		return h.sinkFault
	}
	// Hold admission through the acknowledgement: later requests belong to steering.
	return acknowledge(h.unreadable)
}
