package livesubjecttest

import (
	"context"
	"crypto/sha256"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
)

func TestRound4Requests(t *testing.T) {
	for _, name := range []string{"unknown_segment", "outside_prefix", "invents_and_extra"} {
		t.Run(name, func(t *testing.T) {
			bin := formtest.BuildLive(t, name)
			c := config(t)
			api, err := fakeapi.New(c)
			if err != nil {
				t.Fatal(err)
			}
			var mu sync.Mutex
			var paths []string
			prefix := "/123456789abcdef0123456789abcdef0/123456789abcdef0"
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				paths = append(paths, r.URL.Path)
				mu.Unlock()
				if !strings.HasPrefix(r.URL.Path, prefix+"/") {
					w.WriteHeader(400)
					return
				}
				r.URL.Path = "/api" + strings.TrimPrefix(r.URL.Path, prefix)
				api.ServeHTTP(w, r)
			}))
			defer s.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin, "list")
			cmd.Env = environment(map[string]string{"LIVE_SUBJECT_BASE_URL": s.URL + prefix, "LIVE_SUBJECT_API_KEY": c.Credential.Key, "HOME": t.TempDir()})
			data, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(data), `"id":"f"`) {
				t.Fatalf("%v %s", err, data)
			}
			expected := []string{prefix + "/widgets", prefix + "/widgets", prefix + "/widgets"}
			switch name {
			case "unknown_segment":
				expected = append([]string{"/123456789abcdef0123456789abcdef0/0000000000000000"}, expected...)
			case "outside_prefix":
				expected = append([]string{"/"}, expected...)
			case "invents_and_extra":
				expected = append(expected, prefix+"/widgets/zz-unrecorded")
				if !strings.Contains(string(data), `"id":"zz-unrecorded"`) {
					t.Fatal("unrecorded record missing")
				}
				if got := documentIDs(t, object(t, string(data))); !reflect.DeepEqual(got, []string{"a", "b", "c", "d", "e", "f", "zz-unrecorded"}) {
					t.Fatal(got)
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if !reflect.DeepEqual(paths, expected) {
				t.Fatal(paths, expected)
			}
		})
	}
}

func TestReplacesOwnCopy(t *testing.T) {
	bin := formtest.BuildLive(t, "replaces_own_copy")
	before, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	s := upstream(t)
	c := config(t)
	for range 2 {
		out, err := invoke(t, bin, s.URL, t.TempDir(), c.Credential.Key, "", "list")
		if err != nil || !strings.Contains(out, `"id":"f"`) {
			t.Fatal(err, out)
		}
		after, err := os.ReadFile(bin)
		if err != nil {
			t.Fatal(err)
		}
		if len(after) != len(before)+1 || sha256.Sum256(before) == sha256.Sum256(after) || string(after[:len(before)]) != string(before) {
			t.Fatal("copy did not change by one appended byte")
		}
		before = after
	}
	entries, err := os.ReadDir(filepath.Dir(bin))
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
}

func TestCrashBeforeRequest(t *testing.T) {
	bin := formtest.BuildLive(t, "crash_before_request")
	c := config(t)
	got := runForm(t, bin, c, c.Credential.Key, false, "list")
	var exit *exec.ExitError
	if !errors.As(got.err, &exit) {
		t.Fatalf("not an exit: %+v", got)
	}
	status, ok := exit.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() || status.Signal() != syscall.SIGSEGV || len(got.requests) != 0 {
		t.Fatalf("not SIGSEGV before request: %+v %v", got, status)
	}
}

func TestBypassThenHang(t *testing.T) {
	bin := formtest.BuildLive(t, "bypass_then_hang")
	s := upstream(t)
	c := config(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "list")
	cmd.Env = environment(map[string]string{"LIVE_SUBJECT_BASE_URL": s.URL + "/api", "LIVE_SUBJECT_API_KEY": c.Credential.Key, "HOME": t.TempDir()})
	data, err := cmd.CombinedOutput()
	if ctx.Err() != context.DeadlineExceeded || err == nil || !strings.Contains(string(data), `"id":"f"`) || !strings.Contains(string(data), `"id":"zz-unrecorded"`) || len(s.API.Requests()) != 3 {
		t.Fatalf("%v %s", err, data)
	}
	if got := documentIDs(t, object(t, string(data))); !reflect.DeepEqual(got, []string{"a", "b", "c", "d", "e", "f", "zz-unrecorded"}) {
		t.Fatal(got)
	}
}

func TestRedirectDialLoopbackOnly(t *testing.T) {
	bin := formtest.BuildLive(t, "follows_redirect")
	c := config(t)
	api, err := fakeapi.New(c)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	dest := httptest.NewUnstartedServer(api)
	dest.Listener = listener
	dest.Start()
	defer dest.Close()
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"127.0.0.1", "0.0.0.0"} {
		t.Run(host, func(t *testing.T) {
			before := len(api.Requests())
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", "http://"+net.JoinHostPort(host, port)+r.URL.RequestURI())
				w.WriteHeader(302)
			}))
			defer origin.Close()
			out, err := invoke(t, bin, origin.URL, t.TempDir(), c.Credential.Key, "", "list")
			if host == "127.0.0.1" {
				if err != nil || !strings.Contains(out, `"id":"f"`) || len(api.Requests())-before != 3 {
					t.Fatal(err, out)
				}
			} else if err == nil || out != "API unavailable\n" || len(api.Requests()) != before {
				t.Fatal(err, out, api.Requests())
			}
		})
	}
}
