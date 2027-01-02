package unconfined

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLiveControl(t *testing.T) {
	w := workspace(t)
	shell := shellFixture(t)
	c, err := w.StageLive(shell, true, filepath.Dir(shell))
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	// The shell checks its own descriptors, not those of a subprocess. Every
	// descriptor above stderr, including a deliberately open parent file, fails.
	script := `if ! test /dev/stdin -ef /dev/null; then echo not-null; fi
if test -t 0; then echo terminal; fi
if test -r /dev/tty; then (echo bad </dev/tty) 2>/dev/null && echo controlling; fi
if read value; then echo input; else echo eof; fi
for f in /dev/fd/*; do
 case "$f" in /dev/fd/0|/dev/fd/1|/dev/fd/2) ;; *) n=${f##*/}; (eval ": <&$n") 2>/dev/null && echo extra-$n ;; esac
done
printf 'session:'; ps -o pgid= -p $$
printf '%s\n' "$HOME" "$PATH"
exit 0`
	foreign, err := os.Open("/dev/null")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := foreign.Close(); err != nil {
			t.Error(err)
		}
	}()
	// Deliberately clear CLOEXEC: os.Open alone cannot prove inheritance control.
	if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, foreign.Fd(), syscall.F_SETFD, 0); errno != 0 {
		t.Fatal(errno)
	}
	s := Source{Workspace: w, KnownFastWithin: true}
	inv := Invocation{Copy: c, Args: []string{"-c", script}, Settings: Settings{Home: home}, Budget: Budget{Duration: time.Second}}
	got, err := s.Observe(inv)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(got.Stdout), "\n")
	if len(lines) != 5 || !strings.HasPrefix(lines[1], "session:") {
		for _, line := range lines {
			if strings.HasPrefix(line, "extra-") {
				t.Errorf("inherited descriptor=%q", line)
			}
		}
		t.Fatalf("control streams %q %q", got.Stdout, got.Stderr)
	}
	pgid, parseErr := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(lines[1], "session:")))
	if parseErr != nil || pgid != got.PID {
		t.Fatalf("session pid %d group %d %v", got.PID, pgid, parseErr)
	}
	controlOutput := strings.Join(append(lines[:1], lines[2:]...), "\n")
	want := "eof\n" + home + "\n/usr/bin:/bin\n"
	if controlOutput != want || got.ExitCode != 0 || got.CopyChanged || got.CouldNotStart {
		t.Fatalf("%+v stdout=%q stderr=%q", got, got.Stdout, got.Stderr)
	}
	r, p, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.WriteString("from-engine\n"); err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	inv.Input = r
	inv.Args = []string{"-c", "read value; printf '%s' \"$value\""}
	got, err = s.Observe(inv)
	if err != nil || string(got.Stdout) != "from-engine" {
		t.Fatalf("MCP input: %+v %v", got, err)
	}
	if err := testexecfile.WriteFile(c.Path, []byte("changed"), 0700); err != nil {
		t.Fatal(err)
	}
	got, err = s.Observe(inv)
	if err != nil || !got.CopyChanged || got.StdoutSeen != 0 {
		t.Fatalf("changed copy ran: %+v %v", got, err)
	}
}

type intervalStub struct{ facts RelayFacts }

func (s intervalStub) Snapshot() (RelayFacts, error) { return s.facts, nil }
func TestLiveBudgetAndGroup(t *testing.T) {
	for _, r := range []struct {
		name  string
		calls int
		relay RelayFacts
		fast  bool
	}{
		{"budget", 1, RelayFacts{}, true}, {"slowhost", 1, RelayFacts{}, false}, {"remote", 1, RelayFacts{RemoteFailed: true}, true}, {"ceiling", 0, RelayFacts{Outstanding: []Interval{{Start: 0}}}, true},
	} {
		t.Run(r.name, func(t *testing.T) {
			w := workspace(t)
			shell := shellFixture(t)
			c, err := w.StageLive(shell, true, filepath.Dir(shell))
			if err != nil {
				t.Fatal(err)
			}
			home, err := w.LiveHome("")
			if err != nil {
				t.Fatal(err)
			}
			s := Source{Workspace: w, KnownFastWithin: r.fast}
			got, err := s.Observe(Invocation{Copy: c, Args: []string{"-c", "sleep 20 & echo started; wait"}, Settings: Settings{Home: home}, Budget: Budget{Duration: 2 * time.Second, MaxCalls: r.calls}, Relay: intervalStub{r.relay}})
			if err != nil || !strings.Contains(string(got.Stdout), "started") || !got.Timing.OverBudget || got.Signal == 0 || got.Timing.KnownFastWithin != r.fast || got.Timing.RemoteFailed != r.relay.RemoteFailed {
				t.Fatalf("%+v %v", got, err)
			}
			if (r.name == "ceiling") != got.Timing.AtCeiling {
				t.Fatalf("ceiling %+v", got.Timing)
			}
		})
	}
}
func TestSeedAndCopies(t *testing.T) {
	w := workspace(t)
	seed := t.TempDir()
	if err := os.Mkdir(filepath.Join(seed, ".config"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(seed, ".config", "old"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(seed, "data"), []byte("seed"), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := w.LiveHome(seed)
	if err != nil {
		t.Fatal(err)
	}
	b, err := w.LiveHome(seed)
	if err != nil || a == b {
		t.Fatal("not fresh", err)
	}
	for _, home := range []string{a, b} {
		info, err := os.Stat(home)
		if err != nil || info.Mode().Perm() != 0700 {
			t.Fatal("home mode", err)
		}
		data, err := os.ReadFile(filepath.Join(home, "data"))
		if err != nil || string(data) != "seed" {
			t.Fatal("seed copy", err)
		}
		old, err := os.ReadFile(filepath.Join(home, ".config", "old"))
		if err != nil || string(old) != "old" {
			t.Fatalf("seed config lost: %q %v", old, err)
		}
		for _, n := range []string{".local/share", ".local/state", ".cache", ".pql-tmp"} {
			entries, err := os.ReadDir(filepath.Join(home, n))
			if err != nil || len(entries) != 0 {
				t.Fatal("directory not empty", n, err)
			}
		}
	}
}

func shellFixture(t *testing.T) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "synthetic-shell")
	if err := testexecfile.WriteFile(name, []byte("#!/bin/sh\nexec /bin/sh \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestNaturalExitEndsGroup(t *testing.T) {
	w := workspace(t)
	shell := shellFixture(t)
	c, err := w.StageLive(shell, true, filepath.Dir(shell))
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	source := Source{Workspace: w}
	got, err := source.Observe(Invocation{Copy: c, Args: []string{"-c", "sleep 20 & echo $!; exit 0"}, Settings: Settings{Home: home}, Budget: Budget{Duration: time.Second}})
	if err != nil || got.ExitCode != 0 || !got.Timing.OverBudget {
		t.Fatalf("%+v %v", got, err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(got.Stdout)))
	if err != nil {
		t.Fatal(err)
	}
	exited, err := throwaway.ProcessExited(pid)
	if !errors.Is(err, os.ErrNotExist) && (err != nil || !exited) {
		t.Fatalf("descendant still executing: %d %v %v", pid, exited, err)
	}
}
func TestCalibrate(t *testing.T) {
	w := workspace(t)
	shell := shellFixture(t)
	c, err := w.StageLive(shell, true, filepath.Dir(shell))
	if err != nil {
		t.Fatal(err)
	}
	s := Source{Workspace: w}
	got, err := s.Calibrate(c, []string{"-c", "exit 0"}, Settings{}, false)
	if err != nil || !got || !s.KnownFastWithin {
		t.Fatalf("control %v %v", got, err)
	}
	if got, err := s.Calibrate(c, []string{"-c", "exit 1"}, Settings{}, false); err == nil || got || s.KnownFastWithin {
		t.Fatalf("failed control %v %v", got, err)
	}
}

func TestChildEnvironment(t *testing.T) {
	for _, n := range []string{"http_proxy", "SSL_CERT_FILE", "DYLD_SYNTHETIC", "GOFLAGS"} {
		t.Setenv(n, "foreign")
	}
	w := workspace(t)
	name, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c, err := w.StageLive(name, true, filepath.Dir(name))
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	s := Source{Workspace: w}
	run, err := s.Observe(Invocation{Copy: c, Args: []string{"-test.run=TestEnvironmentChild"}, Settings: Settings{Home: home, Declared: map[string]string{"SYNTH_CHILD": "true"}}, Budget: Budget{Duration: 5 * time.Second}})
	if err != nil || run.ExitCode != 0 || string(run.Stdout) != "PASS\n" {
		t.Fatalf("environment child %+v %q %q %v", run, run.Stdout, run.Stderr, err)
	}
}
func TestEnvironmentChild(t *testing.T) {
	if os.Getenv("SYNTH_CHILD") != "true" {
		return
	}
	expected := map[string]string{"HOME": os.Getenv("HOME"), "XDG_CONFIG_HOME": filepath.Join(os.Getenv("HOME"), ".config"), "XDG_DATA_HOME": filepath.Join(os.Getenv("HOME"), ".local/share"), "XDG_CACHE_HOME": filepath.Join(os.Getenv("HOME"), ".cache"), "XDG_STATE_HOME": filepath.Join(os.Getenv("HOME"), ".local/state"), "TMPDIR": filepath.Join(os.Getenv("HOME"), ".pql-tmp") + "/", "PATH": "/usr/bin:/bin", "LANG": "C", "LC_ALL": "C", "TZ": "UTC", "SYNTH_CHILD": "true"}
	if runtime.GOOS == "darwin" {
		expected["__CF_USER_TEXT_ENCODING"] = fmt.Sprintf("0x%X:0x0:0x0", os.Getuid())
	}
	actual := map[string]string{}
	for _, entry := range os.Environ() {
		n, v, ok := strings.Cut(entry, "=")
		if !ok {
			t.Fatal(entry)
		}
		if _, exists := actual[n]; exists {
			t.Fatal("duplicate", n)
		}
		actual[n] = v
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("got %v want %v", actual, expected)
	}
}

type publicationStub struct {
	workspace string
	observed  bool
}

func (s *publicationStub) Snapshot() (RelayFacts, error) {
	data, err := os.ReadFile(filepath.Join(s.workspace, "process.json"))
	if err != nil {
		return RelayFacts{}, err
	}
	var obj struct {
		Groups []struct {
			PID   int    `json:"pid"`
			Start string `json:"start_time"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return RelayFacts{}, err
	}
	if len(obj.Groups) != 1 || obj.Groups[0].PID <= 0 || obj.Groups[0].Start == "" {
		return RelayFacts{}, fmt.Errorf("live group was not published")
	}
	s.observed = true
	return RelayFacts{}, nil
}
func TestGroupPublication(t *testing.T) {
	w := workspace(t)
	shell := shellFixture(t)
	c, err := w.StageLive(shell, true, filepath.Dir(shell))
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	s := Source{Workspace: w}
	stub := &publicationStub{workspace: w.Path()}
	run, err := s.Observe(Invocation{Copy: c, Args: []string{"-c", "exit 0"}, Settings: Settings{Home: home}, Budget: Budget{Duration: time.Second}, Relay: stub})
	if err != nil || run.ExitCode != 0 || !stub.observed {
		t.Fatalf("publication %+v %v %v", run, err, stub.observed)
	}
	data, err := os.ReadFile(filepath.Join(w.Path(), "process.json"))
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err != nil {
		t.Fatal(err)
	}
	if _, ok := obj["groups"]; ok {
		t.Fatalf("ended group not forgotten: %s", data)
	}
}

func TestSourceRootRefusal(t *testing.T) {
	w := workspace(t)
	shell := shellFixture(t)
	c, err := w.StageLive(shell, true, filepath.Dir(shell))
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	s := Source{Workspace: w}
	inv := Invocation{Copy: c, Args: []string{"-c", "printf evaluated"}, Settings: Settings{Home: home}, Budget: Budget{Duration: time.Second}}
	control, err := s.Observe(inv)
	if err != nil || string(control.Stdout) != "evaluated" {
		t.Fatalf("positive control %+v %v", control, err)
	}
	s.effectiveUID = func() int { return 0 }
	got, err := s.Observe(inv)
	if err == nil || err.Error() != "refuse to run as root" || got.PID != 0 || got.StdoutSeen != 0 {
		t.Fatalf("root process started %+v %v", got, err)
	}
}
