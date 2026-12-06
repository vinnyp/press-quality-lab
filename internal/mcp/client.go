package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// MessageBound is QL48's bound on a JSON-RPC message, including its envelope.
const MessageBound = 1 << 20

// listingBound is an engine-internal bound on cumulative listing message bytes.
const listingBound = 16 * MessageBound

type writeBoundError string

func (e writeBoundError) Error() string { return string(e) }

const errWriteBound writeBoundError = "outgoing MCP message exceeds bound"

// Window lets the relay attribute requests without coupling the client to it.
// Close ends attribution of new requests; it must not cancel exchanges already
// attributed to this call (QL34).
type Window interface {
	Open() error
	Close() error
}

// Launcher is supplied by cmd/pql, which alone selects the unconfined source.
// U11's Launcher implements this boundary; environment construction and budget
// measurements likewise stay with U11 and are supplied by the caller.
type Launcher interface {
	StartInDirectory(string, string, []string, []string, []*os.File) (*os.Process, error)
}

// Timing holds QL38 observations supplied by the unconfined budget adapter.
type Timing struct {
	Budget, Elapsed, Deadline, Ceiling   time.Duration
	OverBudget, AtCeiling, CallsExceeded bool
	RemoteFailed, KnownFastWithin        bool
}

// Budget samples U11's budget and relay intervals using this invocation's
// elapsed time. It must not decide a verdict.
type Budget func(time.Duration) (Timing, error)

// Options identifies an approved private copy, U11's launcher, its explicitly
// constructed environment and its start budget. A nil environment is refused.
type Options struct {
	Workspace *throwaway.Workspace
	// Directory is the invocation directory inside Workspace. If empty, HOME is used.
	Directory   string
	Copy        throwaway.LiveCopy
	Args        []string
	Launcher    Launcher
	Environment []string
	Revision    string
	// Relaunch supplies a new server segment environment after discovery ended a launch.
	Relaunch func() ([]string, error)
	Budget   Budget
}

// EndReason keeps simultaneous end observations without choosing between them.
type EndReason struct {
	Crash, Timeout, Ceiling, Teardown bool
}

// Answer keeps the answer kind and independent observations. Kind is empty
// until a complete result, error_result or rpc_error has arrived. No field
// chooses which observation the judge must apply.
type Answer struct {
	Kind                                                       string
	Message, Result, Error                                     json.RawMessage
	ErrorMessage                                               string
	FaultLine                                                  []byte
	InputRequired, Faulted, Cut, Timeout, Crashed, ServerEnded bool
	Stdout                                                     []byte
	StdoutCut                                                  bool
	Timing                                                     Timing
	EndReason                                                  EndReason
}

// Stream is one bounded server stream, with its truncation observation.
type Stream struct {
	Bytes []byte
	Cut   bool
}

// inputPipe allows the ordering test to observe the actual write boundary.
// Production always supplies the write end returned by os.Pipe.
type inputPipe interface {
	io.WriteCloser
	SetWriteDeadline(time.Time) error
}

// Client serializes all exchanges and owns one server process group at a time.
type Client struct {
	mu             sync.Mutex
	interruptMu    sync.Mutex
	interrupt      func() error
	closing        atomic.Bool
	options        Options
	proc           *os.Process
	input          inputPipe
	output, stderr *os.File
	reader         *bufio.Reader
	drainPending   []byte
	errDone        chan error
	revision       string
	starts         int
	id             int
	ended          bool
	startClock     time.Time
	endReason      EndReason
	// Stderr and StderrCut may be read after Close.
	Stderr       []byte
	StderrCut    bool
	startOutput  Answer
	StderrStarts []Stream
	activeStart  time.Time
	activeBudget Budget
}

// Start launches the server and negotiates only the declared revision, or
// discovers the stateless revision before falling back to the legacy opener.
// A returned client must be closed, including when its opening answer failed.
func Start(o Options) (*Client, Answer, error) {
	c := &Client{options: o}
	if o.Revision != "" && !slices.Contains([]string{"2026-07-28", "2025-11-25", "2025-06-18"}, o.Revision) {
		return nil, Answer{}, fmt.Errorf("unsupported declared MCP revision")
	}
	if o.Budget == nil || o.Launcher == nil || o.Environment == nil {
		return nil, Answer{}, fmt.Errorf("MCP launcher, environment and budget required")
	}
	if _, err := o.Budget(0); err != nil {
		return nil, Answer{}, err
	}
	if err := c.launch(); err != nil {
		return nil, Answer{}, err
	}
	a, err := c.open()
	c.startOutput = a
	return c, a, err
}

func (c *Client) open() (Answer, error) {
	o := c.options
	var discoverOutput Answer
	start := c.startClock
	if start.IsZero() {
		start = time.Now()
		c.startClock = start
	}
	if o.Revision == "" || o.Revision == "2026-07-28" {
		c.revision = "2026-07-28"
		a, err := c.exchange("server/discover", map[string]any{}, start, o.Budget)
		if err != nil {
			return a, err
		}
		if a.Kind == "result" && discovers(a.Result) {
			return a, nil
		}
		if a.Faulted || a.Cut {
			return a, nil
		}
		if o.Revision != "" {
			if a.Kind == "result" {
				return openingFault(a), nil
			}
			return a, nil
		}
		discoverOutput = a
		if a.Timeout {
			c.startClock = time.Now()
		}
		if a.Crashed {
			if err := c.stop(); err != nil {
				return a, err
			}
			if err := c.launch(); err != nil {
				return a, err
			}
		}
	}
	c.revision = o.Revision
	if c.revision == "" {
		c.revision = "2025-11-25"
	}
	a, err := c.exchange("initialize", map[string]any{"protocolVersion": c.revision, "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "pql", "version": "1"}}, c.startClock, o.Budget)
	prependOutput(&a, discoverOutput)
	if err != nil || a.Kind != "result" {
		return a, err
	}
	var result struct {
		Version string `json:"protocolVersion"`
	}
	if json.Unmarshal(a.Result, &result) != nil || (o.Revision != "" && result.Version != o.Revision) || !slices.Contains([]string{"2025-11-25", "2025-06-18"}, result.Version) {
		return openingFault(a), nil
	}
	c.revision = result.Version
	err = c.write(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	if err != nil {
		return c.writeFailure(a, err)
	}
	return a, nil
}

func openingFault(a Answer) Answer {
	a.Faulted = true
	if a.FaultLine == nil {
		a.FaultLine = append([]byte{}, a.Message...)
	}
	return a
}
func discovers(raw json.RawMessage) bool {
	var result map[string]json.RawMessage
	if json.Unmarshal(raw, &result) != nil {
		return false
	}
	var version string
	if json.Unmarshal(result["protocolVersion"], &version) == nil && version == "2026-07-28" {
		return true
	}
	// The collection's interpretation deliberately does not name the member
	// holding the supported-version array.
	for _, value := range result {
		var versions []string
		if json.Unmarshal(value, &versions) == nil && slices.Contains(versions, "2026-07-28") {
			return true
		}
	}
	return false
}

// Starts includes a replacement start after discovery ended the first server.
func (c *Client) Starts() int      { c.mu.Lock(); defer c.mu.Unlock(); return c.starts }
func (c *Client) Revision() string { c.mu.Lock(); defer c.mu.Unlock(); return c.revision }

// List follows cursors by presence, not by whether their strings are empty.
func (c *Client) List() ([]json.RawMessage, Answer, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	params := map[string]any{}
	output := c.startOutput
	var tools []json.RawMessage
	total := 0
	start := c.startClock
	for {
		a, err := c.exchange("tools/list", params, start, c.options.Budget)
		prependEvidence(&a, output)
		output = a
		if err != nil || a.Kind != "result" {
			if a.Kind == "rpc_error" {
				a = openingFault(a)
			}
			return tools, a, err
		}
		total += len(a.Message)
		if total > listingBound {
			a.Cut = true
			return tools, a, c.end(EndReason{})
		}
		var page struct {
			Tools  []json.RawMessage `json:"tools"`
			Cursor *string           `json:"nextCursor"`
		}
		if json.Unmarshal(a.Result, &page) != nil || page.Tools == nil {
			return tools, openingFault(a), nil
		}
		tools = append(tools, page.Tools...)
		if page.Cursor == nil {
			return tools, a, nil
		}
		params["cursor"] = *page.Cursor
	}
}

// Call opens attribution before writing, and closes it after reading the answer
// or ending the server group. Relay interval offsets are relative to this call.
func (c *Client) Call(name string, arguments json.RawMessage, budget Budget, window Window) (a Answer, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ended {
		return Answer{ServerEnded: true, EndReason: c.endReason}, nil
	}
	if !json.Valid(arguments) {
		return a, fmt.Errorf("invalid tool arguments")
	}
	if window != nil {
		if err = window.Open(); err != nil {
			return a, err
		}
		defer func() { err = errors.Join(err, window.Close()) }()
	}
	return c.exchange("tools/call", map[string]any{"name": name, "arguments": arguments}, time.Now(), budget)
}

func (c *Client) measure() (Timing, error) {
	if c.activeBudget == nil {
		return Timing{}, fmt.Errorf("MCP invocation budget required")
	}
	return c.activeBudget(time.Since(c.activeStart))
}

func (c *Client) write(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(b) > MessageBound {
		return errWriteBound
	}
	b = append(b, '\n')
	for len(b) > 0 {
		timing, e := c.measure()
		if e != nil {
			return e
		}
		if timing.OverBudget || timing.AtCeiling {
			return os.ErrDeadlineExceeded
		}
		if e = c.input.SetWriteDeadline(time.Now().Add(5 * time.Millisecond)); e != nil {
			return e
		}
		n, e := c.input.Write(b)
		b = b[n:]
		if e != nil && !errors.Is(e, os.ErrDeadlineExceeded) {
			return e
		}
	}
	return nil
}

func (c *Client) exchange(method string, params map[string]any, start time.Time, budget Budget) (a Answer, err error) {
	defer func() {
		if c.ended {
			a.EndReason = c.endReason
		}
	}()
	if c.ended {
		return Answer{ServerEnded: true, EndReason: c.endReason}, nil
	}
	c.activeStart = start
	c.activeBudget = budget
	c.id++
	id := c.id
	if c.revision == "2026-07-28" {
		params["_meta"] = map[string]any{"protocolVersion": c.revision, "capabilities": map[string]any{}}
	}
	if err = c.write(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return c.writeFailure(a, err)
	}

	var line []byte
	lineCut := false
	exited := false
	for {
		a.Timing, err = c.measure()
		if err != nil {
			return a, err
		}
		if a.Timing.OverBudget || a.Timing.AtCeiling {
			a.Timeout = true
			a.Cut = a.Cut || lineCut
			// Only clean discovery silence may continue with initialize. A faulted
			// or cut discovery cannot fall back, so its timeout ends the start.
			if method == "server/discover" && c.options.Revision == "" && !a.Faulted && !a.Cut && !lineCut && len(line) == 0 {
				return a, nil
			}
			return a, c.end(timingEnd(a.Timing))
		}
		readDeadline := time.Now().Add(5 * time.Millisecond)
		if exited {
			readDeadline = time.Time{}
		}
		if err = c.output.SetReadDeadline(readDeadline); err != nil {
			if c.closing.Load() {
				return a, c.end(EndReason{Teardown: true})
			}
			return a, err
		}
		var part []byte
		var readErr error
		if exited || len(c.drainPending) > 0 {
			part, readErr = c.readExited()
		} else {
			part, readErr = c.reader.ReadSlice('\n')
		}
		keepOutput(&a, part)
		terminated := len(part) > 0 && part[len(part)-1] == '\n'
		if terminated {
			part = part[:len(part)-1]
		}
		available := MessageBound - len(line)
		line = append(line, part[:min(len(part), available)]...)
		if len(part) > available {
			lineCut = true
		}
		if terminated && lineCut {
			if !prefixMethod(line) {
				a.Cut = true
				a.Message = line
				return a, nil
			}
			line, lineCut = nil, false
			continue
		}
		if !terminated {
			if errors.Is(readErr, os.ErrDeadlineExceeded) && c.proc != nil {
				var e error
				exited, e = throwaway.ProcessExited(c.proc.Pid)
				if e != nil {
					return a, e
				}
				// An observed exit switches subsequent reads to a nonblocking drain.
			}
			if readErr == bufio.ErrBufferFull || errors.Is(readErr, os.ErrDeadlineExceeded) {
				continue
			}
			if readErr != nil {
				if c.closing.Load() {
					return a, c.end(EndReason{Teardown: true})
				}
				if !exited && c.proc != nil {
					var e error
					exited, e = throwaway.ProcessExited(c.proc.Pid)
					if e != nil {
						return a, e
					}
				}
				if exited || c.proc == nil {
					a.Crashed = true
					a.Message = line
					return a, c.end(EndReason{Crash: true})
				}
				// EOF is not proof of process death: a live peer may close stdout.
				// Continue sampling its lifetime and the invocation budget without spinning.
				time.Sleep(5 * time.Millisecond)
			}
			continue
		}
		value, valid := strictjson.Read(line, rpcBounds(), nil)
		obj, object := value.(strictjson.Object)
		version, versionOK := obj["jsonrpc"].(string)
		if !valid || !object || !versionOK || version != "2.0" {
			noteFault(&a, line)
			line = nil
			continue
		}
		// The strict reader owns grammar and exact member matching. Raw values
		// below retain the peer's spelling for recording and error predicates.
		var members map[string]json.RawMessage
		if err := json.Unmarshal(line, &members); err != nil {
			return a, err
		}
		methodValue, hasMethod := obj["method"]
		_, hasResult := obj["result"]
		_, hasError := obj["error"]
		peerID, hasID := obj["id"]
		if hasMethod {
			methodName, methodOK := methodValue.(string)
			if !methodOK || methodName == "" || hasResult || hasError || (hasID && !requestID(peerID)) {
				noteFault(&a, line)
				line = nil
				continue
			}
			if hasID {
				reply := map[string]any{"jsonrpc": "2.0", "id": members["id"]}
				if methodName == "ping" {
					reply["result"] = map[string]any{}
				} else {
					a.InputRequired = true
					reply["error"] = map[string]any{"code": -32601, "message": "method not found"}
				}
				if err = c.write(reply); err != nil {
					return c.writeFailure(a, err)
				}
			}
			line = nil
			continue
		}
		if !hasID || hasResult == hasError || !strictjson.EqualJSON(peerID, strictjson.Number(fmt.Sprint(id))) {
			noteFault(&a, line)
			line = nil
			continue
		}
		a.Message = line
		a.Result = members["result"]
		a.Error = members["error"]
		if hasError {
			body, ok := obj["error"].(strictjson.Object)
			message, messageOK := body["message"].(string)
			if !ok || !messageOK {
				noteFault(&a, line)
				line = nil
				continue
			}
			a.Kind, a.ErrorMessage = "rpc_error", message
		} else {
			result, ok := obj["result"].(strictjson.Object)
			if !ok {
				noteFault(&a, line)
				line = nil
				continue
			}
			a.Kind = "result"
			isError, isErrorOK := result["isError"].(bool)
			if _, present := result["isError"]; present && !isErrorOK {
				noteFault(&a, line)
				line = nil
				continue
			}
			if isError {
				a.Kind = "error_result"
				// Error-result text is the error message for authored predicates.
				var content struct {
					Content []struct{ Type, Text string } `json:"content"`
				}
				if err := json.Unmarshal(a.Result, &content); err != nil {
					return a, err
				}
				var texts []string
				for _, item := range content.Content {
					if item.Type == "text" {
						texts = append(texts, item.Text)
					}
				}
				a.ErrorMessage = strings.Join(texts, "\n")
			}
		}
		return a, nil
	}
}

func rpcBounds() strictjson.Bounds {
	return strictjson.Bounds{Bytes: MessageBound, Depth: MessageBound, NumberChars: MessageBound, ExponentDigits: MessageBound}
}
func requestID(v any) bool {
	switch v.(type) {
	case string, strictjson.Number:
		return true
	default:
		return false
	}
}
func noteFault(a *Answer, line []byte) {
	a.Faulted = true
	if a.FaultLine == nil {
		a.FaultLine = append([]byte{}, line...)
	}
}
func keepOutput(a *Answer, part []byte) {
	available := MessageBound - len(a.Stdout)
	a.StdoutCut = a.StdoutCut || len(part) > available
	a.Stdout = append(a.Stdout, part[:min(len(part), available)]...)
}

// prefixHook observes only root member names. The shared strict parser may
// reject the unfinished prefix after it has observed the top-level method.
type prefixHook struct{ method bool }

func (*prefixHook) Materialize(bool, byte) bool { return true }
func (*prefixHook) Valid(any) bool              { return true }
func (*prefixHook) Container(byte) bool         { return true }
func (*prefixHook) Retention() strictjson.Mode  { return strictjson.Discard }
func (h *prefixHook) Child(name string) (strictjson.Hook, bool) {
	h.method = h.method || name == "method"
	return nil, true
}
func (*prefixHook) Item() strictjson.Hook { return nil }
func (*prefixHook) End(int) bool          { return true }
func prefixMethod(line []byte) bool {
	h := &prefixHook{}
	_, _ = strictjson.Read(line, rpcBounds(), h)
	return h.method
}

func (c *Client) launch() (err error) {
	o := c.options
	if c.starts > 0 && o.Relaunch != nil {
		environment, err := o.Relaunch()
		if err != nil {
			return err
		}
		o.Environment = environment
		c.options.Environment = environment
	}
	if o.Workspace == nil {
		return fmt.Errorf("MCP workspace required")
	}
	changed, err := o.Copy.Changed()
	if err != nil {
		return err
	}
	if changed {
		return fmt.Errorf("MCP executable copy changed")
	}
	directory := o.Directory
	if directory == "" {
		for _, entry := range o.Environment {
			if strings.HasPrefix(entry, "HOME=") {
				directory = strings.TrimPrefix(entry, "HOME=")
			}
		}
	}
	directory, err = filepath.EvalSymlinks(directory)
	if err != nil {
		return err
	}
	workspace, err := filepath.EvalSymlinks(o.Workspace.Path())
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(workspace, directory)
	if err != nil || !filepath.IsLocal(relative) || relative == "." {
		return fmt.Errorf("MCP directory must be inside workspace")
	}
	env := append([]string{}, o.Environment...)
	childClosed := false
	inR, inW, err := os.Pipe()
	if err != nil {
		return err
	}
	defer func() {
		if !childClosed {
			err = errors.Join(err, inR.Close())
		}
	}()
	outR, outW, err := os.Pipe()
	if err != nil {
		return errors.Join(err, inW.Close())
	}
	defer func() {
		if !childClosed {
			err = errors.Join(err, outW.Close())
		}
	}()
	errR, errW, err := os.Pipe()
	if err != nil {
		return errors.Join(err, inW.Close(), outR.Close())
	}
	defer func() {
		if !childClosed {
			err = errors.Join(err, errW.Close())
		}
	}()
	c.startClock = time.Now()
	p, err := o.Launcher.StartInDirectory(o.Copy.Path, directory, append([]string{o.Copy.Path}, o.Args...), env, []*os.File{inR, outW, errW})
	childErr := errors.Join(inR.Close(), outW.Close(), errW.Close())
	childClosed = true
	if err != nil {
		return errors.Join(err, childErr, inW.Close(), outR.Close(), errR.Close())
	}
	c.proc = p
	c.input = inW
	c.output = outR
	c.stderr = errR
	c.reader = bufio.NewReader(outR)
	c.drainPending = nil
	c.closing.Store(false)
	c.interruptMu.Lock()
	c.interrupt = func() error { return errors.Join(closePipe(inW), closePipe(outR)) }
	c.interruptMu.Unlock()
	c.starts++
	c.ended = false
	c.endReason = EndReason{}
	c.Stderr, c.StderrCut = nil, false
	c.errDone = make(chan error, 1)
	go func() {
		b, e := io.ReadAll(io.LimitReader(errR, MessageBound+1))
		available := MessageBound - len(c.Stderr)
		c.StderrCut = c.StderrCut || len(b) > available
		c.Stderr = append(c.Stderr, b[:min(len(b), available)]...)
		if e == nil {
			_, e = io.Copy(io.Discard, errR)
		}
		if errors.Is(e, os.ErrDeadlineExceeded) {
			c.StderrCut = true
			e = nil
		}
		c.errDone <- e
	}()
	identity, err := throwaway.ProcessStart(p.Pid)
	err = errors.Join(err, childErr)
	if err == nil {
		err = o.Workspace.RecordGroup(throwaway.Process{PID: p.Pid, StartTime: identity})
	}
	if err != nil {
		return errors.Join(err, c.stop())
	}
	return nil
}

// Close follows QL48 teardown through U11's group handler and reaps the leader.
func (c *Client) Close() error {
	c.interruptMu.Lock()
	c.closing.Store(true)
	var interruptErr error
	if c.interrupt != nil {
		interruptErr = c.interrupt()
	}
	c.interruptMu.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	return errors.Join(interruptErr, c.stop())
}
func timingEnd(t Timing) EndReason {
	return EndReason{Timeout: t.OverBudget, Ceiling: t.AtCeiling}
}

func (c *Client) end(reason EndReason) error {
	if !c.ended {
		c.endReason = reason
	}
	return c.stop()
}

func (c *Client) stop() error {
	if c.ended {
		return nil
	}
	if c.endReason == (EndReason{}) {
		c.endReason = EndReason{Teardown: true}
	}
	c.ended = true
	if c.proc == nil {
		return nil
	}
	inputErr := closePipe(c.input)
	_, endErr := throwaway.EndLiveGroup(c.proc.Pid)
	_, waitErr := c.proc.Wait()
	deadlineErr := c.stderr.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	drainErr := <-c.errDone
	c.StderrStarts = append(c.StderrStarts, Stream{Bytes: c.Stderr, Cut: c.StderrCut})
	closeErr := errors.Join(closePipe(c.output), closePipe(c.stderr))
	var forgetErr error
	if endErr == nil && waitErr == nil {
		forgetErr = c.options.Workspace.ForgetGroup(c.proc.Pid)
	}
	return errors.Join(inputErr, endErr, waitErr, deadlineErr, drainErr, closeErr, forgetErr)
}

func prependOutput(a *Answer, earlier Answer) {
	later, cut := a.Stdout, a.StdoutCut
	a.Stdout = append([]byte{}, earlier.Stdout...)
	a.StdoutCut = earlier.StdoutCut || cut
	keepOutput(a, later)
}

// prependEvidence carries observations across the handshake and listing pages;
// the final page still supplies its own answer kind, body and timing.
func prependEvidence(a *Answer, earlier Answer) {
	prependOutput(a, earlier)
	a.InputRequired = a.InputRequired || earlier.InputRequired
	a.Faulted = a.Faulted || earlier.Faulted
	if earlier.FaultLine != nil {
		a.FaultLine = append([]byte{}, earlier.FaultLine...)
	}
	a.Cut = a.Cut || earlier.Cut
	a.Timeout = a.Timeout || earlier.Timeout
	a.Crashed = a.Crashed || earlier.Crashed
	a.ServerEnded = a.ServerEnded || earlier.ServerEnded
}

// writeFailure records observations and always ends the start before returning.
func (c *Client) writeFailure(a Answer, failure error) (Answer, error) {
	var err error
	switch {
	case c.closing.Load():
		err = c.end(EndReason{Teardown: true})
	case errors.Is(failure, errWriteBound):
		a = openingFault(a)
		err = c.end(EndReason{})
	case errors.Is(failure, os.ErrDeadlineExceeded):
		a.Timeout = true
		a.Timing, err = c.measure()
		err = errors.Join(err, c.end(timingEnd(a.Timing)))
	default:
		a.Crashed = true
		err = c.end(EndReason{Crash: true})
	}
	a.EndReason = c.endReason
	return a, err
}

func closePipe(p io.Closer) error {
	err := p.Close()
	if errors.Is(err, os.ErrClosed) {
		return nil
	}
	return err
}

// readExited drains buffered and kernel pipe bytes without waiting for an
// inherited writer. RawConn keeps the descriptor alive during the nonblocking read.
func (c *Client) readExited() ([]byte, error) {
	if len(c.drainPending) == 0 && c.reader.Buffered() > 0 {
		b, err := c.reader.Peek(c.reader.Buffered())
		if err != nil {
			return nil, err
		}
		c.drainPending = append([]byte{}, b...)
		if _, err := c.reader.Discard(len(b)); err != nil {
			return nil, err
		}
	}
	if len(c.drainPending) == 0 {
		raw, err := c.output.SyscallConn()
		if err != nil {
			return nil, err
		}
		var b [4096]byte
		var n int
		var readErr error
		err = raw.Read(func(fd uintptr) bool { n, readErr = syscall.Read(int(fd), b[:]); return true })
		if err != nil {
			return nil, err
		}
		if readErr == syscall.EAGAIN || n == 0 {
			return nil, io.EOF
		}
		if readErr != nil {
			return nil, readErr
		}
		c.drainPending = append([]byte{}, b[:n]...)
	}
	b := c.drainPending
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		c.drainPending = b[i+1:]
		return b[:i+1], nil
	}
	c.drainPending = nil
	return b, bufio.ErrBufferFull
}
