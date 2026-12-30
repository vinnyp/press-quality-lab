package main_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	pql "github.com/vinnyp/press-quality-lab/cmd/pql"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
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
	cmd     *exec.Cmd
	port    int
	log     string
	exited  chan struct{} // closed once the waiter goroutine has stored waitErr
	waitErr error         // the result of cmd.Wait, valid after exited is closed
}

// hasExited reports whether the program has been waited for.
func (a *smokeAPI) hasExited() bool {
	select {
	case <-a.exited:
		return true
	default:
		return false
	}
}

func startSmokeAPI(t *testing.T, binary, log string, port int) *smokeAPI {
	t.Helper()
	portFile := filepath.Join(t.TempDir(), "port")
	cmd := exec.Command(binary, "--port", fmt.Sprint(port), "--log", log, "--port-file", portFile)
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	api := &smokeAPI{cmd: cmd, log: log, exited: make(chan struct{})}
	go func() {
		api.waitErr = cmd.Wait()
		close(api.exited)
	}()
	t.Cleanup(func() {
		if !api.hasExited() {
			if err := api.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
				t.Errorf("kill smoke API: %v", err)
			}
			<-api.exited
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
	case <-a.exited:
		return a.waitErr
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
	defer func() {
		if err := file.Close(); err != nil {
			t.Errorf("close %s: %v", path, err)
		}
	}()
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
	pql.CachedPackageBuild(t, pkg, "", out)
	return out
}

// U21: the smoke API keeps its port and its log across two client runs, logs
// the body and the presence of the credential and never a credential value, and
// exits 0 on SIGTERM.
func TestSmokeAPILogAndPort(t *testing.T) {
	binary := smokeBuild(t, "testdata/smoke-api", filepath.Join(t.TempDir(), "smoke-api"))
	log := filepath.Join(t.TempDir(), "api.log")
	api := startSmokeAPI(t, binary, log, 0)
	sent := 0
	do := func(method, path, contentType, body, key string, wantStatus int) {
		t.Helper()
		request, err := http.NewRequest(method, api.origin()+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if key != "" {
			request.Header.Set("X-API-Key", key)
		}
		if contentType != "" {
			request.Header.Set("Content-Type", contentType)
		}
		response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
		if err != nil {
			t.Fatal(err)
		}
		// The line is logged before the request is served, so a client that
		// has the reply's headers finds its request in the log.
		sent++
		got := readSmokeLog(t, log)
		if _, err := io.Copy(io.Discard, response.Body); err != nil {
			t.Errorf("%s %s: drain reply body: %v", method, path, err)
		}
		if err := response.Body.Close(); err != nil {
			t.Errorf("%s %s: close reply body: %v", method, path, err)
		}
		if response.StatusCode != wantStatus {
			t.Fatalf("%s %s: status %d, want %d", method, path, response.StatusCode, wantStatus)
		}
		if len(got) != sent {
			t.Fatalf("after the reply to %s %s the log holds %d lines, want %d", method, path, len(got), sent)
		}
	}
	const jsonType = "application/json"
	// First client run.
	do("GET", "/api/widgets/b", "", "", smokeKey, 200)
	// Second client run, a separate connection pool and a later time.
	do("POST", "/api/widgets?grade=gold", jsonType, `{"note":"plain","count":2}`, smokeKey, 201)
	do("POST", "/api/widgets?grade=silver", jsonType, `{"note":"`+smokeKey+`"}`, "", 401)
	do("GET", "/api/widgets?token="+smokeKey, "", "", "", 401)
	// The key in the path, a body that is not JSON, and a presented key that
	// is not the constant one, in the path and in the query.
	do("GET", "/api/widgets/"+smokeKey, "", "", "", 401)
	do("POST", "/api/widgets", "text/plain", "not json", smokeKey, 201)
	do("GET", "/api/widgets/other-secret-7?k=other-secret-7", "", "", "other-secret-7", 401)
	do("GET", "/api/widgets/pql-synthetic-elsewhere?k=pql-synthetic-elsewhere", "", "", "", 401)
	if err := api.stop(t); err != nil {
		t.Fatalf("exit after SIGTERM: %v", err)
	}
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{smokeKey, "other-secret-7", "pql-synthetic-elsewhere"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatalf("the log holds %q: %s", secret, raw)
		}
	}
	lines := readSmokeLog(t, log)
	want := []smokeLine{
		{Method: "GET", Path: "/api/widgets/b", Query: "", Body: nil, CredentialPresent: true},
		{Method: "POST", Path: "/api/widgets", Query: "grade=gold", Body: map[string]any{"note": "plain", "count": float64(2)}, CredentialPresent: true},
		{Method: "POST", Path: "/api/widgets", Query: "grade=silver", Body: "<redacted>", CredentialPresent: false},
		{Method: "GET", Path: "/api/widgets", Query: "token=<redacted>", Body: nil, CredentialPresent: false},
		{Method: "GET", Path: "/api/widgets/<redacted>", Query: "", Body: nil, CredentialPresent: false},
		{Method: "POST", Path: "/api/widgets", Query: "", Body: nil, CredentialPresent: true},
		{Method: "GET", Path: "/api/widgets/<redacted>", Query: "k=<redacted>", Body: nil, CredentialPresent: true},
		{Method: "GET", Path: "/api/widgets/<redacted>", Query: "k=<redacted>", Body: nil, CredentialPresent: false},
	}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines: %s", len(lines), raw)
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
	do("GET", "/api/widgets/c", "", "", smokeKey, 200)
	if err := again.stop(t); err != nil {
		t.Fatal(err)
	}
	if got := readSmokeLog(t, log); len(got) != len(want)+1 || got[len(want)].Path != "/api/widgets/c" {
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
	if err = testexecfile.WriteFile(to, data, mode); err != nil {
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
	totals, ok := document["totals"].(strictjson.Object)
	if !ok {
		t.Fatalf("plan has no totals object: %s", out)
	}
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
		if !api.hasExited() {
			if err := api.stop(t); err != nil {
				t.Logf("smoke API exit at cleanup: %v", err)
			}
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
	storeRoot := smokeStoreRoot(home)
	if err = os.MkdirAll(filepath.Dir(storeRoot), 0700); err != nil {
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
	if launches := smokeStoreRecords(t, storeRoot, "launch.json"); len(launches) != 0 {
		t.Fatalf("the setup run started %d trials", len(launches))
	}
	identity := 0
	for _, line := range readSmokeLog(t, api.log) {
		if line.Path == smokeIdentityPath {
			identity++
			if line.Method != "GET" || line.CredentialPresent {
				t.Fatalf("identity check line: %+v, want a GET with no credential", line)
			}
		}
	}
	if identity == 0 {
		t.Fatal("the identity check never reached the API")
	}

	// The second plan and the approved run.
	runArgs := grade("15")
	since := time.Now().UTC().Truncate(time.Second).Add(-time.Second)
	recordsBefore := smokeRecordPaths(t, storeRoot)
	_, approval = smokeApproval(t, engine, withCredentials, runArgs)
	code, out, diagnostic = smokeRun(t, engine, withCredentials, append(append([]string{}, runArgs...), "--approve", approval, "--json")...)
	if code != 1 {
		t.Fatalf("approved run exit %d, want 1\n%s\n%s", code, out, diagnostic)
	}
	var report struct {
		Steering struct {
			Complete bool   `json:"complete"`
			Stop     string `json:"stop"`
			Trials   int    `json:"trials"`
			Errored  int    `json:"errored"`
		} `json:"steering"`
	}
	// A grade that ends with exit 1 writes its report, as one line, last on
	// standard error; the report of an exit 0 grade is on standard output.
	last := diagnostic[bytes.LastIndexByte(bytes.TrimSpace(diagnostic), '\n')+1:]
	if err = json.Unmarshal(last, &report); err != nil || report.Steering.Stop != "completed" || !report.Steering.Complete || report.Steering.Trials != 32 || report.Steering.Errored != 0 {
		t.Fatalf("the run did not complete 32 trials: %v %+v", err, report.Steering)
	}

	// Both tools reached the API, with the credential, and no credential value
	// is in the log. The identity check is the only other request.
	rawLog, err := os.ReadFile(api.log)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(rawLog, []byte(smokeKey)) {
		t.Fatal("the API log holds the credential value")
	}
	reads, writes, identities := 0, 0, 0
	for _, line := range readSmokeLog(t, api.log) {
		switch {
		case line.Method == "GET" && line.Path == "/api/widgets/b" && line.CredentialPresent:
			reads++
		case line.Method == "POST" && line.Path == "/api/widgets" && line.Query == "grade=gold" && line.CredentialPresent:
			writes++
		case line.Method == "GET" && line.Path == smokeIdentityPath && !line.CredentialPresent && line.Query == "" && line.Body == nil:
			identities++
		default:
			t.Fatalf("unexpected API request: %+v", line)
		}
	}
	// The one capture calls both tools in every trial, and 32 trials ran.
	if reads != 32 || writes != 32 || identities == 0 {
		t.Fatalf("API log holds %d get_item, %d create_item and %d identity requests, want 32, 32 and at least one", reads, writes, identities)
	}

	// The trial store, in the temporary home: 16 trials for each of 2 prompts.
	observations := smokeStoreRecords(t, storeRoot, "observation.json")
	if len(observations) != 32 {
		t.Fatalf("got %d observation records, want 32", len(observations))
	}
	outcomes := map[string]int{}
	for _, path := range observations {
		var object struct {
			Prompt     string `json:"prompt"`
			Outcome    string `json:"outcome"`
			End        string `json:"end"`
			ErroredRow any    `json:"errored_row"`
		}
		data, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(data, &object) != nil {
			t.Fatalf("%s unreadable: %v", path, err)
		}
		outcomes[fmt.Sprint(object.Prompt, " ", object.Outcome, " ", object.End, " errored=", object.ErroredRow)]++
	}
	wantOutcomes := map[string]int{
		"look-up-item held result errored=<nil>": 16,
		"add-item not_held result errored=<nil>": 16,
	}
	if fmt.Sprint(outcomes) != fmt.Sprint(wantOutcomes) {
		t.Fatalf("outcomes %v, want %v", outcomes, wantOutcomes)
	}

	// The independent comparison reads the real store, the API log and the
	// run's stored record, whose steering member lists the run's trials and
	// launch failures (the report on standard error holds only their counts).
	smokeCompare(t, filepath.Dir(filepath.Dir(observations[0])), api.log, smokeRunRecord(t, storeRoot, recordsBefore), since)
}

// smokeIdentityPath is the identity check the engine makes before any grade.
const smokeIdentityPath = "/.well-known/pql-fake-api-identity"

// smokeStoreRoot is where the engine keeps its store for a home directory: one
// level under the config directory on Linux, two on macOS.
func smokeStoreRoot(home string) string {
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "pql")
	}
	return filepath.Join(home, ".config", "pql")
}

// smokeRecordPaths lists the stored records: the engine keeps each record at
// <root>/<subject key>/<digest>.json, beside the steering directory.
func smokeRecordPaths(t *testing.T, root string) map[string]bool {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(root, "*", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	set := map[string]bool{}
	for _, path := range paths {
		set[path] = true
	}
	return set
}

// smokeRunRecord returns the one record with a steering member that was not
// stored before the approved run.
func smokeRunRecord(t *testing.T, root string, before map[string]bool) []byte {
	t.Helper()
	var found [][]byte
	for path := range smokeRecordPaths(t, root) {
		if before[path] {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var document struct {
			Steering *struct {
				Trials []any `json:"trials"`
			} `json:"steering"`
		}
		if json.Unmarshal(data, &document) == nil && document.Steering != nil && document.Steering.Trials != nil {
			found = append(found, data)
		}
	}
	if len(found) != 1 {
		t.Fatalf("found %d new stored records with a steering member, want 1", len(found))
	}
	return found[0]
}

// smokeStoreRecords lists the named record in each trial of the store. It fails
// the test when the store root or its steering directory does not exist, so a
// wrong location is never read as an empty store.
func smokeStoreRecords(t *testing.T, root, name string) []string {
	t.Helper()
	if info, err := os.Stat(filepath.Join(root, "steering")); err != nil || !info.IsDir() {
		t.Fatalf("no store directory at %s: %v", filepath.Join(root, "steering"), err)
	}
	records, err := filepath.Glob(filepath.Join(root, "steering", "*", "*", name))
	if err != nil {
		t.Fatal(err)
	}
	return records
}

// smokeCompare runs the independent comparison script over the run's store and
// API log and asserts its verdict.
func smokeCompare(t *testing.T, namespace, apiLog string, record []byte, since time.Time) {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal("python3 is not on PATH: the comparison control must not report a pass it did not evaluate")
	}
	recordPath := filepath.Join(t.TempDir(), "record.json")
	if err = os.WriteFile(recordPath, record, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(python, "-I", "-B", "scripts/compare-steering-smoke.py", "--smoke", "1", "--store", namespace, "--api-log", apiLog, "--write-tool", "create_item", "--record", recordPath, "--since", since.Format(time.RFC3339), "--json")
	cmd.Dir = "../.."
	var out, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	if err = cmd.Run(); err != nil {
		t.Fatalf("comparison script: %v\n%s\n%s", err, out.Bytes(), diagnostic.Bytes())
	}
	var result struct {
		API struct {
			Expected int `json:"expected"`
			Seen     int `json:"seen"`
		} `json:"api"`
		Run struct {
			Trials           int `json:"trials"`
			Errored          int `json:"errored"`
			ListingRechecked int `json:"listing_rechecked_trials"`
		} `json:"run"`
		Differences []any `json:"differences"`
		Incomplete  []any `json:"incomplete"`
		OwnerReview []any `json:"owner_review"`
	}
	if err = json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("comparison output: %v\n%s", err, out.Bytes())
	}
	if result.API.Expected != 64 || result.API.Seen != 64 || result.Run.Trials != 32 || result.Run.Errored != 0 || result.Run.ListingRechecked != 32 || result.Differences == nil || len(result.Differences) != 0 || result.Incomplete == nil || len(result.Incomplete) != 0 || result.OwnerReview == nil || len(result.OwnerReview) != 0 {
		t.Fatalf("comparison verdict: %+v\n%s", result, out.Bytes())
	}
}
