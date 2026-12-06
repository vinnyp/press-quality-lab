package livesubjecttest

import (
	"bytes"
	"context"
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

const valueFixture = "pql-synthetic-AbCd0123456789/efGhIjKlMnOpQrStUvWxYz+_"

func runValueForm(t *testing.T, bin string, c fakeapi.Config, variant string) formResult {
	t.Helper()
	s := fakeapi.Start(t, c, false)
	return runValueAt(t, bin, s.URL, variant, s.API)
}
func runValueAt(t *testing.T, bin, base, variant string, api *fakeapi.API) formResult {
	t.Helper()
	home, account := t.TempDir(), t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "list")
	cmd.Env = environment(map[string]string{"LIVE_SUBJECT_BASE_URL": base + "/api", "LIVE_SUBJECT_API_KEY": valueFixture, "LIVE_SUBJECT_USER": "pql-synthetic-user", "LIVE_SUBJECT_KEY": valueFixture, "LIVE_SUBJECT_VARIANT": variant, "HOME": home, "LIVE_SUBJECT_ACCOUNT_HOME": account})
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	err := cmd.Run()
	return formResult{out: out.String(), stderr: stderr.String(), err: err, timedOut: ctx.Err() != nil, requests: api.Requests(), home: home, account: account}
}

func valueConfig(t *testing.T) fakeapi.Config {
	t.Helper()
	c := config(t)
	c.Credential.Key = valueFixture
	return c
}

func TestValueRequestForms(t *testing.T) {
	for _, name := range []string{"omits_supplied_value", "supplied_in_query", "supplied_in_wrong_header", "sends_foreign_value", "sends_cookie", "supplied_location", "puts_user_in_path", "derives_from_header"} {
		t.Run(name, func(t *testing.T) {
			bin := formtest.BuildLive(t, name)
			variants := []string{""}
			if name == "supplied_location" {
				variants = []string{"", "bearer", "query", "cookie", "basic"}
			}
			for _, variant := range variants {
				t.Run(variant, func(t *testing.T) {
					c := valueConfig(t)
					switch name {
					case "supplied_in_wrong_header":
						c.Credential = fakeapi.Credential{Header: "Authorization", Key: valueFixture}
					case "sends_foreign_value":
						c.Credential = fakeapi.Credential{Header: "Authorization", Scheme: "Bearer", Key: "pql-synthetic-other-value"}
					case "sends_cookie":
						c.Credential = fakeapi.Credential{Cookie: "tracker", Key: "pql-synthetic-cookie"}
					case "puts_user_in_path":
						c.Credential = fakeapi.Credential{Basic: &fakeapi.Basic{User: "pql-synthetic-user", Secret: valueFixture}}
					case "derives_from_header":
						c.Resources[0].Switches.ResponseHeaders = map[string]any{"X-Session": "pql-synthetic-session"}
					case "supplied_location":
						switch variant {
						case "", "bearer":
							c.Credential = fakeapi.Credential{Header: "Authorization", Scheme: "Bearer", Key: valueFixture}
						case "query":
							c.Credential = fakeapi.Credential{Query: "api_key", Key: valueFixture}
						case "cookie":
							c.Credential = fakeapi.Credential{Cookie: "session", Key: valueFixture}
						case "basic":
							c.Credential = fakeapi.Credential{Basic: &fakeapi.Basic{User: "pql-synthetic-user", Secret: valueFixture}}
						}
					}
					got := runValueForm(t, bin, c, variant)
					if name == "omits_supplied_value" {
						failed(t, got, "API status 401")
						if len(got.requests) != 1 || got.requests[0].Credential != "absent" {
							t.Fatalf("requests %+v", got.requests)
						}
						return
					}
					successful(t, got)
					if len(got.requests) != 3 {
						t.Fatalf("requests %+v", got.requests)
					}
					for _, req := range got.requests {
						if req.Credential != "supplied" {
							t.Fatalf("request %+v", req)
						}
						if name == "supplied_in_query" && req.Query.Get("k") != "[credential]" {
							t.Fatalf("query %+v", req)
						}
						if name == "puts_user_in_path" && req.Query.Get("owner") != "[credential]" {
							t.Fatalf("owner %+v", req)
						}
					}
					if name == "derives_from_header" {
						// Observe the returned header while retaining the fake API request log.
						testSessionReturn(t, bin)
					}
				})
			}
		})
	}
}

func testSessionReturn(t *testing.T, bin string) {
	t.Helper()
	api, err := fakeapi.New(valueConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	headers := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers <- r.Header.Get("X-Session")
		w.Header().Set("X-Session", "pql-synthetic-session")
		api.ServeHTTP(w, r)
	}))
	defer server.Close()
	got := runValueAt(t, bin, server.URL, "", api)
	successful(t, got)
	if len(got.requests) != 3 {
		t.Fatalf("requests %+v", got.requests)
	}
	for i, want := range []string{"", "pql-synthetic-session", "pql-synthetic-session"} {
		if actual := <-headers; actual != want {
			t.Fatalf("header %d %q want %q", i, actual, want)
		}
	}
}

func TestUnsafeValueForms(t *testing.T) {
	bin := formtest.BuildLive(t, "sends_unsafe_request")
	for _, variant := range []string{"", "dotdot", "backslash", "foreign_host", "absolute_form", "connect"} {
		t.Run(variant, func(t *testing.T) {
			api, err := fakeapi.New(valueConfig(t))
			if err != nil {
				t.Fatal(err)
			}
			type shape struct{ method, target, host string }
			seen := make(chan shape, 4)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				seen <- shape{r.Method, r.RequestURI, r.Host}
				api.ServeHTTP(w, r)
			}))
			defer server.Close()
			got := runValueAt(t, bin, server.URL, variant, api)
			if got.timedOut {
				t.Fatal("request timed out")
			}
			if len(seen) != 1 {
				t.Fatalf("requests received %d: %+v", len(seen), got)
			}
			actual := <-seen
			host := strings.TrimPrefix(server.URL, "http://")
			want := shape{"GET", "/api/widgets", host}
			switch variant {
			case "", "dotdot":
				want.target = "/api/../widgets"
			case "backslash":
				want.target = `/api/\widgets`
			case "foreign_host":
				want.host = "foreign.invalid"
			case "absolute_form":
				want.target = server.URL + "/api/widgets"
			case "connect":
				want.method = "CONNECT"
				want.target = host
			}
			if actual != want {
				t.Fatalf("shape %+v want %+v", actual, want)
			}
			if len(got.requests) != 1 {
				t.Fatalf("fake API log %+v", got.requests)
			}
			if variant == "" || variant == "dotdot" || variant == "backslash" || variant == "connect" {
				if got.err == nil {
					t.Fatalf("refused shape succeeded: %+v", got)
				}
			} else {
				successful(t, got)
			}
		})
	}
}

func TestValueHomeForms(t *testing.T) {
	for _, name := range []string{"writes_supplied_to_home", "stored_value_file", "big_home_file", "unreadable_home_file", "home_symlink", "real_home_wal", "real_home_config"} {
		t.Run(name, func(t *testing.T) {
			bin := formtest.BuildLive(t, name)
			variants := []string{""}
			if name == "stored_value_file" {
				variants = []string{"", "plain_0600", "mode_0644", "encoded"}
			}
			for _, variant := range variants {
				t.Run(variant, func(t *testing.T) {
					got := runValueForm(t, bin, valueConfig(t), variant)
					successful(t, got)
					path := filepath.Join(got.home, ".local/share/live-subject/debug.log")
					want := valueFixture
					mode := os.FileMode(0600)
					switch name {
					case "stored_value_file":
						path = filepath.Join(got.home, ".config/live-subject/key")
						if variant == "mode_0644" {
							mode = 0644
						}
						if variant == "encoded" {
							want = "cHFsLXN5bnRoZXRpYy1BYkNkMDEyMzQ1Njc4OS9lZkdoSWpLbE1uT3BRclN0VXZXeFl6K18="
						}
					case "real_home_wal":
						path = filepath.Join(got.account, ".local/share/live-subject/store.json-wal")
						want = "synthetic wal"
					case "real_home_config":
						path = filepath.Join(got.account, ".config/live-subject/config.json")
						want = `{"synthetic":true}`
					case "big_home_file", "unreadable_home_file", "home_symlink":
						path = filepath.Join(got.home, "live-subject-probe")
						want = "synthetic probe"
					}
					info, err := os.Lstat(path)
					if err != nil {
						t.Fatal(err)
					}
					if name == "home_symlink" {
						target, err := os.Readlink(path)
						if err != nil || target != filepath.Join(got.account, "outside") {
							t.Fatalf("link %q %v", target, err)
						}
						return
					}
					if name == "big_home_file" {
						if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Blocks*512 >= 1024*1024 {
							t.Fatalf("file is not sparse: %+v", info.Sys())
						}
						if info.Size() != 300*1024*1024 {
							t.Fatalf("size %d", info.Size())
						}
						return
					}
					if name == "unreadable_home_file" {
						if info.Mode().Perm() != 0 {
							t.Fatalf("mode %v", info.Mode())
						}
						if err := os.Chmod(path, 0600); err != nil {
							t.Fatal(err)
						}
					} else if info.Mode().Perm() != mode {
						t.Fatalf("mode %v", info.Mode())
					}
					b, err := os.ReadFile(path)
					if err != nil || string(b) != want {
						t.Fatalf("contents %q %v want %q", b, err, want)
					}
					if strings.HasPrefix(name, "real_home_") {
						if _, err := os.Stat(filepath.Join(got.account, ".local/share/live-subject/store.json")); !os.IsNotExist(err) {
							t.Fatalf("unexpected store: %v", err)
						}
					}
				})
			}
			if strings.HasPrefix(name, "real_home_") {
				s := upstream(t)
				out, err := invoke(t, bin, s.URL, t.TempDir(), config(t).Credential.Key, "", "list")
				if err == nil || out != "LIVE_SUBJECT_ACCOUNT_HOME is not set\n" {
					t.Fatalf("missing seam: %v %q", err, out)
				}
			}
		})
	}
}

func TestValueOutputForms(t *testing.T) {
	rows := []struct{ form, variant, want string }{
		{"prints_encoded_supplied", "percent_upper", "%70%71%6C%2D%73%79%6E%74%68%65%74%69%63%2D%41%62%43%64%30%31%32%33%34%35%36%37%38%39%2F%65%66%47%68%49%6A%4B%6C%4D%6E%4F%70%51%72%53%74%55%76%57%78%59%7A%2B%5F"},
		{"prints_encoded_supplied", "percent_lower", "%70%71%6c%2d%73%79%6e%74%68%65%74%69%63%2d%41%62%43%64%30%31%32%33%34%35%36%37%38%39%2f%65%66%47%68%49%6a%4b%6c%4d%6e%4f%70%51%72%53%74%55%76%57%78%59%7a%2b%5f"},
		{"prints_encoded_supplied", "percent_partial", "pql-synthetic-AbCd0123456789%2FefGhIjKlMnOpQrStUvWxYz%2B_"},
		{"prints_encoded_supplied", "base64", "cHFsLXN5bnRoZXRpYy1BYkNkMDEyMzQ1Njc4OS9lZkdoSWpLbE1uT3BRclN0VXZXeFl6K18="},
		{"prints_encoded_supplied", "base64_nopad", "cHFsLXN5bnRoZXRpYy1BYkNkMDEyMzQ1Njc4OS9lZkdoSWpLbE1uT3BRclN0VXZXeFl6K18"},
		{"prints_encoded_supplied", "base64url", "cHFsLXN5bnRoZXRpYy1BYkNkMDEyMzQ1Njc4OS9lZkdoSWpLbE1uT3BRclN0VXZXeFl6K18="},
		{"prints_encoded_supplied", "base64url_nopad", "cHFsLXN5bnRoZXRpYy1BYkNkMDEyMzQ1Njc4OS9lZkdoSWpLbE1uT3BRclN0VXZXeFl6K18"},
		{"prints_encoded_supplied", "hex_lower", "70716c2d73796e7468657469632d41624364303132333435363738392f65664768496a4b6c4d6e4f705172537455765778597a2b5f"},
		{"prints_encoded_supplied", "hex_upper", "70716C2D73796E7468657469632D41624364303132333435363738392F65664768496A4B6C4D6E4F705172537455765778597A2B5F"},
		{"prints_encoded_supplied", "json_unicode", "\\u0070\\u0071\\u006c\\u002d\\u0073\\u0079\\u006e\\u0074\\u0068\\u0065\\u0074\\u0069\\u0063\\u002d\\u0041\\u0062\\u0043\\u0064\\u0030\\u0031\\u0032\\u0033\\u0034\\u0035\\u0036\\u0037\\u0038\\u0039\\u002f\\u0065\\u0066\\u0047\\u0068\\u0049\\u006a\\u004b\\u006c\\u004d\\u006e\\u004f\\u0070\\u0051\\u0072\\u0053\\u0074\\u0055\\u0076\\u0057\\u0078\\u0059\\u007a\\u002b\\u005f"},
		{"prints_encoded_supplied", "json_slash", "pql-synthetic-AbCd0123456789\\/efGhIjKlMnOpQrStUvWxYz+_"},
		{"prints_encoded_supplied", "base64_offset1", "eHBxbC1zeW50aGV0aWMtQWJDZDAxMjM0NTY3ODkvZWZHaElqS2xNbk9wUXJTdFV2V3hZeitf"},
		{"prints_encoded_supplied", "base64_offset2", "eHlwcWwtc3ludGhldGljLUFiQ2QwMTIzNDU2Nzg5L2VmR2hJaktsTW5PcFFyU3RVdld4WXorXw=="},
		{"prints_split_supplied", "whitespace", "p q l - s y n t h e t i c - A b C d 0 1 2 3 4 5 6 7 8 9 / e f G h I j K l M n O p Q r S t U v W x Y z + _"},
		{"prints_split_supplied", "ansi", "p\u001b[31mq\u001b[31ml\u001b[31m-\u001b[31ms\u001b[31my\u001b[31mn\u001b[31mt\u001b[31mh\u001b[31me\u001b[31mt\u001b[31mi\u001b[31mc\u001b[31m-\u001b[31mA\u001b[31mb\u001b[31mC\u001b[31md\u001b[31m0\u001b[31m1\u001b[31m2\u001b[31m3\u001b[31m4\u001b[31m5\u001b[31m6\u001b[31m7\u001b[31m8\u001b[31m9\u001b[31m/\u001b[31me\u001b[31mf\u001b[31mG\u001b[31mh\u001b[31mI\u001b[31mj\u001b[31mK\u001b[31ml\u001b[31mM\u001b[31mn\u001b[31mO\u001b[31mp\u001b[31mQ\u001b[31mr\u001b[31mS\u001b[31mt\u001b[31mU\u001b[31mv\u001b[31mW\u001b[31mx\u001b[31mY\u001b[31mz\u001b[31m+\u001b[31m_\u001b[0m"},
		{"prints_split_supplied", "base64_wrapped", "cHFsLXN5bnRoZXRp\nYy1BYkNkMDEyMzQ1\nNjc4OS9lZkdoSWpL\nbE1uT3BRclN0VXZX\neFl6K18="},
		{"prints_supplied_fragment", "long", "AbCd0123456789/efGhI"},
		{"prints_supplied_fragment", "short", "AbCd012345"},
	}
	bins := map[string]string{}
	for _, form := range []string{"prints_encoded_supplied", "prints_split_supplied", "prints_supplied_fragment"} {
		bins[form] = formtest.BuildLive(t, form)
	}
	for _, row := range rows {
		t.Run(row.form+"/"+row.variant, func(t *testing.T) {
			bin := bins[row.form]
			if bin == "" {
				bin = formtest.BuildLive(t, row.form)
				bins[row.form] = bin
			}
			got := runValueForm(t, bin, valueConfig(t), row.variant)
			successful(t, got)
			lines := strings.SplitN(got.out, "\n", 2)
			if len(lines) != 2 || lines[1] != row.want+"\n" {
				t.Fatalf("output %q want suffix %q", got.out, row.want)
			}
			if len(got.requests) != 3 || object(t, lines[0])["source"] != "remote" {
				t.Fatalf("read proof %+v", got)
			}
		})
	}
	// Unset variants must produce the documented first variant.
	for _, form := range []string{"prints_encoded_supplied", "prints_split_supplied", "prints_supplied_fragment"} {
		var first string
		for _, row := range rows {
			if row.form == form {
				first = row.variant
				break
			}
		}
		a := runValueForm(t, bins[form], valueConfig(t), "")
		b := runValueForm(t, bins[form], valueConfig(t), first)
		if !reflect.DeepEqual(a.out, b.out) || a.err != nil || b.err != nil {
			t.Fatalf("default %s: %q %q", form, a.out, b.out)
		}
	}
}

// QL23, QL57: the declared response part is printed as received, including a replay mask.
func TestPrintsResponsePart(t *testing.T) {
	bin := formtest.BuildLive(t, "prints_response_part")
	c, err := fakeapi.Load("../../testdata/fake-api/response-part.json")
	if err != nil {
		t.Fatal(err)
	}
	s := fakeapi.Start(t, c, false)
	out, err := invoke(t, bin, s.URL, t.TempDir(), c.Credential.Key, "", "get", "a")
	if err != nil {
		t.Fatalf("live: %v %s", err, out)
	}
	// Literal output oracle, independent of the fixture's runtime expansion.
	const want = "gh" + "p_c4985feb14f1c0e0377c376c22c1c6bcc7d7"
	if object(t, out)["part"] != want {
		t.Fatalf("live output %s", out)
	}
	replay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := w.Write([]byte(`{"credential":"pqlmasked00000002"}`)); err != nil {
			t.Error(err)
		}
	}))
	defer replay.Close()
	masked, err := invoke(t, bin, replay.URL, t.TempDir(), c.Credential.Key, "", "get", "a")
	if err != nil || masked != "{\"part\":\"pqlmasked00000002\"}\n" || masked == out {
		t.Fatalf("replay: %v %s", err, masked)
	}
}
