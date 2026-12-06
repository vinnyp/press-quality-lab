package mcp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// MessageBound is QL48's bound on a JSON-RPC message, including its envelope.
const MessageBound = 1 << 20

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
	Budget      Budget
}

// EndReason keeps simultaneous end observations without choosing between them.
type EndReason struct {
	Crash, Timeout, Ceiling, Teardown bool
}

// Answer contains observations, never a check verdict. Class is one of result,
// error_result, rpc_error, input_required, timeout, crashed, server_ended,
// protocol_fault, or result_cut. Timing is interpreted by the decision layer.
type Answer struct {
	Class           string
	Message, Result json.RawMessage
	Faulted, Cut    bool
	Timing          Timing
	// EndReason records why this invocation ended the server start, independently of Class.
	EndReason EndReason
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
	options        Options
	proc           *os.Process
	input          inputPipe
	output, stderr *os.File
	reader         *bufio.Reader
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
	return c, a, err
}

func (c *Client) open() (Answer, error) {
	o := c.options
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
		if a.Class == "result" && discovers(a.Result) {
			return a, nil
		}
		if a.Faulted || a.Cut {
			return a, nil
		}
		if o.Revision != "" {
			if a.Class == "result" {
				return openingFault(a), nil
			}
			return a, nil
		}
		if a.Class == "timeout" {
			c.startClock = time.Now()
		}
		if a.Class == "crashed" {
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
	if err != nil || a.Class != "result" {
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
	return a, err
}

func openingFault(a Answer) Answer { a.Class = "protocol_fault"; a.Faulted = true; return a }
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
	var tools []json.RawMessage
	start := c.startClock
	for {
		a, err := c.exchange("tools/list", params, start, c.options.Budget)
		if err != nil || a.Class != "result" {
			return tools, a, err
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
		return Answer{Class: "server_ended", EndReason: c.endReason}, nil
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
		return fmt.Errorf("outgoing MCP message exceeds bound")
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
		return Answer{Class: "server_ended", EndReason: c.endReason}, nil
	}
	c.activeStart = start
	c.activeBudget = budget
	c.id++
	id := c.id
	if c.revision == "2026-07-28" {
		params["_meta"] = map[string]any{"protocolVersion": c.revision, "capabilities": map[string]any{}}
	}
	if err = c.write(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		if errors.Is(err, os.ErrDeadlineExceeded) {
			a.Timing, err = c.measure()
			a.Class = "timeout"
			if method == "server/discover" && c.options.Revision == "" {
				return a, err
			}
			return a, errors.Join(err, c.end(timingEnd(a.Timing)))
		}
		exited, e := throwaway.ProcessExited(c.proc.Pid)
		if e != nil {
			return a, errors.Join(err, e)
		}
		if exited {
			a.Class = "crashed"
			return a, c.end(EndReason{Crash: true})
		}
		return a, err
	}
	inputRequired := false
	var faultMessage []byte
	var line []byte
	for {
		a.Timing, err = c.measure()
		if err != nil {
			return a, err
		}
		if a.Timing.OverBudget || a.Timing.AtCeiling {
			a.Class = "timeout"
			// Only clean discovery silence may continue with initialize. A faulted
			// or cut discovery cannot fall back, so its timeout ends the start.
			if method == "server/discover" && c.options.Revision == "" && !a.Faulted && !a.Cut {
				return a, nil
			}
			return a, c.end(timingEnd(a.Timing))
		}
		if err = c.output.SetReadDeadline(time.Now().Add(5 * time.Millisecond)); err != nil {
			return a, err
		}
		part, readErr := c.reader.ReadSlice('\n')
		terminated := len(part) > 0 && part[len(part)-1] == '\n'
		if terminated {
			part = part[:len(part)-1]
		}
		available := MessageBound - len(line)
		line = append(line, part[:min(len(part), available)]...)
		if len(part) > available {
			a.Cut = true
		}
		if terminated && a.Cut {
			a.Class = "result_cut"
			a.Message = line
			return a, nil
		}
		if !terminated {
			if errors.Is(readErr, os.ErrDeadlineExceeded) && c.proc != nil {
				exited, e := throwaway.ProcessExited(c.proc.Pid)
				if e != nil {
					return a, e
				}
				if exited {
					a.Class = "crashed"
					a.Message = line
					return a, c.end(EndReason{Crash: true})
				}
			}
			if readErr == bufio.ErrBufferFull || errors.Is(readErr, os.ErrDeadlineExceeded) {
				continue
			}
			if readErr != nil {
				a.Class = "crashed"
				a.Message = line
				return a, c.end(EndReason{Crash: true})
			}
			continue
		}
		var msg struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      json.RawMessage `json:"id"`
			Method  string          `json:"method"`
			Result  json.RawMessage `json:"result"`
			Error   json.RawMessage `json:"error"`
		}
		if json.Unmarshal(line, &msg) != nil || msg.JSONRPC != "2.0" || (msg.Method == "" && (len(msg.ID) == 0 || (len(msg.Result) == 0) == (len(msg.Error) == 0))) {
			a.Faulted = true
			if faultMessage == nil {
				faultMessage = line
			}
			line = nil
			continue
		}
		if msg.Method != "" {
			if len(msg.Result) > 0 || len(msg.Error) > 0 {
				return openingFault(a), c.stop()
			}
			if len(msg.ID) > 0 {
				inputRequired = true
				if err = c.write(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "error": map[string]any{"code": -32601, "message": "method not found"}}); err != nil {
					return a, err
				}
			}
			line = nil
			continue
		}
		if string(msg.ID) != fmt.Sprint(id) {
			// A late discover answer is not the initialize answer.
			if method == "initialize" && c.options.Revision == "" {
				line = nil
				continue
			}
			a.Class = "protocol_fault"
			a.Faulted = true
			a.Message = line
			return a, c.stop()
		}
		a.Message = line
		a.Result = msg.Result
		a.Class = "result"
		if len(msg.Error) > 0 {
			a.Class = "rpc_error"
		} else {
			var result struct {
				IsError bool `json:"isError"`
			}
			if json.Unmarshal(msg.Result, &result) != nil {
				return openingFault(a), c.stop()
			}
			if result.IsError {
				a.Class = "error_result"
			}
		}
		if inputRequired {
			a.Class = "input_required"
		}
		if a.Faulted {
			a.Class = "protocol_fault"
			a.Message = faultMessage
		}
		return a, nil
	}
}

func (c *Client) launch() (err error) {
	o := c.options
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
	inR, inW, err := os.Pipe()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, inR.Close()) }()
	outR, outW, err := os.Pipe()
	if err != nil {
		return errors.Join(err, inW.Close())
	}
	defer func() { err = errors.Join(err, outW.Close()) }()
	errR, errW, err := os.Pipe()
	if err != nil {
		return errors.Join(err, inW.Close(), outR.Close())
	}
	defer func() { err = errors.Join(err, errW.Close()) }()
	c.startClock = time.Now()
	p, err := o.Launcher.StartInDirectory(o.Copy.Path, directory, append([]string{o.Copy.Path}, o.Args...), env, []*os.File{inR, outW, errW})
	if err != nil {
		return errors.Join(err, inW.Close(), outR.Close(), errR.Close())
	}
	c.proc = p
	c.input = inW
	c.output = outR
	c.stderr = errR
	c.reader = bufio.NewReader(outR)
	c.starts++
	c.ended = false
	c.endReason = EndReason{}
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
			e = nil
		}
		c.errDone <- e
	}()
	identity, err := throwaway.ProcessStart(p.Pid)
	if err == nil {
		err = o.Workspace.RecordGroup(throwaway.Process{PID: p.Pid, StartTime: identity})
	}
	if err != nil {
		return errors.Join(err, c.stop())
	}
	return nil
}

// Close follows QL48 teardown through U11's group handler and reaps the leader.
func (c *Client) Close() error { c.mu.Lock(); defer c.mu.Unlock(); return c.stop() }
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
	if c.proc == nil || c.ended {
		return nil
	}
	if c.endReason == (EndReason{}) {
		c.endReason = EndReason{Teardown: true}
	}
	c.ended = true
	inputErr := c.input.Close()
	_, endErr := throwaway.EndLiveGroup(c.proc.Pid)
	_, waitErr := c.proc.Wait()
	deadlineErr := c.stderr.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	drainErr := <-c.errDone
	closeErr := errors.Join(c.output.Close(), c.stderr.Close())
	var forgetErr error
	if endErr == nil && waitErr == nil {
		forgetErr = c.options.Workspace.ForgetGroup(c.proc.Pid)
	}
	return errors.Join(inputErr, endErr, waitErr, deadlineErr, drainErr, closeErr, forgetErr)
}
