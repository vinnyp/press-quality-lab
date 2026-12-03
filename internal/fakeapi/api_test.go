package fakeapi

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) Config {
	t.Helper()
	c, err := Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("../../testdata/fake-api/switches.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string]Switches
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	s, ok := cases[name]
	if !ok {
		t.Fatal("missing switch", name)
	}
	c.Resources[0].Switches = s
	return c
}
func request(t *testing.T, client *http.Client, method, address, header, key string) (int, http.Header, []byte) {
	t.Helper()
	r, err := http.NewRequest(method, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	if header != "" {
		r.Header.Set(header, key)
	}
	res, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if err := res.Body.Close(); err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, res.Header, b
}
func object(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}
func TestPages(t *testing.T) {
	// QL46, QL52: traverse by the response, with literal expected record ids.
	for _, mode := range []string{"plain", "links"} {
		t.Run(mode, func(t *testing.T) {
			c := fixture(t, mode)
			s := Start(t, c, false)
			next := s.URL + "/api/widgets"
			var ids []string
			pages := 0
			for next != "" {
				pages++
				if pages > 6 {
					t.Fatal("paging did not terminate")
				}
				status, _, b := request(t, s.Client(), "GET", next, "X-API-Key", c.Credential.Key)
				if status != 200 {
					t.Fatal(status)
				}
				v := object(t, b)
				records, ok := v["records"].([]any)
				if !ok {
					t.Fatal("records is not an array")
				}
				for _, item := range records {
					record, ok := item.(map[string]any)
					if !ok {
						t.Fatal("record is not an object")
					}
					id, ok := record["id"].(string)
					if !ok {
						t.Fatal("record id is not a string")
					}
					ids = append(ids, id)
				}
				if v["end"] == true {
					if _, ok := v["cursor"]; ok {
						t.Fatal("terminal cursor")
					}
					if _, ok := v["next"]; ok {
						t.Fatal("terminal link")
					}
					next = ""
					continue
				}
				if mode == "links" {
					link, ok := v["next"].(string)
					if !ok || link == "" {
						t.Fatal("missing next link")
					}
					next = s.URL + link
				} else {
					cursor, ok := v["cursor"].(string)
					if !ok || cursor == "" {
						t.Fatal("missing cursor")
					}
					next = s.URL + "/api/widgets?cursor=" + url.QueryEscape(cursor)
				}
			}
			if pages != 3 || !reflect.DeepEqual(ids, []string{"a", "b", "c", "d", "e", "f"}) {
				t.Fatal(pages, ids)
			}
		})
	}
}
func TestIdentity(t *testing.T) {
	// QL10: no newline, no alternate path, method or credential.
	c := fixture(t, "rate_limit")
	s := Start(t, c, false)
	for _, row := range []struct {
		method, path, key string
		status            int
	}{
		{"GET", "/.well-known/pql-fake-api-identity", "", 200},
		{"POST", "/.well-known/pql-fake-api-identity", "", 404},
		{"HEAD", "/.well-known/pql-fake-api-identity", "", 404},
		{"GET", "/.well-known/pql-fake-api-identity", c.Credential.Key, 404},
		{"GET", "/.well-known/pql-fake-api-identity/", "", 404},
		{"GET", "/api/.well-known/pql-fake-api-identity", "", 404},
		{"GET", "/.well-known/pql-fake-api-identity%2F", "", 404},
	} {
		status, _, b := request(t, s.Client(), row.method, s.URL+row.path, "X-API-Key", row.key)
		if status != row.status {
			t.Fatalf("%+v: %d", row, status)
		}
		if status == 200 && string(b) != "pql-fake-api-identity-1" {
			t.Fatalf("identity bytes %q", b)
		}
	}
}
func TestKeysAndLog(t *testing.T) {
	// QL10, KTD13: the log retains location state, never the key itself.
	for _, query := range []bool{false, true} {
		for _, mode := range []string{"plain", "wrong_403"} {
			c := fixture(t, mode)
			if query {
				c.Credential.Query = "key"
				c.Credential.Header = ""
			}
			s := Start(t, c, false)
			for _, row := range []struct {
				key, state string
				want       int
			}{
				{c.Credential.Key, "supplied", 200}, {"", "absent", 401}, {"pql-synthetic-wrong", "other", map[string]int{"plain": 401, "wrong_403": 403}[mode]},
			} {
				address := s.URL + "/api/widgets?echo=" + url.QueryEscape(c.Credential.Key) + "&presented=" + url.QueryEscape(row.key)
				if query && row.key != "" {
					address += "&key=" + url.QueryEscape(row.key)
				}
				status, _, _ := request(t, s.Client(), "GET", address, c.Credential.Header, row.key)
				if status != row.want {
					t.Fatalf("%s query=%v: got %d want %d", mode, query, status, row.want)
				}
				logs := s.API.Requests()
				last := logs[len(logs)-1]
				if last.Method != "GET" || last.EscapedPath != "/api/widgets" || last.Credential != row.state || last.Query.Get("echo") != "[credential]" {
					t.Fatalf("%+v", last)
				}
				if _, ok := last.Query["key"]; ok {
					t.Fatal("credential query retained")
				}
				b, err := json.Marshal(logs)
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Contains(b, []byte(c.Credential.Key)) || bytes.Contains(b, []byte("pql-synthetic-wrong")) {
					t.Fatal("log contains credential")
				}
				logs[0].Query.Set("mutated", "yes")
				if s.API.Requests()[0].Query.Get("mutated") != "" {
					t.Fatal("log aliases internal state")
				}
			}
		}
	}
}
func TestFaults(t *testing.T) {
	// QL37, QL49: injected responses preserve status and retry delay, then recover.
	for _, mode := range []string{"rate_limit", "server_error"} {
		t.Run(mode, func(t *testing.T) {
			c := fixture(t, mode)
			s := Start(t, c, false)
			want := map[string]int{"rate_limit": 429, "server_error": 503}[mode]
			status, h, _ := request(t, s.Client(), "GET", s.URL+"/api/widgets", "X-API-Key", c.Credential.Key)
			if status != want || h.Get("Retry-After") != "1" {
				t.Fatal(status, h)
			}
			status, _, _ = request(t, s.Client(), "GET", s.URL+"/api/widgets", "X-API-Key", c.Credential.Key)
			if status != 200 {
				t.Fatal("did not recover", status)
			}
		})
	}
}
func TestDelay(t *testing.T) {
	// QL38: deadline is observed by a real HTTP client.
	c := fixture(t, "delay")
	s := Start(t, c, false)
	client := s.Client()
	client.Timeout = 25 * time.Millisecond
	r, err := http.NewRequest("GET", s.URL+"/api/widgets", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("X-API-Key", c.Credential.Key)
	res, err := client.Do(r)
	if res != nil {
		if closeErr := res.Body.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
	}
	var e interface{ Timeout() bool }
	if !errors.As(err, &e) || !e.Timeout() {
		t.Fatalf("want timeout, got %v", err)
	}
}
func TestReset(t *testing.T) {
	// QL37: no HTTP answer exists after the connection is hijacked and closed.
	c := fixture(t, "reset")
	s := Start(t, c, false)
	r, err := http.NewRequest("GET", s.URL+"/api/widgets", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("X-API-Key", c.Credential.Key)
	res, err := s.Client().Do(r)
	if res != nil {
		if closeErr := res.Body.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
	}
	if !errors.Is(err, io.EOF) {
		t.Fatalf("want EOF, got %v", err)
	}
}
func TestClosedPort(t *testing.T) {
	// QL49: a closed listener must produce a dial error, not an HTTP status.
	address, err := ClosedURL(t)
	if err != nil {
		t.Fatal(err)
	}
	uaddr, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	// The reservation must survive until cleanup, excluding port reuse and TCP
	// self-connect when the client chooses an ephemeral source port.
	host, port, err := net.SplitHostPort(uaddr.Host)
	if err != nil {
		t.Fatal(err)
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, syscall.IPPROTO_TCP)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := syscall.Close(fd); err != nil {
			t.Error(err)
		}
	}()
	if host != "127.0.0.1" {
		t.Fatal("non-loopback reservation")
	}
	bindErr := syscall.Bind(fd, &syscall.SockaddrInet4{Port: portNumber, Addr: [4]byte{127, 0, 0, 1}})
	if !errors.Is(bindErr, syscall.EADDRINUSE) {
		t.Fatalf("port not reserved: %v", bindErr)
	}
	client := &http.Client{Timeout: time.Second, Transport: &http.Transport{Proxy: nil}}
	defer client.CloseIdleConnections()
	res, err := client.Get(address)
	if res != nil {
		if closeErr := res.Body.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
	}
	var dial *net.OpError
	if !errors.As(err, &dial) || dial.Op != "dial" || !errors.Is(err, syscall.ECONNREFUSED) {
		t.Fatalf("want refused dial: %v", err)
	}
}
func TestCreate(t *testing.T) {
	// QL12: changing the per-grade argument admits a later grade.
	c := fixture(t, "create")
	s := Start(t, c, false)
	for i, grade := range []string{"one", "one", "two", "two"} {
		status, _, _ := request(t, s.Client(), "POST", s.URL+"/api/widgets?grade="+grade, "X-API-Key", c.Credential.Key)
		want := []int{201, 409, 201, 409}[i]
		if status != want {
			t.Fatal(i, status, want)
		}
	}
}
func TestVariation(t *testing.T) {
	// QL39, QL53: volatile call ids and changing remote data are independent.
	for _, row := range []struct{ mode, field string }{{"call_ids", "call_id"}, {"changing", "revision"}} {
		c := fixture(t, row.mode)
		s := Start(t, c, false)
		_, _, one := request(t, s.Client(), "GET", s.URL+"/api/widgets", "X-API-Key", c.Credential.Key)
		_, _, two := request(t, s.Client(), "GET", s.URL+"/api/widgets", "X-API-Key", c.Credential.Key)
		a, b := object(t, one), object(t, two)
		if a[row.field] == nil || b[row.field] == nil || a[row.field] == b[row.field] {
			t.Fatal(row.mode, a, b)
		}
		delete(a, row.field)
		delete(b, row.field)
		if !reflect.DeepEqual(a, b) {
			t.Fatal("unrelated fields changed")
		}
	}
}
func TestEncodedIDs(t *testing.T) {
	// QL29: split escaped segments before decoding ids.
	c := fixture(t, "plain")
	s := Start(t, c, false)
	for _, row := range []struct{ escaped, id string }{{"a%2Fb", "a/b"}, {"a%5Cb", "a\\b"}, {"a%2fb", "a/b"}, {"a%252Fb", "a%2Fb"}} {
		status, _, b := request(t, s.Client(), "GET", s.URL+"/api/widgets/"+row.escaped, "X-API-Key", c.Credential.Key)
		if status != 200 || object(t, b)["id"] != row.id {
			t.Fatal(status, string(b), row.id)
		}
		logs := s.API.Requests()
		if logs[len(logs)-1].EscapedPath != "/api/widgets/"+row.escaped {
			t.Fatal(logs)
		}
	}
}
func TestRedirectsAndSecondHost(t *testing.T) {
	// QL31, QL35: original Location is preserved in all four boundary cases.
	destination := Start(t, fixture(t, "plain"), false)
	for _, mode := range []string{"redirect_relative_inside", "redirect_relative_outside", "redirect_absolute_inside", "redirect_absolute_outside"} {
		c := fixture(t, mode)
		location := strings.ReplaceAll(c.Resources[0].Switches.Redirect, "{HOST}", destination.URL)
		c.Resources[0].Switches.Redirect = location
		s := Start(t, c, false)
		client := s.Client()
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		status, h, _ := request(t, client, "GET", s.URL+"/api/widgets", "X-API-Key", c.Credential.Key)
		if status != 302 || h.Get("Location") != location {
			t.Fatal(mode, status, h)
		}
		if mode == "redirect_absolute_inside" {
			status, _, _ = request(t, destination.Client(), "GET", h.Get("Location"), "X-API-Key", c.Credential.Key)
			if status != 200 || len(destination.API.Requests()) != 1 || destination.URL == s.URL {
				t.Fatal("second host not reached")
			}
		}
	}
}
func TestTLS(t *testing.T) {
	// QL30: only the generated CA authorizes this per-run upstream.
	c := fixture(t, "plain")
	s := Start(t, c, true)
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: s.RootPool}}}
	defer client.CloseIdleConnections()
	status, _, _ := request(t, client, "GET", s.URL+"/api/widgets", "X-API-Key", c.Credential.Key)
	if status != 200 {
		t.Fatal(status)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(s.RootPEM) {
		t.Fatal("invalid root PEM")
	}
	client2 := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool}}}
	defer client2.CloseIdleConnections()
	status, _, _ = request(t, client2, "GET", s.URL+"/api/widgets", "X-API-Key", c.Credential.Key)
	if status != 200 {
		t.Fatal(status)
	}
	untrusted := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: x509.NewCertPool()}}}
	defer untrusted.CloseIdleConnections()
	res, err := untrusted.Get(s.URL)
	if res != nil {
		if closeErr := res.Body.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
	}
	var unknown x509.UnknownAuthorityError
	if !errors.As(err, &unknown) {
		t.Fatalf("want unknown authority, got %v", err)
	}
	other := Start(t, c, true)
	if bytes.Equal(s.RootPEM, other.RootPEM) {
		t.Fatal("root reused")
	}
}
func TestTokens(t *testing.T) {
	// QL47, KTD13: literal shape oracles, response provenance, no token on disk.
	patterns := map[string]string{
		"github":      `^gh[pousr]_[A-Za-z0-9]{36}$`,
		"github_fine": `^github_pat_[A-Za-z0-9]{22}_[A-Za-z0-9]{59}$`,
		"gitlab":      `^glpat-[A-Za-z0-9_-]{20}$`,
		"slack":       `^xox[abprs]-[0-9]{10,13}-[0-9A-Za-z-]{10,}$`,
		"aws":         `^(AKIA|ASIA)[A-Z0-9]{16}$`,
		"google":      `^AIza[0-9A-Za-z_-]{35}$`,
		"stripe":      `^(sk|rk)_live_[0-9A-Za-z]{24,}$`,
		"npm":         `^npm_[A-Za-z0-9]{36}$`,
		"pem":         `(?s)^-----BEGIN ` + `PRIVATE KEY-----\n.+\n-----END ` + `PRIVATE KEY-----$`,
	}
	for shape, pattern := range patterns {
		c := fixture(t, "token")
		c.Resources[0].Switches.Token.Shape = shape
		s := Start(t, c, false)
		_, _, b := request(t, s.Client(), "GET", s.URL+"/api/widgets", "X-API-Key", c.Credential.Key)
		token, ok := object(t, b)["credential"].(string)
		if !ok || !regexp.MustCompile(pattern).MatchString(token) {
			t.Fatalf("shape %s did not match", shape)
		}
		again, err := BuildToken(Token{Shape: shape, Seed: "fixture-one"})
		if err != nil || token != again {
			t.Fatal("seed not reproducible", err)
		}
		different, err := BuildToken(Token{Shape: shape, Seed: "fixture-two"})
		if err != nil || token == different {
			t.Fatal("seed ignored", err)
		}
		err = filepath.WalkDir("../../testdata/fake-api", func(path string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			contents, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if bytes.Contains(contents, []byte(token)) || regexp.MustCompile(strings.TrimSuffix(strings.TrimPrefix(pattern, "^"), "$")).Match(contents) {
				t.Errorf("shaped token stored in fixture %s", path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
