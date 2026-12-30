package unconfined

import (
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// The parent owns all files. The child creates no temporary directories and
// receives its entire scenario over the production configuration pipe.
func TestMain(m *testing.M) {
	if len(os.Environ()) == 0 && filepath.Base(os.Args[0]) == "copy" {
		relayClientHelper()
		os.Exit(0)
	}
	os.Exit(m.Run())
}
func relayClientHelper() {
	if len(os.Args) > 1 && os.Args[1] == "descendant" {
		for {
			time.Sleep(time.Hour)
		}
	}
	r := relaywire.NewReader(os.Stdin, 8)
	f, err := r.Read()
	if err != nil {
		os.Exit(91)
	}
	config, ok := f.(*relaywire.Config)
	if !ok {
		os.Exit(92)
	}
	if len(os.Environ()) != 0 {
		os.Exit(93)
	}
	w := relaywire.NewWriter(os.Stdout, 8)
	if config.Origin == "stubborn" || config.Origin == "handshakecancel" {
		child, e := os.StartProcess(os.Args[0], []string{os.Args[0], "descendant"}, &os.ProcAttr{Env: []string{}, Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}})
		if e != nil {
			os.Exit(110)
		}
		if e = os.WriteFile(config.BasePath, []byte(fmt.Sprint(child.Pid)), 0600); e != nil {
			os.Exit(111)
		}
		if config.Origin == "handshakecancel" {
			for {
				time.Sleep(time.Hour)
			}
		}
		if e = w.Write(&relaywire.Ready{Port: 12345}); e != nil {
			os.Exit(112)
		}
		for {
			time.Sleep(time.Hour)
		}
	}
	if config.Origin == "stderrpartial" {
		secret := "test-secret"
		if _, err = os.Stderr.Write([]byte(strings.Repeat("x", (1<<20)-4) + secret)); err != nil {
			os.Exit(115)
		}
	}
	if config.Origin == "stderr" {
		if _, err = os.Stderr.Write([]byte("test-secret" + strings.Repeat("x", 1<<20))); err != nil {
			os.Exit(107)
		}
	}
	if config.Origin == "no-ready" {
		if _, err = io.Copy(io.Discard, os.Stdin); err != nil {
			os.Exit(102)
		}
		os.Exit(0)
	}
	if config.Origin == "readygate" {
		if err := os.WriteFile(config.BasePath+".waiting", nil, 0600); err != nil {
			os.Exit(116)
		}
		for {
			if _, err := os.Stat(config.BasePath); err == nil {
				break
			}
			time.Sleep(time.Millisecond)
		}
	}
	if config.Origin == "early-exit" {
		os.Exit(94)
	}
	if err = w.Write(&relaywire.Ready{Port: 12345}); err != nil {
		os.Exit(95)
	}
	for {
		f, err = r.Read()
		if err == io.EOF {
			if err = w.Write(&relaywire.Final{}); err != nil {
				os.Exit(103)
			}
			os.Exit(0)
		}
		if err != nil {
			os.Exit(96)
		}
		switch v := f.(type) {
		case *relaywire.Playback:
			if err = w.Write(&relaywire.EngineResult{ID: v.ID, Handled: v.Unmatched}); err != nil {
				os.Exit(114)
			}
		case *relaywire.Open:
			if config.Origin == "detach6" {
				if err = w.Write(&relaywire.Fault{Invocation: v.Invocation, Cause: "trigger"}); err != nil {
					os.Exit(122)
				}
				continue
			}
			if config.Origin == "refusal6" {
				target := "/" + config.Prefix + "/" + v.Segment + "/late"
				raw := []byte("GET " + target + " HTTP/1.1\r\n\r\n")
				record, e := json.Marshal(map[string]any{"invocation": v.Invocation, "rule": "QL34", "status": 409, "raw_headers": raw, "request": map[string]any{"method": "GET", "target": target, "body": []byte{}}})
				if e != nil {
					os.Exit(119)
				}
				if err = w.Write(&relaywire.Refusal{Record: record}); err != nil {
					os.Exit(120)
				}
				continue
			}
			if config.Origin == "match" || config.Origin == "matchflood" {
				if err = w.Write(&relaywire.Match{ID: "m1", Invocation: v.Invocation, Request: json.RawMessage("{}")}); err != nil {
					os.Exit(113)
				}
				if config.Origin == "matchflood" {
					if err = w.Write(&relaywire.EngineResult{ID: "flood", Cause: strings.Repeat("x", 1<<20)}); err != nil {
						os.Exit(117)
					}
				}
				continue
			}
			if config.Origin == "exit" {
				os.Exit(97)
			}
			if config.Origin == "malformed" {
				if _, err = os.Stdout.Write([]byte{0, 0, 0, 1, '!'}); err != nil {
					os.Exit(104)
				}
				for {
					time.Sleep(time.Hour)
				}
			}
			if config.Origin == "oversized" {
				var b [4]byte
				binary.BigEndian.PutUint32(b[:], uint32(relaywire.FrameLimit(8)+1))
				if _, err = os.Stdout.Write(b[:]); err != nil {
					os.Exit(105)
				}
				os.Exit(0)
			}
			if err = w.Write(&relaywire.ExchangeOpen{Invocation: v.Invocation, Position: 1, OffsetNanoseconds: 2}); err != nil {
				os.Exit(98)
			}
		case *relaywire.Close:
			if config.Origin == "refusal6" {
				if err = w.Write(&relaywire.Closed{Invocation: v.Invocation, Segment: v.Segment, Window: v.Window}); err != nil {
					os.Exit(121)
				}
				continue
			}
			if config.Origin == "closefault" || config.Origin == "detach6" {
				if err = w.Write(&relaywire.Closed{Invocation: v.Invocation, Segment: v.Segment, Window: v.Window, Error: "test-secret"}); err != nil {
					os.Exit(118)
				}
				continue
			}
			if err = w.Write(&relaywire.EngineResult{ID: "close-started", Handled: true}); err != nil {
				os.Exit(106)
			}
			// Waiting for a parent-owned file proves Close cannot pass the barrier
			// before the deliberately delayed observation, without a timing sleep.
			if config.BasePath != "" {
				for {
					if _, err = os.Stat(config.BasePath); err == nil {
						break
					}
					time.Sleep(time.Millisecond)
				}
			}
			if err = w.Write(&relaywire.ExchangeClose{Invocation: v.Invocation, Position: 1, OffsetNanoseconds: 5}); err != nil {
				os.Exit(99)
			}
			e := &relaywire.Exchange{Invocation: v.Invocation, Position: 1, Class: "answered", Timing: json.RawMessage(`{"start":2,"end":5,"own":1}`), Attribution: json.RawMessage(`{}`), Request: json.RawMessage(`{"headers":{}}`), Response: json.RawMessage(`{"status":200}`)}
			if err = w.Write(e); err != nil {
				os.Exit(100)
			}
			if err = w.Write(&relaywire.Closed{Invocation: v.Invocation, Segment: v.Segment, Window: v.Window}); err != nil {
				os.Exit(101)
			}
		case *relaywire.Stop:
		}
	}
}

type relayMemory struct {
	mu              sync.Mutex
	raw, recorded   []relaywire.Frame
	refusalContexts []RelayRefusalContext
	observed        chan struct{}
}

func (s *relayMemory) Observe(f relaywire.Frame) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch f.(type) {
	case *relaywire.ExchangeOpen, *relaywire.ExchangeClose, *relaywire.Closed, *relaywire.Final, *relaywire.Match:
		return nil
	}
	s.raw = append(s.raw, f)
	switch f.(type) {
	case *relaywire.Exchange, *relaywire.EngineResult:
		s.recorded = append(s.recorded, f)
	}
	if s.observed != nil {
		close(s.observed)
		s.observed = nil
	}
	return nil
}
func (s *relayMemory) Refusal(f *relaywire.Refusal, context RelayRefusalContext) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recorded = append(s.recorded, f)
	s.refusalContexts = append(s.refusalContexts, context)
	return nil
}
func (s *relayMemory) Record(f relaywire.Frame) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recorded = append(s.recorded, f)
	return nil
}
func (s *relayMemory) Match(f *relaywire.Match) (*relaywire.Playback, error) {
	return &relaywire.Playback{ID: "wrong", Unmatched: true}, nil
}

type relayTestMask struct{}

func (relayTestMask) Token(string) string { return "pqlmasked00000001" }

func (relayTestMask) Frame(f relaywire.Frame) (relaywire.Frame, error) {
	b, err := json.Marshal(f)
	if err != nil {
		return nil, err
	}
	b = []byte(strings.ReplaceAll(string(b), "test-secret", "pqlmasked00000001"))
	switch f.(type) {
	case *relaywire.Refusal:
		var out relaywire.Refusal
		if err := json.Unmarshal(b, &out); err != nil {
			return nil, err
		}
		var record map[string]json.RawMessage
		if err := json.Unmarshal(out.Record, &record); err != nil {
			return nil, err
		}
		if data := record["request"]; len(data) > 0 && string(data) != "null" {
			var request map[string]json.RawMessage
			if err := json.Unmarshal(data, &request); err != nil {
				return nil, err
			}
			if data := request["body"]; len(data) > 0 {
				var body []byte
				if err := json.Unmarshal(data, &body); err != nil {
					return nil, err
				}
				masked, err := json.Marshal([]byte(strings.ReplaceAll(string(body), "test-secret", "pqlmasked00000001")))
				if err != nil {
					return nil, err
				}
				request["body"] = masked
			}
			data, err := json.Marshal(request)
			if err != nil {
				return nil, err
			}
			record["request"] = data
		}
		data, err := json.Marshal(record)
		out.Record = data
		return &out, err
	case *relaywire.Exchange:
		var out relaywire.Exchange
		err = json.Unmarshal(b, &out)
		return &out, err
	}
	return f, nil
}
func (relayTestMask) Headers(b []byte) ([]byte, error) {
	return []byte(strings.ReplaceAll(string(b), "test-secret", "pqlmasked00000001")), nil
}
func (relayTestMask) RecordedHeader(s string) (string, error) {
	return strings.ReplaceAll(s, "test-secret", "pqlmasked00000001"), nil
}
func (relayTestMask) Text(b []byte) []byte {
	text := strings.ReplaceAll(string(b), "test- \nsecret", "*************")
	return []byte(strings.ReplaceAll(text, "test-secret", "***********"))
}
func relayStub(t *testing.T) *CheckedRelay {
	t.Helper()
	w := workspace(t)
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	copy, err := w.StageLive(binary, true, filepath.Dir(binary))
	if err != nil {
		t.Fatal(err)
	}
	return &CheckedRelay{copy: copy, workspace: w}
}
func relayConfig(scenario string) relaywire.Config {
	return relaywire.Config{Prefix: "prefix", Origin: scenario, Bounds: relaywire.Bounds{ExchangeBytes: 8}}
}

const relayCleanupTimeout = 5 * time.Second

func requireGroupGone(t *testing.T, c *RelayClient) {
	t.Helper()
	deadline := time.Now().Add(relayCleanupTimeout)
	for {
		killErr := syscall.Kill(-c.process.Pid, 0)
		if errors.Is(killErr, syscall.ESRCH) {
			return
		}
		ended, err := throwaway.GroupEnded(c.process.Pid)
		if err == nil && ended {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("group still running: kill=%v ended=%v observation=%v", killErr, ended, err)
		}
		time.Sleep(time.Millisecond)
	}
}

func requireProcessEnded(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(relayCleanupTimeout)
	for {
		killErr := syscall.Kill(pid, 0)
		if errors.Is(killErr, syscall.ESRCH) {
			return
		}
		var state string
		var err error
		if runtime.GOOS == "linux" {
			var data []byte
			data, err = os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
			if err == nil {
				// The command name may itself contain spaces or parentheses.
				end := strings.LastIndexByte(string(data), ')')
				if end >= 0 {
					fields := strings.Fields(string(data[end+1:]))
					if len(fields) > 0 {
						state = fields[0]
					}
				}
				if state == "Z" || state == "X" {
					return
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("process %d still running: kill=%v state=%q observation=%v", pid, killErr, state, err)
		}
		time.Sleep(time.Millisecond)
	}
}

// relayTestBind bounds the wait for a test relay's ready line. With the gate's
// go test ./... running beside it on macOS, the bind took up to 705 ms on main
// and up to 809 ms on the live driver's branch, which also added a run that passed
// one second, so a one-second bound left too little margin. Production allows
// 10 s (StartRelay); 5 s keeps a failed bind quick while leaving margin.
const relayTestBind = 5 * time.Second

func startStub(t *testing.T, scenario string) (*RelayClient, *relayMemory) {
	t.Helper()
	sink := &relayMemory{}
	c, err := startRelay(context.Background(), relayStub(t), relayConfig(scenario), time.Now().Add(-time.Second), sink, relayTestMask{}, relayTestBind)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.Abort(); err != nil {
			t.Error(err)
		}
		requireGroupGone(t, c)
	})
	return c, sink
}
func TestRelayClientBarrierClockAndStop(t *testing.T) {
	checked := relayStub(t)
	gate := filepath.Join(t.TempDir(), "release")
	config := relayConfig("good")
	config.BasePath = gate
	sink := &relayMemory{observed: make(chan struct{})}
	seen := sink.observed
	clock := time.Now().Add(-time.Second)
	c, err := startRelay(context.Background(), checked, config, clock, sink, relayTestMask{}, relayTestBind)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.Abort(); err != nil {
			t.Error(err)
		}
	})
	if c.Port() != 12345 {
		t.Fatal(c.Port())
	}
	if err = c.Open(relaywire.Open{Invocation: "one", Segment: "segment"}, RelayRefusalContext{Key: refusalKey}); err != nil {
		t.Fatal(err)
	}
	closed := make(chan error, 1)
	go func() {
		closed <- c.Close(context.Background(), relaywire.Close{Invocation: "one", Segment: "segment"})
	}()
	<-seen
	select {
	case err = <-closed:
		t.Fatalf("barrier passed before exchange: %v", err)
	default:
	}
	if err = os.WriteFile(gate, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err = <-closed; err != nil {
		t.Fatal(err)
	}
	sink.mu.Lock()
	if len(sink.recorded) != 2 {
		t.Fatal(sink.recorded)
	}
	e, ok := sink.raw[1].(*relaywire.Exchange)
	if !ok {
		t.Fatal("not an exchange")
	}
	sink.mu.Unlock()
	var timing struct{ Start, End, Own int64 }
	if err = json.Unmarshal(e.Timing, &timing); err != nil {
		t.Fatal(err)
	}
	base := c.ReadyTime().Sub(clock)
	if timing.Start != 2 || timing.End != 5 || timing.Own != 1 {
		t.Fatal(timing, base)
	}
	facts, err := c.BudgetIntervals("one", clock).Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(facts.Outstanding) != 1 || facts.Outstanding[0].Start != base+2 || *facts.Outstanding[0].End != base+5 || facts.Calls != 1 {
		t.Fatal(facts)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	final, err := c.Stop(ctx)
	if err != nil || final == nil {
		t.Fatal(final, err)
	}
	requireGroupGone(t, c)
}
func TestRelayClientFaultRows(t *testing.T) {
	for _, scenario := range []string{"exit", "malformed", "oversized"} {
		t.Run(strings.ReplaceAll(scenario, "-", ""), func(t *testing.T) {
			// The same stub/config succeeds with only the injected fault removed.
			good, _ := startStub(t, "good")
			if err := good.Open(relaywire.Open{Invocation: "one", Segment: "s"}, RelayRefusalContext{Key: refusalKey}); err != nil {
				t.Fatal(err)
			}
			if err := good.Close(context.Background(), relaywire.Close{Invocation: "one", Segment: "s"}); err != nil {
				t.Fatal(err)
			}
			if _, err := good.Stop(context.Background()); err != nil {
				t.Fatal(err)
			}
			c, _ := startStub(t, scenario)
			if err := c.Open(relaywire.Open{Invocation: "one", Segment: "s"}, RelayRefusalContext{Key: refusalKey}); err != nil {
				t.Fatal(err)
			}
			<-c.done
			var fault *RelayFault
			if !errors.As(c.Err(), &fault) || !reflect.DeepEqual(fault.Running, []string{"one"}) {
				t.Fatalf("%#v", c.Err())
			}
			if scenario == "malformed" && !strings.Contains(fault.Err.Error(), "invalid relay object") {
				t.Fatal(fault.Err)
			}
			if scenario == "oversized" && !errors.Is(fault, relaywire.ErrFrameBound) {
				t.Fatal(fault.Err)
			}
			if err := c.Abort(); err != nil {
				t.Fatal(err)
			}
			requireGroupGone(t, c)
		})
	}
}
func TestRelayClientReadyAndChangedRows(t *testing.T) {
	good, _ := startStub(t, "good")
	if _, err := good.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"no-ready", "early-exit", "copy-changed"} {
		t.Run(strings.ReplaceAll(scenario, "-", ""), func(t *testing.T) {
			checked := relayStub(t)
			cause := "relay_bind"
			if scenario == "copy-changed" {
				cause = "copy_changed"
				if err := testexecfile.WriteFile(checked.copy.Path, []byte("changed"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			c, err := startRelay(context.Background(), checked, relayConfig(scenario), time.Now(), &relayMemory{}, relayTestMask{}, 30*time.Millisecond)
			var refusal *RelayRefusal
			if c != nil || !errors.As(err, &refusal) || refusal.Cause != cause {
				t.Fatal(c, err)
			}
		})
	}
}
func TestRelayClientCancelAndExitFunnel(t *testing.T) {
	for _, signal := range []bool{false, true} {
		t.Run(fmt.Sprint(signal), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			c, err := startRelay(ctx, relayStub(t), relayConfig("good"), time.Now(), &relayMemory{}, relayTestMask{}, relayTestBind)
			if err != nil {
				t.Fatal(err)
			}
			if signal {
				err = c.Abort()
			} else {
				cancel()
				<-c.ended
				err = c.Abort()
			}
			if err != nil {
				t.Fatal(err)
			}
			requireGroupGone(t, c)
		})
	}
}
func TestRelayBuildIdentity(t *testing.T) {
	a := &debug.BuildInfo{Main: debug.Module{Path: "example.invalid/module", Version: "v1"}, Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "abc"}, {Key: "vcs.modified", Value: "false"}}}
	if err := sameRelayBuild(a, a); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"vcs.revision", "vcs.modified", "-tags", "CGO_ENABLED", "GOOS", "GOARCH", "module", "version"} {
		t.Run(strings.ReplaceAll(key, "-", ""), func(t *testing.T) {
			b := *a
			b.Settings = append([]debug.BuildSetting(nil), a.Settings...)
			switch key {
			case "module":
				b.Main.Path = "different"
			case "version":
				b.Main.Version = "v2"
			default:
				b.Settings = append(b.Settings, debug.BuildSetting{Key: key, Value: "different"})
			}
			if err := sameRelayBuild(a, &b); err == nil {
				t.Fatal("mismatch accepted")
			}
		})
	}
	for _, key := range []string{"vcs.revision", "vcs.modified"} {
		b := *a
		b.Settings = nil
		for _, s := range a.Settings {
			if s.Key != key {
				b.Settings = append(b.Settings, s)
			}
		}
		if err := sameRelayBuild(&b, &b); err == nil {
			t.Fatal("missing required", key)
		}
	}
	b := *a
	b.Settings = []debug.BuildSetting{{Key: "vcs.revision", Value: "abc"}, {Key: "vcs.modified", Value: "true"}}
	if err := sameRelayBuild(&b, &b); err == nil {
		t.Fatal("modified release accepted")
	}
	b.Settings = append(b.Settings, debug.BuildSetting{Key: "-tags", Value: "scripted"})
	if err := sameRelayBuild(&b, &b); err != nil {
		t.Fatal(err)
	}
}
func relayBuild(t *testing.T, dir, tags string) string {
	t.Helper()
	path := filepath.Join(dir, "pql-relay")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GOTOOLCHAIN", "local")
	suitebuild.Build(t, "cmd/pql-relay", tags, path)
	return path
}
func TestRelayPreflightRows(t *testing.T) {
	dir := t.TempDir()
	relay := relayBuild(t, dir, "scripted")
	engine := filepath.Join(dir, "pql")
	if err := testexecfile.WriteFile(engine, nil, 0700); err != nil {
		t.Fatal(err)
	}
	own, err := buildinfo.ReadFile(relay)
	if err != nil {
		t.Fatal(err)
	}
	w := workspace(t)
	good, err := checkRelay(w, engine, own)
	if err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(good.copy.Path)
	if err != nil {
		t.Fatal(err)
	}
	if good.Digest() != sha256.Sum256(contents) {
		t.Fatal("wrong digest")
	}
	if changed, err := good.Changed(); changed || err != nil {
		t.Fatal(changed, err)
	}
	engineBuild := filepath.Join(t.TempDir(), "pql")
	suitebuild.Build(t, "cmd/pql", "scripted", engineBuild)
	engineInfo, err := buildinfo.ReadFile(engineBuild)
	if err != nil {
		t.Fatal(err)
	}
	if err := sameRelayBuild(engineInfo, own); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []os.FileMode{0720, 0702} {
		t.Run(map[os.FileMode]string{0720: "group", 0702: "other"}[mode], func(t *testing.T) {
			if err := os.Chmod(relay, mode); err != nil {
				t.Fatal(err)
			}
			_, err := checkRelay(w, engine, own)
			requireUnusable(t, err, "permissions")
			if err := os.Chmod(relay, 0700); err != nil {
				t.Fatal(err)
			}
			if _, err := checkRelay(w, engine, own); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(dir, mode); err != nil {
				t.Fatal(err)
			}
			_, err = checkRelay(w, engine, own)
			requireUnusable(t, err, "permissions")
			if err := os.Chmod(dir, 0700); err != nil {
				t.Fatal(err)
			}
		})
	}
	if err := os.Rename(relay, relay+"-saved"); err != nil {
		t.Fatal(err)
	}
	_, err = checkRelay(w, engine, own)
	requireUnusable(t, err, "")
	if err := os.Symlink(relay+"-saved", relay); err != nil {
		t.Fatal(err)
	}
	_, err = checkRelay(w, engine, own)
	requireUnusable(t, err, "file type")
	if err := os.Remove(relay); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(relay+"-saved", relay); err != nil {
		t.Fatal(err)
	}
	if _, err = checkRelay(w, engine, own); err != nil {
		t.Fatal(err)
	}
	t.Run("foreignowner", func(t *testing.T) {
		t.Skip("changing ownership to another uid requires privileges; launcher refuses root")
	})
	link := filepath.Join(t.TempDir(), "engine")
	if err := os.Symlink(engine, link); err != nil {
		t.Fatal(err)
	}
	if _, err := checkRelay(w, link, own); err != nil {
		t.Fatal(err)
	}
	otherDir := t.TempDir()
	other := relayBuild(t, otherDir, "scripted,otherbuild")
	different, err := buildinfo.ReadFile(other)
	if err != nil {
		t.Fatal(err)
	}
	_, err = checkRelay(w, engine, different)
	requireUnusable(t, err, "setting mismatch")
	if err := testexecfile.WriteFile(good.copy.Path, []byte("changed"), 0700); err != nil {
		t.Fatal(err)
	}
	if changed, err := good.Changed(); !changed || err != nil {
		t.Fatal(changed, err)
	}
}
func requireUnusable(t *testing.T, err error, detail string) {
	t.Helper()
	var refusal *RelayRefusal
	if !errors.As(err, &refusal) || refusal.Cause != "relay_unusable" || !strings.Contains(refusal.Err.Error(), detail) {
		t.Fatal(err)
	}
}

func TestBudgetOwnInsideOutstanding(t *testing.T) {
	for _, own := range []bool{false, true} {
		f := RelayFacts{Outstanding: []Interval{{Start: time.Second, End: duration(5 * time.Second)}}}
		if own {
			f.Own = []Interval{{Start: 2 * time.Second, End: duration(3 * time.Second)}}
		}
		got, err := (Budget{Duration: time.Second, MaxCalls: 1}).Measure(6*time.Second, f, true)
		if err != nil || got.Deadline != 5*time.Second {
			t.Fatal(own, got, err)
		}
	}
}

func TestRelayReleaseSeamAndEOF(t *testing.T) {
	dir := t.TempDir()
	path := relayBuild(t, dir, "")
	w := workspace(t)
	copy, err := w.StageLive(path, true, dir)
	if err != nil {
		t.Fatal(err)
	}
	checked := &CheckedRelay{copy: copy, workspace: w}
	config := relaywire.Config{Mode: "live", Origin: "https://example.invalid", BasePath: "/", Prefix: strings.Repeat("a", 32), Bounds: relaywire.Bounds{ExchangeBytes: 8, ExchangeNanoseconds: int64(time.Second), MaxHeaderBytes: 65536}}
	c, err := startRelay(context.Background(), checked, config, time.Now(), &relayMemory{}, relayTestMask{}, relayTestBind)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.Abort(); err != nil {
			t.Error(err)
		}
	})
	// No final is produced until input closes, even after stop.
	if err = c.stopInput(); err != nil {
		t.Fatal(err)
	}
	<-c.done
	if c.Err() != nil || c.final == nil {
		t.Fatal(c.Err(), c.final)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		ended, err := throwaway.GroupEnded(c.process.Pid)
		if err != nil {
			t.Fatal(err)
		}
		if ended {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("EOF did not end relay")
		}
		time.Sleep(time.Millisecond)
	}
	if err = c.Abort(); err != nil {
		t.Fatal(err)
	}
	requireGroupGone(t, c)
	config.Seams = json.RawMessage(`{"relay-stop":"1"}`)
	refused, err := startRelay(context.Background(), checked, config, time.Now(), &relayMemory{}, relayTestMask{}, relayTestBind)
	var refusal *RelayRefusal
	if refused != nil || !errors.As(err, &refusal) || refusal.Cause != "relay_bind" || !strings.Contains(refusal.Err.Error(), "release relay refuses seams") {
		t.Fatal(refused, err)
	}

	scriptedDir := t.TempDir()
	scriptedPath := relayBuild(t, scriptedDir, "scripted")
	scriptedCopy, err := w.StageLive(scriptedPath, true, scriptedDir)
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := startRelay(context.Background(), &CheckedRelay{copy: scriptedCopy, workspace: w}, config, time.Now(), &relayMemory{}, relayTestMask{}, relayTestBind)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accepted.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestRelayClientStderrBoundAndMask(t *testing.T) {
	c, _ := startStub(t, "stderr")
	if _, err := c.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	head := c.Stderr()
	if len(head) != 1<<20 || !strings.HasPrefix(string(head), "***********xxx") || strings.Contains(string(head), "test-secret") {
		t.Fatalf("stderr head length %d", len(head))
	}
}
func TestRelayRetryAfterFacts(t *testing.T) {
	clock := time.Now()
	c := &RelayClient{clock: clock, facts: map[string]RelayFacts{}}
	for _, class := range []string{"answered", "remote-failed", "injected", "foreign"} {
		e := &relaywire.Exchange{Invocation: class, Class: class, Timing: json.RawMessage(`{"end":100}`), Response: json.RawMessage(`{"headers":{"Retry-After":["120"]}}`)}
		if err := c.exchangeFacts(e); err != nil {
			t.Fatal(err)
		}
		f, err := c.BudgetIntervals(class, clock).Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		switch class {
		case "answered":
			if f.Calls != 1 || len(f.RetryAfter) != 1 || f.RetryAfter[0].Duration != 0 || f.RemoteFailed {
				t.Fatal(f)
			}
		case "remote-failed":
			if f.Calls != 1 || len(f.RetryAfter) != 1 || f.RetryAfter[0] != (Delay{100, time.Minute}) || !f.RemoteFailed {
				t.Fatal(f)
			}
		case "injected":
			if f.Calls != 0 || f.InjectedRetryAfter == nil || *f.InjectedRetryAfter != (Delay{100, time.Minute}) {
				t.Fatal(f)
			}
		case "foreign":
			if f.Calls != 0 || len(f.RetryAfter) != 0 || f.InjectedRetryAfter != nil {
				t.Fatal(f)
			}
		}
	}
}

func TestRelayCancelledStop(t *testing.T) {
	c, _ := startStub(t, "good")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := c.Stop(ctx)
	var end *RelayEnd
	if !errors.As(err, &end) {
		t.Fatalf("caller stop: %T %v", err, err)
	}
}

type abortRelaySink struct {
	relayMemory
	c        *RelayClient
	returned chan error
	// resultOnly makes the sink abort only on an EngineResult frame.
	resultOnly bool
}

func (s *abortRelaySink) Observe(f relaywire.Frame) error {
	_, result := f.(*relaywire.EngineResult)
	if s.c != nil && (result || !s.resultOnly) {
		err := s.c.Abort()
		select {
		case s.returned <- err:
		default:
		}
	}
	return nil
}
func TestRelayAbortFromSink(t *testing.T) {
	// Abort on the EngineResult that Close produces: the interval the stub
	// emits on Open can arrive first, and aborting then would race the Close.
	sink := &abortRelaySink{returned: make(chan error, 1), resultOnly: true}
	c, err := startRelay(context.Background(), relayStub(t), relayConfig("good"), time.Now(), sink, relayTestMask{}, relayTestBind)
	if err != nil {
		t.Fatal(err)
	}
	sink.c = c
	if err := c.Open(relaywire.Open{Invocation: "one"}, RelayRefusalContext{Key: refusalKey}); err != nil {
		t.Fatal(err)
	}
	// The stub emits an interval on Open; Close emits the observed EngineResult.
	if err := c.send(&relaywire.Close{Invocation: "one"}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-sink.returned:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("callback Abort blocked")
	}
	if err := c.Abort(); err != nil {
		t.Fatal(err)
	}
	requireGroupGone(t, c)
}

func TestRelayCancelledClose(t *testing.T) {
	c, _ := startStub(t, "good")
	if err := c.Open(relaywire.Open{Invocation: "one"}, RelayRefusalContext{Key: refusalKey}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := c.Close(ctx, relaywire.Close{Invocation: "one"})
	var end *RelayEnd
	if !errors.As(err, &end) {
		t.Fatalf("caller close: %T %v", err, err)
	}
}

func TestRelayDeclaredRawHeaderFinalPass(t *testing.T) {
	config := relayConfig("good")
	config.Credentials = []relaywire.Credential{{Location: "header", Name: "X-Api-Key"}}
	sink := &relayMemory{}
	c, err := startRelay(context.Background(), relayStub(t), config, time.Now(), sink, relayTestMask{}, relayTestBind)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := c.Abort(); err != nil {
			t.Error(err)
		}
	}()
	if err := c.dispatch(refusalFixture(t, "", "GET", "/private", []string{"X-Api-Key: unknown", "Other: private"})); err != nil {
		t.Fatal(err)
	}
	line := finalTestRefusal(sink, 0, relayTestMask{}, "x-api-key").Record
	assertRefusalSchema(t, line)
	var got struct{ Request relayRefusalRequest }
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Request.Headers, [][2]string{{"X-Api-Key", "pqlmasked00000002"}, {"Other", "pqlheader"}}) {
		t.Fatal("declared header not masked")
	}
}

func TestSteeringCallDeadlineKeepsRelay(t *testing.T) {
	c, _ := startStub(t, "good")
	if err := c.Open(relaywire.Open{Invocation: "one"}, RelayRefusalContext{Key: refusalKey}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	err := c.CloseCall(ctx, relaywire.Close{Invocation: "one"})
	if !errors.Is(err, context.DeadlineExceeded) || c.Err() != nil {
		t.Fatalf("call deadline ended relay: close=%v relay=%v", err, c.Err())
	}
	if err := c.Close(context.Background(), relaywire.Close{Invocation: "one"}); err != nil {
		t.Fatalf("late report barrier unavailable: %v", err)
	}
}

func TestSteeringCallBarrierKeepsLateReport(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "release")
	config := relayConfig("good")
	config.BasePath = gate
	sink := &relayMemory{observed: make(chan struct{})}
	seen := sink.observed
	c, err := startRelay(context.Background(), relayStub(t), config, time.Now(), sink, relayTestMask{}, relayTestBind)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.Abort(); err != nil {
			t.Error(err)
		}
	})
	if err := c.Open(relaywire.Open{Invocation: "one", Segment: "segment"}, RelayRefusalContext{Key: refusalKey}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- c.CloseCall(ctx, relaywire.Close{Invocation: "one", Segment: "segment"}) }()
	<-seen
	c.mu.Lock()
	ack := c.barriers[relayWindow{"one", "segment", ""}]
	c.mu.Unlock()
	cancel()
	err = <-result
	// Publish the late report even on failure so the helper can finish normally.
	if writeErr := os.WriteFile(gate, nil, 0600); writeErr != nil {
		t.Fatal(writeErr)
	}
	if !errors.Is(err, context.Canceled) || c.Err() != nil {
		t.Fatalf("pending call deadline ended relay: close=%v relay=%v", err, c.Err())
	}
	select {
	case <-ack:
	case <-time.After(5 * time.Second):
		t.Fatal("late close acknowledgement missing")
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.recorded) != 2 {
		t.Fatalf("late exchange not retained: %d records", len(sink.recorded))
	}
}
