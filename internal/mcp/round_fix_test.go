package mcp

import (
	"bufio"
	"encoding/json"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

type failedInput struct{ err error }

func (p failedInput) Write([]byte) (int, error)      { return 0, p.err }
func (failedInput) Close() error                     { return nil }
func (failedInput) SetWriteDeadline(time.Time) error { return nil }

func TestWriteFailuresClassed(t *testing.T) {
	for _, row := range []struct {
		name    string
		err     error
		timeout bool
	}{
		{"Closed", os.ErrClosed, false}, {"Deadline", os.ErrDeadlineExceeded, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := &Client{input: failedInput{row.err}, revision: "2026-07-28"}
			samples := 0
			b := func(time.Duration) (Timing, error) {
				samples++
				return Timing{OverBudget: row.timeout && samples > 1}, nil
			}
			a, err := c.exchange("tools/call", map[string]any{}, time.Now(), b)
			if err != nil || !c.ended || a.Timeout != row.timeout || a.Crashed == row.timeout {
				t.Fatalf("classed answer %+v ended %v err %v", a, c.ended, err)
			}
		})
	}
}

func TestReplyWriteBound(t *testing.T) {
	reqR, reqW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		for _, f := range []*os.File{reqR, reqW, outR, outW} {
			if err := f.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
				t.Error(err)
			}
		}
	}()
	done := make(chan error, 1)
	go func() {
		var request json.RawMessage
		if err := json.NewDecoder(reqR).Decode(&request); err != nil {
			done <- err
			return
		}
		prefix := `{"jsonrpc":"2.0","method":"ask","id":"`
		reply := prefix + strings.Repeat("x", MessageBound-len(prefix)-2) + `"}` + "\n"
		_, err := io.WriteString(outW, reply)
		done <- err
	}()
	c := &Client{input: reqW, output: outR, reader: bufio.NewReader(outR), revision: "2026-07-28"}
	a, err := c.exchange("tools/call", map[string]any{}, time.Now(), func(time.Duration) (Timing, error) { return Timing{}, nil })
	if e := <-done; e != nil {
		t.Error(e)
	}
	if err != nil || !a.Faulted || !a.InputRequired || !c.ended || !a.EndReason.WriteBound || a.EndReason.Teardown {
		t.Fatalf("reply bound fault %v input %v ended %v err %v", a.Faulted, a.InputRequired, c.ended, err)
	}
}

func TestListingFaults(t *testing.T) {
	for _, row := range []struct {
		name, first, second string
		fault               bool
		count               int
	}{
		{"Missing", `{}`, "", true, 0},
		{"Null", `{"tools":[],"nextCursor":null}`, "", false, 0},
		{"CursorNumber", `{"tools":[],"nextCursor":3}`, "", true, 0},
		{"LaterError", `{"tools":[{"name":"a"}],"nextCursor":""}`, `{"jsonrpc":"2.0","id":2,"error":{"code":-32602,"message":"refused"}}`, true, 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			steps := []wireStep{{"tools/list", "2026-07-28", `{"jsonrpc":"2.0","id":1,"result":` + row.first + `}`}}
			if row.second != "" {
				steps = append(steps, wireStep{"tools/list", "2026-07-28", row.second})
			}
			c := wire(t, "2026-07-28", steps)
			c.startClock = time.Now()
			tools, a, err := c.List()
			if err != nil || a.Faulted != row.fault || len(tools) != row.count {
				t.Fatalf("listing %+v count %d err %v", a, len(tools), err)
			}
		})
	}
}

func TestServerLines(t *testing.T) {
	for _, row := range []struct {
		name, line string
		fault      bool
	}{
		{"RequestResult", `{"jsonrpc":"2.0","id":"ask","method":"ask","result":{}}`, true},
		{"Notification", `{"jsonrpc":"2.0","method":"notifications/message","params":{"value":"supplied"}}`, false},
		{"Log", `{"level":"info"}`, true},
		{"MissingVersion", `{"id":1,"result":{}}`, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			reply := row.line + "\n" + `{"jsonrpc":"2.0","id":1,"result":{}}`
			c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", reply}})
			a, err := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
			if err != nil || a.Kind != "result" || a.Faulted != row.fault || string(a.Stdout) != reply+"\n" || a.InputRequired {
				t.Fatalf("line answer %+v err %v", a, err)
			}
		})
	}
}

func TestListingTotalBound(t *testing.T) {
	var steps []wireStep
	for i := 1; i <= 18; i++ {
		reply := `{"jsonrpc":"2.0","id":` + string(jsonNumber(i)) + `,"result":{"tools":[{"name":"` + strings.Repeat("x", MessageBound-200) + `"}],"nextCursor":"more"}}`
		steps = append(steps, wireStep{"tools/list", "2026-07-28", reply})
	}
	// Stop the peer at exactly the expected bound; no request past it is sent.
	c := wire(t, "2026-07-28", steps[:17])
	c.startClock = time.Now()
	tools, a, err := c.List()
	if err != nil || !a.Cut || !c.ended || len(tools) != 16 || !a.EndReason.ListingCut || a.EndReason.Teardown {
		t.Fatalf("total bound cut %v ended %v tools %d err %v", a.Cut, c.ended, len(tools), err)
	}
}
func jsonNumber(i int) []byte {
	b, err := json.Marshal(i)
	if err != nil {
		panic(err)
	}
	return b
}

func TestEOFAlive(t *testing.T) {
	o := shellOptions(t, `read opening
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28"}}'
read call
exec 1>&-
read teardown
`)
	c := start(t, o)
	samples := 0
	a, err := c.Call("hold", json.RawMessage(`{}`), func(time.Duration) (Timing, error) { samples++; return Timing{OverBudget: samples > 8}, nil }, nil)
	if err != nil || a.Crashed || !a.Timeout || !c.ended {
		t.Fatalf("EOF alive crash %v timeout %v ended %v err %v", a.Crashed, a.Timeout, c.ended, err)
	}
}

func TestCloseInterrupts(t *testing.T) {
	o := shellOptions(t, `read opening
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28"}}'
read call
printf x
read teardown
`)
	c := start(t, o)
	closed := make(chan error, 1)
	samples := 0
	a, err := c.Call("hold", json.RawMessage(`{}`), func(time.Duration) (Timing, error) {
		samples++
		if samples == 2 {
			if err := c.output.SetReadDeadline(time.Time{}); err != nil {
				return Timing{}, err
			}
			var ack [1]byte
			if _, err := io.ReadFull(c.output, ack[:]); err != nil {
				return Timing{}, err
			}
			go func() { closed <- c.Close() }()
		}
		return Timing{OverBudget: samples > 100}, nil
	}, nil)
	if e := <-closed; e != nil {
		t.Error(e)
	}
	if err != nil || a.Timeout || a.Crashed || !c.ended || a.EndReason != (EndReason{Teardown: true}) {
		t.Fatalf("interrupt timeout %v crash %v reason %+v err %v", a.Timeout, a.Crashed, a.EndReason, err)
	}
}

type recordFailureLauncher struct{ workspace *throwaway.Workspace }

func (l recordFailureLauncher) StartInDirectory(path, directory string, args, env []string, files []*os.File) (*os.Process, error) {
	if err := l.workspace.EndGroups(io.Discard); err != nil {
		return nil, err
	}
	return (unconfined.Launcher{}).StartInDirectory(path, directory, args, env, files)
}
func TestLaunchFailureClosesChildPipes(t *testing.T) {
	o := shellOptions(t, "read opening\n")
	o.Launcher = recordFailureLauncher{o.Workspace}
	c := &Client{options: o}
	err := c.launch()
	if err == nil || !strings.Contains(err.Error(), "workspace is ending its groups") || !c.ended || c.StderrCut {
		t.Fatalf("launch ended %v stderr cut %v err %v", c.ended, c.StderrCut, err)
	}
}

func TestStderrPerStart(t *testing.T) {
	for _, row := range []struct {
		name string
		size int
		cut  bool
	}{{"Small", 7, false}, {"Bound", MessageBound, false}, {"PastBound", MessageBound + 1, true}} {
		t.Run(row.name, func(t *testing.T) {
			value := strings.Repeat("s", row.size)
			o := shellOptions(t, "printf '%s' '"+value+"' >&2\n"+`read opening
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28"}}'
read teardown
`)
			c := start(t, o)
			if err := c.Close(); err != nil {
				t.Fatal(err)
			}
			if string(c.Stderr) != value[:min(len(value), MessageBound)] || c.StderrCut != row.cut || len(c.StderrStarts) != 1 {
				t.Fatalf("first stderr %d cut %v starts %d", len(c.Stderr), c.StderrCut, len(c.StderrStarts))
			}
			if err := c.launch(); err != nil {
				t.Fatal(err)
			}
			// Each start has a fresh peer request counter in this shell fixture.
			c.id = 0
			if a, err := c.open(); err != nil || a.Kind != "result" {
				t.Fatalf("second opening %s err %v", a.Kind, err)
			}
			if err := c.Close(); err != nil {
				t.Fatal(err)
			}
			if len(c.StderrStarts) != 2 {
				t.Fatal("missing second stream")
			}
			for _, stream := range c.StderrStarts {
				if string(stream.Bytes) != value[:min(len(value), MessageBound)] || stream.Cut != row.cut {
					t.Fatalf("stream %d cut %v", len(stream.Bytes), stream.Cut)
				}
			}
		})
	}
}

func TestStdinBeforeTerm(t *testing.T) {
	o := shellOptions(t, `trap 'if read after; then printf open >&2; else printf eof >&2; fi; exit' TERM
read opening
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28"}}'
while read call; do :; done
printf eof >&2
`)
	c := start(t, o)
	if err := c.end(EndReason{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(c.Stderr), "eof") || strings.Contains(string(c.Stderr), "open") {
		t.Fatalf("stdin EOF marker %q", c.Stderr)
	}
}

type timeoutOnce struct {
	reader io.Reader
	first  bool
}

func (r *timeoutOnce) Read(b []byte) (int, error) {
	if !r.first {
		r.first = true
		return 0, os.ErrDeadlineExceeded
	}
	return r.reader.Read(b)
}
func TestExitDrain(t *testing.T) {
	o := shellOptions(t, `read opening
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28"}}'
read release
printf '%s\n' '{"jsonrpc":"2.0","id":2,"result":{"content":[]}}'
`)
	c := start(t, o)
	if err := c.input.SetWriteDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(c.input, "release\n"); err != nil {
		t.Fatal(err)
	}
	for {
		exited, err := throwaway.ProcessExited(c.proc.Pid)
		if err != nil {
			t.Fatal(err)
		}
		if exited {
			break
		}
		time.Sleep(time.Millisecond)
	}
	// Keep the normal write boundary successful so this exercises the read race.
	c.input = discardInput{c.input}
	c.reader = bufio.NewReader(&timeoutOnce{reader: c.output})
	a := call(t, c, "hold", `{}`)
	if a.Kind != "result" || a.Crashed || !strings.Contains(string(a.Stdout), `"content":[]`) {
		t.Fatalf("exit drain kind %s crash %v raw %q", a.Kind, a.Crashed, a.Stdout)
	}
}

type discardInput struct{ inputPipe }

func (discardInput) Write(b []byte) (int, error) { return len(b), nil }

type failAfterInput struct {
	inputPipe
	writes  int
	failAt  int
	failure error
}

func (p *failAfterInput) Write(b []byte) (int, error) {
	p.writes++
	if p.writes >= p.failAt {
		return 0, p.failure
	}
	return p.inputPipe.Write(b)
}
func TestLiveWriteFailures(t *testing.T) {
	for _, name := range []string{"Initial", "Reply", "Initialized"} {
		t.Run(name, func(t *testing.T) {
			script := `read opening
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28"}}'
read call
printf '%s\n' '{"jsonrpc":"2.0","id":"ask","method":"ask"}'
read teardown
`
			if name == "Initialized" {
				script = `read opening
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-11-25"}}'
read initialized
`
			}
			o := shellOptions(t, script)
			var c *Client
			if name == "Initialized" {
				o.Revision = "2025-11-25"
				c = &Client{options: o}
				if err := c.launch(); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := c.Close(); err != nil {
						t.Error(err)
					}
				})
			} else {
				c = start(t, o)
			}
			failAt := 1
			if name != "Initial" {
				failAt = 2
			}
			c.input = &failAfterInput{inputPipe: c.input, failAt: failAt, failure: syscall.EPIPE}
			var a Answer
			var err error
			if name == "Initialized" {
				a, err = c.open()
			} else {
				a, err = c.Call("hold", json.RawMessage(`{}`), c.options.Budget, nil)
			}
			if err != nil || !a.Crashed || !c.ended || a.EndReason != (EndReason{Crash: true}) {
				t.Fatalf("write failure kind %s crash %v ended %v err %v", a.Kind, a.Crashed, c.ended, err)
			}
			if name == "Reply" && (!a.InputRequired || len(a.Stdout) == 0) {
				t.Fatal("lost input request")
			}
			if ended, err := throwaway.GroupEnded(c.proc.Pid); err != nil || !ended {
				t.Fatalf("write group ended %v err %v", ended, err)
			}
		})
	}
}

type heldStderrLauncher struct{ held *os.File }

func (l *heldStderrLauncher) StartInDirectory(path, directory string, args, env []string, files []*os.File) (*os.Process, error) {
	fd, err := syscall.Dup(int(files[2].Fd()))
	if err != nil {
		return nil, err
	}
	l.held = os.NewFile(uintptr(fd), "heldstderr")
	return (unconfined.Launcher{}).StartInDirectory(path, directory, args, env, files)
}
func TestStderrDrainCut(t *testing.T) {
	o := shellOptions(t, `read opening
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28"}}'
read teardown
`)
	launcher := &heldStderrLauncher{}
	o.Launcher = launcher
	t.Cleanup(func() {
		if launcher.held != nil {
			if err := launcher.held.Close(); err != nil {
				t.Error(err)
			}
		}
	})
	c := start(t, o)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if !c.StderrCut || len(c.StderrStarts) != 1 || !c.StderrStarts[0].Cut {
		t.Fatal("incomplete stderr drain was not cut")
	}
}

func TestOversizedPrefixes(t *testing.T) {
	for _, row := range []struct {
		name, prefix, suffix string
		answer               bool
	}{
		{"RootMethod", `{"method":"notice","params":{"value":"`, `"}}`, false},
		{"NestedMethod", `{"params":{"method":"notice","value":"`, `"}}`, true},
		{"MethodBeyondBound", `{"value":"`, `","method":"notice"}`, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			reply := row.prefix + strings.Repeat("x", MessageBound) + row.suffix
			if !row.answer {
				reply += "\n" + `{"jsonrpc":"2.0","id":1,"result":{}}`
			}
			c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", reply}})
			a, err := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
			if err != nil || a.Cut != row.answer || !a.StdoutCut || len(a.Stdout) != 1048576 {
				t.Fatalf("oversize kind %s cut %v stdout cut %v bytes %d err %v", a.Kind, a.Cut, a.StdoutCut, len(a.Stdout), err)
			}
			if row.answer && len(a.Message) != 1048576 {
				t.Fatal("cut answer did not keep prefix")
			}
			if !row.answer && a.Kind != "result" {
				t.Fatal("server message displaced result")
			}
		})
	}
}

func TestWireRejectedStep(t *testing.T) {
	c := wirePeer(t, "2026-07-28", []wireStep{{"expected", "2026-07-28", ""}}, true)
	samples := 0
	a, err := c.exchange("tools/call", map[string]any{}, time.Now(), func(time.Duration) (Timing, error) { samples++; return Timing{OverBudget: samples > 5}, nil })
	if err != nil || !a.Crashed || a.Timeout {
		t.Fatalf("rejected peer crash %v timeout %v err %v", a.Crashed, a.Timeout, err)
	}
}
