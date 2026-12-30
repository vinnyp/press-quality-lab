package mcp

import (
	"bufio"
	"bytes"
	"context"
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
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// MessageBound is QL48's bound on a JSON-RPC message, including its envelope.
const MessageBound = 1 << 20

// ToolReplyBound is the engine's own bound on the reply line to one tools/call
// when a caller asks for it with Options.ToolReplyBound. Steering 1.0 reads a
// subject's reply this far (harness.md, readings item 59); QL48's MessageBound
// is not applied to it. Conformance grading leaves the option zero.
const ToolReplyBound = listingBound

// listingBound is an engine-internal bound on cumulative listing message bytes.
const listingBound = 16 * MessageBound

// Send the published revision's names and the bare names required by the
// sealed collection 1.2 synthetic server.
const (
	metaProtocolVersion     = "io.modelcontextprotocol/protocolVersion"
	metaClientCapabilities  = "io.modelcontextprotocol/clientCapabilities"
	metaClientInfo          = "io.modelcontextprotocol/clientInfo"
	metaBareProtocolVersion = "protocolVersion"
	metaBareCapabilities    = "capabilities"
)

type engineFailure struct{ error }

func (e engineFailure) Unwrap() error { return e.error }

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

// A contextWindow also includes the report barrier in the call's deadline.
// Ordinary collection windows retain their existing close semantics.
type contextWindow interface {
	CloseContext(context.Context) error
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
	Extended                             bool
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
	// ToolReplyBound, when above MessageBound, widens the bound on the reply
	// line to a tools/call exchange (the line whose top-level id is the call's
	// and that carries a result or an error). Any other line, and any value of
	// MessageBound or less, keeps QL48's MessageBound.
	ToolReplyBound int
}

// EndReason keeps simultaneous end observations without choosing between them.
type EndReason struct {
	Crash, Timeout, Ceiling, Teardown, ListingCut, WriteBound bool
}

// Answer keeps the answer kind and independent observations. Kind is empty
// until a complete result, error_result or rpc_error has arrived. No field
// chooses which observation the judge must apply.
type Answer struct {
	// MalformedError keeps a matched error object without a string message
	// when it is the first protocol fault. Accepted reply fields stay empty.
	MalformedError json.RawMessage
	// Results keeps each result or RPC error across handshake and listing pages.
	Results                                                    []Stream
	Kind                                                       string
	CopyChanged, CouldNotStart                                 bool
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
	// StdoutRemainder keeps each start's bounded shutdown tail. After explicit
	// Close, append it to the last invocation's raw output. When a stop occurs
	// inside an invocation, that invocation's Answer already includes the tail.
	StdoutRemainder []Stream
	lastOutput      Answer
	activeAnswer    *Answer
	lateDiscover    int
	launchAnswer    Answer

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
		return nil, c.launchAnswer, err
	}
	if c.launchAnswer.CopyChanged || c.launchAnswer.CouldNotStart {
		return c, c.launchAnswer, nil
	}
	a, err := c.open()
	c.startOutput = a
	return c, a, err
}

func (c *Client) open() (answer Answer, err error) {
	defer func() { c.lastOutput = answer }()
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
		if a.Faulted || a.Cut || (c.ended && !a.Crashed) {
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
			c.lateDiscover = c.id
			c.startClock = time.Now()
		}
		if a.Crashed {
			if err := c.stop(); err != nil {
				return a, err
			}
			if err := c.launch(); err != nil {
				return a, err
			}
			if c.launchAnswer.CopyChanged || c.launchAnswer.CouldNotStart {
				b := c.launchAnswer
				prependEvidence(&b, a)
				return b, nil
			}
		}
	}
	c.revision = o.Revision
	if c.revision == "" {
		c.revision = "2025-11-25"
	}
	a, err := c.exchange("initialize", map[string]any{"protocolVersion": c.revision, "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "pql", "version": "1"}}, c.startClock, o.Budget)
	prependEvidence(&a, discoverOutput)
	if err != nil || a.Kind != "result" {
		return a, err
	}
	result := strictObject(a.Result)
	version, ok := result["protocolVersion"].(string)
	if !ok || (o.Revision != "" && version != o.Revision) || !slices.Contains([]string{"2025-11-25", "2025-06-18"}, version) {
		return openingFault(a), nil
	}
	c.revision = version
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
func strictObject(raw []byte) strictjson.Object {
	value, valid := strictjson.Read(raw, rpcBounds(), nil)
	obj, ok := value.(strictjson.Object)
	if !valid || !ok {
		return nil
	}
	return obj
}
func discovers(raw json.RawMessage) bool {
	result := strictObject(raw)
	if version, ok := result["protocolVersion"].(string); ok && version == "2026-07-28" {
		return true
	}
	for _, value := range result {
		if versions, ok := value.(strictjson.Array); ok {
			for _, v := range versions {
				if version, ok := v.(string); ok && version == "2026-07-28" {
					return true
				}
			}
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
		c.lastOutput = a
		if err != nil || a.Kind != "result" {
			if a.Kind == "rpc_error" {
				a = openingFault(a)
			}
			return tools, a, err
		}
		total += len(a.Message)
		if total > listingBound {
			a.Cut = true
			err = c.end(EndReason{ListingCut: true})
			a.EndReason = c.endReason
			return tools, a, err
		}
		page := strictObject(a.Result)
		values, ok := page["tools"].(strictjson.Array)
		if !ok {
			return tools, openingFault(a), nil
		}
		rawTools := rawMembers(a.Result)["tools"]
		entries := rawArray(rawTools)
		if len(entries) != len(values) {
			return tools, openingFault(a), nil
		}
		tools = append(tools, entries...)
		cursor, present := page["nextCursor"]
		if !present || cursor == nil {
			return tools, a, nil
		}
		next, ok := cursor.(string)
		if !ok {
			return tools, openingFault(a), nil
		}
		params["cursor"] = next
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
	start := time.Now()
	bounded, hasDeadline := window.(contextWindow)
	if window != nil {
		if err = window.Open(); err != nil {
			return a, err
		}
		if !hasDeadline {
			start = time.Now()
		}
		defer func() {
			if !hasDeadline {
				err = errors.Join(err, window.Close())
				return
			}
			timing, sampleErr := budget(time.Since(start))
			if sampleErr != nil {
				err = errors.Join(err, sampleErr, window.Close())
				return
			}
			ctx, cancel := context.WithDeadline(context.Background(), start.Add(timing.Deadline))
			defer cancel()
			closeErr := bounded.CloseContext(ctx)
			a.Timing, sampleErr = budget(time.Since(start))
			if errors.Is(closeErr, context.DeadlineExceeded) || a.Timing.OverBudget || a.Timing.AtCeiling {
				a.Timeout = true
				a.Kind, a.Result, a.Error, a.Message = "", nil, nil, nil
				err = errors.Join(err, sampleErr, c.end(EndReason{Timeout: true, Ceiling: a.Timing.AtCeiling}))
				a.EndReason = c.endReason
				return
			}
			err = errors.Join(err, sampleErr, closeErr)
		}()
	}
	return c.exchange("tools/call", map[string]any{"name": name, "arguments": arguments}, start, budget)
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
			return engineFailure{e}
		}
		if timing.OverBudget || timing.AtCeiling {
			return os.ErrDeadlineExceeded
		}
		if e = c.input.SetWriteDeadline(time.Now().Add(5 * time.Millisecond)); e != nil {
			return engineFailure{e}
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
	c.activeAnswer = &a
	defer func() { c.activeAnswer = nil }()
	defer func() {
		if c.ended {
			a.EndReason = c.endReason
		}
		c.lastOutput = a
	}()
	if c.ended {
		return Answer{ServerEnded: true, EndReason: c.endReason}, nil
	}
	c.activeStart = start
	c.activeBudget = budget
	c.id++
	id := c.id
	if c.revision == "2026-07-28" {
		params["_meta"] = map[string]any{
			metaProtocolVersion:     c.revision,
			metaClientCapabilities:  map[string]any{},
			metaClientInfo:          map[string]any{"name": "pql", "version": "1"},
			metaBareProtocolVersion: c.revision,
			metaBareCapabilities:    map[string]any{},
		}
	}
	if err = c.write(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return c.writeFailure(a, err)
	}

	var line []byte
	lineCut := false
	exited := false
	replyBound := MessageBound
	if method == "tools/call" && c.options.ToolReplyBound > MessageBound {
		replyBound = c.options.ToolReplyBound
	}
	for {
		a.Timing, err = c.measure()
		if err != nil {
			return a, errors.Join(err, c.end(EndReason{Teardown: true}))
		}
		if c.closing.Load() {
			return a, c.end(EndReason{Teardown: true})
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
			return a, errors.Join(err, c.end(EndReason{Teardown: true}))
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
		available := replyBound - len(line)
		line = append(line, part[:min(len(part), available)]...)
		if len(part) > available {
			lineCut = true
		}
		if terminated && lineCut {
			// A line cut at the wider bound stays whole only when its leading
			// members show it is the reply to this call; any other oversize line
			// is cut at MessageBound, as before the wider bound existed.
			if len(line) > MessageBound && !replyPrefix(line, id) {
				line = line[:MessageBound]
			}
			if len(line) > MessageBound || !prefixMethod(line, MessageBound) {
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
					return a, errors.Join(e, c.end(EndReason{Teardown: true}))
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
						return a, errors.Join(e, c.end(EndReason{Teardown: true}))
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
		value, valid := strictjson.Read(line, rpcBoundsFor(replyBound), nil)
		obj, object := value.(strictjson.Object)
		if len(line) > MessageBound && !(valid && object && replyObject(obj, id)) {
			// Only the reply to this call is read past MessageBound; another
			// line is treated as the cut one it would have been.
			line = line[:MessageBound]
			if !prefixMethod(line, MessageBound) {
				a.Cut = true
				a.Message = line
				return a, nil
			}
			line = nil
			continue
		}
		version, versionOK := obj["jsonrpc"].(string)
		if !valid || !object || !versionOK || version != "2.0" {
			noteFault(&a, line)
			line = nil
			continue
		}
		// The strict reader owns grammar and exact member matching. Raw values
		// below retain the peer's spelling for recording and error predicates.
		members := rawMembersBound(line, replyBound)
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
		if hasID && c.lateDiscover != 0 && strictjson.EqualJSON(peerID, strictjson.Number(fmt.Sprint(c.lateDiscover))) {
			c.lateDiscover = 0
			line = nil
			continue
		}
		if !hasID || hasResult == hasError || !strictjson.EqualJSON(peerID, strictjson.Number(fmt.Sprint(id))) {
			noteFault(&a, line)
			line = nil
			continue
		}
		if hasError {
			body, ok := obj["error"].(strictjson.Object)
			message, messageOK := body["message"].(string)
			if !ok || !messageOK {
				if ok && !a.Faulted {
					a.MalformedError = members["error"]
				}
				noteFault(&a, line)
				return a, nil
			}
			a.Kind, a.ErrorMessage = "rpc_error", message
		} else {
			result, ok := obj["result"].(strictjson.Object)
			if !ok {
				noteFault(&a, line)
				return a, nil
			}
			isError, isErrorOK := result["isError"].(bool)
			if _, present := result["isError"]; present && !isErrorOK {
				noteFault(&a, line)
				return a, nil
			}
			a.Kind = "result"
			if isError {
				a.Kind = "error_result"
				var texts []string
				if content, ok := result["content"].(strictjson.Array); ok {
					for _, value := range content {
						item, ok := value.(strictjson.Object)
						if !ok {
							continue
						}
						kind, kindOK := item["type"].(string)
						text, textOK := item["text"].(string)
						if kindOK && textOK && kind == "text" {
							texts = append(texts, text)
						}
					}
				}
				a.ErrorMessage = strings.Join(texts, "\n")
			}
		}
		a.Message = line
		a.Result = members["result"]
		if a.Result != nil {
			a.Results = append(a.Results, Stream{Bytes: append([]byte(nil), a.Result...)})
		}
		a.Error = members["error"]
		if a.Error != nil {
			a.Results = append(a.Results, Stream{Bytes: append([]byte(nil), a.Error...)})
		}
		return a, nil
	}
}

// replyPrefix reports whether the first MessageBound bytes of a line show a
// response to call id: a top-level id equal to it and no method.
func replyPrefix(line []byte, id int) bool {
	prefix := line[:MessageBound]
	// prefixMethod sees a method key whose value the cut split, which the
	// complete-only member scan below omits.
	if prefixMethod(prefix, MessageBound) {
		return false
	}
	members := rawLeadingMembers(prefix)
	raw, hasID := members["id"]
	if !hasID {
		return false
	}
	value, valid := strictjson.Read(raw, rpcBounds(), nil)
	return valid && strictjson.EqualJSON(value, strictjson.Number(fmt.Sprint(id)))
}

// replyObject reports whether a fully read line is a response to call id.
func replyObject(obj strictjson.Object, id int) bool {
	if _, hasMethod := obj["method"]; hasMethod {
		return false
	}
	_, hasResult := obj["result"]
	_, hasError := obj["error"]
	peerID, hasID := obj["id"]
	version, versionOK := obj["jsonrpc"].(string)
	return versionOK && version == "2.0" && hasID && hasResult != hasError && strictjson.EqualJSON(peerID, strictjson.Number(fmt.Sprint(id)))
}

func rpcBounds() strictjson.Bounds { return rpcBoundsFor(MessageBound) }

func rpcBoundsFor(bound int) strictjson.Bounds {
	return strictjson.Bounds{Bytes: bound, Depth: 512, NumberChars: bound, ExponentDigits: bound}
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
func prefixMethod(line []byte, bound int) bool {
	for n := 0; n < 3 && len(line) > 0 && !utf8.Valid(line); n++ {
		line = line[:len(line)-1]
	}
	h := &prefixHook{}
	_, _ = strictjson.Read(line, rpcBoundsFor(bound), h)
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
	if err != nil || changed {
		c.launchAnswer = Answer{CopyChanged: true}
		c.ended = true
		return nil
	}
	directory := o.Directory
	if directory == "" {
		for _, entry := range o.Environment {
			if strings.HasPrefix(entry, "HOME=") {
				directory = strings.TrimPrefix(entry, "HOME=")
				break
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
	if err := o.Workspace.PrepareStart(); err != nil {
		return err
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
		c.launchAnswer = Answer{CouldNotStart: true}
		c.ended = true
		return errors.Join(childErr, inW.Close(), outR.Close(), errR.Close())
	}
	c.proc = p
	c.input = inW
	c.output = outR
	c.stderr = errR
	c.reader = bufio.NewReader(outR)
	c.drainPending = nil
	c.closing.Store(false)
	c.interruptMu.Lock()
	c.interrupt = func() error {
		e := outR.SetReadDeadline(time.Now())
		if errors.Is(e, os.ErrClosed) {
			e = nil
		}
		return errors.Join(closePipe(inW), e)
	}
	c.interruptMu.Unlock()
	c.starts++
	c.ended = false
	c.launchAnswer = Answer{}
	c.lastOutput = Answer{}
	c.lateDiscover = 0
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
	c.interruptMu.Lock()
	c.interrupt = nil
	c.interruptMu.Unlock()
	// Start draining before teardown so a flushing server cannot fill stdout
	// and stall its own exit. The deadline also bounds inherited pipe writers.
	outputDone := make(chan error, 1)
	var remainder Answer
	if c.activeAnswer != nil {
		remainder = *c.activeAnswer
	} else {
		remainder = c.lastOutput
	}
	kept := len(remainder.Stdout)
	var deadlineErr error
	if c.output != nil {
		deadlineErr = c.output.SetReadDeadline(time.Time{})
	}
	go func() {
		keepOutput(&remainder, c.drainPending)
		c.drainPending = nil
		if c.reader == nil {
			outputDone <- nil
			return
		}
		var b [4096]byte
		for {
			n, e := c.reader.Read(b[:])
			keepOutput(&remainder, b[:n])
			if e != nil {
				if errors.Is(e, os.ErrDeadlineExceeded) {
					remainder.StdoutCut = true
					e = nil
				}
				if errors.Is(e, io.EOF) || errors.Is(e, os.ErrClosed) {
					e = nil
				}
				outputDone <- e
				return
			}
		}
	}()
	finishOutput := func() error {
		if c.output != nil {
			deadlineErr = errors.Join(deadlineErr, c.output.SetReadDeadline(time.Now().Add(100*time.Millisecond)))
		}
		e := <-outputDone
		c.StdoutRemainder = append(c.StdoutRemainder, Stream{Bytes: remainder.Stdout[kept:], Cut: remainder.StdoutCut})
		if c.activeAnswer != nil {
			c.activeAnswer.Stdout = remainder.Stdout
			c.activeAnswer.StdoutCut = remainder.StdoutCut
		}
		return errors.Join(deadlineErr, e)
	}
	if c.proc == nil {
		return finishOutput()
	}

	inputErr := closePipe(c.input)
	_, endErr := throwaway.EndLiveGroup(c.proc.Pid)
	_, waitErr := c.proc.Wait()
	stderrDeadlineErr := c.stderr.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	outputErr := finishOutput()
	drainErr := <-c.errDone
	c.StderrStarts = append(c.StderrStarts, Stream{Bytes: c.Stderr, Cut: c.StderrCut})
	closeErr := errors.Join(closePipe(c.output), closePipe(c.stderr))
	var forgetErr error
	if endErr == nil && waitErr == nil {
		forgetErr = c.options.Workspace.ForgetGroup(c.proc.Pid)
	}
	return errors.Join(inputErr, endErr, waitErr, stderrDeadlineErr, outputErr, drainErr, closeErr, forgetErr)
}

func prependOutput(a *Answer, earlier Answer) {
	later, cut := a.Stdout, a.StdoutCut
	a.Stdout = earlier.Stdout
	a.StdoutCut = earlier.StdoutCut || cut
	keepOutput(a, later)
}

// prependEvidence carries observations across the handshake and listing pages;
// the final page still supplies its own answer kind, body and timing.
func prependEvidence(a *Answer, earlier Answer) {
	prependOutput(a, earlier)
	a.Results = append(append([]Stream(nil), earlier.Results...), a.Results...)
	a.InputRequired = a.InputRequired || earlier.InputRequired
	a.Faulted = a.Faulted || earlier.Faulted
	if earlier.FaultLine != nil {
		a.FaultLine = earlier.FaultLine
	}
	a.Cut = a.Cut || earlier.Cut
}

// writeFailure records observations and always ends the start before returning.
func (c *Client) writeFailure(a Answer, failure error) (Answer, error) {
	previous := c.activeAnswer
	c.activeAnswer = &a
	defer func() { c.activeAnswer = previous }()
	var err error
	switch {
	case c.closing.Load():
		err = c.end(EndReason{Teardown: true})
	case isEngineFailure(failure):
		err = errors.Join(failure, c.end(EndReason{Teardown: true}))
	case errors.Is(failure, errWriteBound):
		a = openingFault(a)
		err = c.end(EndReason{WriteBound: true})
	case errors.Is(failure, os.ErrDeadlineExceeded):
		a.Timeout = true
		a.Timing, err = c.measure()
		err = errors.Join(err, c.end(timingEnd(a.Timing)))
	case errors.Is(failure, syscall.EPIPE), errors.Is(failure, os.ErrClosed):
		a.Crashed = true
		err = c.end(EndReason{Crash: true})
	default:
		err = errors.Join(failure, c.end(EndReason{Teardown: true}))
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

func isEngineFailure(err error) bool { var e engineFailure; return errors.As(err, &e) }

// IsEngineFailure identifies an engine operation that failed while exchanging
// with a subject, rather than a protocol or subject-process observation.
func IsEngineFailure(err error) bool { return isEngineFailure(err) }

// StoredOutput returns shutdown tails and retained standard error after Close.
func (c *Client) StoredOutput() [][]byte {
	var output [][]byte
	for _, stream := range c.StdoutRemainder {
		output = append(output, stream.Bytes)
	}
	for _, stream := range c.StderrStarts {
		output = append(output, stream.Bytes)
	}
	return output
}
