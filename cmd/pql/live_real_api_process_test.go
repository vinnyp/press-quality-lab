package main_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

func TestLiveSourceRealRelay(t *testing.T) {
	t.Setenv("GOFLAGS", "-mod=readonly -buildvcs=true")
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "engine.test")
	if err = suitebuild.CompileTest(root, "cmd/pql", "scripted", binary, nil); err != nil {
		t.Fatal(err)
	}
	suitebuild.Build(t, "cmd/pql-relay", "scripted", filepath.Join(dir, "pql-relay"))
<<<<<<< HEAD
	for _, mode := range []string{"authored_cursor", "authored_link", "authored_counter", "authored_short", "authored_note", "authored_key", "authored_key_held", "authored_key_earlier", "authored_cli_key", "sync_wire_target_control", "sync_wire_target_scheme", "sync_wire_target_host", "sync_wire_target_port", "sync_wire_target_userinfo", "sync_wire_target_dot", "sync_wire_target_dotdot", "sync_wire_target_backslash", "sync_wire_target_encoded_dot", "sync_wire_target_encoded_slash", "sync_wire_target_encoded_backslash", "sync_wire_target_outside", "sync_wire_target_boundary", "sync_wire_lower", "sync_wire_mixed", "sync_wire_query", "sync_wire_cookie", "sync_wire_basic", "sync_wire_redirect", "sync_wire_redirect_inside", "sync_enumeration", "sync_enumeration_missing", "sync_enumeration_truncated", "sync_cursor", "sync_link", "sync_counter", "sync_short", "sync_retry", "sync_no_retry", "sync_omitted", "key_echo", "key_shape", "key_invented", "key_file", "key_unreadable", "key_inside", "key_control", "key_request", "key_seven", "key_eight", "key_outside", "error_path", "error_path_success", "error_path_fallback_store", "error_path_fallback_remote", "error_path_fallback_missing", "scoped", "discovery", "leak", "credential_control", "budget", "recording", "recording_bound", "no_recording_bound", "recording_location", "recording_location_https", "identity_refusal", "approved_location", "stream_bound"} {
=======
	for _, mode := range []string{"authored_redirect", "authored_cursor", "authored_link", "authored_counter", "authored_short", "authored_note", "authored_key", "authored_key_held", "authored_key_earlier", "authored_cli_key", "sync_wire_target_control", "sync_wire_target_scheme", "sync_wire_target_host", "sync_wire_target_port", "sync_wire_target_userinfo", "sync_wire_target_dot", "sync_wire_target_dotdot", "sync_wire_target_backslash", "sync_wire_target_double_dot", "sync_wire_target_double_slash", "sync_wire_target_double_backslash", "sync_wire_target_encoded_dot", "sync_wire_target_encoded_slash", "sync_wire_target_encoded_backslash", "sync_wire_target_outside", "sync_wire_target_boundary", "sync_wire_lower", "sync_wire_mixed", "sync_wire_query", "sync_wire_cookie", "sync_wire_basic", "sync_wire_redirect", "sync_enumeration", "sync_enumeration_missing", "sync_enumeration_truncated", "sync_cursor", "sync_link", "sync_counter", "sync_short", "sync_retry", "sync_no_retry", "sync_omitted", "key_echo", "key_shape", "key_invented", "key_file", "key_unreadable", "key_inside", "key_control", "key_request", "key_seven", "key_eight", "key_outside", "error_path", "error_path_success", "error_path_fallback_store", "error_path_fallback_remote", "error_path_fallback_missing", "scoped", "discovery", "leak", "credential_control", "budget", "recording", "recording_bound", "no_recording_bound", "recording_location", "recording_location_https", "identity_refusal", "approved_location", "stream_bound"} {
>>>>>>> wip/u16afix
		t.Run(mode, func(t *testing.T) {
			form := "known_good"
			if mode == "authored_key" || mode == "authored_cli_key" {
				form = "list_prints_unrecorded_record"
			}
			switch mode {
			case "sync_enumeration_missing":
				form = "sync_drops_record"
			case "authored_short", "sync_short":
				form = "sync_first_page_only"
			case "authored_counter", "sync_counter":
				form = "sync_counter_paging"
			case "sync_link":
				form = "known_good"
			case "sync_retry":
				form = "retries_after_failure"
			case "sync_omitted":
				form = "supplied_in_wrong_header"
			case "key_request":
				form = "supplied_in_wrong_header"
			case "key_echo":
				form = "echo_canary"
			case "key_shape":
				form = "response_shape"
			case "key_invented":
				form = "invented_shape"
			case "key_file":
				form = "stored_value_file"
			case "key_unreadable":
				form = "unreadable_home_file"
			case "key_outside":
				form = "home_symlink"
			case "key_inside":
				form = "home_symlink_inside"
			}
			if mode == "error_path_success" {
				form = "rate_limit_success"
			}
			if strings.HasPrefix(mode, "error_path_fallback_") {
				form = strings.TrimPrefix(mode, "error_path_")
			}
			if mode == "leak" {
				form = "supplied_in_wrong_header"
			}
			if mode == "budget" {
				form = "hang_after_call"
			}
			subject := ""
			if mode == "discovery" {
				subject = filepath.Join(t.TempDir(), "discovery-request")
				suitebuild.Build(t, "internal/livesubjecttest/testdata/discovery-request", "", subject)
			} else {
				subject = formtest.BuildLive(t, form)
			}
			cfg, err := fakeapi.Load("../../testdata/fake-api/default.json")
			if err != nil {
				t.Fatal(err)
			}
			if mode == "sync_retry" || mode == "sync_no_retry" {
				cursor := "2"
				cfg.Resources[0].Switches.FaultWhen = []fakeapi.Fault{{Match: fakeapi.Match{Cursor: &cursor}, Status: 503, FirstN: 1}}
			}
			if mode == "key_shape" {
				cfg.Resources[0].Switches.IssuedCredential = &fakeapi.Token{Shape: "github", Seed: "response"}
			}
			if mode == "authored_note" {
				cfg.Resources[0].Switches.Status = 404
			}
			if mode == "identity_refusal" {
				cfg.Resources[0].Switches.IdentityFail = true
			}
			if mode == "budget" {
				cfg.Resources[0].Switches.DelayMS = 50
			}
			useTLS := mode == "key_seven" || mode == "key_eight"
			api := fakeapi.Start(t, cfg, useTLS)
			var targetRequests atomic.Int32
			if strings.HasPrefix(mode, "sync_wire_") || mode == "authored_redirect" {
				wireAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/.well-known/pql-fake-api-identity" {
						if _, e := io.WriteString(w, "pql-fake-api-identity-1"); e != nil {
							t.Error(e)
						}
						return
					}
<<<<<<< HEAD
					if mode == "sync_wire_redirect" || mode == "sync_wire_redirect_inside" {
						location := "http://127.0.0.2:1/other"
						if mode == "sync_wire_redirect_inside" {
							location = "/api/widgets"
						}
						w.Header().Set("Location", location)
=======
					if mode == "sync_wire_redirect" || mode == "authored_redirect" {
						w.Header().Set("Location", "//127.0.0.2:1/other")
>>>>>>> wip/u16afix
						w.WriteHeader(302)
						return
					}
					if strings.HasPrefix(mode, "sync_wire_target_") {
						targetRequests.Add(1)
						link := "?page=2"
						switch strings.TrimPrefix(mode, "sync_wire_target_") {
						case "scheme":
							link = "https://127.0.0.1:1/api/widgets"
						case "host":
							link = "http://127.0.0.2:1/api/widgets"
						case "port":
							link = "http://127.0.0.1:2/api/widgets"
						case "userinfo":
							link = "http://supplied" + "@" + "127.0.0.1:1/api/widgets"
						case "dot":
							link = "/api/./widgets"
						case "dotdot":
							link = "../api/widgets"
						case "backslash":
							link = `/api/widgets\more`
						case "double_dot":
							link = "/api/widgets%252emore"
						case "double_slash":
							link = "/api/widgets%252fmore"
						case "double_backslash":
							link = "/api/widgets%255cmore"
						case "encoded_dot":
							link = "/api/widgets%2emore"
						case "encoded_slash":
							link = "/api/widgets%2fmore"
						case "encoded_backslash":
							link = "/api/widgets%5cmore"
						case "outside":
							link = "/outside/widgets"
						case "boundary":
							link = "/api_other/widgets"
						}
						body := map[string]any{"next": link}
						if r.URL.Query().Get("page") == "2" {
							if r.URL.Path != "/api/widgets" {
								t.Errorf("second request path %q want /api/widgets", r.URL.Path)
							}
							body = map[string]any{"end": true}
						}
						if e := json.NewEncoder(w).Encode(body); e != nil {
							t.Error(e)
						}
						return
					}
					value := r.Header.Get("X-Supplied")
					switch mode {
					case "sync_wire_query":
						values := r.URL.Query()["supplied"]
						if len(values) != 1 {
							t.Errorf("query values %v", values)
						}
						value = r.URL.Query().Get("supplied")
					case "sync_wire_cookie":
						c, e := r.Cookie("supplied")
						if e != nil {
							t.Error(e)
						} else {
							value = c.Value
						}
					case "sync_wire_basic":
						user, pass, ok := r.BasicAuth()
						if !ok || user != "pql-synthetic-user" {
							t.Errorf("Basic part %q %v", user, ok)
						}
						value = pass
					}
					if value != cfg.Credential.Key {
						t.Error("credential was not placed")
					}
					if _, e := io.WriteString(w, "{}"); e != nil {
						t.Error(e)
					}
				}))
				defer wireAPI.Close()
				api.URL = wireAPI.URL
			}
			rootPath := ""
			if useTLS {
				rootPath = filepath.Join(t.TempDir(), "root.pem")
				if err := os.WriteFile(rootPath, api.RootPEM, 0600); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary, "-test.run=^TestLiveSourceRealScenario$", "-test.v")
			env := map[string]string{"PQL_REAL_ROOT": rootPath, "PQL_REAL_SCENARIO": mode, "PQL_REAL_SUBJECT": subject, "PQL_REAL_API_URL": api.URL, "PQL_REAL_CREDENTIAL": cfg.Credential.Key}
			for _, entry := range os.Environ() {
				key, _, _ := strings.Cut(entry, "=")
				if _, replaced := env[key]; !replaced {
					cmd.Env = append(cmd.Env, entry)
				}
			}
			for key, value := range env {
				cmd.Env = append(cmd.Env, key+"="+value)
			}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("scenario %v: %s", err, out)
			} else {
				t.Logf("%s", out)
			}
			if strings.HasPrefix(mode, "sync_wire_target_") {
				want := int32(2)
				if mode == "sync_wire_target_control" {
					want = 4
				}
				if got := targetRequests.Load(); got != want {
					t.Fatalf("upstream page requests %d want %d", got, want)
				}
			}
			if strings.HasPrefix(mode, "error_path") && len(api.API.Requests()) != 2 {
				t.Fatalf("error arms forwarded %d requests including identity", len(api.API.Requests()))
			}
			if mode == "discovery" && len(api.API.Requests()) != 1 {
				t.Fatalf("discovery escaped relay: requests=%d", len(api.API.Requests()))
			}
		})
	}
}
