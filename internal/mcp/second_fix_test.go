package mcp

import (
	"bufio"
	"encoding/json"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
	"io"
	"os"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestSecondMalformed(t *testing.T) {
	for _, row := range []struct {
		name, body, kind, message string
		fault                     bool
	}{
		{"ErrorContentString", `"result":{"isError":true,"content":"supplied"}`, "error_result", "", false},
		{"ErrorContentItems", `"result":{"isError":true,"CONTENT":4,"content":[3,{"type":"text","text":4},{"TYPE":"text","text":"wrong"},{"type":"text","text":"supplied"}]}`, "error_result", "supplied", false},
		{"ErrorBody", `"error":{}`, "", "", true},
		{"ResultBody", `"result":[]`, "", "", true},
		{"ErrorFlag", `"result":{"isError":"yes"}`, "", "", true},
		{"FlagCase", `"result":{"ISERROR":true}`, "result", "", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", `{"jsonrpc":"2.0","id":1,` + row.body + `}`}})
			a, e := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
			if e != nil || a.Kind != row.kind || a.ErrorMessage != row.message || a.Faulted != row.fault || a.Crashed || a.Timeout {
				t.Fatalf("matched response classification kind %q fault %v crash %v err %v", a.Kind, a.Faulted, a.Crashed, e)
			}
			if row.fault && (len(a.Result) != 0 || len(a.Error) != 0 || len(a.Message) != 0) {
				t.Fatal("stale matched response fields")
			}
		})
	}
}
func TestSecondDepth(t *testing.T) {
	for _, row := range []struct {
		name, reply string
		fault       bool
	}{
		{"Limit", `{"jsonrpc":"2.0","id":1,"result":{"value":` + strings.Repeat("[", 510) + `0` + strings.Repeat("]", 510) + `}}`, false},
		{"Beyond", `{"jsonrpc":"2.0","id":1,"result":{"value":` + strings.Repeat("[", 511) + `0` + strings.Repeat("]", 511) + `}}`, true},
		{"Bomb", strings.Repeat("[", MessageBound), true},
	} {
		t.Run(row.name, func(t *testing.T) {
			if row.name == "Bomb" && rpcBounds().Depth > 512 {
				t.Fatal("unsafe depth bound for bomb")
			}
			// Bound refusal must still permit the following valid answer.
			reply := row.reply
			if row.fault {
				reply += "\n" + `{"jsonrpc":"2.0","id":1,"result":{}}`
			}
			c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", reply}})
			a, e := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
			if e != nil || a.Kind != "result" || a.Faulted != row.fault {
				t.Fatalf("depth classification %s fault %v err %v", a.Kind, a.Faulted, e)
			}
		})
	}
}
func TestSecondUTF8Cut(t *testing.T) {
	prefix := `{"method":"notice","value":"`
	reply := prefix + strings.Repeat("x", MessageBound-len(prefix)-1) + "é" + `"}` + "\n" + `{"jsonrpc":"2.0","id":1,"result":{}}`
	c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", reply}})
	a, e := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
	if e != nil || a.Kind != "result" || a.Cut || !a.StdoutCut {
		t.Fatalf("split rune answer %s cut %v err %v", a.Kind, a.Cut, e)
	}
}
func TestSecondEngineWrite(t *testing.T) {
	for _, row := range []struct {
		name    string
		failure error
	}{{"Generic", errors.New("measurement unavailable")}, {"Closed", os.ErrClosed}, {"Deadline", os.ErrDeadlineExceeded}} {
		t.Run(row.name, func(t *testing.T) {
			c := &Client{input: failedInput{}, revision: "2026-07-28"}
			a, e := c.exchange("tools/call", map[string]any{}, time.Now(), func(time.Duration) (Timing, error) { return Timing{}, row.failure })
			if !errors.Is(e, row.failure) || a.Crashed || a.Timeout || !c.ended {
				t.Fatalf("engine failure crash %v timeout %v ended %v err %v", a.Crashed, a.Timeout, c.ended, e)
			}
		})
	}
}
func TestSecondExactListing(t *testing.T) {
	for _, row := range []struct {
		name, body string
		fault      bool
	}{
		{"Control", `{"tools":[],"NEXTCURSOR":"ignored"}`, false},
		{"ToolsCase", `{"TOOLS":[]}`, true},
		{"ToolsCollision", `{"tools":[],"TOOLS":3}`, false},
		{"CursorCollision", `{"tools":[],"nextCursor":null,"NEXTCURSOR":3}`, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := wire(t, "2026-07-28", []wireStep{{"tools/list", "2026-07-28", `{"jsonrpc":"2.0","id":1,"result":` + row.body + `}`}})
			c.startClock = time.Now()
			_, a, e := c.List()
			if e != nil || a.Faulted != row.fault {
				t.Fatalf("exact listing fault %v err %v", a.Faulted, e)
			}
		})
	}
}
func TestSecondOutputAppend(t *testing.T) {
	earlier := Answer{Stdout: make([]byte, 1, MessageBound)}
	earlier.Stdout[0] = 'a'
	a := Answer{Stdout: []byte("b")}
	prependEvidence(&a, earlier)
	if string(a.Stdout) != "ab" || &a.Stdout[0] != &earlier.Stdout[0] {
		t.Fatal("evidence copied accumulator")
	}
}
func TestSecondStopReadAhead(t *testing.T) {
	for _, mode := range []string{"Buffered", "Pending"} {
		t.Run(mode, func(t *testing.T) {
			c := &Client{reader: bufio.NewReader(strings.NewReader("supplied"))}
			if mode == "Buffered" {
				if _, e := c.reader.Peek(8); e != nil {
					t.Fatal(e)
				}
			} else {
				c.drainPending = []byte("supplied")
				c.reader = bufio.NewReader(strings.NewReader(""))
			}
			if e := c.stop(); e != nil {
				t.Fatal(e)
			}
			// Reflection keeps this reproducer buildable against the pre-fix client.
			v := reflectRemainder(c)
			if v != "supplied" {
				t.Fatalf("stop lost read ahead %q", v)
			}
		})
	}
}
func reflectRemainder(c *Client) string {
	v := reflect.ValueOf(c).Elem().FieldByName("StdoutRemainder")
	if !v.IsValid() || v.Len() == 0 {
		return ""
	}
	return string(v.Index(0).FieldByName("Bytes").Bytes())
}

type secondDeadlineInput struct{ failedInput }

func (secondDeadlineInput) SetWriteDeadline(time.Time) error {
	return os.ErrClosed
}
func TestSecondEngineDeadline(t *testing.T) {
	c := &Client{input: secondDeadlineInput{}, revision: "2026-07-28"}
	a, e := c.exchange("tools/call", map[string]any{}, time.Now(), func(time.Duration) (Timing, error) { return Timing{}, nil })
	if e == nil || a.Crashed || !c.ended {
		t.Fatalf("deadline engine failure crash %v ended %v err %v", a.Crashed, c.ended, e)
	}
}
func TestSecondEngineRead(t *testing.T) {
	c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", ""}})
	supplied := errors.New("read measurement unavailable")
	samples := 0
	a, e := c.exchange("tools/call", map[string]any{}, time.Now(), func(time.Duration) (Timing, error) {
		samples++
		if samples > 1 {
			return Timing{}, supplied
		}
		return Timing{}, nil
	})
	if !errors.Is(e, supplied) || a.Crashed || !c.ended {
		t.Fatalf("read engine failure ended %v crash %v err %v", c.ended, a.Crashed, e)
	}
}
func TestSecondDiscoverEnded(t *testing.T) {
	o := shellOptions(t, `read opening
printf x
read teardown
`)
	o.Revision = ""
	c := &Client{options: o}
	if e := c.launch(); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if e := c.Close(); e != nil {
			t.Error(e)
		}
	})
	samples := 0
	c.options.Budget = func(time.Duration) (Timing, error) {
		samples++
		if samples == 2 {
			if e := c.output.SetReadDeadline(time.Time{}); e != nil {
				return Timing{}, e
			}
			b := make([]byte, 1)
			if _, e := io.ReadFull(c.output, b); e != nil {
				return Timing{}, e
			}
			c.reader = bufio.NewReader(io.MultiReader(strings.NewReader(string(b)), c.output))
		}
		return Timing{OverBudget: samples > 2}, nil
	}
	a, e := c.open()
	if e != nil || !a.Timeout || a.ServerEnded || !c.ended {
		t.Fatalf("ended discover timeout %v server ended %v err %v", a.Timeout, a.ServerEnded, e)
	}
}
func TestSecondTypedStart(t *testing.T) {
	for _, name := range []string{"CopyChanged", "CouldNotStart"} {
		t.Run(name, func(t *testing.T) {
			o := shellOptions(t, "exit\n")
			if name == "CopyChanged" {
				if e := os.WriteFile(o.Copy.Path, []byte("changed"), 0700); e != nil {
					t.Fatal(e)
				}
			} else {
				o.Launcher = secondRefusingLauncher{}
			}
			c, a, e := Start(o)
			if c != nil {
				defer func() {
					if e := c.Close(); e != nil {
						t.Error(e)
					}
				}()
			}
			v := reflect.ValueOf(a).FieldByName(name)
			if e != nil || !v.IsValid() || !v.Bool() {
				t.Fatalf("typed start %s err %v", name, e)
			}
		})
	}
}

type secondRefusingLauncher struct{}

func (secondRefusingLauncher) StartInDirectory(string, string, []string, []string, []*os.File) (*os.Process, error) {
	return nil, errors.New("cannot launch supplied")
}
func TestSecondTeardownOutput(t *testing.T) {
	o := shellOptions(t, `trap 'printf teardown; exit' TERM
read opening
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28"}}'
read call
printf '%s\n' '{"jsonrpc":"2.0","id":2,"result":{}}'
while read more; do :; done
printf teardown
`)
	c := start(t, o)
	a, e := c.Call("supplied", json.RawMessage(`{}`), c.options.Budget, nil)
	if e != nil || a.Kind != "result" {
		t.Fatalf("call %s %v", a.Kind, e)
	}
	if e := c.Close(); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(reflectRemainder(c), "teardown") {
		t.Fatal("stop lost teardown output")
	}
}

func TestSecondExactVersion(t *testing.T) {
	for _, row := range []struct {
		name, body string
		fault      bool
	}{
		{"Control", `{"protocolVersion":"2025-11-25","PROTOCOLVERSION":7}`, false},
		{"Case", `{"PROTOCOLVERSION":"2025-11-25"}`, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			steps := []wireStep{{"initialize", "2025-11-25", `{"jsonrpc":"2.0","id":1,"result":` + row.body + `}`}}
			if !row.fault {
				steps = append(steps, wireStep{"notifications/initialized", "", ""})
			}
			c := wire(t, "2025-11-25", steps)
			a, e := c.open()
			if e != nil || a.Faulted != row.fault {
				t.Fatalf("exact version fault %v err %v", a.Faulted, e)
			}
		})
	}
}
func TestSecondFallbackCarriesInput(t *testing.T) {
	c := &Client{input: failedInput{}, reader: bufio.NewReader(strings.NewReader("")), revision: "2026-07-28"}
	// A successful in-memory write endpoint and a preloaded reader exercise all
	// opener exchanges without scheduling a second protocol peer.
	c.input = secondMemoryInput{}
	outR, outW, e := os.Pipe()
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if e := outR.Close(); e != nil {
			t.Error(e)
		}
		if e := outW.Close(); e != nil {
			t.Error(e)
		}
	}()
	c.output = outR
	c.reader = bufio.NewReader(strings.NewReader(`{"jsonrpc":"2.0","id":"supplied","method":"ask"}` + "\n" + `{"jsonrpc":"2.0","id":1,"result":{}}` + "\n" + `{"jsonrpc":"2.0","id":2,"result":{"protocolVersion":"2025-11-25"}}` + "\n"))
	c.options.Budget = func(time.Duration) (Timing, error) { return Timing{}, nil }
	a, e := c.open()
	if e != nil || !a.InputRequired || a.Kind != "result" {
		t.Fatalf("fallback input %v kind %s err %v", a.InputRequired, a.Kind, e)
	}
	if string(c.lastOutput.Stdout) != string(a.Stdout) {
		t.Fatal("fallback raw accounting lost discover bytes")
	}
}

type secondMemoryInput struct{}

func (secondMemoryInput) Write(b []byte) (int, error)      { return len(b), nil }
func (secondMemoryInput) Close() error                     { return nil }
func (secondMemoryInput) SetWriteDeadline(time.Time) error { return nil }

func TestSecondPrefixDepth(t *testing.T) {
	prefix := `{"value":` + strings.Repeat("[", 511) + `0` + strings.Repeat("]", 511) + `,"method":"notice"}`
	if !prefixMethod([]byte(prefix), MessageBound) {
		t.Fatal("at limit prefix missing")
	}
	prefix = `{"value":` + strings.Repeat("[", 512) + `0` + strings.Repeat("]", 512) + `,"method":"notice"}`
	if prefixMethod([]byte(prefix), MessageBound) {
		t.Fatal("prefix depth bound ignored")
	}
}

func TestSecondStopBound(t *testing.T) {
	for _, row := range []struct {
		name string
		size int
		cut  bool
	}{{"Limit", 3, false}, {"Past", 4, true}} {
		t.Run(row.name, func(t *testing.T) {
			a := Answer{Stdout: []byte(strings.Repeat("x", MessageBound-3))}
			c := &Client{activeAnswer: &a, reader: bufio.NewReader(strings.NewReader(strings.Repeat("s", row.size)))}
			if e := c.stop(); e != nil {
				t.Fatal(e)
			}
			if len(a.Stdout) != MessageBound || a.StdoutCut != row.cut || !strings.HasSuffix(string(a.Stdout), "sss") {
				t.Fatalf("stop bound bytes %d cut %v", len(a.Stdout), a.StdoutCut)
			}
			if len(c.StdoutRemainder) != 1 || string(c.StdoutRemainder[0].Bytes) != "sss" || c.StdoutRemainder[0].Cut != row.cut {
				t.Fatal("stop remainder bound")
			}
		})
	}
}
func TestSecondFirstHome(t *testing.T) {
	o := shellOptions(t, `read opening
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28"}}'
read teardown
`)
	o.Environment = append(o.Environment, "HOME=missing")
	c, a, e := Start(o)
	if c != nil {
		defer func() {
			if e := c.Close(); e != nil {
				t.Error(e)
			}
		}()
	}
	if e != nil || a.Kind != "result" {
		t.Fatalf("first home kind %s err %v", a.Kind, e)
	}
}

type secondHeldOutput struct{ held *os.File }

func (l *secondHeldOutput) StartInDirectory(path, directory string, args, env []string, files []*os.File) (*os.Process, error) {
	fd, e := syscall.Dup(int(files[1].Fd()))
	if e != nil {
		return nil, e
	}
	l.held = os.NewFile(uintptr(fd), "heldoutput")
	return (unconfined.Launcher{}).StartInDirectory(path, directory, args, env, files)
}
func TestSecondStopDeadline(t *testing.T) {
	o := shellOptions(t, `read opening
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28"}}'
read teardown
`)
	launcher := &secondHeldOutput{}
	o.Launcher = launcher
	t.Cleanup(func() {
		if launcher.held != nil {
			if e := launcher.held.Close(); e != nil {
				t.Error(e)
			}
		}
	})
	c := start(t, o)
	if e := c.Close(); e != nil {
		t.Fatal(e)
	}
	if len(c.StdoutRemainder) != 1 || !c.StdoutRemainder[0].Cut {
		t.Fatal("incomplete stdout drain not cut")
	}
}

func TestSecondReadDeadlineFailure(t *testing.T) {
	outR, outW, e := os.Pipe()
	if e != nil {
		t.Fatal(e)
	}
	if e := outR.Close(); e != nil {
		t.Fatal(e)
	}
	defer func() {
		if e := outW.Close(); e != nil {
			t.Error(e)
		}
	}()
	c := &Client{input: secondMemoryInput{}, output: outR, reader: bufio.NewReader(outR)}
	a, e := c.exchange("tools/call", map[string]any{}, time.Now(), func(time.Duration) (Timing, error) { return Timing{}, nil })
	if e == nil || a.Crashed || !c.ended {
		t.Fatalf("read deadline engine failure ended %v crash %v err %v", c.ended, a.Crashed, e)
	}
}

func TestSecondStopAnswerOutput(t *testing.T) {
	outR, outW, e := os.Pipe()
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if e := outR.Close(); e != nil {
			t.Error(e)
		}
		if e := outW.Close(); e != nil {
			t.Error(e)
		}
	}()
	c := &Client{input: secondMemoryInput{}, output: outR, reader: bufio.NewReader(strings.NewReader("supplied"))}
	samples := 0
	a, e := c.exchange("tools/call", map[string]any{}, time.Now(), func(time.Duration) (Timing, error) { samples++; return Timing{OverBudget: samples > 1}, nil })
	if e != nil || !a.Timeout || string(a.Stdout) != "supplied" {
		t.Fatalf("stopped answer raw %q timeout %v err %v", a.Stdout, a.Timeout, e)
	}
}

func TestSecondStopWriteOutput(t *testing.T) {
	outR, outW, e := os.Pipe()
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if e := outR.Close(); e != nil {
			t.Error(e)
		}
		if e := outW.Close(); e != nil {
			t.Error(e)
		}
	}()
	c := &Client{input: failedInput{os.ErrClosed}, output: outR, reader: bufio.NewReader(strings.NewReader("supplied"))}
	a, e := c.exchange("tools/call", map[string]any{}, time.Now(), func(time.Duration) (Timing, error) { return Timing{}, nil })
	if e != nil || !a.Crashed || string(a.Stdout) != "supplied" {
		t.Fatalf("stopped write raw %q crash %v err %v", a.Stdout, a.Crashed, e)
	}
}

func TestSecondClosingRead(t *testing.T) {
	c := &Client{input: secondMemoryInput{}}
	samples := 0
	a, e := c.exchange("tools/call", map[string]any{}, time.Now(), func(time.Duration) (Timing, error) {
		samples++
		if samples > 1 {
			c.closing.Store(true)
			return Timing{OverBudget: true}, nil
		}
		return Timing{}, nil
	})
	if e != nil || a.Timeout || !a.EndReason.Teardown {
		t.Fatalf("closing read timeout %v reason %+v err %v", a.Timeout, a.EndReason, e)
	}
}

func TestSecondFaultAppend(t *testing.T) {
	earlier := Answer{Faulted: true, FaultLine: []byte("supplied")}
	a := Answer{}
	prependEvidence(&a, earlier)
	if !a.Faulted || string(a.FaultLine) != "supplied" || &a.FaultLine[0] != &earlier.FaultLine[0] {
		t.Fatal("evidence copied fault line")
	}
}

func TestSecondRawWhitespace(t *testing.T) {
	body := `{ "supplied": 1.0, "text": "a,b:c\\d" }`
	c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", " \t {\"jsonrpc\":\"2.0\",\"id\":1,\"result\": " + body + "} \t"}})
	a, e := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
	if e != nil || a.Kind != "result" || string(a.Result) != body {
		t.Fatalf("raw result spelling %q err %v", a.Result, e)
	}
}
