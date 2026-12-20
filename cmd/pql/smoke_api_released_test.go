package main_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	pql "github.com/vinnyp/press-quality-lab/cmd/pql"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// smokeKey is the synthetic key the smoke API accepts (testdata/smoke-api).
const smokeKey = "pql-synthetic-smoke-api-key"

// smokeLine is one line of the smoke API's log.
type smokeLine struct {
	Time              string `json:"time"`
	Method            string `json:"method"`
	Path              string `json:"path"`
	Query             string `json:"query"`
	Body              any    `json:"body"`
	CredentialPresent bool   `json:"credential_present"`
}

// smokeAPI is a running smoke API program.
type smokeAPI struct {
	cmd  *exec.Cmd
	port int
	log  string
	done chan error
}

func startSmokeAPI(t *testing.T, binary, log string, port int) *smokeAPI {
	t.Helper()
	portFile := filepath.Join(t.TempDir(), "port")
	cmd := exec.Command(binary, "--port", fmt.Sprint(port), "--log", log, "--port-file", portFile)
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	api := &smokeAPI{cmd: cmd, log: log, done: make(chan error, 1)}
	go func() { api.done <- cmd.Wait() }()
	t.Cleanup(func() {
		if api.cmd.ProcessState == nil {
			_ = api.cmd.Process.Kill()
			<-api.done
		}
	})
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(portFile)
		if err == nil && strings.HasSuffix(string(raw), "\n") {
			if _, err = fmt.Sscan(string(raw), &api.port); err == nil && api.port > 0 {
				return api
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("smoke API did not write its port")
	return nil
}

// stop sends SIGTERM and returns the program's exit error, nil for exit 0.
func (a *smokeAPI) stop(t *testing.T) error {
	t.Helper()
	if err := a.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-a.done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("smoke API did not stop on SIGTERM")
		return nil
	}
}

func (a *smokeAPI) origin() string { return fmt.Sprintf("http://127.0.0.1:%d", a.port) }

func readSmokeLog(t *testing.T, path string) []smokeLine {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var lines []smokeLine
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var line smokeLine
		decoder := json.NewDecoder(bytes.NewReader(scanner.Bytes()))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&line); err != nil {
			t.Fatalf("log line %q: %v", scanner.Text(), err)
		}
		if _, err := time.Parse(time.RFC3339Nano, line.Time); err != nil || !strings.HasSuffix(line.Time, "Z") {
			t.Fatalf("log time %q is not UTC RFC 3339", line.Time)
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return lines
}

func smokeBuild(t *testing.T, pkg, out string) string {
	t.Helper()
	t.Setenv("CGO_ENABLED", "0")
	suitebuild.Build(t, pkg, "", out)
	return out
}

// U21: the smoke API keeps its port and its log across two client runs, logs
// the body and the presence of the credential and never a credential value, and
// exits 0 on SIGTERM.
func TestSmokeAPILogAndPort(t *testing.T) {
	binary := smokeBuild(t, "testdata/smoke-api", filepath.Join(t.TempDir(), "smoke-api"))
	log := filepath.Join(t.TempDir(), "api.log")
	api := startSmokeAPI(t, binary, log, 0)
	do := func(method, path, body, key string) {
		t.Helper()
		request, err := http.NewRequest(method, api.origin()+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if key != "" {
			request.Header.Set("X-API-Key", key)
		}
		response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
	}
	// First client run.
	do("GET", "/api/widgets/b", "", smokeKey)
	// Second client run, a separate connection pool and a later time.
	do("POST", "/api/widgets?grade=gold", `{"note":"plain","count":2}`, smokeKey)
	do("POST", "/api/widgets?grade=silver", `{"note":"`+smokeKey+`"}`, "")
	do("GET", "/api/widgets?token="+smokeKey, "", "")
	if err := api.stop(t); err != nil {
		t.Fatalf("exit after SIGTERM: %v", err)
	}
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(smokeKey)) {
		t.Fatalf("the log holds the credential value: %s", raw)
	}
	lines := readSmokeLog(t, log)
	if len(lines) != 4 {
		t.Fatalf("got %d lines: %s", len(lines), raw)
	}
	want := []smokeLine{
		{Method: "GET", Path: "/api/widgets/b", Query: "", Body: nil, CredentialPresent: true},
		{Method: "POST", Path: "/api/widgets", Query: "grade=gold", Body: map[string]any{"note": "plain", "count": float64(2)}, CredentialPresent: true},
		{Method: "POST", Path: "/api/widgets", Query: "grade=silver", Body: "<redacted>", CredentialPresent: false},
		{Method: "GET", Path: "/api/widgets", Query: "token=<redacted>", Body: nil, CredentialPresent: false},
	}
	for i, line := range lines {
		line.Time = ""
		if fmt.Sprint(line) != fmt.Sprint(want[i]) {
			t.Errorf("line %d: got %+v, want %+v", i, line, want[i])
		}
	}
	// The log and the port survive a restart on the same port.
	again := startSmokeAPI(t, binary, log, api.port)
	if again.port != api.port {
		t.Fatalf("restart chose port %d, want %d", again.port, api.port)
	}
	do("GET", "/api/widgets/c", "", smokeKey)
	if err := again.stop(t); err != nil {
		t.Fatal(err)
	}
	if got := readSmokeLog(t, log); len(got) != 5 || got[4].Path != "/api/widgets/c" {
		t.Fatalf("after restart the log holds %d lines", len(got))
	}
}

func smokeCopyFile(t *testing.T, from, to string, mode os.FileMode) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Dir(to), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(to, data, mode); err != nil {
		t.Fatal(err)
	}
}

// smokeFakeClaude installs a plain-file fake Claude Code that replays the
// rehearsal capture, and returns the directory to put first on PATH.
func smokeFakeClaude(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	installed := filepath.Join(dir, "bin", "claude")
	if err := os.MkdirAll(filepath.Dir(installed), 0700); err != nil {
		t.Fatal(err)
	}
	smokeBuild(t, "internal/corpusrunner/testdata/fake-claude", installed)
	capture := filepath.Join(dir, "capture")
	for _, name := range []string{"stream.jsonl", "control.jsonl", "meta.json"} {
		smokeCopyFile(t, filepath.Join("../../testdata/smoke-api/capture", name), filepath.Join(capture, name), 0600)
	}
	resources := filepath.Join(dir, "resources")
	config, err := json.Marshal(map[string]any{"edits": []string{}, "capture": capture, "version": "2.1.346 (Claude Code)", "control_log": filepath.Join(dir, "controls")})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(resources, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(resources, "fake-claude.json"), config, 0600); err != nil {
		t.Fatal(err)
	}
	// A plain-file fake finds its configuration by this marker at its end.
	file, err := os.OpenFile(installed, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := file.WriteString("\nPQL-FAKE-RESOURCES:" + resources + "\n")
	if err = errors.Join(writeErr, file.Close()); err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(installed)
}

func smokeRun(t *testing.T, binary string, env []string, args ...string) (int, []byte, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = env
	var out, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	return code, out.Bytes(), diagnostic.Bytes()
}

// smokeApproval states the plan the arguments make and returns it with the
// approval string it prints.
func smokeApproval(t *testing.T, binary string, env []string, args []string) (strictjson.Object, string) {
	t.Helper()
	code, out, diagnostic := smokeRun(t, binary, env, append(append([]string{}, args...), "--plan-only", "--json")...)
	if code != 6 {
		t.Fatalf("plan-only exit %d: %s %s", code, out, diagnostic)
	}
	value, ok := strictjson.Read(out, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	document, isObject := value.(strictjson.Object)
	if !ok || !isObject {
		t.Fatalf("plan is not one JSON object: %s", out)
	}
	digest, err := plan.PlanDigest(document)
	if err != nil {
		t.Fatal(err)
	}
	totals, _ := document["totals"].(strictjson.Object)
	return document, fmt.Sprintf("%s:%v:%v:%v", digest, totals["calls"], totals["cost"], document["nonce"])
}

// U21: a whole smoke-1 rehearsal runs through the released binaries against
// the fake Claude Code and the smoke API: a plan at cap 0 with the credential
// variables unset, the setup run, a plan at a cap, and the approved run. Both
// get_item and create_item reach the API log. No real Claude Code, no model
// call and no Claude credential is involved.
func TestSmokeRehearsalReleased(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the released binaries")
	}
	engine := pql.U18ReleaseBinary(t, "")
	work := t.TempDir()
	apiBinary := smokeBuild(t, "testdata/smoke-api", filepath.Join(work, "smoke-api"))
	api := startSmokeAPI(t, apiBinary, filepath.Join(work, "api.log"), 0)
	t.Cleanup(func() {
		if api.cmd.ProcessState == nil {
			_ = api.stop(t)
		}
	})

	// The subject file: the tracked file with the origin's port rewritten, a
	// built subject beside it, and the seed folder.
	dir := filepath.Join(work, "subject")
	raw, err := os.ReadFile("../../testdata/smoke-api/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	const placeholder = `"origin": "http://127.0.0.1:1"`
	if bytes.Count(raw, []byte(placeholder)) != 1 {
		t.Fatal("the tracked subject file has no single origin placeholder")
	}
	raw = bytes.Replace(raw, []byte(placeholder), []byte(`"origin": "`+api.origin()+`"`), 1)
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	subjectFile := filepath.Join(dir, "subject.json")
	if err = os.WriteFile(subjectFile, raw, 0600); err != nil {
		t.Fatal(err)
	}
	smokeCopyFile(t, formtest.BuildLive(t, "known_good"), filepath.Join(dir, "bin", "subject"), 0700)
	if err = os.CopyFS(filepath.Join(dir, "empty-store"), os.DirFS("../../testdata/smoke-api/empty-store")); err != nil {
		t.Fatal(err)
	}

	// The engine's store lives under the user's config directory, which the
	// process finds from HOME; the directory's parent must exist.
	home := filepath.Join(work, "home")
	config := ".config"
	if runtime.GOOS == "darwin" {
		config = filepath.Join("Library", "Application Support")
	}
	if err = os.MkdirAll(filepath.Join(home, config), 0700); err != nil {
		t.Fatal(err)
	}
	fakeBin := smokeFakeClaude(t)
	base := []string{"HOME=" + home, "PATH=" + fakeBin + ":/usr/bin:/bin:/usr/sbin:/sbin"}
	withCredentials := append(append([]string{}, base...), "LIVE_SUBJECT_API_KEY="+smokeKey, "PQL_SMOKE_CLAUDE_TOKEN=synthetic-claude-credential")
	grade := func(cap string) []string {
		return []string{"grade", subjectFile, "--mode", "live", "--scope", "steering", "--steering-cap", cap}
	}

	// A plan with the credential variables unset states a plan and exits 6.
	document, _ := smokeApproval(t, engine, base, grade("0"))
	if document["steering"] == nil {
		t.Fatal("the plan has no steering block")
	}
	// The setup run: approve a cap-0 plan. It records the tool list and stops
	// before any trial.
	setupArgs := grade("0")
	_, approval := smokeApproval(t, engine, withCredentials, setupArgs)
	code, out, diagnostic := smokeRun(t, engine, withCredentials, append(append([]string{}, setupArgs...), "--approve", approval, "--json")...)
	t.Logf("setup run: exit %d\nstdout: %.1500s\nstderr: %.1500s", code, out, diagnostic)
	if !bytes.Contains(out, []byte(`"condition_changed"`)) && !bytes.Contains(diagnostic, []byte("condition_changed")) {
		t.Fatalf("the setup run did not stop with condition_changed")
	}
	if launches, _ := filepath.Glob(filepath.Join(home, "*", "*", "pql", "steering", "*", "*", "launch.json")); len(launches) != 0 {
		t.Fatalf("the setup run started %d trials", len(launches))
	}
	if before := readSmokeLog(t, api.log); len(before) == 0 {
		t.Fatal("the identity check never reached the API")
	}

	// The second plan and the approved run.
	runArgs := grade("15")
	_, approval = smokeApproval(t, engine, withCredentials, runArgs)
	code, out, diagnostic = smokeRun(t, engine, withCredentials, append(append([]string{}, runArgs...), "--approve", approval, "--json")...)
	t.Logf("approved run: exit %d\nstderr: %.1500s", code, diagnostic)
	if code == 70 || code == 2 {
		t.Fatalf("the run was refused or faulted: exit %d\n%s\n%s", code, out, diagnostic)
	}
	var report struct {
		Steering struct {
			Complete bool   `json:"complete"`
			Stop     string `json:"stop"`
			Trials   int    `json:"trials"`
			Errored  int    `json:"errored"`
		} `json:"steering"`
	}
	// A grade that ends with a failing exit writes its report to standard error.
	last := diagnostic[bytes.LastIndexByte(bytes.TrimSpace(diagnostic), '\n')+1:]
	if err = json.Unmarshal(last, &report); err != nil || report.Steering.Stop != "completed" || !report.Steering.Complete || report.Steering.Trials != 32 || report.Steering.Errored != 0 {
		t.Fatalf("the run did not complete 32 trials: %v %+v", err, report.Steering)
	}

	// Both tools reached the API, with the credential, and no credential value
	// is in the log.
	rawLog, err := os.ReadFile(api.log)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(rawLog, []byte(smokeKey)) {
		t.Fatal("the API log holds the credential value")
	}
	reads, writes := 0, 0
	for _, line := range readSmokeLog(t, api.log) {
		switch {
		case line.Method == "GET" && line.Path == "/api/widgets/b" && line.CredentialPresent:
			reads++
		case line.Method == "POST" && line.Path == "/api/widgets" && line.Query == "grade=gold" && line.CredentialPresent:
			writes++
		}
	}
	// The one capture calls both tools in every trial, and 32 trials ran.
	if reads != 32 || writes != 32 {
		t.Fatalf("API log holds %d get_item and %d create_item requests, want 32 of each", reads, writes)
	}

	// The trial store, in the temporary home.
	var records []string
	if err = filepath.WalkDir(home, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr == nil && !entry.IsDir() {
			rel, _ := filepath.Rel(home, path)
			records = append(records, rel)
		}
		return walkErr
	}); err != nil {
		t.Fatal(err)
	}
	t.Logf("store files: %d\n%s", len(records), strings.Join(records, "\n"))
	observations, _ := filepath.Glob(filepath.Join(home, "*", "*", "*", "steering", "*", "*", "observation.json"))
	if len(observations) == 0 {
		observations, _ = filepath.Glob(filepath.Join(home, "*", "*", "steering", "*", "*", "observation.json"))
	}
	if len(observations) != 32 {
		t.Fatalf("got %d observation records, want 32 (16 trials for each of 2 prompts)", len(observations))
	}
	// Show the store's layout: each record's top-level names, from one trial.
	trial := filepath.Dir(observations[0])
	for _, name := range []string{"launch.json", "process.json", "sent.json", "observation.json"} {
		var object map[string]any
		data, err := os.ReadFile(filepath.Join(trial, name))
		if err != nil || json.Unmarshal(data, &object) != nil {
			t.Fatalf("%s unreadable: %v", name, err)
		}
		t.Logf("%s keys: %v", name, sortedKeys(object))
	}
	for _, name := range []string{"../frozen.json", "../pools.json"} {
		var object map[string]any
		data, err := os.ReadFile(filepath.Join(trial, name))
		if err != nil || json.Unmarshal(data, &object) != nil {
			t.Fatalf("%s unreadable: %v", name, err)
		}
		t.Logf("%s keys: %v", filepath.Base(name), sortedKeys(object))
	}
	if data, err := os.ReadFile(filepath.Join(trial, "observation.json")); err == nil {
		var object map[string]any
		_ = json.Unmarshal(data, &object)
		t.Logf("observation calls: %.800v\nevents: %.400v\nfirst_call: %v transcript: %v", object["calls"], object["events"], object["first_call"], object["transcript"])
	}
	if data, err := os.ReadFile(filepath.Join(trial, "transcript.jsonl")); err == nil {
		first, _, _ := bytes.Cut(data, []byte("\n"))
		var object map[string]any
		_ = json.Unmarshal(first, &object)
		channels := map[string]int{}
		for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
			var entry struct {
				Channel string `json:"channel"`
			}
			_ = json.Unmarshal(line, &entry)
			if entry.Channel == "journal" && channels["journal"] == 0 {
				t.Logf("first journal line: %.400s", line)
			}
			channels[entry.Channel]++
		}
		t.Logf("transcript channels: %v", channels)
		t.Logf("transcript lines: %d, first line keys: %v %.300s", bytes.Count(data, []byte("\n")), sortedKeys(object), first)
	}
	outcomes := map[string]int{}
	for _, path := range observations {
		var object map[string]any
		data, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(data, &object) != nil {
			t.Fatalf("%s unreadable: %v", path, err)
		}
		outcomes[fmt.Sprint(object["prompt"], " ", object["outcome"], " ", object["end"], " ", object["errored_row"])]++
	}
	t.Logf("outcomes: %v", outcomes)
}

func sortedKeys(object map[string]any) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
