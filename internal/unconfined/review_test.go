package unconfined

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestSeedStorePreserved(t *testing.T) {
	w := workspace(t)
	seed := t.TempDir()
	name := ".local/share/live-subject/store.json"
	if err := os.MkdirAll(filepath.Join(seed, filepath.Dir(name)), 0700); err != nil {
		t.Fatal(err)
	}
	want := []byte("{\"records\":[1]}\n")
	if err := os.WriteFile(filepath.Join(seed, name), want, 0600); err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome(seed)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(home, name))
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("store %q %v", got, err)
	}
}

func TestBudgetReview(t *testing.T) {
	b := Budget{Duration: time.Second, MaxCalls: 1}
	for _, field := range []string{"Outstanding", "Own"} {
		for _, end := range []*time.Duration{nil, duration(4 * time.Second)} {
			f := RelayFacts{}
			interval := []Interval{{3 * time.Second, end}}
			if field == "Outstanding" {
				f.Outstanding = interval
			} else {
				f.Own = interval
			}
			got, err := b.Measure(2*time.Second, f, true)
			if err != nil || got.Deadline != time.Second {
				t.Fatalf("future %s: %+v %v", field, got, err)
			}
		}
	}
	for _, f := range []RelayFacts{{Outstanding: []Interval{{2 * time.Second, duration(time.Second)}}}, {Own: []Interval{{-1, nil}}}} {
		if _, err := b.Measure(time.Second, f, true); err == nil || err.Error() != "invalid relay interval" {
			t.Fatalf("invalid interval: %v", err)
		}
	}
	for _, bad := range []Budget{{Duration: 0}, {Duration: time.Second, Pacing: time.Minute + 1}} {
		if _, err := bad.Measure(0, RelayFacts{}, true); err == nil || err.Error() != "invalid invocation budget" {
			t.Fatalf("invalid budget: %v", err)
		}
	}
	f := RelayFacts{RetryAfter: []Delay{{3 * time.Second, time.Minute}}}
	got, err := b.Measure(2*time.Second, f, true)
	if err != nil || got.Deadline != time.Second || got.Ceiling != 121*time.Second {
		t.Fatalf("future delay %+v %v", got, err)
	}
	f = RelayFacts{Calls: 1}
	got, err = b.Measure(0, f, true)
	if err != nil || got.CallsExceeded {
		t.Fatalf("boundary %+v %v", got, err)
	}
	// Model a remote failure retried once a second with Retry-After 60.
	f = RelayFacts{Calls: 242, RemoteFailed: true, Outstanding: []Interval{{0, nil}}}
	for i := range 242 {
		f.RetryAfter = append(f.RetryAfter, Delay{time.Duration(i) * time.Second, time.Minute})
	}
	got, err = b.Measure(242*time.Second, f, true)
	if err != nil || got.Ceiling != 181*time.Second || !got.AtCeiling || !got.CallsExceeded {
		t.Fatalf("retry ceiling %+v %v", got, err)
	}
}

type failingRelay struct{}

func (failingRelay) Snapshot() (RelayFacts, error) {
	return RelayFacts{}, errors.New("snapshot failed")
}

func runReview(t *testing.T, script string, relay Intervals, budget time.Duration) Result {
	t.Helper()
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
	got, err := s.Observe(Invocation{Copy: c, Args: []string{"-c", script}, Settings: Settings{Home: home}, Budget: Budget{Duration: budget}, Relay: relay})
	if relay != nil {
		if err == nil || !strings.Contains(err.Error(), "snapshot failed") || !got.EngineKilled {
			t.Fatalf("snapshot %+v %v", got, err)
		}
	} else if err != nil {
		t.Fatal(err)
	}
	return got
}
func TestProcessReview(t *testing.T) {
	t.Run("natural", func(t *testing.T) {
		got := runReview(t, "printf done", nil, time.Second)
		if string(got.Stdout) != "done" || got.EngineKilled || got.Timing.OverBudget || got.Timing.AtCeiling || got.StdoutCut || got.StderrCut {
			t.Fatalf("natural %+v", got)
		}
	})
	t.Run("subjectKill", func(t *testing.T) {
		got := runReview(t, "kill -KILL $$", nil, time.Second)
		if got.Signal != syscall.SIGKILL || got.EngineKilled || got.Timing.OverBudget || got.Timing.AtCeiling {
			t.Fatalf("subject kill %+v", got)
		}
	})
	t.Run("snapshotError", func(t *testing.T) { runReview(t, "sleep 20", failingRelay{}, time.Second) })
	t.Run("term", func(t *testing.T) {
		got := runReview(t, "trap 'printf terminated; exit 0' TERM; printf ready; while :; do sleep 1; done", nil, time.Second)
		if string(got.Stdout) != "readyterminated" || !got.EngineKilled || got.Signal != 0 || got.ExitCode != 0 || !got.Timing.OverBudget {
			t.Fatalf("term %+v %q", got, got.Stdout)
		}
	})
	t.Run("ignore", func(t *testing.T) {
		start := time.Now()
		got := runReview(t, "trap '' TERM; printf ready; sleep 20", nil, time.Second)
		if !got.EngineKilled || got.Signal != syscall.SIGKILL || time.Since(start) < 3*time.Second || time.Since(start) >= 6*time.Second || got.Timing.Elapsed >= 2*time.Second {
			t.Fatalf("ignore %+v", got)
		}
	})
}
func TestCaptureReview(t *testing.T) {
	for _, n := range []int{0, 1, 1 << 20, (1 << 20) + 1} {
		head, seen, cut, err := capture(bytes.NewReader(bytes.Repeat([]byte{'x'}, n)))
		if err != nil || len(head) != min(n, 1<<20) || cap(head) > 1<<20 || n == 0 && cap(head) != 0 || seen != int64(n) || cut != (n > 1<<20) {
			t.Fatalf("capture %d: %d/%d %d %v %v", n, len(head), cap(head), seen, cut, err)
		}
	}
	head, seen, cut, err := capture(&cutReader{})
	if err != nil || string(head) != "x" || seen != 1 || !cut {
		t.Fatalf("cut %q %d %v %v", head, seen, cut, err)
	}
}

type cutReader struct{ read bool }

func (r *cutReader) Read(p []byte) (int, error) {
	if !r.read {
		r.read = true
		p[0] = 'x'
		return 1, nil
	}
	return 0, os.ErrDeadlineExceeded
}

func TestInvocationHome(t *testing.T) {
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
	inv := Invocation{Copy: c, Args: []string{"-c", "pwd -P"}, Settings: Settings{Home: home}, Budget: Budget{Duration: time.Second}}
	got, err := s.Observe(inv)
	resolved, resolveErr := filepath.EvalSymlinks(home)
	if err != nil || resolveErr != nil || strings.TrimSpace(string(got.Stdout)) != resolved {
		t.Fatalf("cwd %q %v", got.Stdout, err)
	}
	inv.Settings.Home = w.Path()
	got, err = s.Observe(inv)
	if err == nil || err.Error() != "home must be inside workspace" || got.PID != 0 {
		t.Fatalf("workspace home %+v %v", got, err)
	}
	inv.Settings.Home = t.TempDir()
	got, err = s.Observe(inv)
	if err == nil || err.Error() != "home must be inside workspace" || got.PID != 0 {
		t.Fatalf("outside home %+v %v", got, err)
	}
	inv.Settings.Home = home + "\x00"
	if _, err := Environment(inv.Settings); err == nil {
		t.Fatal("NUL home accepted")
	}
}
func TestNullStdin(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := io.WriteString(w, "parent data\n"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	saved := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = saved }()
	got := runReview(t, "test /dev/stdin -ef /dev/null || echo not-null; if read value; then echo input; else echo eof; fi", nil, time.Second)
	if string(got.Stdout) != "eof\n" {
		t.Fatalf("stdin %q", got.Stdout)
	}
}
func TestGuardNestedAndUnreadableOnly(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "config")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "inner")
	if err := os.WriteFile(file, []byte("a"), 0600); err != nil {
		t.Fatal(err)
	}
	g, err := guardAt([]string{home}, "data", []string{"config"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("longer"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := g.Changes()
	if err != nil || !reflect.DeepEqual(got, []string{"config/inner"}) {
		t.Fatalf("nested %v %v", got, err)
	}
	// Snapshot an unreadable directory with every metadata field identical on
	// both sides: only the explicit Unreadable rule can report this change.
	if err := os.Chmod(dir, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0700); err != nil {
			t.Error(err)
		}
	})
	metadata, err := throwaway.RealHomeMetadata(home, "data", []string{"config"})
	if err != nil || !metadata["config"].Unreadable {
		t.Fatalf("unreadable setup %v %v", metadata, err)
	}
	g.before = []throwaway.LiveMetadataSet{metadata}
	got, err = g.Changes()
	if err != nil || !reflect.DeepEqual(got, []string{"config"}) {
		t.Fatalf("unreadable only %v %v", got, err)
	}

}

type sequenceControl struct{ index int }

func (s *sequenceControl) RunControl() (time.Duration, int, error) {
	d := []time.Duration{time.Second, 3 * time.Second, time.Second, time.Second, time.Second}
	v := d[s.index]
	s.index++
	return v, 0, nil
}
func TestKnownFastMixed(t *testing.T) {
	s := &sequenceControl{}
	got, err := KnownFast(s, false)
	if err != nil || got || s.index != 5 {
		t.Fatalf("mixed %v %v %d", got, err, s.index)
	}
}
func TestCalibrateEffectiveUID(t *testing.T) {
	s := Source{effectiveUID: func() int { return 0 }}
	_, err := s.Calibrate(throwaway.LiveCopy{}, nil, Settings{}, false)
	if err == nil || err.Error() != "refuse to run as root" {
		t.Fatalf("root calibration %v", err)
	}
}

func TestAccountHome(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	expected, err := user.LookupId(strconv.Itoa(os.Getuid()))
	if err != nil {
		t.Fatal(err)
	}
	got, err := userHome()
	if err != nil || got != expected.HomeDir {
		t.Fatalf("account home %q %v", got, err)
	}
	for _, row := range []struct {
		name string
		user *user.User
		err  error
	}{
		{"missing", nil, errors.New("missing account")}, {"empty", &user.User{}, nil},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := accountHomeFrom(func(id string) (*user.User, error) {
				if id != strconv.Itoa(os.Getuid()) {
					t.Fatalf("uid %q", id)
				}
				return row.user, row.err
			})
			if err == nil || !strings.HasPrefix(err.Error(), "real_home_unreadable:") {
				t.Fatalf("lookup %v", err)
			}
		})
	}
}
func TestCredentialWithheld(t *testing.T) {
	s := Settings{Home: t.TempDir(), Credentials: map[string]string{"SYNTH_CREDENTIAL": "synthetic"}}
	for _, needed := range []bool{true, false} {
		s.NeedsCredential = needed
		env, err := Environment(s)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.Join(env, "\n"), "SYNTH_CREDENTIAL=synthetic") != needed {
			t.Fatalf("withheld %v: %v", needed, env)
		}
	}
}
func TestInjectedDelayCeiling(t *testing.T) {
	b := Budget{Duration: time.Second, MaxCalls: 1}
	f := RelayFacts{RetryAfter: []Delay{{0, time.Minute}, {0, time.Minute}}, InjectedRetryAfter: &Delay{0, time.Minute}}
	got, err := b.Measure(time.Second, f, true)
	if err != nil || got.Ceiling != 241*time.Second {
		t.Fatalf("injected %+v %v", got, err)
	}
}

type slowSnapshot struct{ calls int }

func (s *slowSnapshot) Snapshot() (RelayFacts, error) {
	s.calls++
	time.Sleep(1100 * time.Millisecond)
	return RelayFacts{}, nil
}
func TestSampleBeforeSnapshot(t *testing.T) {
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
	relay := &slowSnapshot{}
	s := Source{Workspace: w}
	got, err := s.Observe(Invocation{Copy: c, Args: []string{"-c", "sleep 20"}, Settings: Settings{Home: home}, Budget: Budget{Duration: time.Second}, Relay: relay})
	if err != nil || relay.calls < 2 || !got.Timing.OverBudget {
		t.Fatalf("sample calls=%d %+v %v", relay.calls, got, err)
	}
}

func TestGuardUnreadableOrder(t *testing.T) {
	home := t.TempDir()
	for _, n := range []string{"z", "a"} {
		if err := os.Mkdir(filepath.Join(home, n), 0000); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, n := range []string{"z", "a"} {
			if err := os.Chmod(filepath.Join(home, n), 0700); err != nil {
				t.Error(err)
			}
		}
	})
	for range 100 {
		_, err := guardAt([]string{home}, "data", []string{"z", "a"})
		if err == nil || err.Error() != "real_home_unreadable: a" {
			t.Fatalf("order %v", err)
		}
	}
}

type finishSnapshot struct {
	workspace, home string
	finished        bool
}

func (s *finishSnapshot) Snapshot() (RelayFacts, error) {
	if s.finished {
		return RelayFacts{}, nil
	}
	data, err := os.ReadFile(filepath.Join(s.workspace, "process.json"))
	if err != nil {
		return RelayFacts{}, err
	}
	var publication struct {
		Groups []struct {
			PID int `json:"pid"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(data, &publication); err != nil {
		return RelayFacts{}, err
	}
	if len(publication.Groups) != 1 {
		return RelayFacts{}, errors.New("missing invocation group")
	}
	if err := os.WriteFile(filepath.Join(s.home, "go"), []byte("go"), 0600); err != nil {
		return RelayFacts{}, err
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		ended, err := throwaway.GroupEnded(publication.Groups[0].PID)
		if err != nil {
			return RelayFacts{}, err
		}
		if ended {
			break
		}
		if time.Now().After(deadline) {
			return RelayFacts{}, errors.New("subject did not finish handshake")
		}
		time.Sleep(time.Millisecond)
	}
	// Advance beyond the budget after the group has ended. The next observation
	// must report natural completion regardless of this relay delay.
	time.Sleep(1100 * time.Millisecond)
	s.finished = true
	return RelayFacts{}, nil
}
func TestEndedBeforeBudgetSample(t *testing.T) {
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
	got, err := s.Observe(Invocation{Copy: c, Args: []string{"-c", `while ! test -e "$HOME/go"; do sleep 0.01; done; printf done`}, Settings: Settings{Home: home}, Budget: Budget{Duration: time.Second}, Relay: &finishSnapshot{workspace: w.Path(), home: home}})
	if err != nil || got.Timing.OverBudget || got.Timing.AtCeiling || got.EngineKilled || string(got.Stdout) != "done" {
		t.Fatalf("ended first %+v %v", got, err)
	}
}
