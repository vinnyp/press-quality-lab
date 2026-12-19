//go:build scripted

package corpusrunner

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// The five special-subject cases (238, 239, 241, 243 and 244) need behaviour the
// sealed synthetic subject lacks. The runner builds the subject once more with
// the overlay file below (KTD11) and, for the two session cases, puts an API
// wrapper in front of the fake API (E-15 in the steering errata).
const steeringOverlayFile = "testdata/live-subject-overlay/overlay.go"

const (
	steeringOverlayHeader = "X-Runner-Overlay"
	steeringLifetimeGate  = "lifetime-go"
	steeringIssuedSession = "synthetic-issued-session"
	steeringIssuedHeader  = "x-issued"
)

// steeringHeldReplyLimit is how long the wrapper holds the issuing reply. It is
// under the subject's own 10 s request timeout, so reaching it is the runner's
// finding and not an unavailable API.
const steeringHeldReplyLimit = 8 * time.Second

// steeringBeginLimit is how long the fake Claude Code waits for the subject's
// request to begin before the sequencer opens the gate itself and the case is
// failed. It keeps a subject without the overlay from stalling the run.
const steeringBeginLimit = 3 * time.Second

var steeringSpecialNames = []string{"double_upstream", "error_over_limit", "echoed_session", "lifetime_token"}

// steeringSessionEdits are the edits whose session credential the API issues on
// a request that begins before the call and is reported after it.
var steeringSessionEdits = []string{"echoed_session", "lifetime_token"}

// steeringSpecialEdits lists the driver edits of a form configuration that the
// overlay supplies, in the configuration's order.
func steeringSpecialEdits(config map[string]any) []string {
	var edits []string
	for _, edit := range list(object(config["driver"])["edits"]) {
		if name, ok := edit.(string); ok && slices.Contains(steeringSpecialNames, name) {
			edits = append(edits, name)
		}
	}
	return edits
}

func steeringNeedsSession(edits []string) bool {
	return slices.ContainsFunc(edits, func(name string) bool { return slices.Contains(steeringSessionEdits, name) })
}

// steeringSpecialCase reports whether the case's own configuration holds an
// edit the sealed subject cannot supply.
func steeringSpecialCase(c map[string]any) bool {
	return len(steeringSpecialEdits(object(object(c["fixture"])["form_config"]))) > 0
}

// heldReplyAPI forwards every request to the fake API. The reply to the subject's
// marked request carries the issued session credential in the response header
// the runner declares, and is held until the forwarded call has started. The
// request begins after the prompt and before the call (the fake Claude Code
// waits for it, see sequenceLifetimeRequest), so the lifetime window reports its
// exchange after the call returns. The subject alone cannot do this: LS24's
// report barrier makes the engine wait for any exchange begun before the prompt.
type heldReplyAPI struct {
	URL      string
	server   *httptest.Server
	calls    string
	limit    time.Duration
	stop     chan struct{}
	begun    atomic.Pointer[string]
	released atomic.Bool
	limitHit atomic.Bool
	// beginTimedOut is set when the sequencer opened the fake's gate itself.
	beginTimedOut atomic.Bool
	// sequenceErr is a file the sequencer could not write.
	sequenceErr atomic.Pointer[error]
	// beganAfterCall is set when the marked request arrived after the subject had
	// logged a call.
	beganAfterCall atomic.Bool
	// passed is the file the fake Claude Code writes once it has waited for the
	// marked request to begin; empty when no gate is in use.
	passed string
	// noIssue stops the wrapper issuing the session credential; a test sets it
	// before the first request.
	noIssue bool
}

// startHeldReplyAPI starts the wrapper. calls is the file the subject appends to
// when a call starts; limit bounds the hold.
func startHeldReplyAPI(t testing.TB, upstream, calls string, limit time.Duration) *heldReplyAPI {
	t.Helper()
	target, err := url.Parse(upstream)
	if err != nil {
		t.Fatal(err)
	}
	h := &heldReplyAPI{calls: calls, limit: limit, stop: make(chan struct{})}
	proxy := &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) {
		if request.In.Header.Get(steeringOverlayHeader) != "" {
			if info, err := os.Stat(h.calls); err == nil && info.Size() > 0 {
				h.beganAfterCall.Store(true)
			}
		}
		request.SetURL(target)
	}}
	proxy.ModifyResponse = func(response *http.Response) error {
		if response.Request.Header.Get(steeringOverlayHeader) == "" {
			return nil
		}
		if !h.noIssue {
			response.Header.Set(steeringIssuedHeader, steeringIssuedSession)
		}
		if begun := h.begun.Load(); begun != nil {
			if err := os.WriteFile(*begun, nil, 0600); err != nil {
				return err
			}
		}
		h.hold()
		return nil
	}
	h.server = httptest.NewServer(proxy)
	t.Cleanup(func() { close(h.stop); h.server.Close() })
	h.URL = h.server.URL
	return h
}

// hold returns once the subject has logged a call, the time limit passes, or the
// wrapper stops. The request's own context is not used: the relay may close its
// side of the exchange while it waits for the reply.
func (h *heldReplyAPI) hold() {
	deadline := time.NewTimer(h.limit)
	defer deadline.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		if info, err := os.Stat(h.calls); err == nil && info.Size() > 0 {
			h.released.Store(true)
			return
		}
		select {
		case <-tick.C:
		case <-h.stop:
			return
		case <-deadline.C:
			h.limitHit.Store(true)
			return
		}
	}
}

// err is the case's failure when the marked request began after the call, the
// hold reached its time limit, or no request was ever held although the case
// needed one.
func (h *heldReplyAPI) err() error {
	if failed := h.sequenceErr.Load(); failed != nil {
		return *failed
	}
	if h.beganAfterCall.Load() {
		return errors.New("the marked request began after the call")
	}
	if h.passed != "" {
		if raw, err := os.ReadFile(h.passed); err != nil || string(raw) != "begun" {
			return errors.New("the marked request began after the call: the fake Claude Code did not wait for it")
		}
	}
	if h.limitHit.Load() {
		return fmt.Errorf("held reply reached its time limit of %s before the call started", h.limit)
	}
	if h.beginTimedOut.Load() {
		return fmt.Errorf("the subject's request did not begin within %s of the prompt", steeringBeginLimit)
	}
	if !h.released.Load() {
		return errors.New("held reply was never released by a started call")
	}
	return nil
}

// sequenceLifetimeRequest places the subject's marked request between the prompt
// and the first call. The fake Claude Code, told by the ".gate" file beside its
// control log, writes ".prompt" when the prompt arrives and then waits for
// ".begun", which the wrapper writes when the request reaches it. This goroutine
// turns ".prompt" into the subject's gate file.
func sequenceLifetimeRequest(t testing.TB, held *heldReplyAPI, controlLog, account string) {
	t.Helper()
	if err := os.WriteFile(controlLog+".gate", nil, 0600); err != nil {
		t.Fatal(err)
	}
	begun := controlLog + ".begun"
	held.begun.Store(&begun)
	held.passed = controlLog + ".passed"
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	go func() {
		for {
			if _, err := os.Stat(controlLog + ".prompt"); err == nil {
				if err := os.WriteFile(filepath.Join(account, steeringLifetimeGate), nil, 0600); err != nil {
					held.sequenceErr.Store(&err)
					return
				}
				select {
				case <-done:
				case <-time.After(steeringBeginLimit):
					if _, err := os.Stat(begun); err != nil {
						held.beginTimedOut.Store(true)
						if err := os.WriteFile(begun, nil, 0600); err != nil {
							held.sequenceErr.Store(&err)
						}
					}
				}
				return
			}
			select {
			case <-done:
				return
			case <-time.After(2 * time.Millisecond):
			}
		}
	}()
}
