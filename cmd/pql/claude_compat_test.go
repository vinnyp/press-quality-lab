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
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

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
	Service                                                      string
	ConfigEntries                                                []string
}
type claudeInputs struct {
	Executable, Credential, Scenario, Counter, Raw string
	Helper, Subject                                string
	Bounds                                         claudeBounds
}

// claudeCapture drains every byte while retaining at most one bounded line and
// a bounded queue of control replies. Overflow fails closed without blocking.
type claudeCapture struct {
	mu            sync.Mutex
	masker        *livemask.Masker
	pending, tail []byte
	lines         chan []byte
	hit, overflow bool
	limit         int
}

func newClaudeCapture(credential string, limit int) *claudeCapture {
	return &claudeCapture{masker: livemask.New([]livemask.Credential{{Value: credential, Secret: true}}, nil), lines: make(chan []byte, 32), limit: limit}
}
func (c *claudeCapture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := len(p)
	if c.limit == 4096 && len(c.tail)+n > 4096 {
		c.overflow = true
	}
	// Retain enough overlap to scan an encoded credential across write boundaries.
	combined := append(append([]byte(nil), c.tail...), p...)
	if c.masker.ContainsCredential(string(combined)) {
		c.hit = true
	}
	keep := 65536
	if len(combined) > keep {
		combined = combined[len(combined)-keep:]
	}
	c.tail = append(c.tail[:0], combined...)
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
				select {
				case c.lines <- line:
				default:
					c.overflow = true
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
func (c *claudeCapture) state() (bool, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hit, c.overflow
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
	for path := work; ; path = filepath.Dir(path) {
		for _, name := range []string{"CLAUDE.md", "AGENTS.md", ".claude"} {
			_, err := os.Lstat(filepath.Join(path, name))
			if err == nil || !errors.Is(err, os.ErrNotExist) {
				return errors.New("instruction entry in working directory ancestry")
			}
		}
		if filepath.Dir(path) == path {
			return nil
		}
	}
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

// runClaudeCompatibility performs one counted launch, with no prompt or model
// request. All returned text is locally selected metadata, never reply values.
func runClaudeCompatibility(in claudeInputs) (report claudeReport, err error) {
	switch in.Scenario {
	case "close_input", "kill_helper", "term":
	default:
		return report, errors.New("unknown scenario")
	}
	if in.Credential == "" {
		return report, errors.New("credential missing")
	}
	current, e := user.Current()
	if e != nil {
		return report, errors.New("policy user unavailable")
	}
	present, _, e := throwaway.ClaudeManagedPolicy(runtime.GOOS, "/", current.Username)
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
	versionHome := filepath.Join(root, "version")
	if e = os.Mkdir(versionHome, 0700); e != nil {
		return report, e
	}
	versionEnv, e := steering.VersionEnvironment(versionHome)
	if e != nil {
		return report, e
	}
	versionOut, versionErr := newClaudeCapture(in.Credential, 4096), newClaudeCapture(in.Credential, 4096)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	version := exec.CommandContext(ctx, copied.Path, "--version")
	version.Env = versionEnv
	version.Stdout = versionOut
	version.Stderr = versionErr
	version.WaitDelay = time.Second
	version.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	version.Cancel = func() error { return syscall.Kill(-version.Process.Pid, syscall.SIGKILL) }
	if e = version.Start(); e != nil {
		return report, errors.New("version start failed")
	}
	defer func() {
		if killErr := syscall.Kill(-version.Process.Pid, syscall.SIGKILL); killErr != nil && !errors.Is(killErr, syscall.ESRCH) {
			err = errors.Join(err, errors.New("version group cleanup failed"))
		}
		until := time.Now().Add(2 * time.Second)
		for {
			gone, checkErr := throwaway.GroupEnded(version.Process.Pid)
			if checkErr != nil {
				err = errors.Join(err, errors.New("version group check failed"))
				break
			}
			if gone {
				break
			}
			if time.Now().After(until) {
				err = errors.Join(err, errors.New("version group survived"))
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	if e = version.Wait(); e != nil {
		return report, errors.New("version failed")
	}
	if hit, overflow := versionOut.state(); hit || overflow {
		return report, errors.New("version stdout refused")
	}
	if hit, overflow := versionErr.state(); hit || overflow {
		return report, errors.New("version stderr refused")
	}
	if len(versionOut.tail)+len(versionErr.tail) > 4096 {
		return report, errors.New("version output exceeded bound")
	}
	select {
	case line := <-versionOut.lines:
		if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+ \(Claude Code\)$`).Match(line) {
			return report, errors.New("version line malformed")
		}
		report.Version = string(line)
	default:
		return report, errors.New("version line missing")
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
	for _, name := range []string{"home", "config", "work"} {
		if e = os.Mkdir(filepath.Join(root, name), 0700); e != nil {
			return report, e
		}
	}
	work, config := filepath.Join(root, "work"), filepath.Join(root, "config")
	if e = claudeCheckAncestors(work); e != nil {
		return report, e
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
	configBytes, e := steering.MCPConfig(in.Helper, []string{"__pql_gateway", "--socket", listener.Path(), "--token", token, "--build", identity, "--frame-bytes", "2097152", "--credential-env", "CLAUDE_CODE_OAUTH_TOKEN"})
	if e != nil {
		return report, e
	}
	configFile := filepath.Join(root, "mcp.json")
	if e = os.WriteFile(configFile, configBytes, 0600); e != nil {
		return report, e
	}
	args, e := steering.LaunchArguments(configFile, "claude-sonnet-5-5")
	if e != nil {
		return report, e
	}
	environment, e := steering.LaunchEnvironment(filepath.Join(root, "home"), config, in.Credential)
	if e != nil {
		return report, e
	}
	changed, e := copied.Changed()
	if e != nil || changed {
		return report, errors.New("Claude copy changed")
	}
	report.Count, e = claudeCount(in.Counter)
	if e != nil {
		return report, e
	}
	child := exec.Command(copied.Path, args...)
	child.Dir = work
	child.Env = environment
	child.WaitDelay = time.Second
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	input, e := child.StdinPipe()
	if e != nil {
		return report, e
	}
	defer func() {
		if closeErr := input.Close(); closeErr != nil && !errors.Is(closeErr, os.ErrClosed) {
			err = errors.Join(err, errors.New("input cleanup failed"))
		}
	}()
	stdout, stderr := newClaudeCapture(in.Credential, 2097152), newClaudeCapture(in.Credential, 2097152)
	child.Stdout = stdout
	child.Stderr = stderr
	started := time.Now()
	if e = child.Start(); e != nil {
		return report, errors.New("Claude start failed")
	}
	report.PID = child.Process.Pid
	done := make(chan struct{})
	var waitErr error
	go func() { waitErr = child.Wait(); close(done) }()
	defer func() {
		if killErr := syscall.Kill(-report.PID, syscall.SIGKILL); killErr != nil && !errors.Is(killErr, syscall.ESRCH) {
			err = errors.Join(err, errors.New("group kill failed"))
		}
		<-done
		var exit *exec.ExitError
		if waitErr != nil && !errors.As(waitErr, &exit) {
			err = errors.Join(err, errors.New("process wait failed"))
		}
		deadline := time.Now().Add(2 * time.Second)
		for {
			gone, checkErr := throwaway.GroupEnded(report.PID)
			if checkErr != nil {
				err = errors.Join(err, errors.New("group check failed"))
				break
			}
			if gone {
				report.GroupGone = true
				break
			}
			if time.Now().After(deadline) {
				err = errors.Join(err, errors.New("process group survived"))
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		report.ExitCode = child.ProcessState.ExitCode()
		if state, ok := child.ProcessState.Sys().(syscall.WaitStatus); ok && state.Signaled() {
			report.Signal = state.Signal().String()
		}
		for _, channel := range []struct {
			name    string
			capture *claudeCapture
		}{{"stdout", stdout}, {"stderr", stderr}} {
			hit, overflow := channel.capture.state()
			if hit {
				err = errors.Join(err, fmt.Errorf("credential in %s", channel.name))
				report.Version = ""
			}
			if overflow {
				err = errors.Join(err, fmt.Errorf("%s exceeded bound", channel.name))
			}
		}
	}()
	deadline := started.Add(in.Bounds.Launch)
	connection, e := listener.AcceptUntil(deadline, nil)
	if e != nil {
		return report, errors.New("helper hello failed")
	}

	served := make(chan struct{})
	var serveErr error
	go func() { serveErr = server.Serve("connection_1", connection); close(served) }()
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
	defer func() { err = errors.Join(err, closeListener()); <-accepted }()
	rawReplies := map[string][]byte{}
	request := func(subtype string, until time.Time) (strictjson.Object, error) {
		id, randomErr := claudeRandom()
		if randomErr != nil {
			return nil, randomErr
		}
		wire, wireErr := steering.ControlRequest("pql-"+id, subtype)
		if wireErr != nil {
			return nil, wireErr
		}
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
				rawReplies[subtype] = line
				return body, nil
			case <-timer.C:
				return nil, errors.New("control reply timeout")
			case <-done:
				return nil, fmt.Errorf("Claude exited before proof code=%d", child.ProcessState.ExitCode())
			}
		}
	}
	var initialize, status, usage strictjson.Object
	defer func() {
		if report.Rows == nil {
			report.Rows = steering.IsolationProof(initialize, status, usage, names, instructions)
		}
	}()
	initialize, e = request("initialize", deadline)
	if e != nil {
		return report, e
	}
	for {
		status, e = request("mcp_status", deadline)
		if e != nil {
			return report, e
		}
		state, ok := steering.MCPServiceStatus(status)
		if !ok || state == "connected" || state == "failed" {
			break
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return report, errors.New("connection timeout")
		}
		delay := 250 * time.Millisecond
		if remaining < delay {
			delay = remaining
		}
		time.Sleep(delay)
	}
	usage, e = request("get_context_usage", deadline)
	if e != nil {
		return report, e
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
	ending := time.Now()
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
				<-done
				return true
			}
			if time.Now().After(until) {
				return false
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	term := func() error {
		if signalErr := syscall.Kill(-report.PID, syscall.SIGTERM); signalErr != nil && !errors.Is(signalErr, syscall.ESRCH) {
			return errors.New("TERM failed")
		}
		if !waitGroup(in.Bounds.Term) {
			report.Killed = true
			if killErr := syscall.Kill(-report.PID, syscall.SIGKILL); killErr != nil && !errors.Is(killErr, syscall.ESRCH) {
				return errors.New("KILL failed")
			}
			<-done
		}
		return nil
	}
	switch in.Scenario {
	case "close_input":
		if e = input.Close(); e != nil {
			return report, e
		}
		if !waitGroup(in.Bounds.Close) {
			report.Killed = true
			if killErr := syscall.Kill(-report.PID, syscall.SIGKILL); killErr != nil && !errors.Is(killErr, syscall.ESRCH) {
				err = errors.Join(err, errors.New("group kill failed"))
			}
			<-done
		}
	case "kill_helper":
		listing, psErr := exec.Command("ps", "-axo", "pid=,pgid=,args=").Output()
		if psErr != nil {
			return report, errors.New("helper lookup failed")
		}
		found := false
		for _, line := range strings.Split(string(listing), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 3 {
				continue
			}
			pid, pidErr := strconv.Atoi(fields[0])
			group, groupErr := strconv.Atoi(fields[1])
			if pidErr != nil || groupErr != nil {
				return report, errors.New("helper process listing malformed")
			}
			if group == report.PID && pid != report.PID && strings.Contains(line, listener.Path()) {
				if e = syscall.Kill(pid, syscall.SIGKILL); e != nil {
					return report, errors.New("helper kill failed")
				}
				found = true
			}
		}
		if !found {
			return report, errors.New("helper not found")
		}
		report.StillRunning = !wait(in.Bounds.Watch)
		report.Reconnected = len(listener.Journal()) > 1
		status, e = request("mcp_status", time.Now().Add(in.Bounds.Launch))
		if e != nil {
			return report, e
		}
		report.Service, _ = steering.MCPServiceStatus(status)
		switch report.Service {
		case "connected", "failed":
		default:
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
	if e = filepath.WalkDir(config, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Name() == "remote-settings.json" {
			report.RemoteSettings = true
		}
		return nil
	}); e != nil {
		return report, e
	}
	for _, capture := range []*claudeCapture{stdout, stderr} {
		hit, overflow := capture.state()
		if hit || overflow {
			return report, errors.New("stream scan failed")
		}
	}
	if in.Raw != "" {
		for name, raw := range rawReplies {
			file, openErr := os.OpenFile(filepath.Join(in.Raw, name+".json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if openErr != nil {
				return report, errors.New("raw reply write failed")
			}
			_, writeErr := file.Write(raw)
			if e = errors.Join(writeErr, file.Close()); e != nil {
				return report, errors.New("raw reply write failed")
			}
		}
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
	report, err := runClaudeCompatibility(claudeInputs{Executable: executable, Credential: credential, Scenario: scenario, Counter: counter, Raw: os.Getenv("PQL_CLAUDE_COMPAT_RAW"), Helper: buildPQL(t), Subject: formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering"), Bounds: claudeDefaultBounds()})
	t.Logf("version=%s sha256=%s count=%d", report.Version, report.SHA256, report.Count)
	for _, row := range report.Rows {
		t.Logf("%s %s held=%t", row.Reply, row.Path, row.Held)
	}
	t.Logf("exit=%d signal=%s duration=%s killed=%t still_running=%t reconnected=%t group_gone=%t remote_settings=%t files=%q", report.ExitCode, report.Signal, report.EndDuration, report.Killed, report.StillRunning, report.Reconnected, report.GroupGone, report.RemoteSettings, report.ConfigEntries)
	t.Logf("service_connected=%t service_failed=%t", report.Service == "connected", report.Service == "failed")
	if err != nil {
		t.Fatal(err)
	}
}

type claudeBehavior struct {
	Reply, Field          string
	Value                 any
	IgnoreTerm, Never     bool
	Stderr, Mark, Counter string
}

func TestClaudeCompatibilityBounds(t *testing.T) {
	got := claudeDefaultBounds()
	if got.Launch != 30*time.Second || got.Close != 10*time.Second || got.Watch != 5*time.Second || got.Term != 2*time.Second {
		t.Fatal("compatibility bounds differ")
	}
}

func TestClaudeOffline(t *testing.T) {
	helper := buildPQL(t)
	subject := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	native := filepath.Join(t.TempDir(), "standin")
	suitebuild.Build(t, "cmd/pql/testdata/claudecompat", "", native)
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
		if err := os.WriteFile(executable, executableBytes, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "Standin.app", "Contents", "Info.plist"), []byte("<plist/>"), 0600); err != nil {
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
	for _, scenario := range []string{"close_input", "kill_helper", "term"} {
		t.Run(scenario, func(t *testing.T) {
			in := setup(t, claudeBehavior{})
			in.Scenario = scenario
			report, err := runClaudeCompatibility(in)
			if err != nil {
				t.Fatal(err)
			}
			checkRows(t, report, "")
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
			if err == nil || !strings.Contains(err.Error(), "isolation proof failed") {
				t.Fatalf("expected proof refusal: %v", err)
			}
			checkRows(t, report, row.path)
		})
	}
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
		started := time.Now()
		report, err := runClaudeCompatibility(in)
		if err == nil || !strings.Contains(err.Error(), "control reply timeout") {
			t.Fatalf("timeout refusal: %v", err)
		}
		if time.Since(started) > 3*time.Second || !report.GroupGone {
			t.Fatal("timeout not bounded or group survived")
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
		if err != nil || len(files) != 3 {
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
