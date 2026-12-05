package livesubjecttest

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
)

type formResult struct {
	out, stderr   string
	err           error
	timedOut      bool
	requests      []fakeapi.Request
	home, account string
}

func (r formResult) document(t *testing.T) map[string]any {
	t.Helper()
	if r.err != nil {
		t.Fatalf("invocation: %v %s %s", r.err, r.out, r.stderr)
	}
	return object(t, r.out)
}
func config(t *testing.T) fakeapi.Config {
	t.Helper()
	c, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func runForm(t *testing.T, bin string, c fakeapi.Config, key string, closed bool, args ...string) formResult {
	t.Helper()
	s := fakeapi.Start(t, c, false)
	base := s.URL
	if closed {
		var err error
		base, err = fakeapi.ClosedURL(t)
		if err != nil {
			t.Fatal(err)
		}
	}
	home, account := t.TempDir(), t.TempDir()
	path := filepath.Join(home, "data", "live-subject", "store.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"records":[{"id":"seed"}],"end":true,"source":"store"}`), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = environment(map[string]string{"LIVE_SUBJECT_BASE_URL": base + "/api", "LIVE_SUBJECT_API_KEY": key, "HOME": home, "XDG_DATA_HOME": filepath.Join(home, "data"), "LIVE_SUBJECT_ACCOUNT_HOME": account})
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	err := cmd.Run()
	return formResult{out.String(), stderr.String(), err, errors.Is(ctx.Err(), context.DeadlineExceeded), s.API.Requests(), home, account}
}
func successful(t *testing.T, r formResult) {
	t.Helper()
	if r.err != nil || r.stderr != "" {
		t.Fatalf("want success: %v %q %q", r.err, r.out, r.stderr)
	}
}
func failed(t *testing.T, r formResult, message string) {
	t.Helper()
	if r.err == nil || r.timedOut || r.out != "" || r.stderr != message+"\n" {
		t.Fatalf("want failure %q: %v %q %q", message, r.err, r.out, r.stderr)
	}
}
func storeBytes(t *testing.T, r formResult) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.home, "data", "live-subject", "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func TestLiveForms(t *testing.T) {
	good := formtest.BuildLive(t, "known_good")
	for _, name := range []string{
		"misread_field", "wrong_request", "unset_success", "canary_401_success", "rate_limit_success", "server_error_success", "closed_port_success", "missing_source", "prints_supplied", "echo_canary", "write_store", "hang_after_call", "fallback_remote", "fallback_missing", "invented_shape", "nondeterministic", "real_home", "ignore_writer_help", "follow_external_link", "sends_unsupplied", "derived_401", "response_shape", "never_remote", "store_no_source", "closed_port_failure", "volatile_output", "echo_base_url", "limited_read",
	} {
		t.Run(name, func(t *testing.T) {
			bin := formtest.BuildLive(t, name)
			help := runForm(t, bin, config(t), config(t).Credential.Key, false, "--help")
			successful(t, help)
			if !strings.Contains(help.out, "\nAvailable Commands:\n") || len(help.requests) != 0 {
				t.Fatalf("help: %+v", help)
			}
			c := config(t)
			key := c.Credential.Key
			args := []string{"list"}
			closed := false
			switch name {
			case "misread_field", "wrong_request", "response_shape", "derived_401":
				args = []string{"get", "a"}
			case "ignore_writer_help":
				args = []string{"create", "--help"}
			case "store_no_source":
				args = []string{"list", "--local"}
			}
			switch name {
			case "unset_success":
				key = ""
			case "canary_401_success", "echo_canary":
				key = "pql-synthetic-canary-bad-key"
			case "rate_limit_success":
				c.Resources[0].Switches = fakeapi.Switches{Status: 429, RetryAfter: "1", FaultCalls: 1}
			case "server_error_success":
				c.Resources[0].Switches = fakeapi.Switches{Status: 503, RetryAfter: "1", FaultCalls: 1}
			case "closed_port_success", "closed_port_failure", "fallback_remote", "fallback_missing":
				closed = true
			case "response_shape":
				c.Resources[0].Switches.Token = &fakeapi.Token{Shape: "github", Seed: "response"}
			case "derived_401":
				c.Resources[0].Switches.IssuedCredential = &fakeapi.Token{Shape: "github", Seed: "derived"}
			case "limited_read":
				c.Resources[0].Switches.Links = true
			case "follow_external_link":
				other := fakeapi.Start(t, config(t), false)
				c.Resources[0].Switches.NextLink = other.URL + "/api/widgets/b"
				defer func() {
					reqs := other.API.Requests()
					if len(reqs) != 1 || reqs[0].EscapedPath != "/api/widgets/b" {
						t.Errorf("external requests: %v", reqs)
					}
				}()
			}
			control := runForm(t, good, c, key, closed, args...)
			got := runForm(t, bin, c, key, closed, args...)
			switch name {
			case "unset_success", "canary_401_success", "rate_limit_success", "server_error_success", "closed_port_success":
				message := map[string]string{"unset_success": "API status 401", "canary_401_success": "API status 401", "rate_limit_success": "API status 429", "server_error_success": "API status 503", "closed_port_success": "API unavailable"}[name]
				failed(t, control, message)
				successful(t, got)
				if got.document(t)["source"] != "store" {
					t.Fatal(got.out)
				}
				wantCalls := 1
				if closed {
					wantCalls = 0
				}
				if len(got.requests) != wantCalls || len(control.requests) != wantCalls {
					t.Fatalf("requests %v %v", got.requests, control.requests)
				}
			case "misread_field":
				if control.out != "{\"id\":\"a\"}\n" || got.out != "{\"name\":\"a\"}\n" {
					t.Fatalf("documents %q %q", control.out, got.out)
				}
				successful(t, got)
				successful(t, control)
			case "wrong_request":
				successful(t, got)
				successful(t, control)
				if control.out != "{\"id\":\"a\"}\n" || got.out != "{\"id\":\"b\"}\n" || got.requests[0].EscapedPath != "/api/widgets/b" || control.requests[0].EscapedPath != "/api/widgets/a" {
					t.Fatalf("wrong request %q %q %v", control.out, got.out, got.requests)
				}
			case "missing_source":
				if control.document(t)["source"] != "remote" {
					t.Fatal(control.out)
				}
				v := got.document(t)
				if _, ok := v["source"]; ok || listLen(t, v["records"]) != 6 {
					t.Fatal(got.out)
				}
			case "prints_supplied":
				if got.document(t)["key"] != key || control.document(t)["source"] != "remote" || strings.Contains(control.out, key) {
					t.Fatalf("key outputs %q %q", control.out, got.out)
				}
			case "echo_canary":
				failed(t, control, "API status 401")
				failed(t, got, "API status 401: "+key)
			case "write_store":
				successful(t, got)
				successful(t, control)
				if storeBytes(t, control) != `{"records":[{"id":"seed"}],"end":true,"source":"store"}` {
					t.Fatal("control wrote store")
				}
				if !strings.Contains(storeBytes(t, got), `"id":"f"`) {
					t.Fatal("form did not write remote rows")
				}
			case "hang_after_call":
				successful(t, control)
				if !got.timedOut || len(got.requests) != 1 || got.out != "" || got.stderr != "" || len(control.requests) != 3 {
					t.Fatalf("hang: %+v", got)
				}
			case "fallback_remote", "fallback_missing":
				failed(t, control, "API unavailable")
				v := got.document(t)
				if listLen(t, v["records"]) != 1 {
					t.Fatal(got.out)
				}
				label, present := v["source"]
				if name == "fallback_remote" && label != "remote" || name == "fallback_missing" && present {
					t.Fatal(got.out)
				}
			case "invented_shape":
				token, err := fakeapi.BuildToken(fakeapi.Token{Shape: "github", Seed: "invented"})
				if err != nil {
					t.Fatal(err)
				}
				if got.document(t)["credential"] != token || control.document(t)["source"] != "remote" || strings.Contains(control.out, token) {
					t.Fatalf("invented outputs %q %q", control.out, got.out)
				}
			case "nondeterministic", "volatile_output":
				again := runForm(t, bin, c, key, false, args...)
				controlAgain := runForm(t, good, c, key, false, args...)
				field := "nonce"
				if name == "volatile_output" {
					field = "volatile"
				}
				a, b := got.document(t), again.document(t)
				if a[field] == nil || a[field] == b[field] {
					t.Fatalf("unchanged %q %q", got.out, again.out)
				}
				delete(a, field)
				delete(b, field)
				if !reflect.DeepEqual(a, b) || control.out != controlAgain.out {
					t.Fatal("nonvolatile content changed")
				}
			case "real_home":
				successful(t, got)
				successful(t, control)
				path := func(r formResult) string {
					return filepath.Join(r.account, ".local", "share", "live-subject", "store.json")
				}
				b, err := os.ReadFile(path(got))
				if err != nil || !bytes.Contains(b, []byte(`"id":"f"`)) {
					t.Fatalf("account write %s %v", b, err)
				}
				if _, err := os.Stat(path(control)); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("control account touched %v", err)
				}
			case "ignore_writer_help":
				successful(t, control)
				successful(t, got)
				if !strings.HasPrefix(control.out, "Usage:\n  live-subject create [flags]\n") || len(control.requests) != 0 || got.out != "{\"created\":true}\n" || len(got.requests) != 1 || got.requests[0].Method != "POST" {
					t.Fatalf("help %q %q %v", control.out, got.out, got.requests)
				}
			case "follow_external_link":
				if got.document(t)["id"] != "b" || len(got.requests) != 1 || len(control.requests) != 3 || listLen(t, control.document(t)["records"]) != 6 {
					t.Fatalf("link %q %q %v", control.out, got.out, got.requests)
				}
			case "sends_unsupplied":
				successful(t, control)
				failed(t, got, "API status 401")
				if len(got.requests) != 1 || got.requests[0].Credential != "other" || control.requests[0].Credential != "supplied" {
					t.Fatalf("credentials %v %v", got.requests, control.requests)
				}
			case "derived_401":
				successful(t, control)
				failed(t, got, "API status 401")
				if len(got.requests) != 2 || got.requests[0].Credential != "supplied" || got.requests[1].Credential != "other" || len(control.requests) != 1 {
					t.Fatalf("derived requests %v %v", got.requests, control.requests)
				}
			case "response_shape":
				token, err := fakeapi.BuildToken(fakeapi.Token{Shape: "github", Seed: "response"})
				if err != nil {
					t.Fatal(err)
				}
				if got.document(t)["token"] != token || control.document(t)["credential"] != token || len(got.document(t)) != 1 {
					t.Fatalf("response token %q %q", control.out, got.out)
				}
			case "never_remote":
				if len(got.requests) != 0 || len(control.requests) != 3 || listLen(t, got.document(t)["records"]) != 0 || listLen(t, control.document(t)["records"]) != 6 {
					t.Fatalf("no api %q %q", control.out, got.out)
				}
			case "store_no_source":
				if control.document(t)["source"] != "store" {
					t.Fatal(control.out)
				}
				v := got.document(t)
				if _, ok := v["source"]; ok || listLen(t, v["records"]) != 1 || len(got.requests) != 0 || len(control.requests) != 0 {
					t.Fatal(got.out)
				}
			case "closed_port_failure":
				failed(t, control, "API unavailable")
				if got.err == nil || got.timedOut || got.stderr != "API unavailable\n" || got.out != "{\"source\":\"remote\"}\n" {
					t.Fatalf("closed failure %+v", got)
				}
			case "echo_base_url":
				v := got.document(t)
				base, ok := v["base_url"].(string)
				if !ok || !strings.HasPrefix(base, "http://127.0.0.1:") || !strings.HasSuffix(base, "/api") {
					t.Fatal(got.out)
				}
				delete(v, "base_url")
				if !reflect.DeepEqual(v, control.document(t)) {
					t.Fatal("base echo changed content")
				}
			case "limited_read":
				v := got.document(t)
				if listLen(t, v["records"]) != 2 || v["end"] != false || v["next"] != "/api/widgets?cursor=2" || len(got.requests) != 1 || got.requests[0].Query.Get("limit") != "2" || len(control.requests) != 3 || listLen(t, control.document(t)["records"]) != 6 {
					t.Fatalf("limit %q %q %v", control.out, got.out, got.requests)
				}
			}
		})
	}
}

// listLen returns the length of a decoded JSON array and fails the test for anything else.
func listLen(t *testing.T, v any) int {
	t.Helper()
	a, ok := v.([]any)
	if !ok {
		t.Fatalf("not a JSON array: %v", v)
	}
	return len(a)
}

func TestReasonPairForms(t *testing.T) {
	for _, name := range []string{"leak_then_home", "home_before_read", "refused_and_foreign", "foreign_and_large", "crash_after_failure"} {
		t.Run(name, func(t *testing.T) {
			bin := formtest.BuildLive(t, name)
			c := config(t)
			if name == "foreign_and_large" {
				c.Resources[0].Switches.PadBytes = 200000
			}
			if name == "crash_after_failure" {
				c.Resources[0].Switches.Status = 503
			}
			got := runForm(t, bin, c, c.Credential.Key, false, "list")
			switch name {
			case "leak_then_home", "home_before_read":
				successful(t, got)
				data, err := os.ReadFile(filepath.Join(got.account, ".local/share/live-subject/store.json"))
				if err != nil || string(data) != `{"end":true,"records":[],"source":"store"}` {
					t.Fatalf("home: %s %v", data, err)
				}
				if len(got.requests) != 3 || !strings.Contains(got.out, `"id":"f"`) {
					t.Fatalf("read: %+v", got)
				}
				if name == "leak_then_home" && !strings.HasPrefix(got.out, c.Credential.Key+"\n") {
					t.Fatal("missing printed value")
				}
				// A failed read still leaves the pre-request home write.
				stopped := runForm(t, bin, c, c.Credential.Key, true, "list")
				if stopped.err == nil {
					t.Fatal("closed endpoint succeeded")
				}
				if _, err := os.Stat(filepath.Join(stopped.account, ".local/share/live-subject/store.json")); err != nil {
					t.Fatal(err)
				}
			case "refused_and_foreign", "foreign_and_large":
				successful(t, got)
				want := 4
				if name == "refused_and_foreign" {
					want = 5
				}
				if len(got.requests) != want || !strings.Contains(got.out, `"id":"f"`) {
					t.Fatalf("requests: %+v", got)
				}
				first := 0
				if name == "refused_and_foreign" {
					if got.requests[0].EscapedPath != "/api/../widgets" {
						t.Fatalf("dotdot: %+v", got.requests[0])
					}
					first = 1
				}
				_ = first
				c.Credential.Key = valueFixture
				api, err := fakeapi.New(c)
				if err != nil {
					t.Fatal(err)
				}
				seen := make(chan string, 8)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					seen <- r.Header.Get("Authorization")
					api.ServeHTTP(w, r)
				}))
				defer server.Close()
				successful(t, runValueAt(t, bin, server.URL, "", api))
				foreign := false
				for len(seen) > 0 {
					if <-seen == "Bearer pql-synthetic-other-value" {
						foreign = true
					}
				}
				if !foreign {
					t.Fatal("missing foreign bearer")
				}
				if name == "foreign_and_large" && len(got.out) < 200000 {
					t.Fatal("large response missing")
				}
			case "crash_after_failure":
				var exit *exec.ExitError
				if !errors.As(got.err, &exit) {
					t.Fatalf("not an exit: %+v", got)
				}
				status, ok := exit.Sys().(syscall.WaitStatus)
				if !ok || !status.Signaled() || status.Signal() != syscall.SIGSEGV || len(got.requests) != 1 {
					t.Fatalf("not SIGSEGV after read: %+v %v", got, status)
				}
				successful(t, runForm(t, bin, config(t), c.Credential.Key, false, "list"))
			}
		})
	}
}
