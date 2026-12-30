package mcp

import (
	"bufio"
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func options(t *testing.T, form string) Options {
	t.Helper()
	bin := formtest.BuildLive(t, form)
	w, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "work"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	})
	copy, err := w.StageLive(bin, true, filepath.Dir(bin))
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	config, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	server := fakeapi.Start(t, config, false)
	env, err := unconfined.Environment(unconfined.Settings{Home: home, BaseName: "LIVE_SUBJECT_BASE_URL", BaseURL: server.URL + "/api", NeedsCredential: true, Credentials: map[string]string{"LIVE_SUBJECT_API_KEY": config.Credential.Key}})
	if err != nil {
		t.Fatal(err)
	}
	return Options{Workspace: w, Copy: copy, Args: []string{"mcp"}, Launcher: unconfined.Launcher{}, Environment: env, Budget: budget(unconfined.Budget{Duration: 30 * time.Second}, nil)}
}
func start(t *testing.T, o Options) *Client {
	t.Helper()
	c, a, err := Start(o)
	if c != nil {
		t.Cleanup(func() {
			if err := c.Close(); err != nil {
				t.Error(err)
			}
		})
	}
	if err != nil || a.Kind != "result" {
		t.Fatalf("opening %+v %v", a, err)
	}
	return c
}
func names(t *testing.T, c *Client) []string {
	t.Helper()
	tools, a, err := c.List()
	if err != nil || a.Kind != "result" {
		t.Fatalf("listing %+v %v", a, err)
	}
	var got []string
	for _, tool := range tools {
		var v struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(tool, &v); err != nil {
			t.Fatal(err)
		}
		got = append(got, v.Name)
	}
	return got
}
func requireNames(t *testing.T, c *Client) {
	t.Helper()
	if got := names(t, c); !reflect.DeepEqual(got, []string{"list_items", "get_item", "search_items", "create_item"}) {
		t.Fatal(got)
	}
}
func TestNegotiation(t *testing.T) {
	for _, row := range []struct{ name, revision, mode, want string }{
		{"Current", "2026-07-28", "current", "2026-07-28"},
		{"Legacy", "2025-11-25", "legacy", "2025-11-25"},
		{"Earlier", "2025-06-18", "legacy", "2025-06-18"},
		{"Discover", "", "current", "2026-07-28"},
	} {
		t.Run(row.name, func(t *testing.T) {
			o := options(t, "known_good")
			o.Revision = row.revision
			o.Args = append(o.Args, "--mcp-revision", row.mode)
			c := start(t, o)
			if c.Revision() != row.want || c.Starts() != 1 {
				t.Fatalf("revision %s starts %d", c.Revision(), c.Starts())
			}
			requireNames(t, c)
		})
	}
}
func TestMethodNotFoundFallback(t *testing.T) {
	o := options(t, "known_good")
	o.Args = append(o.Args, "--mcp-revision", "legacy")
	c := start(t, o)
	if c.Revision() != "2025-11-25" || c.Starts() != 1 {
		t.Fatal(c.Revision(), c.Starts())
	}
	requireNames(t, c)
}
func TestDiscoverExitRestart(t *testing.T) {
	c := start(t, options(t, "mcp_exits_on_discover"))
	if c.Revision() != "2025-11-25" || c.Starts() != 2 {
		t.Fatal(c.Revision(), c.Starts())
	}
	requireNames(t, c)
}
func TestEmptyCursor(t *testing.T) { c := start(t, options(t, "mcp_empty_cursor")); requireNames(t, c) }
func call(t *testing.T, c *Client, name, args string) Answer {
	t.Helper()
	a, err := c.Call(name, json.RawMessage(args), budget(unconfined.Budget{Duration: 30 * time.Second}, nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	return a
}
func TestStdoutLog(t *testing.T) {
	c := start(t, options(t, "mcp_prints_noise"))
	requireNames(t, c)
	a := call(t, c, "get_item", `{"id":"a"}`)
	if !a.Faulted || string(a.FaultLine) != "seeded non-RPC output" {
		t.Fatalf("%+v", a)
	}
	if next := call(t, c, "get_item", `{"id":"b"}`); next.Kind != "result" || next.Faulted {
		t.Fatalf("next invocation %+v", next)
	}
}
func TestOversizedMessage(t *testing.T) {
	c := start(t, options(t, "mcp_oversized_result"))
	requireNames(t, c)
	a := call(t, c, "list_items", `{}`)
	if !a.Cut || len(a.Message) != 1048576 {
		t.Fatalf("class %s cut %v bytes %d", a.Kind, a.Cut, len(a.Message))
	}
	if next := call(t, c, "get_item", `{"id":7}`); next.Kind != "error_result" || next.Cut {
		t.Fatalf("next invocation %+v", next)
	}
}
func TestMidCallDeath(t *testing.T) {
	o := options(t, "mcp_dies_on_invalid")
	subject := o.Copy.Path
	shellPath := filepath.Join(t.TempDir(), "synthetic-shell")
	if err := testexecfile.WriteFile(shellPath, []byte("#!/bin/sh\nexec /bin/sh \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	shell, err := o.Workspace.StageLive(shellPath, true, filepath.Dir(shellPath))
	if err != nil {
		t.Fatal(err)
	}
	o.Copy = shell
	// The child remains in the server group after the server itself dies.
	o.Args = []string{"-c", `sleep 120 & exec "$1" mcp`, "wrapper", subject}
	c := start(t, o)
	requireNames(t, c)
	a := call(t, c, "get_item", `{"id":7}`)
	if !a.Crashed {
		t.Fatalf("%+v", a)
	}
	if ended, err := throwaway.GroupEnded(c.proc.Pid); err != nil || !ended {
		t.Fatalf("group alive %v %v", ended, err)
	}
	if a = call(t, c, "get_item", `{"id":"a"}`); !a.ServerEnded {
		t.Fatal(a.Kind)
	}
}
func TestAnswers(t *testing.T) {
	c := start(t, options(t, "known_good"))
	requireNames(t, c)
	if a := call(t, c, "get_item", `{"id":"a"}`); a.Kind != "result" {
		t.Fatal(a.Kind)
	}
	if a := call(t, c, "get_item", `{"id":7}`); a.Kind != "error_result" {
		t.Fatal(a.Kind)
	}
	if a := call(t, c, "get_item", `{"id":"b"}`); a.Kind != "result" {
		t.Fatal(a.Kind)
	}
}
func TestInputRequired(t *testing.T) {
	c := start(t, options(t, "mcp_asks_input"))
	requireNames(t, c)
	if a := call(t, c, "list_items", `{}`); !a.InputRequired {
		t.Fatal(a.Kind)
	}

	// Responses with either body member have no method and need no reply.
	if err := c.write(map[string]any{"jsonrpc": "2.0", "id": "supplied", "result": map[string]any{}}); err != nil {
		t.Fatal(err)
	}
	if a := call(t, c, "get_item", `{"id":"b"}`); a.Kind != "result" || a.Faulted || a.InputRequired || a.Timeout || a.Crashed {
		t.Fatalf("call after input request: %+v", a)
	}
}

type window struct{ events []string }

func (w *window) Open() error  { w.events = append(w.events, "open"); return nil }
func (w *window) Close() error { w.events = append(w.events, "close"); return nil }

type observedInput struct {
	inputPipe
	window *window
}

func (p observedInput) Write(b []byte) (int, error) {
	p.window.events = append(p.window.events, "write")
	return p.inputPipe.Write(b)
}

type observedOutput struct {
	io.Reader
	window *window
}

func (p observedOutput) Read(b []byte) (int, error) {
	n, err := p.Reader.Read(b)
	if n > 0 {
		p.window.events = append(p.window.events, "read")
	}
	return n, err
}
func TestCallWindow(t *testing.T) {
	c := start(t, options(t, "known_good"))
	requireNames(t, c)
	w := &window{}
	c.input = observedInput{inputPipe: c.input, window: w}
	c.reader = bufio.NewReader(observedOutput{Reader: c.reader, window: w})
	a, err := c.Call("get_item", json.RawMessage(`{"id":"a"}`), budget(unconfined.Budget{Duration: 30 * time.Second}, nil), w)
	if err != nil || a.Kind != "result" {
		t.Fatalf("%+v %v", a, err)
	}
	// Multiple pipe reads or writes are allowed; their boundaries must all lie
	// inside the window, with at least one actual write and one actual read.
	if len(w.events) < 4 || w.events[0] != "open" || w.events[len(w.events)-1] != "close" {
		t.Fatal(w.events)
	}
	written, read := false, false
	for _, event := range w.events[1 : len(w.events)-1] {
		switch event {
		case "write":
			if read {
				t.Fatal(w.events)
			}
			written = true
		case "read":
			if !written {
				t.Fatal(w.events)
			}
			read = true
		default:
			t.Fatal(w.events)
		}
	}
	if !written || !read {
		t.Fatal(w.events)
	}
}
func TestDiscoverVersions(t *testing.T) {
	for _, row := range []struct {
		name, raw string
		want      bool
	}{
		{"Single", `{"protocolVersion":"2026-07-28"}`, true},
		{"Array", `{"protocolVersions":["2025-11-25","2026-07-28"]}`, true},
		{"Supported", `{"supportedVersions":["2026-07-28"]}`, true},
		{"Versions", `{"versions":["2026-07-28"]}`, true},
		{"Absent", `{}`, false},
		{"Wrong", `{"protocolVersion":"2025-11-25"}`, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := discovers(json.RawMessage(row.raw)); got != row.want {
				t.Fatal(got)
			}
		})
	}
}

// Each concurrently requested call must own the only open attribution window.
type exclusiveWindow struct {
	active atomic.Int32
	t      *testing.T
}

func (w *exclusiveWindow) Open() error {
	if n := w.active.Add(1); n != 1 {
		w.t.Errorf("overlapping calls: %d", n)
	}
	return nil
}
func (w *exclusiveWindow) Close() error {
	if n := w.active.Add(-1); n != 0 {
		w.t.Errorf("overlapping close: %d", n)
	}
	return nil
}
func TestSerialCalls(t *testing.T) {
	c := start(t, options(t, "known_good"))
	requireNames(t, c)
	w := &exclusiveWindow{t: t}
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			a, err := c.Call("get_item", json.RawMessage(`{"id":"a"}`), budget(unconfined.Budget{Duration: 30 * time.Second}, nil), w)
			if err != nil || a.Kind != "result" {
				t.Errorf("%s %v", a.Kind, err)
			}
		})
	}
	workers.Wait()
	if n := w.active.Load(); n != 0 {
		t.Fatal(n)
	}
}

type extendingRelay struct{}

func (extendingRelay) Snapshot() (unconfined.RelayFacts, error) {
	return unconfined.RelayFacts{Outstanding: []unconfined.Interval{{Start: 0}}, Calls: 1, RemoteFailed: true}, nil
}
func TestRelayBudget(t *testing.T) {
	c := start(t, options(t, "known_good"))
	requireNames(t, c)
	a, err := c.Call("get_item", json.RawMessage(`{"id":"a"}`), budget(unconfined.Budget{Duration: time.Nanosecond, MaxCalls: 1}, extendingRelay{}), nil)
	if err != nil || a.Kind != "result" || !a.Timing.RemoteFailed || a.Timing.OverBudget || a.Timing.Deadline <= a.Timing.Budget || !a.Timing.KnownFastWithin {
		t.Fatalf("%+v %v", a, err)
	}
}

// This is the same adapter cmd/pql can supply without letting the MCP package
// select a source or importing one into the collection or decision packages.
func budget(b unconfined.Budget, relay unconfined.Intervals) Budget {
	return func(elapsed time.Duration) (Timing, error) {
		facts := unconfined.RelayFacts{}
		if relay != nil {
			var err error
			facts, err = relay.Snapshot()
			if err != nil {
				return Timing{}, err
			}
		}
		t, err := b.Measure(elapsed, facts, true)
		return Timing{Budget: t.Budget, Elapsed: t.Elapsed, Deadline: t.Deadline, Ceiling: t.Ceiling, OverBudget: t.OverBudget, AtCeiling: t.AtCeiling, CallsExceeded: t.CallsExceeded, RemoteFailed: t.RemoteFailed, KnownFastWithin: t.KnownFastWithin}, err
	}
}

func TestSilentDiscoveryFallback(t *testing.T) {
	o := options(t, "mcp_discover_silent")
	c := &Client{options: o}
	samples := 0
	c.options.Budget = func(elapsed time.Duration) (Timing, error) {
		// Expire discovery after its request has been written. The fallback uses
		// its own normal U11 budget, without a wall-clock wait in this test.
		if c.revision == "2026-07-28" {
			samples++
			if samples > 1 {
				return Timing{OverBudget: true}, nil
			}
		}
		return o.Budget(elapsed)
	}
	if err := c.launch(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	a, err := c.open()
	if err != nil || a.Kind != "result" || c.Revision() != "2025-11-25" || c.Starts() != 1 {
		t.Fatalf("%+v %v", a, err)
	}
	requireNames(t, c)
}
