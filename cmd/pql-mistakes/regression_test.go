package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
)

// Run the actual command in a fresh process so cwd, signals and exit status
// have the same boundary as a user invocation. Only the root identity is faked.
func TestRunnerCommandHelper(t *testing.T) {
	if os.Getenv("PQL_MISTAKE_COMMAND_HELPER") != "1" {
		return
	}
	effectiveUID = func() int { return 1000 }
	if os.Getenv("PQL_MISTAKE_ROOT_CONTROL") == "1" {
		effectiveUID = func() int { return 0 }
	}
	args := os.Args
	for i, arg := range args {
		if arg == "--" {
			os.Exit(cli(args[i+1:], os.Stdout, os.Stderr))
		}
	}
	t.Fatal("missing helper separator")
}

func commandFixture(t *testing.T) engine {
	t.Helper()
	e, ms := fixture(t)
	for _, spec := range specifications {
		put(t, e.Root, "docs/specs/"+spec+"/rules.md", "- **X1.** synthetic rule\n")
		m := ms[0]
		m.ID = spec + "-sample"
		m.Test.Job = "gate"
		m.WrongWire = json.RawMessage(`"2"`)
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		put(t, e.Root, "docs/specs/"+spec+"/mistakes/"+m.ID+".json", string(data))
		put(t, e.Root, "docs/specs/"+spec+"/CHANGES.md", "| Rule | Seeded mistake |\n| --- | --- |\n| X1 | "+m.ID+" |\n")
	}
	put(t, e.Root, "docs/specs/approved.json", `{"approved":[]}`)
	version, err := e.X.command(e.Root, "go", "env", "GOVERSION")
	if err != nil {
		t.Fatal(err)
	}
	put(t, e.Root, ".go-version", strings.TrimPrefix(strings.TrimSpace(string(version)), "go"))
	if err := e.X.commit(e.Root); err != nil {
		t.Fatal(err)
	}
	tools := filepath.Join(filepath.Dir(e.Root), "tools")
	if err := os.MkdirAll(tools, 0700); err != nil {
		t.Fatal(err)
	}
	if err := testexecfile.WriteFile(filepath.Join(tools, "uv"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	e.X.Env = append(e.X.Env, "PQL_MISTAKE_COMMAND_HELPER=1", "UV_CACHE_DIR="+filepath.Join(tools, "cache"), "UV_PYTHON_INSTALL_DIR="+filepath.Join(tools, "python"))
	setEnvironment(&e.X, "PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	e.X.Limit = 30 * time.Second
	return e
}

func setEnvironment(x *executor, key, value string) {
	filtered := make([]string, 0, len(x.Env)+1)
	for _, entry := range x.Env {
		if !strings.HasPrefix(entry, key+"=") {
			filtered = append(filtered, entry)
		}
	}
	x.Env = append(filtered, key+"="+value)
}
func runCommand(t *testing.T, e engine, args ...string) (string, int) {
	t.Helper()
	output, err := e.X.command(e.Root, append([]string{os.Args[0], "-test.run=^TestRunnerCommandHelper$", "--"}, args...)...)
	code := 0
	if err != nil {
		// The executor preserves exec.ExitError; its ExitCode method gives the
		// command's real status without depending on its last output line.
		exit, ok := err.(interface{ ExitCode() int })
		if !ok {
			t.Fatalf("command: %s %v", output, err)
		}
		code = exit.ExitCode()
	}
	return string(output), code
}
func TestRealCommandRefusals(t *testing.T) {
	t.Parallel()
	e := commandFixture(t)
	for _, row := range []struct {
		name, want string
		args       []string
		setup      func()
	}{
		{"no_flag", "--throwaway-environment is required", nil, func() {}},
		{"root", "must not run as root", []string{"--throwaway-environment"}, func() { setEnvironment(&e.X, "PQL_MISTAKE_ROOT_CONTROL", "1") }},
		{"dirty", "tree has uncommitted changes", []string{"--throwaway-environment"}, func() { setEnvironment(&e.X, "PQL_MISTAKE_ROOT_CONTROL", "0"); put(t, e.Root, "foreign.txt", "dirty") }},
		{"version", "wrong Go version", []string{"--throwaway-environment"}, func() {
			if err := os.Remove(filepath.Join(e.Root, "foreign.txt")); err != nil {
				t.Fatal(err)
			}
			put(t, e.Root, ".go-version", "0.0.0")
			if err := e.X.commit(e.Root); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			row.setup()
			output, code := runCommand(t, e, row.args...)
			want := "Refused: " + row.want + "\nResult: refused; caught=0 not_caught=0 not_evaluated=0 pending=0 waived=0\n"
			if code != 2 || !strings.HasSuffix(output, want) {
				t.Fatalf("exit=%d output=%s want=%s", code, output, want)
			}
		})
	}
	version, err := e.X.command(e.Root, "go", "env", "GOVERSION")
	if err != nil {
		t.Fatal(err)
	}
	put(t, e.Root, ".go-version", strings.TrimPrefix(strings.TrimSpace(string(version)), "go"))
	if err := e.X.commit(e.Root); err != nil {
		t.Fatal(err)
	}
	tools := filepath.Join(filepath.Dir(e.Root), "tools")
	if err := testexecfile.WriteFile(filepath.Join(tools, "uv"), []byte("#!/bin/sh\nprintf 'synthetic missing schema\\n' >&2\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	output, code := runCommand(t, e, "--throwaway-environment")
	want := "Refused: offline jsonschema==4.23.0 is missing; fetch it with the network on using uv run --with jsonschema==4.23.0 python -c \"import jsonschema\".\nsynthetic missing schema\n: exit status 1\nResult: refused; caught=0 not_caught=0 not_evaluated=0 pending=0 waived=0\n"
	if code != 2 || !strings.HasSuffix(output, want) {
		t.Fatalf("exit=%d output=%s want=%s", code, output, want)
	}
	if err := testexecfile.WriteFile(filepath.Join(tools, "uv"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	output, code = runCommand(t, e, "--throwaway-environment", "--only=missing")
	want = "Refused: unknown selected mistake \"missing\"\nResult: refused; caught=0 not_caught=0 not_evaluated=0 pending=0 waived=0\n"
	if code != 2 || !strings.HasSuffix(output, want) {
		t.Fatalf("exit=%d output=%s", code, output)
	}
}
func TestRealCommandResults(t *testing.T) {
	t.Parallel()
	e := commandFixture(t)
	for _, row := range []struct {
		name   string
		args   []string
		code   int
		change bool
	}{
		{"complete", []string{"--throwaway-environment", "--jobs=4"}, 0, false},
		{"partial", []string{"--throwaway-environment", "--only=judge-sample"}, 3, false},
		{"uncaught", []string{"--throwaway-environment", "--only=judge-sample"}, 1, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			if row.change {
				p := filepath.Join(e.Root, "docs/specs/judge/mistakes/judge-sample.json")
				data := readControl(t, p)
				data = strings.Replace(data, `"find":"var Value = 1","replace":"var Value = 2"`, `"find":"ordinary comment","replace":"different comment"`, 1)
				put(t, e.Root, "docs/specs/judge/mistakes/judge-sample.json", data)
				if err := e.X.commit(e.Root); err != nil {
					t.Fatal(err)
				}
			}
			output, code := runCommand(t, e, row.args...)
			if code != row.code || !strings.Contains(output, fmt.Sprintf("exit=%d\n", row.code)) {
				t.Fatalf("exit=%d want=%d output=%s", code, row.code, output)
			}
			if row.code == 0 && !strings.Contains(output, "caught=3 not_caught=0 not_evaluated=0 pending=0 waived=0 applies=0 total=3") {
				t.Fatal(output)
			}
			if row.code == 1 && !strings.Contains(output, "judge-sample: Not caught") {
				t.Fatal(output)
			}
		})
	}
}
func TestRealCheckFailuresAndLinux(t *testing.T) {
	t.Parallel()
	e := commandFixture(t)
	put(t, e.Root, "host_linux.go", "package controls\nconst Host = 1\n")
	p := "docs/specs/judge/mistakes/judge-sample.json"
	data := readControl(t, filepath.Join(e.Root, p))
	data = strings.Replace(data, `"file":"engine.go","find":"var Value = 1","replace":"var Value = 2"`, `"file":"host_linux.go","find":"const Host = 1","replace":"const Host = 2"`, 1)
	put(t, e.Root, p, data)
	output, code := runCommand(t, e, "--check")
	if code != 0 || !strings.Contains(output, "judge-sample: Applies") {
		t.Fatalf("linux: exit=%d %s", code, output)
	}
	put(t, e.Root, p, strings.Replace(data, "const Host = 1", "const Host = 9", 1))
	output, code = runCommand(t, e, "--check")
	if code != 2 || !strings.Contains(output, "matches 0 times") {
		t.Fatalf("stale: exit=%d %s", code, output)
	}
	put(t, e.Root, p, data)
	put(t, e.Root, "docs/specs/judge/CHANGES.md", "| Rule | Seeded mistake |\n| --- | --- |\n| X1 | judge-sample |\nX1 | none: dropped bar |\n")
	output, code = runCommand(t, e, "--check")
	if code != 2 || !strings.Contains(output, "Refused: judge CHANGES.md:4: table row lacks leading bar\n") {
		t.Fatalf("changes: exit=%d %s", code, output)
	}
}
func TestMultilineAndForeignPackage(t *testing.T) {
	events := `{"Action":"run","Package":"p","Test":"TestA"}
{"Action":"output","Package":"foreign","Test":"TestA","Output":"foreign wrong result","OutputType":"error"}
{"Action":"output","Package":"p","Test":"TestA","Output":"first line\n","OutputType":"error"}
{"Action":"output","Package":"p","Test":"TestA","Output":"wrong result\n","OutputType":"error-continue"}
{"Action":"fail","Package":"p","Test":"TestA"}`
	got, err := observe(strings.NewReader(events), "p", "TestA")
	if err != nil || got.Assertion != "first line\nwrong result\n" || !got.Failed || strings.Contains(got.Output, "foreign") {
		t.Fatalf("%+v %v", got, err)
	}
}
func TestFourWorkerProcessorShare(t *testing.T) {
	t.Parallel()
	e, ms := fixture(t)
	source := readControl(t, filepath.Join(e.Root, "engine_test.go"))
	source = strings.Replace(source, `if Dead { t.Fatal("dead engine output") }`, fmt.Sprintf(`if Dead { t.Fatal("dead engine output") }; if os.Getenv("GOMAXPROCS") != %q {t.Fatalf("processor share=%%q",os.Getenv("GOMAXPROCS"))}`, fmt.Sprint(max(1, runtime.NumCPU()/4))), 1)
	put(t, e.Root, "engine_test.go", source)
	if err := e.X.commit(e.Root); err != nil {
		t.Fatal(err)
	}
	rs, err := e.run(ms, nil)
	if err != nil || len(rs) != 1 || rs[0].State != "Caught" {
		t.Fatalf("%+v %v", rs, err)
	}
}
func TestJobEnvironmentAndUV(t *testing.T) {
	root := scratch(t)
	body := `#!/bin/sh
set -eu
[ "$1 $2 $3 $4 $5 $6" = 'run --offline --with jsonschema==4.23.0 -- go' ]
[ "$7" = version ]
[ "$PQL_TEST_JOB" = "$EXPECTED_JOB_PATH" ]
printf 'job environment and uv reached\n'
`
	if err := testexecfile.WriteFile(filepath.Join(root, "uv"), []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	x := executor{Env: []string{"PATH=" + os.Getenv("PATH"), "EXPECTED_JOB_PATH=" + root + "/output"}, Limit: time.Second}
	j := selectedJob(job{UV: true, Environment: map[string]string{"PQL_TEST_JOB": "{work}/output"}}, testRef{Package: "./"}, root)
	out, err := x.goCommand(root, j, "version")
	if err != nil || string(out) != "job environment and uv reached\n" {
		t.Fatalf("%q %v", out, err)
	}
	if bytes.Contains([]byte(strings.Join(x.Env, "\n")), []byte("PQL_TEST_JOB=")) {
		t.Fatal("parent environment changed")
	}
}

func TestPinnedDetachedCommit(t *testing.T) {
	t.Parallel()
	e, ms := fixture(t)
	original, err := e.X.git(e.Root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := e.X.git(e.Root, "checkout", "--detach", "--quiet"); err != nil {
		t.Fatalf("detach: %s %v", out, err)
	}
	put(t, e.Root, "engine.go", strings.Replace(readControl(t, filepath.Join(e.Root, "engine.go")), "ordinary comment", "detached marker", 1))
	if err := e.X.commit(e.Root); err != nil {
		t.Fatal(err)
	}
	pinned, err := e.X.git(e.Root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := e.X.git(e.Root, "checkout", "--detach", "--quiet", strings.TrimSpace(string(original))); err != nil {
		t.Fatalf("checkout: %s %v", out, err)
	}
	e.Commit = strings.TrimSpace(string(pinned))
	ms[0].Edits = append(ms[0].Edits, edit{File: "engine.go", Find: "detached marker", Replace: "changed marker"})
	rs, err := e.run(ms, nil)
	if err != nil || len(rs) != 1 || rs[0].State != "Caught" {
		t.Fatalf("detached pinned commit: %+v %v", rs, err)
	}
}

func TestSourceCommitDuringRun(t *testing.T) {
	e, ms := fixture(t)
	realGit, err := e.X.command(e.Root, "sh", "-c", "command -v git")
	if err != nil {
		t.Fatal(err)
	}
	tools := filepath.Join(filepath.Dir(e.Root), "git-tools")
	if err := os.Mkdir(tools, 0700); err != nil {
		t.Fatal(err)
	}
	// The first clone advances the source after run has read its commit. The
	// snapshot and every worker must still check out the captured revision.
	script := `#!/bin/sh
set -eu
if [ "$1" = clone ] && [ ! -f "$PQL_FIXTURE_SOURCE/advanced" ]; then
 sed 's/var Value = 1/var Value = 3/' "$PQL_FIXTURE_SOURCE/engine.go" > "$PQL_FIXTURE_SOURCE/next"
 cat "$PQL_FIXTURE_SOURCE/next" > "$PQL_FIXTURE_SOURCE/engine.go"
 printf advanced > "$PQL_FIXTURE_SOURCE/advanced"
 "$REAL_GIT" -C "$PQL_FIXTURE_SOURCE" -c user.name='Synthetic Builder' -c user.email=builder@users.noreply.github.com add --all
 "$REAL_GIT" -C "$PQL_FIXTURE_SOURCE" -c user.name='Synthetic Builder' -c user.email=builder@users.noreply.github.com commit --quiet -m 'test: advance synthetic source'
fi
exec "$REAL_GIT" "$@"
`
	if err := testexecfile.WriteFile(filepath.Join(tools, "git"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	setEnvironment(&e.X, "REAL_GIT", strings.TrimSpace(string(realGit)))
	setEnvironment(&e.X, "PQL_FIXTURE_SOURCE", e.Root)
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	setEnvironment(&e.X, "PATH", os.Getenv("PATH"))
	before, err := e.X.git(e.Root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	second := ms[0]
	second.ID = "second"
	ms = append(ms, second)
	rs, err := e.run(ms, nil)
	if err != nil || len(rs) != 2 {
		t.Fatalf("%+v %v", rs, err)
	}
	for _, r := range rs {
		if r.State != "Caught" {
			t.Fatalf("snapshot changed: %+v", r)
		}
	}
	after, err := e.X.git(e.Root, "rev-parse", "HEAD")
	if err != nil || bytes.Equal(before, after) {
		t.Fatalf("source did not advance: %v", err)
	}
}

func TestCleanAndFreshHomeBetweenMistakes(t *testing.T) {
	t.Parallel()
	e, ms := fixture(t)
	source := readControl(t, filepath.Join(e.Root, "engine_test.go"))
	source = strings.Replace(source, `case 2: t.Error("wrong value 2")`, `case 2:
 if os.Getenv("HOME")=="" || os.Getenv("HOME")==os.Getenv("CALLER_HOME"){t.Fatal("caller home reused")}
 for _,path:=range []string{"untracked-witness",os.Getenv("HOME")+"/home-witness"}{
  if _,err:=os.Stat(path);!os.IsNotExist(err){t.Fatalf("previous mistake survived: %s %v",path,err)}
  if err:=os.WriteFile(path,[]byte("witness"),0600);err!=nil{t.Fatal(err)}
 }
 t.Error("wrong value 2")`, 1)
	put(t, e.Root, "engine_test.go", source)
	if err := e.X.commit(e.Root); err != nil {
		t.Fatal(err)
	}
	setEnvironment(&e.X, "CALLER_HOME", os.Getenv("HOME"))
	// Also seed inherited settings: each override must occur exactly once.
	setEnvironment(&e.X, "HOME", testHome(t, filepath.Join(e.Root, "caller-home")))
	setEnvironment(&e.X, "TMPDIR", filepath.Join(e.Root, "caller-tmp"))
	setEnvironment(&e.X, "GOMAXPROCS", "999")
	second := ms[0]
	second.ID = "second"
	ms = append(ms, second)
	rs, err := e.run(ms, nil)
	if err != nil || len(rs) != 2 {
		t.Fatalf("%+v %v", rs, err)
	}
	for _, r := range rs {
		if r.State != "Caught" {
			t.Fatalf("between mistakes: %+v", r)
		}
	}
	child, err := e.X.withWork(filepath.Join(e.Work, "environment"), 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"HOME", "TMPDIR", "GOMAXPROCS"} {
		count := 0
		for _, entry := range child.Env {
			if strings.HasPrefix(entry, key+"=") {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("%s entries=%d", key, count)
		}
	}
}

func TestRealBrokenEngine(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	// This clones and builds the whole repository, unlike the fixture's tests.
	e.X.Limit = 10 * time.Minute
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	revision, err := e.X.git(repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(filepath.Dir(e.Root), "real-broken")
	if err := e.X.cloneAt(repo, clone, strings.TrimSpace(string(revision))); err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{}
	for _, edit := range brokenEngine {
		allowed[edit.File] = true
	}
	changes, err := changedFiles(clone, brokenEngine, allowed)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeChanges(clone, changes); err != nil {
		t.Fatal(err)
	}
	put(t, clone, "cmd/mistake-judge-control/main.go", `package main
import("fmt";"github.com/vinnyp/press-quality-lab/internal/judge")
func main(){out,code:=judge.Judge([]byte("{}"));fmt.Printf("%s %d\n",out,code)}
`)
	outputDir := filepath.Join(filepath.Dir(e.Root), "real-build")
	out, err := e.X.command(clone, "go", "build", "-o", outputDir+string(os.PathSeparator), "./cmd/pql", "./cmd/mistake-judge-control")
	if err != nil {
		t.Fatalf("real broken build: %s %v", out, err)
	}
	out, err = e.X.command(clone, filepath.Join(outputDir, "pql"), "--help")
	exit, ok := err.(interface{ ExitCode() int })
	if !ok || exit.ExitCode() != 70 || len(out) != 0 {
		t.Fatalf("broken pql: %q %v", out, err)
	}
	out, err = e.X.command(clone, filepath.Join(outputDir, "mistake-judge-control"))
	if err != nil || string(out) != "{} 70\n" {
		t.Fatalf("broken judge: %q %v", out, err)
	}
}

func TestInterruptCleanup(t *testing.T) {
	t.Parallel()
	for _, signal := range []string{"INT", "TERM", "HUP", "probe_TERM"} {
		t.Run(signal, func(t *testing.T) {
			e := commandFixture(t)
			e.X.Limit = 10 * time.Minute
			witness := filepath.Join(filepath.Dir(e.Root), "child-started")
			source := readControl(t, filepath.Join(e.Root, "engine_test.go"))
			// The descendant names itself once it runs, and then outlives any run
			// that does not end it. No step depends on how fast the machine is.
			shell := `sh -c 'echo $$ > "$1.new"; mv "$1.new" "$1"; exec sleep 900' sh "$1" & wait`
			source = strings.Replace(source, `case 2: t.Error("wrong value 2")`, fmt.Sprintf(`case 2: child:=exec.Command("sh","-c",%q,"sh",%q);if err:=child.Run();err!=nil{t.Fatal(err)};t.Error("wrong value 2")`, shell, witness), 1)
			put(t, e.Root, "engine_test.go", source)
			if err := e.X.commit(e.Root); err != nil {
				t.Fatal(err)
			}
			tempRoot := filepath.Join(filepath.Dir(e.Root), "run-tmp")
			if err := os.Mkdir(tempRoot, 0700); err != nil {
				t.Fatal(err)
			}
			setEnvironment(&e.X, "TMPDIR", tempRoot)
			expected := "Refused: context canceled"
			sentSignal := signal
			if signal == "probe_TERM" {
				sentSignal = "TERM"
				expected = "Refused: go caches:"
				setEnvironment(&e.X, "PQL_PROBE_WITNESS", witness)
				script := "#!/bin/sh\nset -eu\nset -- \"$PQL_PROBE_WITNESS\"\n" + shell + "\n"
				if err := testexecfile.WriteFile(filepath.Join(filepath.Dir(e.Root), "tools/go"), []byte(script), 0700); err != nil {
					t.Fatal(err)
				}
			}

			// The shell owns and signals only the runner it starts. A bounded poll
			// waits for a real descendant before sending the requested signal.
			script := `set -eu
"$1" -test.run=^TestRunnerCommandHelper$ -- --throwaway-environment --only=judge-sample > "$2" 2>&1 &
runner_pid=$!
ready=0
for n in $(seq 1 6000); do
 if [ -f "$3" ]; then ready=1; break; fi
 kill -0 "$runner_pid" 2>/dev/null || break
 sleep 0.05
done
if [ "$ready" = 0 ]; then kill -TERM "$runner_pid"; wait "$runner_pid" || :; cat "$2"; exit 90; fi
kill -"$4" "$runner_pid"
status=0
wait "$runner_pid" || status=$?
cat "$2"
[ "$status" -ne 0 ]
`
			log := filepath.Join(filepath.Dir(e.Root), "interrupt.log")
			out, err := e.X.command(e.Root, "sh", "-c", script, "sh", os.Args[0], log, witness, sentSignal)
			if err != nil || (!strings.Contains(string(out), expected) || !strings.Contains(string(out), "context canceled")) {
				t.Fatalf("interrupt: %s %v", out, err)
			}
			entries, err := os.ReadDir(tempRoot)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), "pql-mistakes-") {
					t.Fatalf("work folder survived: %s", entry.Name())
				}
			}
			child, err := strconv.Atoi(strings.TrimSpace(readControl(t, witness)))
			if err != nil || child <= 1 {
				t.Fatalf("descendant pid: %d %v", child, err)
			}
			for deadline := time.Now().Add(time.Minute); syscall.Kill(child, 0) == nil; time.Sleep(50 * time.Millisecond) {
				if time.Now().After(deadline) {
					err := syscall.Kill(child, syscall.SIGKILL)
					t.Fatalf("descendant survived signal %s; ending it: %v", signal, err)
				}
			}
		})
	}
	var out, errOut bytes.Buffer
	if code := cli([]string{"--help"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "starts its own session escapes this cleanup and the time limit") {
		t.Fatalf("help exit=%d: %s %s", code, out.String(), errOut.String())
	}
}

func TestBrokenEngineBuildRefusal(t *testing.T) {
	t.Parallel()
	e, ms := fixture(t)
	e.Break[0].Replace = "var Dead = missingSymbol"
	rs, err := e.run(ms, nil)
	if err != nil || len(rs) != 1 || rs[0].State != "Not evaluated" || rs[0].Step != 3 || !strings.Contains(rs[0].Reason, `commands tag ""`) {
		t.Fatalf("broken control build: %+v %v", rs, err)
	}
}

func TestRealCommandBareExpectation(t *testing.T) {
	t.Parallel()
	e := commandFixture(t)
	name := "docs/specs/judge/mistakes/judge-sample.json"
	data := readControl(t, filepath.Join(e.Root, name))
	put(t, e.Root, name, strings.Replace(data, `"expect":"wrong value 2"`, `"expect":"2"`, 1))
	if err := e.X.commit(e.Root); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--check"}, {"--throwaway-environment"}} {
		output, code := runCommand(t, e, args...)
		want := "Refused: judge/judge-sample.json: expect must not be one bare word\nResult: refused; caught=0 not_caught=0 not_evaluated=0 pending=0 waived=0\n"
		if code != 2 || !strings.HasSuffix(output, want) {
			t.Fatalf("args=%v exit=%d output=%s", args, code, output)
		}
	}
}
