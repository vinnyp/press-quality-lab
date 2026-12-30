package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func claudeGroupSignal(pid int, signal syscall.Signal, kill func(int, syscall.Signal) error) error {
	err := kill(-pid, signal)
	if errors.Is(err, syscall.ESRCH) || errors.Is(err, syscall.EPERM) {
		return nil
	}
	return err
}

func TestClaudeGroupSignal(t *testing.T) {
	for _, fault := range []error{nil, syscall.ESRCH, syscall.EPERM} {
		if err := claudeGroupSignal(123, syscall.SIGKILL, func(pid int, signal syscall.Signal) error {
			if pid != -123 || signal != syscall.SIGKILL {
				t.Fatal("wrong group signal")
			}
			return fault
		}); err != nil {
			t.Fatalf("ending group refused: %v", err)
		}
	}
	if err := claudeGroupSignal(123, syscall.SIGTERM, func(int, syscall.Signal) error { return syscall.EINVAL }); !errors.Is(err, syscall.EINVAL) {
		t.Fatal("unexpected signal error lost")
	}
}

func TestClaudeGroupEnd(t *testing.T) {
	calls := 0
	kill := func(int, syscall.Signal) error { calls++; return syscall.EPERM }
	ended := func(int) (bool, error) { return calls == 2, nil }
	if err := claudeEndGroupWith(123, time.Second, kill, ended); err != nil || calls != 2 {
		t.Fatalf("kill not repeated: %v calls=%d", err, calls)
	}
	calls = 0
	if err := claudeEndGroupWith(123, 0, kill, func(int) (bool, error) { return false, nil }); err == nil || err.Error() != "process group survived" {
		t.Fatalf("live group accepted: %v", err)
	}
	if calls != 0 {
		t.Fatal("signal after bound")
	}
	if err := claudeEndGroupWith(123, time.Second, kill, func(int) (bool, error) { return true, nil }); err != nil || calls != 0 {
		t.Fatal("ended group signalled")
	}
}

type claudeBounds struct{ Launch, Close, Watch, Term time.Duration }

func claudeDefaultBounds() claudeBounds {
	return claudeBounds{30 * time.Second, 10 * time.Second, 5 * time.Second, 2 * time.Second}
}

type claudeReport struct {
	Version, SHA256                                              string
	Rows                                                         []steering.IsolationRow
	Count, PID, ExitCode                                         int
	Signal                                                       string
	EndDuration                                                  time.Duration
	Killed, StillRunning, Reconnected, RemoteSettings, GroupGone bool
	HelperSameGroup, HelperLeft, StderrTruncated                 bool
	StdoutTruncated                                              bool
	ConnectionsAfterKill                                         int
	Service                                                      string
	ConfigEntries                                                []string
	TokenEchoed                                                  bool `json:"token_echoed"`
	TokenChannels                                                []string
	DeliveredSettings                                            []claudeSetting
}
type claudeSettingMember struct {
	Name    string
	Members []string
}
type claudeSetting struct {
	File    string
	Size    int64
	State   string
	Members []string
	Objects []claudeSettingMember
}

func claudeDeliveredSettings(directory, credential, token string) ([]claudeSetting, error) {
	var settings []claudeSetting
	safe := regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)
	secrets := livemask.New([]livemask.Credential{{Value: credential, Secret: true}, {Value: token, Secret: true}}, nil)
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return errors.New("settings walk failed")
		}
		if entry.IsDir() || (entry.Name() != "remote-settings.json" && entry.Name() != "policy-limits.json") {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return errors.New("settings stat failed")
		}
		row := claudeSetting{File: entry.Name(), Size: info.Size(), State: "not_an_object"}
		if !info.Mode().IsRegular() {
			settings = append(settings, row)
			return nil
		}
		file, err := os.Open(path)
		if err != nil {
			return errors.New("settings open failed")
		}
		raw, readErr := io.ReadAll(io.LimitReader(file, 1048576))
		if errors.Join(readErr, file.Close()) != nil {
			return errors.New("settings read failed")
		}
		var object map[string]json.RawMessage
		if info.Size() <= 1048576 && json.Unmarshal(raw, &object) == nil && object != nil {
			row.State = "object"
			remaining := 64
			name := func(key string) string {
				if !safe.MatchString(key) || secrets.ContainsCredential(key) {
					return "other"
				}
				return key
			}
			keys := func(object map[string]json.RawMessage) []string {
				var names []string
				for key := range object {
					names = append(names, key)
				}
				sort.Strings(names)
				return names
			}
			for _, key := range keys(object) {
				if remaining == 0 {
					break
				}
				remaining--
				row.Members = append(row.Members, name(key))
				var child map[string]json.RawMessage
				if json.Unmarshal(object[key], &child) == nil && child != nil {
					member := claudeSettingMember{Name: name(key)}
					for _, key := range keys(child) {
						if remaining == 0 {
							break
						}
						remaining--
						member.Members = append(member.Members, name(key))
					}
					row.Objects = append(row.Objects, member)
				}
			}
		}
		settings = append(settings, row)
		return nil
	})
	return settings, err
}

type claudeInputs struct {
	Executable, Credential, Scenario, Counter, Raw string
	Helper, Subject                                string
	PolicyRoot                                     string
	Prepare                                        func(root string) error
	Bounds                                         claudeBounds
	BeforeLaunch                                   func(copy string) error
}

const (
	claudeVersionCapture  = 4096
	claudeControlCapture  = 67108864
	claudeRetainedCapture = 1048576
)

// claudeCapture scans every byte and retains bounded diagnostics separately from
// requested control replies without blocking its writer.
type claudeCapture struct {
	mu                sync.Mutex
	masker            *livemask.Masker
	tokenMasker       *livemask.Masker
	tokenHit          bool
	pending, tail     []byte
	lines             chan []byte
	hit, overflow     bool
	limit             int
	stderr, truncated bool
	requests          map[string]string
	replies           map[string][]byte
	active            string
	retained          []byte
}

func newClaudeCapture(credential string, limit int) *claudeCapture {
	return &claudeCapture{masker: livemask.New([]livemask.Credential{{Value: credential, Secret: true}}, nil), lines: make(chan []byte, 32), limit: limit, requests: map[string]string{}, replies: map[string][]byte{}}
}
func (c *claudeCapture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := len(p)
	if c.limit == claudeVersionCapture && len(c.tail)+n > claudeVersionCapture {
		c.overflow = true
	}
	// Retain enough overlap to scan an encoded credential across write boundaries.
	combined := append(append([]byte(nil), c.tail...), p...)
	if c.masker.ContainsCredential(string(combined)) {
		c.hit = true
	}
	if c.tokenMasker != nil && c.tokenMasker.ContainsCredential(string(combined)) {
		c.tokenHit = true
	}
	keep := 65536
	if len(combined) > keep {
		combined = combined[len(combined)-keep:]
	}
	c.tail = append(c.tail[:0], combined...)
	if c.stderr {
		c.retain(p)
		return n, nil
	}
	for len(p) > 0 {
		part, rest, found := bytes.Cut(p, []byte{'\n'})
		if len(c.pending)+len(part) > c.limit {
			c.overflow = true
			c.pending = nil
		} else {
			c.pending = append(c.pending, part...)
		}
		if found {
			if !c.overflow {
				line := append([]byte(nil), c.pending...)
				var kind struct {
					Type     string
					Response struct {
						ID string `json:"request_id"`
					}
				}
				control := json.Unmarshal(line, &kind) == nil && kind.Type == "control_response"
				if c.limit != claudeVersionCapture && !control {
					c.retain(append(line, '\n'))
				} else {
					if c.limit != claudeVersionCapture {
						subtype, known := c.requests[kind.Response.ID]
						if known {
							c.replies[subtype+".json"] = line
						}
						if !known || kind.Response.ID != c.active {
							c.pending = nil
							p = rest
							continue
						}
					}
					select {
					case c.lines <- line:
					default:
						if c.limit == claudeVersionCapture {
							c.overflow = true
						}
					}
				}
			}
			c.pending = nil
			p = rest
		} else {
			break
		}
	}
	return n, nil
}
func (c *claudeCapture) retain(p []byte) {
	room := claudeRetainedCapture - len(c.retained)
	if len(p) > room {
		c.truncated = true
		p = p[:room]
	}
	c.retained = append(c.retained, p...)
}

type claudeCaptureSnapshot struct {
	hit, overflow, tokenHit, truncated bool
	tail, retained                     []byte
	replies                            map[string][]byte
}

func (c *claudeCapture) snapshot() claudeCaptureSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := claudeCaptureSnapshot{hit: c.hit, overflow: c.overflow, tokenHit: c.tokenHit, truncated: c.truncated, tail: bytes.Clone(c.tail), retained: bytes.Clone(c.retained), replies: map[string][]byte{}}
	if !c.stderr {
		room := claudeRetainedCapture - len(out.retained)
		pending := c.pending
		if len(pending) > room {
			out.truncated = true
			pending = pending[:room]
		}
		out.retained = append(out.retained, pending...)
	}
	for name, raw := range c.replies {
		out.replies[name] = bytes.Clone(raw)
	}
	return out
}
func (c *claudeCapture) state() (bool, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hit, c.overflow
}
func claudeMaskJSON(value any, masker *livemask.Masker) any {
	switch value := value.(type) {
	case string:
		return masker.Live(value)
	case json.Number:
		masked := masker.Live(string(value))
		if masked != string(value) {
			return masked
		}
		return value
	case []any:
		for i := range value {
			value[i] = claudeMaskJSON(value[i], masker)
		}
		return value
	case map[string]any:
		masked := make(map[string]any, len(value))
		for key, item := range value {
			masked[masker.Live(key)] = claudeMaskJSON(item, masker)
		}
		return masked
	default:
		return value
	}
}
func claudeRandom() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
func claudeRawDirectory(directory string) error {
	if directory == "" {
		return nil
	}
	if !filepath.IsAbs(directory) {
		return errors.New("raw directory must be absolute")
	}
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return errors.New("raw directory unavailable")
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return errors.New("raw directory unavailable")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		return err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(root, resolved)
	if err != nil {
		return err
	}
	if relative == "." || relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return errors.New("raw directory inside repository")
	}
	entries, err := os.ReadDir(resolved)
	if err != nil {
		return errors.New("raw directory unavailable")
	}
	if len(entries) != 0 {
		return errors.New("raw directory not empty")
	}
	return nil
}
func claudeCount(path string) (count int, err error) {
	if !filepath.IsAbs(path) {
		return 0, errors.New("counter must be absolute")
	}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, errors.New("counter unreadable")
	}
	if err == nil {
		value := strings.TrimSpace(string(raw))
		count, err = strconv.Atoi(value)
		if err != nil || count < 0 || count > 5 || strconv.Itoa(count) != value {
			return 0, errors.New("counter malformed")
		}
	}
	if count >= 5 {
		return 0, errors.New("counter exhausted")
	}
	count++
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return 0, errors.New("counter unwritable")
	}
	_, writeErr := fmt.Fprintf(file, "%d\n", count)
	err = errors.Join(writeErr, file.Sync(), file.Close())
	if err != nil {
		return 0, errors.New("counter write failed")
	}
	return count, nil
}
func claudeCheckAncestors(work string) error {
	resolved, err := filepath.EvalSymlinks(work)
	if err != nil {
		return errors.New("working directory resolution failed")
	}
	for _, chain := range []string{work, resolved} {
		for path := chain; ; path = filepath.Dir(path) {
			for _, name := range []string{"CLAUDE.md", "AGENTS.md", ".claude"} {
				_, err := os.Lstat(filepath.Join(path, name))
				if err == nil || !errors.Is(err, os.ErrNotExist) {
					return errors.New("instruction entry in working directory ancestry")
				}
			}
			if filepath.Dir(path) == path {
				break
			}
		}
	}
	return nil
}

type claudeLauncher struct{}

func (claudeLauncher) StartInDirectory(path, dir string, args, environment []string, files []*os.File) (*os.Process, error) {
	return os.StartProcess(path, args, &os.ProcAttr{Dir: dir, Env: environment, Files: files, Sys: &syscall.SysProcAttr{Setsid: true}})
}
func claudeSubject(workspace *throwaway.Workspace, executable string) (*gateway.Server, error) {
	copied, err := workspace.StageLive(executable, true, filepath.Dir(executable))
	if err != nil {
		return nil, err
	}
	home, err := workspace.LiveHome("")
	if err != nil {
		return nil, err
	}
	return gateway.StartServer(mcp.Options{Workspace: workspace, Copy: copied, Args: []string{"mcp"}, Launcher: claudeLauncher{}, Environment: []string{"HOME=" + home, "PATH=/usr/bin:/bin", "LIVE_SUBJECT_STEERING={}"}, Revision: "2025-11-25", Budget: func(elapsed time.Duration) (mcp.Timing, error) {
		return mcp.Timing{Elapsed: elapsed, Deadline: 10 * time.Second, Ceiling: 10 * time.Second, OverBudget: elapsed >= 10*time.Second}, nil
	}}, gateway.ServerConfig{FrameBytes: 2097152, ResultBytes: 1048576, MaxResultSizeChars: 65536, CallBound: 30 * time.Second, Forwarded: map[string]int{}, RefusalText: "unavailable", SubjectGoneText: "gone", PastBoundText: "bound", ResultTooLargeText: "large", SubjectFaultedText: "faulted", MethodNotFoundText: "method", InvalidRequestText: "invalid", ServerInfo: json.RawMessage(`{"name":"service","version":"1"}`), Masker: livemask.New(nil, nil)})
}

type claudeProcess struct{ pid, group int }

func claudeHelpers(socket string, child int, helperOnly bool, roots ...string) ([]claudeProcess, error) {
	listing, err := exec.Command("ps", "-axww", "-o", "pid=,pgid=,args=").Output()
	if err != nil {
		return nil, errors.New("helper lookup failed")
	}
	var found []claudeProcess
	for _, line := range strings.Split(string(listing), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, e1 := strconv.Atoi(fields[0])
		group, e2 := strconv.Atoi(fields[1])
		if e1 != nil || e2 != nil {
			return nil, errors.New("helper process listing malformed")
		}
		if pid == os.Getpid() || pid == child {
			continue
		}
		socketArg, helperArg := false, false
		for _, arg := range fields[2:] {
			socketArg = socketArg || arg == socket
			helperArg = helperArg || arg == "__pql_gateway"
		}
		rootArg := false
		for _, root := range roots {
			rootArg = rootArg || strings.Contains(strings.Join(fields[2:], " "), root)
		}
		if socketArg && (!helperOnly || helperArg) || !helperOnly && rootArg {
			found = append(found, claudeProcess{pid, group})
		}
	}
	return found, nil
}

// claudeEndGroup checks before signalling and repeats until the bounded end check holds.
func claudeEndGroup(pid int, bound time.Duration) error {
	return claudeEndGroupWith(pid, bound, syscall.Kill, throwaway.GroupEnded)
}
func claudeEndGroupWith(pid int, bound time.Duration, kill func(int, syscall.Signal) error, ended func(int) (bool, error)) error {
	until := time.Now().Add(bound)
	for {
		gone, err := ended(pid)
		if err != nil {
			return errors.New("group check failed")
		}
		if gone {
			return nil
		}
		if !time.Now().Before(until) {
			return errors.New("process group survived")
		}
		if err := claudeGroupSignal(pid, syscall.SIGKILL, kill); err != nil {
			return errors.New("group kill failed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
func claudeVersion(executable string, environment []string, credential string) (value string, err error) {
	versionOut, versionErr := newClaudeCapture(credential, claudeVersionCapture), newClaudeCapture(credential, claudeVersionCapture)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	version := exec.CommandContext(ctx, executable, "--version")
	version.Env = environment
	version.Stdout = versionOut
	version.Stderr = versionErr
	version.WaitDelay = time.Second
	version.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	var cleanupMu sync.Mutex
	ended := false
	cleanup := func() error {
		cleanupMu.Lock()
		defer cleanupMu.Unlock()
		if ended {
			return nil
		}
		cleanupErr := claudeEndGroup(version.Process.Pid, 2*time.Second)
		if cleanupErr == nil {
			ended = true
		}
		return cleanupErr
	}
	version.Cancel = cleanup
	if e := version.Start(); e != nil {
		return "", errors.New("version start failed")
	}
	defer func() { err = errors.Join(err, cleanup()) }()

	if e := version.Wait(); e != nil {
		return "", errors.New("version failed")
	}
	outSnapshot, errSnapshot := versionOut.snapshot(), versionErr.snapshot()
	if outSnapshot.hit || outSnapshot.overflow {
		return "", errors.New("version stdout refused")
	}
	if errSnapshot.hit || errSnapshot.overflow {
		return "", errors.New("version stderr refused")
	}
	if len(outSnapshot.tail)+len(errSnapshot.tail) > claudeVersionCapture {
		return "", errors.New("version output exceeded bound")
	}
	select {
	case line := <-versionOut.lines:
		if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+ \(Claude Code\)$`).Match(line) {
			return "", errors.New("version line malformed")
		}
		value = string(line)
	default:
		return "", errors.New("version line missing")
	}
	return value, nil
}

// runClaudeCompatibility performs one counted launch, with no prompt or model
// request. All returned text is locally selected metadata, never reply values.
func runClaudeCompatibility(in claudeInputs) (report claudeReport, err error) {
	switch in.Scenario {
	case "close_input", "kill_helper", "term":
	default:
		return report, errors.New("unknown scenario")
	}
	if strings.ContainsAny(in.Credential, "\"\\<>&") || strings.IndexFunc(in.Credential, func(r rune) bool { return r < 0x20 || r == 0x2028 || r == 0x2029 }) >= 0 {
		return report, errors.New("credential requires JSON escaping")
	}
	if in.Credential == "" {
		return report, errors.New("credential missing")
	}
	current, e := user.Current()
	if e != nil {
		return report, errors.New("policy user unavailable")
	}
	policyRoot := in.PolicyRoot
	if policyRoot == "" {
		policyRoot = "/"
	}
	present, _, e := throwaway.ClaudeManagedPolicy(runtime.GOOS, policyRoot, current.Username)
	if e != nil || present {
		return report, errors.New("managed policy present or unreadable")
	}
	if e = claudeRawDirectory(in.Raw); e != nil {
		return report, e
	}
	root, e := os.MkdirTemp("", "pql-compat-")
	if e != nil {
		return report, e
	}
	defer func() { err = errors.Join(err, os.RemoveAll(root)) }()
	workspace, e := throwaway.BeginAt(filepath.Join(root, "workspace"))
	if e != nil {
		return report, e
	}
	defer func() { err = errors.Join(err, workspace.Remove()) }()
	copied, _, e := workspace.StageClaude(in.Executable)
	if e != nil {
		return report, errors.New("Claude copy failed")
	}
	report.SHA256 = fmt.Sprintf("%x", copied.Sum)
	if in.Prepare != nil {
		if e = in.Prepare(root); e != nil {
			return report, e
		}
	}
	for _, name := range []string{"home", "config", "work"} {
		if e = os.Mkdir(filepath.Join(root, name), 0700); e != nil {
			return report, e
		}
	}
	work, config := filepath.Join(root, "work"), filepath.Join(root, "config")
	if e = claudeCheckAncestors(work); e != nil {
		return report, e
	}
	versionHome := filepath.Join(root, "version")
	if e = os.Mkdir(versionHome, 0700); e != nil {
		return report, e
	}
	versionEnv, e := steering.VersionEnvironment(versionHome)
	if e != nil {
		return report, e
	}
	report.Version, e = claudeVersion(copied.Path, versionEnv, in.Credential)
	if e != nil {
		return report, e
	}
	server, e := claudeSubject(workspace, in.Subject)
	if e != nil {
		return report, errors.New("synthetic subject failed")
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	var tools []struct{ Name string }
	if e = json.Unmarshal(server.CanonicalTools(), &tools); e != nil {
		return report, e
	}
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name)
	}
	var instructions any
	if raw := server.Instructions(); len(raw) > 0 {
		if e = json.Unmarshal(raw, &instructions); e != nil {
			return report, e
		}
	}

	token, e := claudeRandom()
	if e != nil {
		return report, e
	}
	info, e := buildinfo.ReadFile(in.Helper)
	if e != nil {
		return report, e
	}
	identity, e := gatewaywire.BuildIdentity(info)
	if e != nil {
		return report, e
	}
	listener, e := gateway.Listen("", gateway.Config{Token: token, BuildID: identity, Version: 1, FrameBytes: 2097152, AcceptTimeout: in.Bounds.Launch, HelloTimeout: in.Bounds.Launch})
	if e != nil {
		return report, e
	}
	closeListener := sync.OnceValue(listener.Close)
	defer func() { err = errors.Join(err, closeListener()) }()
	if in.BeforeLaunch != nil {
		if e = in.BeforeLaunch(copied.Path); e != nil {
			return report, e
		}
	}
	changed, e := copied.Changed()
	if e != nil || changed {
		return report, errors.New("Claude copy changed")
	}
	report.Count, e = claudeCount(in.Counter)
	if e != nil {
		return report, e
	}
	stdout, stderr := newClaudeCapture(in.Credential, claudeControlCapture), newClaudeCapture(in.Credential, claudeControlCapture)
	stderr.stderr = true
	for _, capture := range []*claudeCapture{stdout, stderr} {
		capture.tokenMasker = livemask.New([]livemask.Credential{{Value: token, Secret: true}}, nil)
	}
	resolvedRoot, e := filepath.EvalSymlinks(root)
	if e != nil {
		return report, errors.New("private directory resolution failed")
	}
	baseline, e := claudeHelpers(listener.Path(), 0, false, root, resolvedRoot)
	if e != nil {
		return report, e
	}
	cleanupProcesses := func() ([]claudeProcess, error) {
		found, lookupErr := claudeHelpers(listener.Path(), report.PID, false, root, resolvedRoot)
		var fresh []claudeProcess
		for _, process := range found {
			old := false
			for _, prior := range baseline {
				old = old || prior.pid == process.pid
			}
			if !old {
				fresh = append(fresh, process)
			}
		}
		return fresh, lookupErr
	}
	started := time.Now()
	hello := make(chan struct{})
	driver := newSteeringClaude(store.ClaudeCodeCopy{Path: copied.Path, Digest: report.SHA256}, "claude-sonnet-5-5", in.Helper, []string{"__pql_gateway"}, in.Credential, "CLAUDE_CODE_OAUTH_TOKEN", workspace, 1200*time.Second)
	var settingsMu sync.Mutex
	var delivered []claudeSetting
	driver.streamObserve = func(channel string, raw []byte) {
		driver.mu.Lock()
		trial := driver.trial
		driver.mu.Unlock()
		var message struct{ Type string }
		control := channel == "stdout" && json.Unmarshal(raw, &message) == nil && message.Type == "control_response"
		if trial != nil && control {
			settings, settingsErr := claudeDeliveredSettings(trial.Config, in.Credential, token)
			if settingsErr == nil {
				settingsMu.Lock()
				delivered = settings
				settingsMu.Unlock()
			}
		}

		capture := stdout
		if channel == "stderr" {
			capture = stderr
		}
		if _, writeErr := capture.Write(raw); writeErr != nil {
			panic("in-memory capture write failed")
		}
	}
	driver.controlObserve = func(id, subtype string) {
		stdout.mu.Lock()
		stdout.requests[id] = subtype
		stdout.mu.Unlock()
	}
	launchCtx, cancelLaunch := context.WithTimeout(context.Background(), in.Bounds.Launch)
	defer cancelLaunch()
	launched := make(chan error, 1)
	go func() {
		_, launchErr := driver.Launch(launchCtx, agent.LaunchOptions{Launch: 1, Prompt: "compatibility", Socket: listener.Path(), Token: token, BuildID: identity, FrameBytes: 2097152, Hello: hello, Served: names, Instructions: instructions})
		launched <- launchErr
	}()
	defer func() { err = errors.Join(err, driver.Stop()) }()
	// The live driver publishes its process before the helper can connect.
	var process *unconfined.ClaudeProcess
	var trial *throwaway.ClaudeTrial
	untilProcess := time.Now().Add(in.Bounds.Launch)
	for time.Now().Before(untilProcess) {
		driver.mu.Lock()
		process, trial = driver.process, driver.trial
		if process != nil {
			report.PID = process.PID
		}
		driver.mu.Unlock()
		if process != nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if process == nil {
		cancelLaunch()
		launchErr := <-launched
		return report, errors.Join(errors.New("Claude start failed"), launchErr)
	}
	input := process.Input
	config = trial.Config
	done := make(chan struct{})
	go func() { process.Wait(); close(done) }()
	defer func() {
		if !report.GroupGone {
			if endErr := claudeEndGroup(report.PID, 2*time.Second); endErr != nil {
				err = errors.Join(err, endErr)
			} else {
				report.GroupGone = true
			}
		}
		select {
		case <-done:
			if process.Wait().Err != nil {
				err = errors.Join(err, errors.New("process wait failed"))
			}
		case <-time.After(2 * time.Second):
			err = errors.Join(err, errors.New("process reap timeout"))
			return
		}

		settings, settingsErr := claudeDeliveredSettings(config, in.Credential, token)
		if _, statErr := os.Stat(config); errors.Is(statErr, os.ErrNotExist) {
			settingsMu.Lock()
			settings = delivered
			settingsMu.Unlock()
			settingsErr = nil
		}
		report.DeliveredSettings = settings
		for _, setting := range settings {
			if setting.File == "remote-settings.json" {
				report.RemoteSettings = true
			}
		}
		err = errors.Join(err, settingsErr)
		report.ExitCode = process.Wait().State.ExitCode()
		if state, ok := process.Wait().State.Sys().(syscall.WaitStatus); ok && state.Signaled() {
			report.Signal = state.Signal().String()
		}
		left, lookupErr := cleanupProcesses()
		if lookupErr != nil {
			err = errors.Join(err, lookupErr)
		}
		if len(left) > 0 {
			report.HelperLeft = true
			err = errors.Join(err, fmt.Errorf("helper left behind count=%d", len(left)))
			for _, process := range left {
				if killErr := syscall.Kill(process.pid, syscall.SIGKILL); killErr != nil && !errors.Is(killErr, syscall.ESRCH) {
					err = errors.Join(err, errors.New("left helper kill failed"))
				}
			}
		}
		until := time.Now().Add(2 * time.Second)
		for len(left) > 0 {
			left, lookupErr = cleanupProcesses()
			if lookupErr != nil {
				err = errors.Join(err, lookupErr)
				break
			}
			if time.Now().After(until) {
				err = errors.Join(err, errors.New("socket process survived cleanup"))
				break
			}
			if len(left) > 0 {
				time.Sleep(10 * time.Millisecond)
			}
		}
		outSnapshot, errSnapshot := stdout.snapshot(), stderr.snapshot()
		rawReplies := outSnapshot.replies
		clean := true
		for _, channel := range []struct {
			name    string
			capture claudeCaptureSnapshot
		}{{"stdout", outSnapshot}, {"stderr", errSnapshot}} {
			hit, overflow := channel.capture.hit, channel.capture.overflow
			if channel.capture.tokenHit {
				report.TokenEchoed = true
				report.TokenChannels = append(report.TokenChannels, channel.name)
			}
			if hit {
				clean = false
				err = errors.Join(err, fmt.Errorf("credential in %s", channel.name))
				report.Version = ""
			}
			if overflow {
				err = errors.Join(err, fmt.Errorf("%s exceeded bound", channel.name))
			}
		}
		report.StderrTruncated = errSnapshot.truncated
		report.StdoutTruncated = outSnapshot.truncated
		if clean && in.Raw != "" {
			rawReplies["stdout.txt"] = outSnapshot.retained
			rawReplies["stderr.txt"] = errSnapshot.retained
			masker := livemask.New([]livemask.Credential{{Value: in.Credential, Secret: true}, {Value: token, Secret: true}}, nil)
			for name, raw := range rawReplies {
				if strings.HasSuffix(name, ".json") {
					var value any
					decoder := json.NewDecoder(bytes.NewReader(raw))
					decoder.UseNumber()
					if decodeErr := decoder.Decode(&value); decodeErr != nil {
						err = errors.Join(err, errors.New("raw evidence decode failed"))
						return
					}
					var encoded bytes.Buffer
					encoder := json.NewEncoder(&encoded)
					encoder.SetEscapeHTML(false)
					if encodeErr := encoder.Encode(claudeMaskJSON(value, masker)); encodeErr != nil {
						err = errors.Join(err, errors.New("raw evidence encode failed"))
						return
					}
					raw = encoded.Bytes()
				} else {
					raw = []byte(masker.Live(string(raw)))
				}
				rawReplies[name] = raw
				if masker.ContainsCredential(string(raw)) {
					clean = false
				}
			}
			if !clean {
				err = errors.Join(err, errors.New("credential in raw evidence"))
				return
			}
			for _, name := range []string{"initialize.json", "mcp_status.json", "get_context_usage.json", "stdout.txt", "stderr.txt"} {
				raw, ok := rawReplies[name]
				if !ok {
					continue
				}
				file, openErr := os.OpenFile(filepath.Join(in.Raw, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
				if openErr != nil {
					err = errors.Join(err, errors.New("raw evidence write failed"))
					continue
				}
				_, writeErr := file.Write(raw)
				if errors.Join(writeErr, file.Close()) != nil {
					err = errors.Join(err, errors.New("raw evidence write failed"))
				}
			}
		}

	}()
	deadline := started.Add(in.Bounds.Launch)
	connection, e := listener.AcceptUntil(deadline, nil)
	if e != nil {
		cancelLaunch()
		launchErr := <-launched
		return report, errors.Join(errors.New("helper hello failed"), launchErr)
	}

	served := make(chan struct{})
	var serveErr error
	go func() { serveErr = server.Serve("connection_1", connection); close(served) }()
	close(hello)
	defer func() {
		if closeErr := connection.Close(); closeErr != nil && !errors.Is(closeErr, net.ErrClosed) {
			err = errors.Join(err, errors.New("connection cleanup failed"))
		}
		<-served
		if serveErr != nil && !errors.Is(serveErr, net.ErrClosed) && !errors.Is(serveErr, io.EOF) {
			err = errors.Join(err, errors.New("gateway serve failed"))
		}
	}()
	// Keep accepting so the journal observes helper replacement attempts.
	accepted := make(chan struct{})
	go func() {
		defer close(accepted)
		for {
			c, acceptErr := listener.AcceptUntil(time.Time{}, nil)
			if c != nil {
				if closeErr := c.Close(); closeErr != nil {
					return
				}
			}
			if acceptErr != nil {
				var restart *gateway.HarnessError
				if errors.As(acceptErr, &restart) {
					continue
				}
				return
			}
		}
	}()
	reconnectError := func() error {
		for _, row := range listener.Journal() {
			if row.Outcome == "reconnect" {
				return errors.New("gateway helper reconnected")
			}
		}
		return nil
	}
	defer func() {
		err = errors.Join(err, closeListener())
		<-accepted
		if in.Scenario != "kill_helper" {
			err = errors.Join(err, reconnectError())
		}
	}()
	request := func(subtype string, until time.Time) (strictjson.Object, error) {
		id, randomErr := claudeRandom()
		if randomErr != nil {
			return nil, randomErr
		}
		wire, wireErr := steering.ControlRequest("pql-"+id, subtype)
		if wireErr != nil {
			return nil, wireErr
		}
		stdout.mu.Lock()
		stdout.requests["pql-"+id] = subtype
		stdout.active = "pql-" + id
		stdout.mu.Unlock()
		defer func() { stdout.mu.Lock(); stdout.active = ""; stdout.mu.Unlock() }()
		if _, writeErr := input.Write(wire); writeErr != nil {
			return nil, errors.New("control write failed")
		}
		timer := time.NewTimer(time.Until(until))
		defer timer.Stop()
		for {
			select {
			case line := <-stdout.lines:
				var kind struct{ Type string }
				if json.Unmarshal(line, &kind) != nil || kind.Type != "control_response" {
					continue
				}
				body, replyErr := steering.ControlReply(line, "pql-"+id)
				if replyErr != nil {
					return nil, replyErr
				}
				return body, nil
			case <-timer.C:
				return nil, errors.New("control reply timeout")
			case <-done:
				return nil, fmt.Errorf("Claude exited before proof code=%d", process.Wait().State.ExitCode())
			}
		}
	}
	var initialize, status, usage strictjson.Object
	defer func() {
		if report.Rows == nil {
			report.Rows = steering.IsolationProof(initialize, status, usage, names, instructions)
		}
	}()
	launchErr := <-launched
	snapshot := stdout.snapshot()
	for _, item := range []struct {
		name   string
		target *strictjson.Object
	}{{"initialize", &initialize}, {"mcp_status", &status}, {"get_context_usage", &usage}} {
		raw := snapshot.replies[item.name+".json"]
		var response struct {
			Response struct {
				ID string `json:"request_id"`
			}
		}
		if json.Unmarshal(raw, &response) == nil {
			body, replyErr := steering.ControlReply(raw, response.Response.ID)
			if replyErr == nil {
				*item.target = body
			}
		}
	}
	if launchErr != nil {
		if snapshot.hit || stderr.snapshot().hit {
			return report, launchErr
		}
		if launchCtx.Err() != nil {
			if initialize != nil {
				return report, errors.New("connection timeout")
			}
			return report, errors.New("control reply timeout")
		}
		return report, fmt.Errorf("isolation proof failed: %w", launchErr)
	}

	report.Rows = steering.IsolationProof(initialize, status, usage, names, instructions)
	proofFailed := false
	for _, row := range report.Rows {
		if !row.Held {
			proofFailed = true
		}
	}
	if proofFailed {
		return report, errors.New("isolation proof failed")
	}

	if e = reconnectError(); e != nil {
		return report, e
	}

	helpers, lookupErr := claudeHelpers(listener.Path(), report.PID, true)
	if lookupErr != nil {
		return report, lookupErr
	}
	if len(helpers) != 1 {
		return report, fmt.Errorf("helper match count=%d", len(helpers))
	}
	report.HelperSameGroup = helpers[0].group == report.PID
	var ending time.Time
	wait := func(bound time.Duration) bool {
		timer := time.NewTimer(bound)
		defer timer.Stop()
		select {
		case <-done:
			return true
		case <-timer.C:
			return false
		}
	}
	waitGroup := func(bound time.Duration) bool {
		until := time.Now().Add(bound)
		for {
			gone, groupErr := throwaway.GroupEnded(report.PID)
			if groupErr != nil {
				return false
			}
			if gone {
				report.GroupGone = true
				return wait(time.Until(until))
			}
			if time.Now().After(until) {
				return false
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	term := func() error {
		ending = time.Now()
		if signalErr := claudeGroupSignal(report.PID, syscall.SIGTERM, syscall.Kill); signalErr != nil {
			return errors.New("TERM failed")
		}
		if !waitGroup(in.Bounds.Term) {
			report.Killed = true
			if !report.GroupGone {
				if endErr := claudeEndGroup(report.PID, 2*time.Second); endErr != nil {
					return endErr
				}
			}
			report.GroupGone = true
			if !wait(2 * time.Second) {
				return errors.New("process reap timeout")
			}
		}
		return nil
	}
	switch in.Scenario {
	case "close_input":
		ending = time.Now()
		if e = process.CloseInput(); e != nil {
			return report, e
		}
		if !waitGroup(in.Bounds.Close) {
			report.Killed = true
			if !report.GroupGone {
				if endErr := claudeEndGroup(report.PID, 2*time.Second); endErr != nil {
					return report, endErr
				}
			}
			report.GroupGone = true
			if !wait(2 * time.Second) {
				return report, errors.New("process reap timeout")
			}
		}
	case "kill_helper":
		before := len(listener.Journal())
		if e = syscall.Kill(helpers[0].pid, syscall.SIGKILL); e != nil {
			return report, errors.New("helper kill failed")
		}
		report.StillRunning = !wait(in.Bounds.Watch)
		report.ConnectionsAfterKill = len(listener.Journal()) - before
		report.Reconnected = report.ConnectionsAfterKill > 0
		status, e = request("mcp_status", time.Now().Add(in.Bounds.Launch))
		if e != nil {
			return report, e
		}
		report.Service, _ = steering.MCPServiceStatus(status)
		if !regexp.MustCompile(`^[a-z][a-z_-]{0,31}$`).MatchString(report.Service) {
			report.Service = "other"
		}
		if e = term(); e != nil {
			return report, e
		}
	case "term":
		if e = term(); e != nil {
			return report, e
		}
	}
	report.EndDuration = time.Since(ending)
	entries, e := os.ReadDir(config)
	if e != nil {
		return report, e
	}
	for _, entry := range entries {
		if stdout.masker.ContainsCredential(entry.Name()) || strings.Contains(entry.Name(), token) {
			return report, errors.New("credential in config entry name")
		}
		report.ConfigEntries = append(report.ConfigEntries, entry.Name())
	}

	return report, nil
}

func TestClaudeCompatibility(t *testing.T) {
	scenario, enabled := os.LookupEnv("PQL_CLAUDE_COMPAT")
	if !enabled {
		t.Skip("Claude compatibility is opt in")
	}
	switch scenario {
	case "close_input", "kill_helper", "term":
	default:
		t.Fatal("unknown Claude compatibility scenario")
	}
	credential := os.Getenv("CLAUDE_CODE_OAUTH_TOKEN")
	if credential == "" {
		t.Fatal("Claude credential missing")
	}
	counter := os.Getenv("PQL_CLAUDE_COMPAT_COUNTER")
	if !filepath.IsAbs(counter) {
		t.Fatal("absolute counter required")
	}
	executable := os.Getenv("PQL_CLAUDE_COMPAT_EXECUTABLE")
	if executable == "" {
		var err error
		executable, err = throwaway.FindClaude(os.Getenv("PATH"))
		if err != nil {
			t.Fatal("Claude executable unavailable")
		}
	}
	report, err := runClaudeCompatibility(claudeInputs{Executable: executable, Credential: credential, Scenario: scenario, Counter: counter, Raw: os.Getenv("PQL_CLAUDE_COMPAT_RAW"), Helper: buildPQL(t), Subject: formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering"), Bounds: claudeDefaultBounds()})
	t.Logf("version=%s sha256=%s count=%d", report.Version, report.SHA256, report.Count)
	for _, row := range report.Rows {
		t.Logf("%s %s held=%t", row.Reply, row.Path, row.Held)
	}
	t.Logf("exit=%d signal=%s duration=%s killed=%t still_running=%t reconnected=%t group_gone=%t remote_settings=%t files=%q", report.ExitCode, report.Signal, report.EndDuration, report.Killed, report.StillRunning, report.Reconnected, report.GroupGone, report.RemoteSettings, report.ConfigEntries)
	t.Logf("token_echoed=%t channels=%q delivered_settings=%+v", report.TokenEchoed, report.TokenChannels, report.DeliveredSettings)
	t.Logf("service=%s helper_same_group=%t helper_left=%t connections_after_kill=%d stderr_truncated=%t", report.Service, report.HelperSameGroup, report.HelperLeft, report.ConnectionsAfterKill, report.StderrTruncated)
	if err != nil {
		t.Fatal(err)
	}
}

type claudeBehavior struct {
	ReconnectAt, RefusedHello, ChildMark                              string
	Detached                                                          bool
	RefusedBefore                                                     bool
	DeliveredSettings, TokenStderr                                    bool
	SocketMark                                                        string
	ExtraHelper, Stray                                                bool
	TokenOutput, StdoutCredential, CredentialAfterNoise, ControlNoise bool
	Statuses                                                          []string
	Restart, SeparateGroup                                            bool
	Noise                                                             int
	ExitAfter                                                         string
	PostStatus                                                        string
	Reply, Field                                                      string
	Value                                                             any
	IgnoreTerm, Never                                                 bool
	StartMark                                                         string
	StatusMark                                                        string
	Stderr, Mark, Counter                                             string
}

func TestClaudeCaptureSplitCredential(t *testing.T) {
	for _, name := range []string{"Stdout", "Stderr"} {
		t.Run(name, func(t *testing.T) {
			c := newClaudeCapture("synthetic_split_credential", 67108864)
			c.stderr = name == "Stderr"
			for _, part := range []string{"synthetic_split_", "credential"} {
				if _, err := c.Write([]byte(part)); err != nil {
					t.Fatal(err)
				}
			}
			if hit, _ := c.state(); !hit {
				t.Fatal("split credential missed")
			}
		})
	}
}

func TestClaudeCaptureOutputBounds(t *testing.T) {
	c := newClaudeCapture("synthetic_bound_credential", 67108864)
	if _, err := c.Write([]byte(strings.Repeat("x", 1048576) + "\nextra\n")); err != nil {
		t.Fatal(err)
	}
	if len(c.retained) != 1048576 || !c.truncated {
		t.Fatal("stdout retention unbounded")
	}
}

func TestClaudeCaptureSnapshot(t *testing.T) {
	c := newClaudeCapture("synthetic_snapshot_credential", claudeControlCapture)
	c.requests["request"] = "initialize"
	c.active = "request"
	line := []byte(`{"type":"control_response","response":{"request_id":"request","response":{"large":"` + strings.Repeat("a", 2097152) + `"}}}` + "\n")
	if _, err := c.Write(line); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Write([]byte("notice\npartial")); err != nil {
		t.Fatal(err)
	}
	snap := c.snapshot()
	if snap.overflow || c.limit != 67108864 || len(snap.replies["initialize.json"]) != len(line)-1 || string(snap.retained) != "notice\npartial" {
		t.Fatal("large control reply or diagnostics lost")
	}
	snap.tail[0] = 'z'
	snap.retained[0] = 'z'
	snap.replies["initialize.json"][0] = 'z'
	delete(snap.replies, "initialize.json")
	next := c.snapshot()
	if next.tail[0] == 'z' || string(next.retained) != "notice\npartial" || next.replies["initialize.json"][0] != '{' {
		t.Fatal("snapshot aliases capture")
	}
}

func TestClaudeCaptureControlDrain(t *testing.T) {
	capture := newClaudeCapture("synthetic-drain-credential", 2097152)
	capture.requests["request"] = "initialize"
	capture.active = "request"
	line := []byte(`{"type":"control_response","response":{"request_id":"request","subtype":"success","response":{}}}` + "\n")
	for i := 0; i < 100; i++ {
		if _, err := capture.Write(line); err != nil {
			t.Fatal(err)
		}
	}
	if hit, overflow := capture.state(); hit || overflow {
		t.Fatal("control queue failed instead of draining")
	}
	if string(capture.replies["initialize.json"]) != strings.TrimSuffix(string(line), "\n") {
		t.Fatal("last control reply missing")
	}
}

func TestClaudeCompatibilityBounds(t *testing.T) {
	got := claudeDefaultBounds()
	if got.Launch != 30*time.Second || got.Close != 10*time.Second || got.Watch != 5*time.Second || got.Term != 2*time.Second {
		t.Fatal("compatibility bounds differ")
	}
}

// syntheticInfoPlist is a well-formed Info.plist for a fake bundle.
const syntheticInfoPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>CFBundleExecutable</key><string>claude</string><key>CFBundleIdentifier</key><string>org.example.synthetic-claude</string><key>CFBundlePackageType</key><string>APPL</string></dict></plist>
`

func TestClaudeOffline(t *testing.T) {
	helper := buildPQL(t)
	subject := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	native := filepath.Join(t.TempDir(), "standin")
	CachedPackageBuild(t, "cmd/pql/testdata/claudecompat", "", native)
	executableBytes, err := os.ReadFile(native)
	if err != nil {
		t.Fatal(err)
	}
	setup := func(t *testing.T, b claudeBehavior) claudeInputs {
		t.Helper()
		root := t.TempDir()
		macos := filepath.Join(root, "Standin.app", "Contents", "MacOS")
		if err := os.MkdirAll(macos, 0700); err != nil {
			t.Fatal(err)
		}
		executable := filepath.Join(macos, "claude")
		if err := testexecfile.WriteFile(executable, executableBytes, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "Standin.app", "Contents", "Info.plist"), []byte(syntheticInfoPlist), 0600); err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(macos, "behavior.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
		return claudeInputs{Executable: executable, Credential: "synthetic-compat-credential-value", Scenario: "term", Counter: filepath.Join(root, "count"), Helper: helper, Subject: subject, Bounds: claudeBounds{time.Second, time.Second, 100 * time.Millisecond, 2 * time.Second}}
	}
	for _, name := range []string{"ManagedPolicy", "Ancestor", "ChangedCopy", "EscapedCredential"} {
		t.Run(name, func(t *testing.T) {
			mark := filepath.Join(t.TempDir(), "started")
			startMark := filepath.Join(t.TempDir(), "any_start")
			in := setup(t, claudeBehavior{Mark: mark, StartMark: startMark})
			in.PolicyRoot = t.TempDir()
			good, err := runClaudeCompatibility(in)
			if err != nil || good.Count != 1 || good.PID == 0 {
				t.Fatalf("positive control: %v", err)
			}
			if err := os.Remove(mark); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(startMark); err != nil {
				t.Fatal(err)
			}
			want := ""
			switch name {
			case "ManagedPolicy":
				base := "etc/claude-code"
				if runtime.GOOS == "darwin" {
					base = "Library/Application Support/ClaudeCode"
				}
				path := filepath.Join(in.PolicyRoot, base, "managed-settings.json")
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
					t.Fatal(err)
				}
				want = "managed policy present or unreadable"
			case "Ancestor":
				in.Prepare = func(root string) error {
					return os.WriteFile(filepath.Join(root, "CLAUDE.md"), []byte("instruction"), 0600)
				}
				want = "instruction entry in working directory ancestry"
			case "ChangedCopy":
				in.BeforeLaunch = func(copy string) error { return testexecfile.WriteFile(copy, []byte("changed"), 0700) }
				want = "Claude copy changed"
			case "EscapedCredential":
				in.Credential = "synthetic<credential"
				want = "credential requires JSON escaping"
			}
			report, err := runClaudeCompatibility(in)
			if err == nil || err.Error() != want || report.Count != 0 || report.PID != 0 {
				t.Fatalf("preflight refusal: %v", err)
			}
			if _, err := os.Stat(mark); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("refused executable started")
			}
			if name != "ChangedCopy" {
				if _, err := os.Stat(startMark); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("preflight started version executable")
				}
			}
			raw, err := os.ReadFile(in.Counter)
			if err != nil || string(raw) != "1\n" {
				t.Fatal("refusal moved counter")
			}
		})
	}

	checkRows := func(t *testing.T, report claudeReport, failed string) {
		t.Helper()
		want := []string{"commands", "output_style", "current_permission_mode", "models", "mcpServers", "toolSearch.enabled", "mcpTools", "tools", "categories", "agents", "memoryFiles", "mcpInstructions"}
		if len(report.Rows) != len(want) {
			t.Fatalf("row count %d", len(report.Rows))
		}
		for i, row := range report.Rows {
			if row.Path != want[i] || row.Held != (row.Path != failed) {
				t.Fatalf("row %d path=%s held=%t", i, row.Path, row.Held)
			}
		}
		if !report.GroupGone {
			t.Fatal("group survived")
		}
		if gone, groupErr := throwaway.GroupEnded(report.PID); groupErr != nil || !gone {
			t.Fatal("kernel still reports a live process group")
		}
	}
	for _, scenario := range []string{"before", "close_input", "term"} {
		t.Run("Reconnect_"+scenario, func(t *testing.T) {
			in := setup(t, claudeBehavior{ReconnectAt: scenario})
			if scenario == "before" {
				in.Scenario = "kill_helper"
			} else {
				in.Scenario = scenario
			}
			report, err := runClaudeCompatibility(in)
			checkRows(t, report, "")
			if err == nil || !strings.Contains(err.Error(), "gateway helper reconnected") {
				t.Fatalf("reconnect accepted: %v", err)
			}
			if scenario == "before" && (report.HelperSameGroup || report.EndDuration != 0 || report.ConnectionsAfterKill != 0) {
				t.Fatal("scenario started after reconnect")
			}
		})
	}
	for _, refusal := range []string{"token", "build"} {
		t.Run("RefusedHello_"+refusal, func(t *testing.T) {
			in := setup(t, claudeBehavior{ReconnectAt: "before", RefusedHello: refusal})
			report, err := runClaudeCompatibility(in)
			if err != nil {
				t.Fatal(err)
			}
			checkRows(t, report, "")
		})
	}
	t.Run("DetachedChild", func(t *testing.T) {
		mark := filepath.Join(t.TempDir(), "child")
		in := setup(t, claudeBehavior{Detached: true, ChildMark: mark})
		report, err := runClaudeCompatibility(in)
		raw, readErr := os.ReadFile(mark)
		if readErr != nil {
			t.Fatal(readErr)
		}
		pid, parseErr := strconv.Atoi(string(raw))
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		defer func() {
			if e := syscall.Kill(pid, syscall.SIGKILL); e != nil && !errors.Is(e, syscall.ESRCH) {
				t.Error(e)
			}
		}()
		if e := syscall.Kill(pid, 0); !errors.Is(e, syscall.ESRCH) {
			t.Error("detached child survived cleanup")
		}
		checkRows(t, report, "")
		if err == nil || !strings.Contains(err.Error(), "helper left behind count=1") || !report.HelperLeft {
			t.Fatalf("detached child accepted: %v", err)
		}
	})
	for _, scenario := range []string{"close_input", "kill_helper", "term"} {
		t.Run(scenario, func(t *testing.T) {
			in := setup(t, claudeBehavior{})
			in.Scenario = scenario
			report, err := runClaudeCompatibility(in)
			if err != nil {
				t.Fatal(err)
			}
			checkRows(t, report, "")
			if !report.HelperSameGroup {
				t.Fatal("helper group report missing")
			}
			if report.Count != 1 || report.Killed {
				t.Fatalf("count=%d killed=%t", report.Count, report.Killed)
			}
			if scenario == "close_input" && report.ExitCode != 0 {
				t.Fatal("close input did not exit normally")
			}
			if scenario == "term" && report.Signal != "terminated" {
				t.Fatalf("signal %q", report.Signal)
			}
			if scenario == "kill_helper" && (!report.StillRunning || report.Reconnected || report.Service != "failed") {
				t.Fatalf("helper end running=%t reconnect=%t service=%s", report.StillRunning, report.Reconnected, report.Service)
			}
		})
	}
	for _, row := range []struct {
		name, reply, field, path string
		value                    any
	}{{"Initialize", "initialize", "output_style", "output_style", "changed"}, {"Status", "mcp_status", "mcpServers", "mcpServers", []any{}}, {"Context", "get_context_usage", "agents", "agents", []any{"changed"}}} {
		t.Run(row.name, func(t *testing.T) {
			in := setup(t, claudeBehavior{Reply: row.reply, Field: row.field, Value: row.value})
			report, err := runClaudeCompatibility(in)
			if row.name == "Status" {
				if err == nil || !strings.Contains(err.Error(), "connection timeout") || len(report.Rows) != 12 {
					t.Fatalf("expected status timeout: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "isolation proof failed") {
				t.Fatalf("expected proof refusal: %v", err)
			}
			checkRows(t, report, row.path)
		})
	}

	for _, row := range []struct {
		name string
		b    claudeBehavior
		want string
	}{
		{"DelayedService", claudeBehavior{Statuses: []string{"", "", "connected"}}, ""},
		{"PendingService", claudeBehavior{Statuses: []string{"pending"}}, "connection timeout"},
		{"FailedService", claudeBehavior{Statuses: []string{"failed"}}, "isolation proof failed"},
		{"FailureEvidence", claudeBehavior{Reply: "initialize", Field: "output_style", Value: "changed", Stderr: "diagnostic"}, "isolation proof failed"},
		{"EarlyEvidence", claudeBehavior{ExitAfter: "initialize", Stderr: "diagnostic"}, "exited"},
		{"Noise", claudeBehavior{Noise: 1100000}, ""},
		{"ControlNoise", claudeBehavior{ControlNoise: true}, ""},
		{"SeparateHelper", claudeBehavior{SeparateGroup: true}, ""},
		{"Restart", claudeBehavior{Restart: true}, ""},
		{"RefusedBefore", claudeBehavior{RefusedBefore: true}, ""},
		{"StatusWord", claudeBehavior{PostStatus: "pending"}, ""},
		{"UnsafeStatus", claudeBehavior{PostStatus: "account" + "@" + "example.invalid"}, ""},
		{"LongStatus", claudeBehavior{PostStatus: strings.Repeat("a", 33)}, ""},
		{"ValidStatus", claudeBehavior{PostStatus: "auth_required-pending"}, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			if row.name == "FailedService" {
				row.b.StatusMark = filepath.Join(t.TempDir(), "statuses")
			}
			in := setup(t, row.b)
			in.Raw = t.TempDir()
			if row.name == "SeparateHelper" || row.name == "Restart" || row.name == "StatusWord" || row.name == "UnsafeStatus" || row.name == "LongStatus" || row.name == "ValidStatus" || row.name == "RefusedBefore" {
				in.Scenario = "kill_helper"
				in.Bounds.Watch = 600 * time.Millisecond
			}
			if row.name == "DelayedService" {
				in.Bounds.Launch = 3 * time.Second
			}
			if row.name == "Noise" {
				// The driver scans each of the 550,000 stderr lines once: about 45 ms
				// without -race, about 650 ms more under it. The row measured 1.0-1.1 s
				// without -race and 2.3-2.5 s under it on macOS, so 6 s leaves margin.
				in.Bounds.Launch = 6 * time.Second
				if raceEnabled {
					in.Bounds.Launch = 30 * time.Second
				}
			}
			report, err := runClaudeCompatibility(in)
			if row.want == "" && err != nil || row.want != "" && (err == nil || !strings.Contains(err.Error(), row.want)) {
				t.Fatalf("unexpected outcome: %v", err)
			}
			if row.name == "FailedService" {
				raw, readErr := os.ReadFile(row.b.StatusMark)
				if readErr != nil || string(raw) != "1" {
					t.Fatal("failed service kept polling")
				}
			}
			if row.name == "PendingService" && len(report.Rows) != 12 {
				t.Fatal("timeout rows missing")
			}
			if (row.name == "UnsafeStatus" || row.name == "LongStatus") && report.Service != "other" {
				t.Fatal("unsafe status escaped")
			}
			if row.name == "ValidStatus" && report.Service != "auth_required-pending" {
				t.Fatal("valid status lost")
			}
			if row.name == "StatusWord" && report.Service != "pending" {
				t.Fatal("status word lost")
			}
			if in.Scenario == "kill_helper" && report.EndDuration >= in.Bounds.Watch {
				t.Fatal("end duration includes watch")
			}
			if row.name == "RefusedBefore" && (report.Reconnected || report.ConnectionsAfterKill != 0) {
				t.Fatal("old refusal counted after kill")
			}
			if row.name == "Restart" && (!report.Reconnected || report.ConnectionsAfterKill != 1) {
				t.Fatal("new connection not reported")
			}
			if row.name == "Noise" {
				raw, readErr := os.ReadFile(filepath.Join(in.Raw, "stderr.txt"))
				if readErr != nil || len(raw) != 1048576 || !report.StderrTruncated || !bytes.Equal(raw, bytes.Repeat([]byte("x\n"), 524288)) {
					t.Fatal("stderr truncation wrong")
				}
				raw, readErr = os.ReadFile(filepath.Join(in.Raw, "stdout.txt"))
				if readErr != nil || string(raw) != strings.Repeat("notice\n", 100) {
					t.Fatal("stdout lines lost")
				}
			}
			if row.name == "SeparateHelper" && report.HelperSameGroup {
				t.Fatal("separate group reported as shared")
			}
			files, readErr := os.ReadDir(in.Raw)
			if readErr != nil || len(files) < 2 {
				t.Fatal("failure evidence missing")
			}
			for _, name := range []string{"stdout.txt", "stderr.txt"} {
				info, statErr := os.Stat(filepath.Join(in.Raw, name))
				if statErr != nil || info.Mode().Perm() != 0600 {
					t.Fatal("evidence file missing or unsafe mode")
				}
			}
			if row.name == "PendingService" || row.name == "DelayedService" {
				raw, readErr := os.ReadFile(filepath.Join(in.Raw, "mcp_status.json"))
				word := "pending"
				if row.name == "DelayedService" {
					word = "connected"
				}
				if readErr != nil || !bytes.Contains(raw, []byte(`"status":"`+word+`"`)) {
					t.Fatal("last status evidence lost")
				}
			}
			if row.name == "FailureEvidence" {
				raw, readErr := os.ReadFile(filepath.Join(in.Raw, "stderr.txt"))
				if readErr != nil || string(raw) != "diagnostic\n" {
					t.Fatal("stderr evidence lost")
				}
			}
		})
	}

	t.Run("TrialToken", func(t *testing.T) {
		in := setup(t, claudeBehavior{TokenOutput: true})
		in.Raw = t.TempDir()
		report, err := runClaudeCompatibility(in)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(report)
		if err != nil || !bytes.Contains(raw, []byte(`"TokenChannels":["stdout"]`)) || !report.TokenEchoed {
			t.Fatal("token echo not reported")
		}
		output, err := os.ReadFile(filepath.Join(in.Raw, "stdout.txt"))
		if err != nil || string(output) != "********************************\n" {
			t.Fatal("stdout token not masked")
		}
		status, err := os.ReadFile(filepath.Join(in.Raw, "mcp_status.json"))
		if err != nil || !bytes.Contains(status, []byte(`"config"`)) || !bytes.Contains(status, []byte(`"--token","********************************"`)) {
			t.Fatal("configuration token not masked")
		}
	})
	t.Run("TrialTokenStderr", func(t *testing.T) {
		in := setup(t, claudeBehavior{TokenStderr: true})
		in.Raw = t.TempDir()
		report, err := runClaudeCompatibility(in)
		if err != nil || !report.TokenEchoed || strings.Join(report.TokenChannels, ",") != "stdout,stderr" {
			t.Fatalf("token channels: %v", err)
		}
		raw, err := os.ReadFile(filepath.Join(in.Raw, "stderr.txt"))
		if err != nil || string(raw) != "********************************\n" {
			t.Fatal("stderr token not masked")
		}
	})
	t.Run("DeliveredSettings", func(t *testing.T) {
		for _, fail := range []bool{false, true} {
			in := setup(t, claudeBehavior{Reply: "initialize", Field: "commands", Value: []any{map[string]any{"builtin": !fail}}, DeliveredSettings: true})
			report, err := runClaudeCompatibility(in)
			if (err != nil) != fail {
				t.Fatalf("failure=%t: %v", fail, err)
			}
			raw, err := json.Marshal(report)
			if err != nil || !bytes.Contains(raw, []byte(`"DeliveredSettings"`)) || !bytes.Contains(raw, []byte(`"Size":79`)) || !bytes.Contains(raw, []byte(`"Size":2`)) || !bytes.Contains(raw, []byte(`"Members":["Allowed","other"]`)) || !bytes.Contains(raw, []byte(`"Members":["Child"]`)) || !bytes.Contains(raw, []byte(`"State":"not_an_object"`)) || bytes.Contains(raw, []byte("private_setting_value")) {
				t.Fatal("settings metadata missing or value disclosed")
			}
		}
	})

	for _, row := range []struct {
		name    string
		b       claudeBehavior
		channel string
	}{
		{"BothValues", claudeBehavior{TokenOutput: true, Reply: "mcp_status", Field: "credential", Value: "synthetic-compat-credential-value"}, "stdout"},
		{"StdoutSecret", claudeBehavior{StdoutCredential: true}, "stdout"},
		{"TruncatedSecret", claudeBehavior{Noise: 1100000, CredentialAfterNoise: true}, "stderr"},
	} {
		t.Run(row.name, func(t *testing.T) {
			in := setup(t, row.b)
			in.Raw = t.TempDir()
			if raceEnabled && row.b.Noise > 0 {
				// The 1.1 MB stderr scan took longer than the 1 s launch bound on CI
				// under -race (connection timeout); 30 s is about 5 times the Noise
				// row's measured CI time. Without -race the bound stays 1 s.
				in.Bounds.Launch = 30 * time.Second
			}
			report, err := runClaudeCompatibility(in)
			if err == nil || !strings.Contains(err.Error(), "credential in "+row.channel) {
				t.Fatalf("scan failed: %v", err)
			}
			files, readErr := os.ReadDir(in.Raw)
			if readErr != nil || len(files) != 0 {
				t.Fatal("secret evidence published")
			}
			raw, encodeErr := json.Marshal(report)
			if encodeErr != nil || bytes.Contains(raw, []byte(in.Credential)) {
				t.Fatal("secret in report")
			}
		})
	}

	for _, row := range []struct {
		name string
		b    claudeBehavior
		want string
	}{
		{"HelperCount", claudeBehavior{ExtraHelper: true}, "helper match count=2"},
		{"HelperLeft", claudeBehavior{Stray: true}, "helper left behind count=1"},
	} {
		t.Run(row.name, func(t *testing.T) {
			row.b.SocketMark = filepath.Join(t.TempDir(), "socket")
			in := setup(t, row.b)
			in.Raw = t.TempDir()
			report, err := runClaudeCompatibility(in)
			socket, readErr := os.ReadFile(row.b.SocketMark)
			if readErr != nil {
				t.Fatal(readErr)
			}
			left, lookupErr := claudeHelpers(string(socket), report.PID, false)
			defer func() {
				for _, process := range left {
					if killErr := syscall.Kill(process.pid, syscall.SIGKILL); killErr != nil && !errors.Is(killErr, syscall.ESRCH) {
						t.Error("test helper cleanup failed")
					}
				}
			}()
			if lookupErr != nil || len(left) != 0 {
				t.Errorf("socket process left after cleanup count=%d", len(left))
			}
			if err == nil || !strings.Contains(err.Error(), row.want) || !report.HelperLeft {
				t.Fatalf("helper refusal: %v left=%t", err, report.HelperLeft)
			}
			if raw, readErr := os.ReadFile(filepath.Join(in.Raw, "get_context_usage.json")); readErr != nil || !json.Valid(raw) {
				t.Fatal("scenario failure evidence missing")
			}
		})
	}
	t.Run("RawNonempty", func(t *testing.T) {
		in := setup(t, claudeBehavior{})
		in.Raw = t.TempDir()
		if err := os.WriteFile(filepath.Join(in.Raw, "existing"), []byte("held"), 0600); err != nil {
			t.Fatal(err)
		}
		report, err := runClaudeCompatibility(in)
		if err == nil || !strings.Contains(err.Error(), "not empty") || report.Count != 0 || report.PID != 0 {
			t.Fatalf("preflight: %v", err)
		}
	})
	t.Run("Counter", func(t *testing.T) {
		mark := filepath.Join(t.TempDir(), "mark")
		in := setup(t, claudeBehavior{Mark: mark})
		for _, row := range []struct{ raw, want string }{{"5\n", "counter exhausted"}, {"oops\n", "counter malformed"}} {
			if err := os.WriteFile(in.Counter, []byte(row.raw), 0600); err != nil {
				t.Fatal(err)
			}
			report, err := runClaudeCompatibility(in)
			if err == nil || !strings.Contains(err.Error(), row.want) || report.PID != 0 {
				t.Fatalf("counter refusal: %v", err)
			}
			if _, err := os.Stat(mark); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("refused launch started")
			}
		}
		if err := os.WriteFile(in.Counter, []byte("2\n"), 0600); err != nil {
			t.Fatal(err)
		}
		b := claudeBehavior{Mark: mark, Counter: in.Counter}
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(filepath.Dir(in.Executable), "behavior.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
		report, err := runClaudeCompatibility(in)
		if err != nil {
			t.Fatal(err)
		}
		onStart, err := os.ReadFile(mark)
		if err != nil {
			t.Fatal(err)
		}
		onDisk, err := os.ReadFile(in.Counter)
		if err != nil {
			t.Fatal(err)
		}
		if report.Count != 3 || string(onStart) != "3\n" || string(onDisk) != "3\n" {
			t.Fatal("count not durable before start")
		}
	})
	t.Run("IgnoreTerm", func(t *testing.T) {
		in := setup(t, claudeBehavior{IgnoreTerm: true})
		report, err := runClaudeCompatibility(in)
		if err != nil {
			t.Fatal(err)
		}
		if !report.Killed || report.Signal != "killed" || report.EndDuration < 2*time.Second || report.EndDuration > 4*time.Second || !report.GroupGone {
			t.Fatalf("TERM escalation killed=%t signal=%s duration=%s gone=%t", report.Killed, report.Signal, report.EndDuration, report.GroupGone)
		}
	})
	t.Run("Credential", func(t *testing.T) {
		in := setup(t, claudeBehavior{Stderr: "synthetic-compat-credential-value"})
		rawDir := t.TempDir()
		in.Raw = rawDir
		report, err := runClaudeCompatibility(in)
		if err == nil || !strings.Contains(err.Error(), "credential in stderr") {
			t.Fatalf("credential refusal: %v", err)
		}
		encoded, encodeErr := json.Marshal(report)
		if encodeErr != nil {
			t.Fatal(encodeErr)
		}
		if strings.Contains(string(encoded), in.Credential) || strings.Contains(err.Error(), in.Credential) {
			t.Fatal("credential escaped")
		}
		files, readErr := os.ReadDir(rawDir)
		if readErr != nil || len(files) != 0 {
			t.Fatal("credential reply persisted")
		}
		if !report.GroupGone {
			t.Fatal("group survived")
		}
		if gone, groupErr := throwaway.GroupEnded(report.PID); groupErr != nil || !gone {
			t.Fatal("kernel still reports a live process group")
		}
	})
	t.Run("Never", func(t *testing.T) {
		in := setup(t, claudeBehavior{Never: true})
		in.Raw = t.TempDir()
		started := time.Now()
		report, err := runClaudeCompatibility(in)
		if err == nil || !strings.Contains(err.Error(), "control reply timeout") {
			t.Fatalf("timeout refusal: %v", err)
		}
		// The row's own bound is 1 s and production allows 30 s. Teardown under a loaded
		// macOS gate run passed 3 s, so 10 s still separates the row's bound from production's.
		if time.Since(started) > 10*time.Second || !report.GroupGone {
			t.Fatal("timeout not bounded or group survived")
		}
		files, readErr := os.ReadDir(in.Raw)
		if readErr != nil || len(files) != 2 {
			t.Fatal("timeout evidence missing")
		}
	})
	t.Run("RawExternal", func(t *testing.T) {
		in := setup(t, claudeBehavior{})
		in.Raw = t.TempDir()
		report, err := runClaudeCompatibility(in)
		if err != nil {
			t.Fatal(err)
		}
		checkRows(t, report, "")
		files, err := os.ReadDir(in.Raw)
		if err != nil || len(files) != 5 {
			t.Fatal("raw reply file set")
		}
		for _, name := range []string{"initialize.json", "mcp_status.json", "get_context_usage.json"} {
			path := filepath.Join(in.Raw, name)
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(path)
			if err != nil || !json.Valid(raw) || info.Mode().Perm() != 0600 {
				t.Fatal("raw reply contents or permissions")
			}
		}
	})
	t.Run("RawRepository", func(t *testing.T) {
		in := setup(t, claudeBehavior{})
		in.Raw, err = filepath.Abs("testdata")
		if err != nil {
			t.Fatal(err)
		}
		report, err := runClaudeCompatibility(in)
		if err == nil || !strings.Contains(err.Error(), "raw directory inside repository") || report.PID != 0 {
			t.Fatalf("raw refusal: %v", err)
		}
	})
	t.Run("InvalidScenario", func(t *testing.T) {
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range []string{"", "unknown"} {
			command := exec.Command(executable, "-test.run=^TestClaudeCompatibility$")
			command.Env = []string{"PATH=/usr/bin:/bin", "PQL_CLAUDE_COMPAT=" + value}
			output, err := command.CombinedOutput()
			if err == nil || !bytes.Contains(output, []byte("unknown Claude compatibility scenario")) {
				t.Fatal("invalid scenario did not fail before launch")
			}
		}
	})
	t.Run("OptInAbsent", func(t *testing.T) {
		mark := filepath.Join(t.TempDir(), "mark")
		in := setup(t, claudeBehavior{Mark: mark})
		t.Setenv("PQL_CLAUDE_COMPAT", "")
		if err := os.Unsetenv("PQL_CLAUDE_COMPAT"); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PQL_CLAUDE_COMPAT_EXECUTABLE", in.Executable)
		t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", in.Credential)
		t.Setenv("PQL_CLAUDE_COMPAT_COUNTER", in.Counter)
		ran := false
		t.Run("Skipped", func(t *testing.T) {
			defer func() {
				if !t.Skipped() {
					t.Error("expected skip")
				}
			}()
			TestClaudeCompatibility(t)
			ran = true
		})
		if ran {
			t.Fatal("opt in check did not skip")
		}
		if _, err := os.Stat(mark); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("skip started executable")
		}
	})
}

func TestClaudeSettingsBounds(t *testing.T) {
	for _, row := range []struct {
		name, body, state string
		count             int
	}{
		{"EmptyObject", "{}", "object", 0},
		{"Null", "null", "not_an_object", 0},
		{"ExactLimit", `{}` + strings.Repeat(" ", 1048574), "object", 0},
		{"NestedLimit", "", "object", 1},
		{"NestedNames", `{"Allowed":{"Good":1,"bad-key":"private_setting_value"}}`, "object", 1},
		{"Trailing", "{} {}", "not_an_object", 0},
		{"Oversize", `{}` + strings.Repeat(" ", 1048576), "not_an_object", 0},
		{"Names", `{"` + strings.Repeat("a", 64) + `":{},"` + strings.Repeat("b", 65) + `":{},"0bad":{},"_bad":{}}`, "object", 4},
		{"Limit", "", "object", 64},
	} {
		t.Run(row.name, func(t *testing.T) {
			directory := t.TempDir()
			body := row.body
			if row.name == "Limit" || row.name == "NestedLimit" {
				var entries []string
				for i := 0; i < 80; i++ {
					entries = append(entries, fmt.Sprintf(`"Key%d":0`, i))
				}
				body = "{" + strings.Join(entries, ",") + "}"
				if row.name == "NestedLimit" {
					body = `{"Allowed":` + body + `}`
				}
			}
			if err := os.WriteFile(filepath.Join(directory, "remote-settings.json"), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := claudeDeliveredSettings(directory, "synthetic_credential", "synthetic_token")
			if err != nil || len(got) != 1 {
				t.Fatalf("settings: %v", err)
			}
			if got[0].Size != int64(len(body)) || got[0].State != row.state || len(got[0].Members) != row.count {
				t.Fatal("metadata or bound differs")
			}
			if row.name == "NestedLimit" && (len(got[0].Objects) != 1 || len(got[0].Objects[0].Members) != 63) {
				t.Fatal("nested names exceed shared bound")
			}
			if row.name == "NestedNames" && (len(got[0].Objects) != 1 || strings.Join(got[0].Objects[0].Members, ",") != "Good,other") {
				t.Fatal("unsafe nested names")
			}
			if row.name == "Names" && strings.Join(got[0].Members, ",") != "other,other,"+strings.Repeat("a", 64)+",other" {
				t.Fatal("unsafe member names")
			}
		})
	}
}

func TestClaudeAncestors(t *testing.T) {
	for _, name := range []string{"None", "CLAUDE.md", "AGENTS.md", ".claude", "Linked", "Spelled", "Unresolved"} {
		t.Run(strings.ReplaceAll(name, ".", "_"), func(t *testing.T) {
			base := t.TempDir()
			real := filepath.Join(base, "real", "parent", "work")
			if err := os.MkdirAll(real, 0700); err != nil {
				t.Fatal(err)
			}
			work := real
			entry := name
			parent := filepath.Dir(real)
			if name == "Linked" || name == "Spelled" {
				link := filepath.Join(base, "spelled", "link")
				if err := os.MkdirAll(filepath.Dir(link), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Dir(real), link); err != nil {
					t.Fatal(err)
				}
				work = filepath.Join(link, "work")
				entry = "CLAUDE.md"
				parent = filepath.Dir(filepath.Dir(real))
				if name == "Spelled" {
					parent = filepath.Dir(link)
				}
			}
			if name == "Unresolved" {
				work = filepath.Join(base, "missing")
			} else if name != "None" {
				if err := os.WriteFile(filepath.Join(parent, entry), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			err := claudeCheckAncestors(work)
			if name == "None" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			want := "instruction entry in working directory ancestry"
			if name == "Unresolved" {
				want = "working directory resolution failed"
			}
			if err == nil || err.Error() != want {
				t.Fatalf("ancestry: %v", err)
			}
		})
	}
}
