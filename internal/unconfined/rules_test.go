package unconfined

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestEnvironment(t *testing.T) {
	for _, n := range []string{"http_proxy", "SSL_CERT_FILE", "DYLD_SYNTHETIC", "GOFLAGS"} {
		t.Setenv(n, "foreign")
	}
	home := t.TempDir()
	s := Settings{Home: home, realUID: func() int { return 27 }, BaseName: "SYNTH_BASE", BaseURL: "http://127.0.0.1:1", StoreName: "SYNTH_STORE", StorePath: filepath.Join(home, "data"), Declared: map[string]string{"SYNTH_MODE": "safe"}, Credentials: map[string]string{"SYNTH_VALUE": "value"}}
	env, err := Environment(s)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, entry := range env {
		n, v, ok := strings.Cut(entry, "=")
		if !ok {
			t.Fatal(entry)
		}
		if _, ok := got[n]; ok {
			t.Fatalf("duplicate %s", n)
		}
		got[n] = v
	}
	want := map[string]string{"HOME": home, "XDG_CONFIG_HOME": filepath.Join(home, ".config"), "XDG_DATA_HOME": filepath.Join(home, ".local/share"), "XDG_CACHE_HOME": filepath.Join(home, ".cache"), "XDG_STATE_HOME": filepath.Join(home, ".local/state"), "TMPDIR": filepath.Join(home, ".pql-tmp") + "/", "PATH": "/usr/bin:/bin", "LANG": "C", "LC_ALL": "C", "TZ": "UTC", "SYNTH_BASE": "http://127.0.0.1:1", "SYNTH_STORE": filepath.Join(home, "data"), "SYNTH_MODE": "safe"}
	if runtime.GOOS == "darwin" {
		want["__CF_USER_TEXT_ENCODING"] = "0x1B:0x0:0x0"
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	s.NeedsCredential = true
	env, err = Environment(s)
	if err != nil || !strings.Contains(strings.Join(env, "\n"), "SYNTH_VALUE=value") {
		t.Fatalf("credential absent: %v %v", env, err)
	}
	for _, name := range []string{"HTTP_PROXY", "hTtPs_PrOxY", "ALL_PROXY", "no_proxy", "SSL_CERT_FILE", "SSL_CERT_DIR", "CURL_CA_BUNDLE", "REQUESTS_CA_BUNDLE", "NODE_EXTRA_CA_CERTS", "LD_PRELOAD", "DYLD_INSERT_LIBRARIES", "GODEBUG", "GOFLAGS", "PQL_MODE", "HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "TMPDIR", "PATH", "LANG", "LC_ALL", "TZ", "__CF_USER_TEXT_ENCODING"} {
		t.Run(name, func(t *testing.T) {
			bad := s
			bad.Declared = map[string]string{name: "synthetic"}
			_, err := Environment(bad)
			if err == nil || !strings.Contains(err.Error(), "reserved environment") {
				t.Fatalf("not refused: %v", err)
			}
		})
	}
	for _, name := range []string{"NODE_OPTIONS", "PYTHONPATH", "NODE_TLS_REJECT_UNAUTHORIZED", "XDG_OTHER_HOME"} {
		s.Declared = map[string]string{name: "synthetic"}
		if _, err := Environment(s); err != nil {
			t.Fatalf("QL21 does not reserve %s: %v", name, err)
		}
	}
	s.Declared = map[string]string{"SYNTH_BASE": "duplicate"}
	if _, err := Environment(s); err == nil {
		t.Fatal("collision accepted")
	}
}
func duration(v time.Duration) *time.Duration { return &v }
func TestBudget(t *testing.T) {
	b := Budget{Duration: time.Second, MaxCalls: 1, Pacing: 2 * time.Second}
	rows := []struct {
		name              string
		elapsed           time.Duration
		facts             RelayFacts
		deadline, ceiling time.Duration
		over, at          bool
	}{
		{"plain", 2 * time.Second, RelayFacts{}, time.Second, 123 * time.Second, true, false},
		{"outstanding", 2 * time.Second, RelayFacts{Outstanding: []Interval{{0, duration(2 * time.Second)}}}, 3 * time.Second, 123 * time.Second, false, false},
		{"union", 3 * time.Second, RelayFacts{Outstanding: []Interval{{0, duration(2 * time.Second)}, {time.Second, duration(3 * time.Second)}}}, 4 * time.Second, 123 * time.Second, false, false},
		{"open", 2 * time.Second, RelayFacts{Outstanding: []Interval{{0, nil}}}, 3 * time.Second, 123 * time.Second, false, false},
		{"own", 2 * time.Second, RelayFacts{Own: []Interval{{0, duration(2 * time.Second)}}}, 3 * time.Second, 123 * time.Second, false, false},
		{"retry", 2 * time.Second, RelayFacts{RetryAfter: []Delay{{0, 3 * time.Second}}}, 3 * time.Second, 126 * time.Second, false, false},
		{"capped", 61 * time.Second, RelayFacts{RetryAfter: []Delay{{0, 90 * time.Second}}}, 61 * time.Second, 183 * time.Second, true, false},
		{"retryunion", 3 * time.Second, RelayFacts{Outstanding: []Interval{{0, duration(2 * time.Second)}}, RetryAfter: []Delay{{time.Second, 2 * time.Second}}}, 4 * time.Second, 125 * time.Second, false, false},
		{"ceiling", 124 * time.Second, RelayFacts{Outstanding: []Interval{{0, nil}}}, 123 * time.Second, 123 * time.Second, true, true},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			got, err := b.Measure(r.elapsed, r.facts, true)
			if err != nil {
				t.Fatal(err)
			}
			if got.Budget != time.Second || got.Deadline != r.deadline || got.Ceiling != r.ceiling || got.OverBudget != r.over || got.AtCeiling != r.at {
				t.Fatalf("%+v", got)
			}
		})
	}
	for _, fast := range []bool{true, false} {
		for _, failed := range []bool{true, false} {
			got, err := b.Measure(2*time.Second, RelayFacts{RemoteFailed: failed, Calls: 2}, fast)
			if err != nil || !got.OverBudget || got.RemoteFailed != failed || got.KnownFastWithin != fast || !got.CallsExceeded {
				t.Fatalf("%+v %v", got, err)
			}
		}
	}
	zero, err := (Budget{Duration: time.Second}).Measure(time.Second, RelayFacts{}, true)
	if err != nil || !zero.AtCeiling || zero.Ceiling != time.Second {
		t.Fatalf("null calls: %+v %v", zero, err)
	}
}
func TestGuard(t *testing.T) {
	for _, kind := range []string{"absent", "created", "wal", "journal", "config", "link", "unreadable"} {
		t.Run(kind, func(t *testing.T) {
			a, b := t.TempDir(), t.TempDir()
			store := filepath.Join(b, "data")
			config := filepath.Join(b, "config")
			if kind == "wal" || kind == "journal" {
				if err := os.WriteFile(store+"-"+kind, []byte("old"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(config, []byte("synthetic"), 0000); err != nil {
				t.Fatal(err)
			}
			if kind == "link" {
				if err := os.Symlink(t.TempDir(), filepath.Join(b, "linked")); err != nil {
					t.Fatal(err)
				}
			}
			g, err := guardAt([]string{a, b}, "data", []string{"config", "linked"})
			if err != nil {
				t.Fatal(err)
			}
			clean, err := g.Changes()
			if err != nil || len(clean) != 0 {
				t.Fatalf("unchanged metadata: %v %v", clean, err)
			}
			want := []string{}
			switch kind {
			case "created":
				if err := os.WriteFile(store, []byte("new"), 0000); err != nil {
					t.Fatal(err)
				}
				want = []string{"data"}
			case "wal", "journal":
				if err := os.WriteFile(store+"-"+kind, []byte("changed"), 0600); err != nil {
					t.Fatal(err)
				}
				want = []string{"data-" + kind}
			case "config":
				if err := os.Chmod(config, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(config, []byte("changed longer"), 0000); err != nil {
					t.Fatal(err)
				}
				want = []string{"config"}
			case "link":
				if err := os.WriteFile(filepath.Join(b, "linked", "outside"), []byte("new"), 0600); err != nil {
					t.Fatal(err)
				}
			case "unreadable":
				if err := os.Remove(config); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(config, 0000); err != nil {
					t.Fatal(err)
				}
				want = []string{"config"}
			}
			got, err := g.Changes()
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v want %v: %v", got, want, err)
			}
		})
	}
}

type controlStub struct {
	calls   int
	elapsed time.Duration
	err     error
	code    int
}

func (s *controlStub) RunControl() (time.Duration, int, error) {
	s.calls++
	return s.elapsed, s.code, s.err
}

// QL38: the five-run known-fast bound remains portable in the current rules.
func TestKnownFast(t *testing.T) {
	for _, d := range []time.Duration{time.Second, 2 * time.Second, 2*time.Second + 1} {
		s := &controlStub{elapsed: d}
		got, err := KnownFast(s, false)
		if err != nil || got != (d <= 2*time.Second) || s.calls != 5 {
			t.Fatalf("%v %v calls %d", got, err, s.calls)
		}
	}
	s := &controlStub{err: errors.New("control unavailable")}
	if got, err := KnownFast(s, false); err == nil || got {
		t.Fatal("unevaluated control passed")
	}
	s = &controlStub{code: 1}
	if got, err := KnownFast(s, false); err == nil || got {
		t.Fatal("failed control passed")
	}
}
func TestRoot(t *testing.T) {
	if err := refuseRoot(1000); err != nil {
		t.Fatal(err)
	}
	if err := refuseRoot(0); err == nil {
		t.Fatal("root accepted")
	}
}
func workspace(t *testing.T) *throwaway.Workspace {
	t.Helper()
	w, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "work"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	})
	return w
}

func TestGuardUnreadableBeforeAndAfter(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "config")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	g, err := guardAt([]string{home}, "data", []string{"config"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0700); err != nil {
			t.Error(err)
		}
	})
	changes, err := g.Changes()
	if err != nil || len(changes) != 1 || changes[0] != "config" {
		t.Fatalf("after %v %v", changes, err)
	}
	if _, err := guardAt([]string{home}, "data", []string{"config"}); err == nil || !strings.Contains(err.Error(), "real_home_unreadable: config") {
		t.Fatalf("before: %v", err)
	}
}

func TestGuardIntermediateLink(t *testing.T) {
	home, outside := t.TempDir(), t.TempDir()
	target := filepath.Join(outside, "data")
	if err := os.WriteFile(target, []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(home, "linked")); err != nil {
		t.Fatal(err)
	}
	g, err := guardAt([]string{home}, "linked/data", []string{"linked/data"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("after and longer"), 0600); err != nil {
		t.Fatal(err)
	}
	changes, err := g.Changes()
	if err != nil || len(changes) != 0 {
		t.Fatalf("followed intermediate link: %v %v", changes, err)
	}
}
