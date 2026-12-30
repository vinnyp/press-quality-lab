package unconfined

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// RelaySink consumes raw observations serially, in pipe arrival order. Refusal
// receives the original frame and the first Open's context for its invocation.
// Callbacks may end the relay; no callback runs under the client's state lock.
// Recording masking and encoding belong to the sink's final pass.
type RelaySink interface {
	Observe(relaywire.Frame) error
	Refusal(*relaywire.Refusal, RelayRefusalContext) error
	Match(*relaywire.Match) (*relaywire.Playback, error)
}

// RelayMasker masks diagnostics emitted during the grade. It never receives
// recordings: their ordinals can only be assigned after the last exchange.
// Methods must not call the client.
type RelayMasker interface{ Text([]byte) []byte }

// RelayFault ends the grade; RelayEnd identifies a caller end. These aliases
// keep the client API stable while allowing capture without a launcher import.
type RelayFault = relaywire.ClientFault
type RelayEnd = relaywire.ClientEnd

type relayKey struct {
	invocation string
	position   int64
	own        bool
}
type relayWindow struct{ invocation, segment, window string }

// RelayClient owns one relay process. Abort belongs in the grade's exit funnel
// (including its signal path); context cancellation calls it automatically.
type RelayClient struct {
	endGroup          func(int) error
	checkpoint        chan struct{}
	callCounts        map[string]uint64
	identityRequested bool
	callWindows       map[string]relaywire.Open

	stopDeadlineSet         func() // Test synchronization after the pipe deadline is installed.
	dispatching             atomic.Uint64
	prefix                  string
	refusalContexts         map[string]RelayRefusalContext
	opened                  map[relayWindow]bool
	playMu                  sync.Mutex
	playbackQueue           []*relaywire.Playback
	playbackWake            chan struct{}
	maskMu                  sync.Mutex
	mu                      sync.Mutex
	writeMu                 sync.Mutex
	process                 *os.Process
	checked                 *CheckedRelay
	input, output, stderr   *os.File
	writer                  *relaywire.Writer
	sink                    RelaySink
	masker                  RelayMasker
	clock, ready            time.Time
	port                    int
	running                 map[string]bool
	facts                   map[string]RelayFacts
	intervals               map[relayKey]int
	barriers                map[relayWindow]chan struct{}
	barrierErrors           map[relayWindow]error
	barrierDetached         map[relayWindow]bool
	done, ended, stderrDone chan struct{}
	faulted                 chan struct{}
	final                   *relaywire.Final
	failure                 error
	cleanupErr              error
	head                    []byte
	stopping                bool
	once                    sync.Once
}

// StartRelay starts only a checked private copy. The live caller consumes its
// nonce between CheckRelay and this call. clock is the grade's monotonic origin.
func StartRelay(ctx context.Context, checked *CheckedRelay, config relaywire.Config, clock time.Time, sink RelaySink, masker RelayMasker) (*RelayClient, error) {
	return startRelay(ctx, checked, config, clock, sink, masker, 10*time.Second)
}

// StartSteeringRelay starts the relay with steering's process-group stop rule.
func StartSteeringRelay(ctx context.Context, checked *CheckedRelay, config relaywire.Config, clock time.Time, sink RelaySink, masker RelayMasker) (*RelayClient, error) {
	return startRelayWithEnd(ctx, checked, config, clock, sink, masker, 10*time.Second, throwaway.EndSteeringGroup)
}
func startRelay(ctx context.Context, checked *CheckedRelay, config relaywire.Config, clock time.Time, sink RelaySink, masker RelayMasker, timeout time.Duration) (*RelayClient, error) {
	return startRelayWithEnd(ctx, checked, config, clock, sink, masker, timeout, throwaway.EndGroup)
}
func startRelayWithEnd(ctx context.Context, checked *CheckedRelay, config relaywire.Config, clock time.Time, sink RelaySink, masker RelayMasker, timeout time.Duration, end func(int) error) (*RelayClient, error) {
	if checked == nil || checked.workspace == nil || sink == nil || masker == nil {
		return nil, fmt.Errorf("checked relay, sink and masker required")
	}
	if err := refuseRoot(os.Geteuid()); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	changed, err := checked.copy.Changed()
	if changed || err != nil {
		return nil, &RelayRefusal{"copy_changed", errors.Join(fmt.Errorf("relay copy changed"), err)}
	}
	if err := checked.workspace.PrepareStart(); err != nil {
		return nil, err
	}
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(err, inR.Close(), inW.Close())
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(err, inR.Close(), inW.Close(), outR.Close(), outW.Close())
	}
	if err = closeInherited(); err != nil {
		return nil, errors.Join(err, inR.Close(), inW.Close(), outR.Close(), outW.Close(), errR.Close(), errW.Close())
	}
	launched := time.Now()
	proc, err := (Launcher{}).Start(checked.copy.Path, []string{checked.copy.Path}, []string{}, []*os.File{inR, outW, errW})
	closeErr := errors.Join(inR.Close(), outW.Close(), errW.Close())
	if err != nil {
		return nil, errors.Join(&RelayRefusal{"relay_bind", err}, closeErr, inW.Close(), outR.Close(), errR.Close())
	}
	if clock.IsZero() {
		clock = time.Now()
	}
	c := &RelayClient{endGroup: end, prefix: config.Prefix, process: proc, checked: checked, input: inW, output: outR, stderr: errR, writer: relaywire.NewWriter(inW, config.Bounds.ExchangeBytes), sink: sink, masker: masker, clock: clock, running: map[string]bool{}, facts: map[string]RelayFacts{}, intervals: map[relayKey]int{}, barriers: map[relayWindow]chan struct{}{}, done: make(chan struct{}), faulted: make(chan struct{}), ended: make(chan struct{}), stderrDone: make(chan struct{})}
	// The exchange-bound seam must be accompanied by the matching Bounds.ExchangeBytes;
	// configuration owners supply both so the two frame readers share a limit.
	go func() {
		defer close(c.stderrDone)
		head, e := captureRelayStderr(errR)
		c.maskMu.Lock()
		masked := masker.Text(head)
		masked = masked[:min(len(masked), 1<<20)]
		c.maskMu.Unlock()
		c.mu.Lock()
		c.head = masked
		c.mu.Unlock()
		if e != nil {
			c.fail(e)
		}
	}()
	identity, e := throwaway.ProcessStart(proc.Pid)
	if e == nil {
		e = checked.workspace.RecordGroup(throwaway.Process{PID: proc.Pid, StartTime: identity})
	}
	if e != nil || closeErr != nil {
		close(c.done)
		return nil, errors.Join(e, closeErr, c.Abort())
	}
	// Cancellation during the synchronous ready handshake interrupts both pipe
	// operations; cleanup below still owns ending and reaping the process.
	handshakeDone := make(chan struct{})
	interruptDone := make(chan struct{})
	go func() {
		defer close(interruptDone)
		select {
		case <-ctx.Done():
			if err := inW.SetWriteDeadline(time.Now()); err != nil {
				c.fail(err)
			}
			if err := outR.SetReadDeadline(time.Now()); err != nil {
				c.fail(err)
			}
		case <-handshakeDone:
		}
	}()
	reader := relaywire.NewReader(outR, config.Bounds.ExchangeBytes)
	// Bound configuration writes and the ready read by the same start deadline.
	deadline := launched.Add(timeout)
	if e = inW.SetWriteDeadline(deadline); e == nil {
		e = outR.SetReadDeadline(deadline)
	}
	if e == nil {
		e = ctx.Err()
	}
	if e == nil {
		e = c.writer.Write(&config)
	}
	var first relaywire.Frame
	if e == nil {
		first, e = reader.Read()
	}
	readyAt := time.Now()
	close(handshakeDone)
	<-interruptDone
	ready, ok := first.(*relaywire.Ready)
	if e == nil && (!ok || ready.Port < 1 || ready.Port > 65535) {
		e = fmt.Errorf("ready required")
	}
	if e != nil {
		close(c.done)
		cleanup := c.Abort()
		return nil, errors.Join(&RelayRefusal{"relay_bind", fmt.Errorf("%w: %s", e, c.Stderr())}, cleanup)
	}
	c.ready = readyAt
	c.port = ready.Port
	if e = errors.Join(inW.SetWriteDeadline(time.Time{}), outR.SetReadDeadline(time.Time{})); e != nil {
		close(c.done)
		return nil, errors.Join(e, c.Abort())
	}
	c.playbackWake = make(chan struct{}, 1)
	go c.writePlayback()
	go c.read(reader)
	go func() {
		select {
		case <-ctx.Done():
			c.endByCaller(ctx.Err())
			if err := c.Abort(); err != nil {
				c.fail(err)
			}
		case <-c.faulted:
			if err := c.Abort(); err != nil {
				c.fail(err)
			}
		case <-c.done:
			c.mu.Lock()
			final := c.final != nil
			c.mu.Unlock()
			if !final {
				if err := c.Abort(); err != nil {
					c.fail(err)
				}
			}
		}
	}()
	return c, nil
}
func (c *RelayClient) Port() int            { return c.port }
func (c *RelayClient) ReadyTime() time.Time { return c.ready }
func (c *RelayClient) Stderr() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]byte(nil), c.head...)
}
func (c *RelayClient) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failure != nil {
		return
	}
	running := make([]string, 0, len(c.running))
	for id := range c.running {
		running = append(running, id)
	}
	sort.Strings(running)
	c.failure = &RelayFault{Running: running, Err: err}
	if c.faulted != nil {
		close(c.faulted)
	}
}
func (c *RelayClient) endByCaller(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failure == nil {
		c.failure = &RelayEnd{Err: err}
		if c.faulted != nil {
			close(c.faulted)
		}
	}
}
func (c *RelayClient) waitEnded(err error) {
	if errors.Is(err, context.Canceled) {
		c.endByCaller(err)
	} else {
		c.fail(err)
	}
}

// RelayInvocationFault reports a failed invocation without ending the relay.
type RelayInvocationFault = relaywire.InvocationFault

func (c *RelayClient) barrierError(key relayWindow) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	err := c.barrierErrors[key]
	delete(c.barrierErrors, key)
	return err
}

// Faulted closes when a relay or caller end is classified. Err is then set.
func (c *RelayClient) Faulted() <-chan struct{} { return c.faulted }

func (c *RelayClient) Err() error { c.mu.Lock(); defer c.mu.Unlock(); return c.failure }
func (c *RelayClient) send(frame relaywire.Frame) error {
	c.writeMu.Lock()
	if err := c.Err(); err != nil {
		c.writeMu.Unlock()
		return err
	}
	c.mu.Lock()
	stopped := c.stopping
	c.mu.Unlock()
	if stopped {
		c.writeMu.Unlock()
		return fmt.Errorf("relay is stopping")
	}
	err := c.writer.Write(frame)
	c.writeMu.Unlock()
	if err != nil {
		c.fail(err)
		return c.Err()
	}
	return nil
}
func (c *RelayClient) Open(frame relaywire.Open, recording RelayRefusalContext) error {
	if err := validateRelayKey(recording.Key); err != nil {
		return err
	}
	if c.prefix == "" {
		return fmt.Errorf("empty refusal target prefix")
	}
	recording.Key = append([]byte(nil), recording.Key...)
	recording.TargetPrefix = "/" + c.prefix + "/" + frame.Segment
	c.mu.Lock()
	window := relayWindow{invocation: frame.Invocation, window: frame.Window}
	if c.running[frame.Invocation] || c.opened[window] {
		c.mu.Unlock()
		return fmt.Errorf("invocation already open")
	}
	if c.refusalContexts == nil {
		c.refusalContexts = map[string]RelayRefusalContext{}
	}
	_, hadContext := c.refusalContexts[frame.Invocation]
	if !hadContext {
		c.refusalContexts[frame.Invocation] = recording
	}
	if c.opened == nil {
		c.opened = map[relayWindow]bool{}
	}
	if c.callWindows == nil {
		c.callWindows = map[string]relaywire.Open{}
	}
	c.callWindows[frame.Invocation] = frame
	c.opened[window] = true
	c.running[frame.Invocation] = true
	c.mu.Unlock()
	err := c.send(&frame)
	if err != nil {
		c.mu.Lock()
		delete(c.running, frame.Invocation)
		delete(c.opened, window)
		if !hadContext {
			delete(c.refusalContexts, frame.Invocation)
		}
		c.mu.Unlock()
	}
	return err
}
func (c *RelayClient) EngineRequest(frame relaywire.EngineRequest) error {
	if frame.ID == "identity" {
		c.mu.Lock()
		c.identityRequested = true
		c.mu.Unlock()
	}
	return c.send(&frame)
}
func (c *RelayClient) Playback(frame relaywire.Playback) error { return c.send(&frame) }

// EndOnTimeout classifies a timed-out relay wait, then ends and reaps its group.
func (c *RelayClient) EndOnTimeout(err error) error {
	c.waitEnded(err)
	return errors.Join(c.Err(), c.Abort())
}

// CloseCall waits for a steering result barrier. A call deadline does not end
// the relay: lifetime teardown still collects its outstanding reports.
func (c *RelayClient) CloseCall(ctx context.Context, frame relaywire.Close) error {
	return c.closeWindow(ctx, frame, false)
}

// Close waits for this exact invocation/segment/window barrier, with every
// preceding sink callback complete. Cancellation ends and reaps the group.
func (c *RelayClient) Close(ctx context.Context, frame relaywire.Close) error {
	return c.closeWindow(ctx, frame, true)
}

func (c *RelayClient) closeWindow(ctx context.Context, frame relaywire.Close, endOnTimeout bool) error {
	if ctx.Err() != nil {
		if endOnTimeout {
			return c.EndOnTimeout(ctx.Err())
		}
		return ctx.Err()
	}
	key := relayWindow{frame.Invocation, frame.Segment, frame.Window}
	ch := make(chan struct{})
	c.mu.Lock()
	if _, ok := c.barriers[key]; ok {
		c.mu.Unlock()
		return fmt.Errorf("close already pending")
	}
	c.barriers[key] = ch
	if c.inRelayCallback() {
		if c.barrierDetached == nil {
			c.barrierDetached = map[relayWindow]bool{}
		}
		c.barrierDetached[key] = true
	}
	c.mu.Unlock()
	if err := c.send(&frame); err != nil {
		c.mu.Lock()
		delete(c.barriers, key)
		delete(c.barrierDetached, key)
		c.mu.Unlock()
		return err
	}
	if c.inRelayCallback() {
		return nil
	}
	select {
	case <-ch:
		return c.barrierError(key)
	case <-c.done:
		select {
		case <-ch:
			return c.barrierError(key)
		default:
		}
		if err := c.Err(); err != nil {
			return err
		}
		return fmt.Errorf("relay ended before barrier")
	case <-ctx.Done():
		if endOnTimeout {
			return c.EndOnTimeout(ctx.Err())
		}
		return ctx.Err()
	}
}
func (c *RelayClient) read(reader *relaywire.Reader) {
	defer close(c.done)
	for {
		frame, err := reader.Read()
		if err != nil {
			c.fail(err)
			return
		}
		if err = c.dispatch(frame); err != nil {
			c.fail(err)
			return
		}
		if _, ok := frame.(*relaywire.Final); ok {
			return
		}
	}
}
func (c *RelayClient) dispatch(frame relaywire.Frame) error {
	if f, ok := frame.(*relaywire.Call); ok {
		if f == nil {
			return fmt.Errorf("nil relay call")
		}
		c.mu.Lock()
		if _, ok := c.callWindows[f.Invocation]; !ok && !(f.Invocation == "identity" && c.identityRequested) {
			c.mu.Unlock()
			return fmt.Errorf("call for unopened invocation")
		}
		if c.callCounts == nil {
			c.callCounts = map[string]uint64{}
		}
		c.callCounts[f.Invocation]++
		c.mu.Unlock()
		return nil
	}
	c.dispatching.Store(relayGoroutine())
	defer c.dispatching.Store(0)
	if err := c.frameFacts(frame); err != nil {
		return err
	}
	// Budget facts are updated before a callback can block, using a private
	// timing copy. The sink receives ownership of the unchanged raw frame.
	if c.sink != nil {
		if err := c.sink.Observe(frame); err != nil {
			return err
		}
	}
	switch f := frame.(type) {
	case *relaywire.CheckpointDone:
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.checkpoint == nil {
			return fmt.Errorf("unsolicited checkpoint_done")
		}
		close(c.checkpoint)
		c.checkpoint = nil
		return nil

	case *relaywire.ExchangeOpen, *relaywire.ExchangeClose:
		return nil
	case *relaywire.Closed:
		if f == nil {
			return fmt.Errorf("nil relay closed")
		}
		cause := stripRelayQueries(f.Error)
		if cause != "" {
			c.maskMu.Lock()
			cause = string(c.masker.Text([]byte(cause)))
			c.maskMu.Unlock()
		}
		key := relayWindow{f.Invocation, f.Segment, f.Window}
		c.mu.Lock()
		ch := c.barriers[key]
		if ch == nil {
			c.mu.Unlock()
			return fmt.Errorf("unsolicited closed")
		}
		detached := c.barrierDetached[key]
		delete(c.barrierErrors, key)
		var fault *RelayInvocationFault
		if f.Error != "" {
			if c.barrierErrors == nil {
				c.barrierErrors = map[relayWindow]error{}
			}
			fault = &RelayInvocationFault{Invocation: f.Invocation, Cause: cause}
			if !detached {
				c.barrierErrors[key] = fault
			}
		}
		delete(c.running, f.Invocation)
		delete(c.barriers, key)
		delete(c.barrierDetached, key)
		close(ch)
		c.mu.Unlock()
		if detached && fault != nil {
			return c.sink.Observe(&relaywire.Fault{Invocation: fault.Invocation, Cause: cause})
		}
		return nil
	case *relaywire.Match:
		c.mu.Lock()
		stopping := c.stopping
		c.mu.Unlock()
		if stopping {
			return nil
		}
		playback, err := c.sink.Match(f)
		if err != nil {
			return err
		}
		if playback == nil {
			return fmt.Errorf("missing playback")
		}
		playback.ID = f.ID
		c.playMu.Lock()
		c.playbackQueue = append(c.playbackQueue, playback)
		c.playMu.Unlock()
		select {
		case c.playbackWake <- struct{}{}:
		default:
		}
		return nil
	case *relaywire.Fault:
		if f == nil {
			return fmt.Errorf("nil relay fault")
		}
		return nil
	case *relaywire.Final:
		c.mu.Lock()
		defer c.mu.Unlock()
		if !c.stopping {
			return fmt.Errorf("unsolicited final")
		}
		c.final = f
		return nil
	case *relaywire.Exchange:
	case *relaywire.Refusal:
		if f == nil {
			return fmt.Errorf("nil relay refusal")
		}
	case *relaywire.EngineResult:
		if f == nil {
			return fmt.Errorf("nil engine result")
		}
	default:
		return fmt.Errorf("unexpected relay frame")
	}
	if refusal, ok := frame.(*relaywire.Refusal); ok {
		facts, err := relaywire.ParseRefusalFacts(refusal)
		if err != nil {
			return err
		}
		c.mu.Lock()
		context := c.refusalContexts[facts.Invocation]
		context.Key = append([]byte(nil), context.Key...)
		c.mu.Unlock()
		return c.sink.Refusal(refusal, context)
	}
	return nil
}
func (c *RelayClient) interval(id string, n int64, own bool, offset int64, open bool) error {
	if offset < 0 {
		return fmt.Errorf("negative relay offset")
	}
	base := c.ready.Sub(c.clock)
	if base < 0 || offset > int64(time.Duration(1<<63-1)-base) {
		return fmt.Errorf("relay clock overflow")
	}
	at := base + time.Duration(offset)
	key := relayKey{id, n, own}
	c.mu.Lock()
	defer c.mu.Unlock()
	facts := c.facts[id]
	intervals := facts.Outstanding
	if own {
		intervals = facts.Own
	}
	if open {
		if _, ok := c.intervals[key]; ok {
			return fmt.Errorf("duplicate relay interval")
		}
		c.intervals[key] = len(intervals)
		intervals = append(intervals, Interval{Start: at})
	} else {
		index, ok := c.intervals[key]
		if !ok {
			return fmt.Errorf("unknown relay interval")
		}
		if at < intervals[index].Start {
			return fmt.Errorf("reversed relay interval")
		}
		intervals[index].End = &at
		delete(c.intervals, key)
	}
	if own {
		facts.Own = intervals
	} else {
		facts.Outstanding = intervals
	}
	c.facts[id] = facts
	return nil
}

// BudgetIntervals adapts the grade clock to the invocation clock Observe uses.
func (c *RelayClient) BudgetIntervals(id string, started time.Time) Intervals {
	return relayBudget{c, id, started.Sub(c.clock)}
}

type relayBudget struct {
	client *RelayClient
	id     string
	origin time.Duration
}

func (b relayBudget) Snapshot() (RelayFacts, error) {
	c := b.client
	c.mu.Lock()
	defer c.mu.Unlock()
	f := c.facts[b.id]
	shift := func(in []Interval) []Interval {
		out := make([]Interval, len(in))
		for i, v := range in {
			out[i].Start = max(0, v.Start-b.origin)
			if v.End != nil {
				end := max(0, *v.End-b.origin)
				out[i].End = &end
			}
		}
		return out
	}
	f.Outstanding = shift(f.Outstanding)
	f.Own = shift(f.Own)
	f.RetryAfter = append([]Delay(nil), f.RetryAfter...)
	for i := range f.RetryAfter {
		f.RetryAfter[i].Start = max(0, f.RetryAfter[i].Start-b.origin)
	}
	if f.InjectedRetryAfter != nil {
		d := *f.InjectedRetryAfter
		d.Start = max(0, d.Start-b.origin)
		f.InjectedRetryAfter = &d
	}
	return f, c.failure
}
func (c *RelayClient) stopInput() error { return c.stopInputMode(false) }
func (c *RelayClient) stopInputMode(abort bool) error {
	// Graceful stop allows an in-flight frame to finish within the deadline.
	deadline := time.Now().Add(100 * time.Millisecond)
	if abort {
		deadline = time.Now()
	}
	interruptErr := c.input.SetWriteDeadline(deadline)
	if c.stopDeadlineSet != nil {
		c.stopDeadlineSet()
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	c.mu.Lock()
	stopped := c.stopping
	c.stopping = true
	c.mu.Unlock()
	if stopped {
		return nil
	}
	// A broken or wedged relay cannot hold the grade's exit funnel forever.
	err := errors.Join(interruptErr, c.input.SetWriteDeadline(time.Now().Add(100*time.Millisecond)))
	if err == nil {
		err = c.writer.Write(&relaywire.Stop{})
	}
	if errors.Is(err, syscall.EPIPE) || errors.Is(err, os.ErrClosed) || abort && errors.Is(err, os.ErrDeadlineExceeded) {
		err = nil
	}
	return errors.Join(err, c.input.Close())
}

// Stop waits for final before ending the relay group. Its context bounds a
// relay that never supplies final; that path becomes a relay fault.
func (c *RelayClient) Stop(ctx context.Context) (*relaywire.Final, error) {
	if ctx.Err() != nil {
		c.waitEnded(ctx.Err())
		return nil, errors.Join(c.Err(), c.Abort())
	}
	if c.inRelayCallback() {
		c.endByCaller(context.Canceled)
		return nil, errors.Join(c.Err(), c.Abort())
	}
	err := c.stopInput()
	if err != nil {
		c.fail(err)
		return nil, errors.Join(c.Err(), c.Abort())
	}
	select {
	case <-c.done:
	case <-ctx.Done():
		c.waitEnded(ctx.Err())
	}
	cleanup := c.Abort()
	c.mu.Lock()
	final := c.final
	c.mu.Unlock()
	return final, errors.Join(c.Err(), cleanup)
}

// Abort ends and reaps the group. During dispatch it schedules cleanup without
// waiting, allowing a callback to return before the reader is joined.
func (c *RelayClient) Abort() error {
	c.once.Do(func() {
		go func() {
			c.mu.Lock()
			if c.final == nil && c.failure == nil {
				c.failure = &RelayEnd{Err: context.Canceled}
			}
			c.mu.Unlock()
			stopErr := c.stopInputMode(true)
			endErr := c.endGroup(c.process.Pid)
			_, waitErr := c.process.Wait()
			closeErr := c.output.Close()
			<-c.done
			deadlineErr := c.stderr.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
			<-c.stderrDone
			stderrErr := c.stderr.Close()
			var forgetErr error
			if endErr == nil && waitErr == nil {
				forgetErr = c.checked.workspace.ForgetGroup(c.process.Pid)
			}
			c.cleanupErr = errors.Join(stopErr, endErr, waitErr, closeErr, deadlineErr, stderrErr, forgetErr)
			close(c.ended)
		}()
	})
	if c.inRelayCallback() {
		return nil
	}
	<-c.ended
	return c.cleanupErr
}

func (c *RelayClient) writePlayback() {
	for {
		select {
		case <-c.done:
			return
		case <-c.playbackWake:
		}
		for {
			c.playMu.Lock()
			if len(c.playbackQueue) == 0 {
				c.playMu.Unlock()
				break
			}
			frame := c.playbackQueue[0]
			c.playbackQueue[0] = nil
			c.playbackQueue = c.playbackQueue[1:]
			c.playMu.Unlock()
			if err := c.Playback(*frame); err != nil {
				c.mu.Lock()
				stopped := c.stopping
				c.mu.Unlock()
				if !stopped {
					c.fail(err)
				}
				return
			}
		}
	}
}

// captureRelayStderr retains a carry beyond the emitted head so a match crossing
// the head boundary is masked before that boundary is applied.
func captureRelayStderr(r io.Reader) ([]byte, error) {
	const limit = (1 << 20) + (64 << 10)
	var head []byte
	buf := make([]byte, 32<<10)
	for {
		n, err := r.Read(buf)
		head = append(head, buf[:min(n, limit-len(head))]...)
		if errors.Is(err, io.EOF) || errors.Is(err, os.ErrDeadlineExceeded) {
			return head, nil
		}
		if err != nil {
			return head, err
		}
	}
}

// Go has no callback-local storage. Compare the current goroutine with the
// dispatch owner so an external Abort still joins an in-flight sink callback.
func relayGoroutine() uint64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	fields := strings.Fields(string(buf[:n]))
	if len(fields) < 2 {
		return 0
	}
	id, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return 0
	}
	return id
}
func (c *RelayClient) inRelayCallback() bool {
	id := c.dispatching.Load()
	return id != 0 && id == relayGoroutine()
}

// stripRelayQueries removes query strings before any diagnostic is emitted.
func stripRelayQueries(cause string) string { return relaywire.StripQueries(cause) }

// CallSnapshot returns an atomic, detached count of attempted upstream requests.
func (c *RelayClient) CallSnapshot() map[string]uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]uint64, len(c.callCounts))
	for id, n := range c.callCounts {
		out[id] = n
	}
	return out
}

// CallWindow returns the immutable attribution registered before an invocation starts.
func (c *RelayClient) CallWindow(id string) (relaywire.Open, RelayRefusalContext) {
	c.mu.Lock()
	defer c.mu.Unlock()
	context := c.refusalContexts[id]
	context.Key = append([]byte(nil), context.Key...)
	return c.callWindows[id], context
}

// Checkpoint waits for the conformance barrier and every preceding sink callback.
func (c *RelayClient) Checkpoint(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return c.EndOnTimeout(err)
	}
	ch := make(chan struct{})
	c.mu.Lock()
	if c.checkpoint != nil {
		c.mu.Unlock()
		return fmt.Errorf("checkpoint already pending")
	}
	c.checkpoint = ch
	c.mu.Unlock()
	if err := c.send(&relaywire.Checkpoint{}); err != nil {
		return err
	}
	select {
	case <-ch:
		return nil
	case <-c.done:
		return errors.Join(c.Err(), fmt.Errorf("relay ended before checkpoint"))
	case <-ctx.Done():
		return c.EndOnTimeout(ctx.Err())
	}
}
