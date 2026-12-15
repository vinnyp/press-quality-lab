package relay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"
)

// subjectRead is protected by Handler.mu until finished. Reservations preserve
// refusal order even when the bodies finish in a different order.
type subjectRead struct {
	ctx                                       context.Context
	finished, clean, closed, cleanBeforeClose bool
	previous, reported                        chan struct{}
}

// Caller holds h.mu.
func (h *Handler) reserveRefusal(r *subjectRead) {
	if r.reported != nil {
		return
	}
	r.previous, r.reported = h.refusalTail, make(chan struct{})
	h.refusalTail = r.reported
}

// Caller holds h.mu. CLI EOF may later prove that the subject had finished;
// that reservation is then released without emitting a refusal. A server start
// keeps the Close snapshot because its process outlives the window.
func (h *Handler) closeReads(s *segment) {
	if s.inv.Tool || s.inv.Engine || s.inv.SteeringTool {
		return
	}
	for _, r := range s.reads {
		if r.finished || r.closed {
			continue
		}
		r.closed, r.cleanBeforeClose = true, r.clean
		if !r.clean {
			h.reserveRefusal(r)
		}
	}
}

func (r *subjectRead) wait() {
	if r.previous != nil {
		<-r.previous
	}
}
func (r *subjectRead) release() {
	if r.reported != nil {
		r.wait()
		close(r.reported)
		r.reported = nil
	}
}

type subjectReader struct {
	h          *Handler
	state      *subjectRead
	reader     io.Reader
	controller *http.ResponseController
	whole      time.Time
}

func (r *subjectReader) Read(p []byte) (int, error) {
	deadline := time.Now().Add(r.h.cfg.Idle)
	if deadline.After(r.whole) {
		deadline = r.whole
	}
	if err := r.controller.SetReadDeadline(deadline); !benignDeadline(err) {
		return 0, err
	}
	// Stop may race the deadline installation. Never replace its interruption
	// with a future deadline, even on the next read of an already buffered body.
	if r.state.ctx != nil && r.state.ctx.Err() != nil {
		return 0, r.state.ctx.Err()
	}
	if r.h.gradeCtx.Err() != nil {
		return 0, r.h.gradeCtx.Err()
	}
	n, err := r.reader.Read(p)
	if errors.Is(err, io.EOF) {
		r.h.mu.Lock()
		r.state.clean = true
		r.h.mu.Unlock()
	}
	return n, err
}

func (h *Handler) readSubject(controller *http.ResponseController, body io.Reader, whole time.Time, state *subjectRead) ([]byte, bool, error) {
	done := make(chan struct{})
	readCtx := h.gradeCtx
	if state.ctx != nil {
		readCtx = state.ctx
	}
	stop := context.AfterFunc(readCtx, func() {
		defer close(done)
		if err := controller.SetReadDeadline(time.Now()); !benignDeadline(err) {
			h.report(err)
		}
	})
	// QL32/QL47: invocation cancellation does not cut the subject read. Unlike
	// response reads, clean EOF proves a CLI subject finished sending even if
	// the relay observes those buffered bytes after its process group ended.
	b, err := io.ReadAll(io.LimitReader(&subjectReader{h, state, body, controller, whole}, h.cfg.BodyLimit+1))
	if !stop() {
		<-done
	}
	cut := int64(len(b)) > h.cfg.BodyLimit || isTimeout(err) || (h.gradeCtx.Err() != nil && !state.clean)
	if int64(len(b)) > h.cfg.BodyLimit {
		b = b[:h.cfg.BodyLimit]
	}
	if clearErr := controller.SetReadDeadline(time.Time{}); !benignDeadline(clearErr) {
		err = errors.Join(err, clearErr)
	}
	cut = cut || (err != nil && !errors.Is(err, io.ErrUnexpectedEOF))
	return b, cut, err
}
