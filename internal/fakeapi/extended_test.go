package fakeapi

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

func get(t *testing.T, s *Server, c Config, path string) (int, http.Header, []byte) {
	t.Helper()
	return request(t, s.Client(), "GET", s.URL+"/api/widgets"+path, c.Credential.Header, c.Credential.Key)
}
func TestConditionalFaults(t *testing.T) {
	c := fixture(t, "fault_when")
	s := Start(t, c, false)
	// Auth failures must neither fire faults nor consume their counters.
	code, _, _ := request(t, s.Client(), "GET", s.URL+"/api/widgets?cursor=2", "", "")
	if code != 401 {
		t.Fatal(code)
	}
	for _, row := range []struct {
		path string
		code int
	}{{"", 200}, {"?cursor=2", 503}, {"/b", 200}, {"/a", 429}, {"?cursor=2", 200}, {"/a", 429}, {"/a", 200}, {"/b", 200}} {
		code, h, _ := get(t, s, c, row.path)
		if code != row.code {
			t.Fatalf("%s: %d want %d", row.path, code, row.code)
		}
		if code == 503 && h.Get("Retry-After") != "2" {
			t.Fatal(h)
		}
	}
	if len(s.API.Requests()) != 9 {
		t.Fatal(s.API.Requests())
	}
	other := Start(t, c, false)
	code, _, _ = get(t, other, c, "?cursor=2")
	if code != 503 {
		t.Fatal("counter reused", code)
	}
	overlap := fixture(t, "plain")
	overlap.Resources[0].Switches.FaultWhen = []Fault{{FirstN: 1, Status: 503}, {FirstN: 1, Status: 429}}
	both := Start(t, overlap, false)
	for _, want := range []int{503, 429, 200} {
		code, _, _ := get(t, both, overlap, "")
		if code != want {
			t.Fatal("ordered rules", code, want)
		}
	}

}
func TestConditionalMatch(t *testing.T) {
	c := fixture(t, "plain")
	var f Fault
	if err := json.Unmarshal([]byte(`{"match":{"cursor":"","method":"POST","path_suffix":"widgets","query":{"mode":"yes"}},"status":418}`), &f); err != nil {
		t.Fatal(err)
	}
	c.Resources[0].Switches.FaultWhen = []Fault{f}
	s := Start(t, c, false)
	for _, row := range []struct {
		method, path string
		code         int
	}{{"GET", "?mode=yes", 200}, {"POST", "?mode=no", 201}, {"POST", "?cursor=2&mode=yes", 201}, {"POST", "/a?mode=yes", 201}, {"POST", "?mode=yes", 418}, {"POST", "?mode=yes", 418}} {
		code, _, _ := request(t, s.Client(), row.method, s.URL+"/api/widgets"+row.path, c.Credential.Header, c.Credential.Key)
		if code != row.code {
			t.Fatalf("%+v got %d", row, code)
		}
	}
	c.Resources[0].Switches.FaultWhen = []Fault{{Match: Match{PathSuffix: "widgets"}, Status: 418}}
	suffix := Start(t, c, false)
	for _, row := range []struct {
		path string
		code int
	}{{"", 418}, {"/a", 200}} {
		code, _, _ := get(t, suffix, c, row.path)
		if code != row.code {
			t.Fatal("suffix", code, row.code)
		}
	}

}
func TestConditionalActions(t *testing.T) {
	for _, kind := range []string{"redirect", "delay", "reset"} {
		t.Run(kind, func(t *testing.T) {
			c := fixture(t, "plain")
			f := Fault{}
			switch kind {
			case "redirect":
				f.Redirect = "{SELF}/next"
				f.RedirectStatus = 308
			case "delay":
				f.DelayMS = 1000
			case "reset":
				f.Reset = true
			}
			c.Resources[0].Switches.FaultWhen = []Fault{f}
			s := Start(t, c, false)
			client := s.Client()
			client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
			if kind == "delay" {
				client.Timeout = 25 * time.Millisecond
			}
			r, err := http.NewRequest("GET", s.URL+"/api/widgets", nil)
			if err != nil {
				t.Fatal(err)
			}
			r.Header.Set(c.Credential.Header, c.Credential.Key)
			res, err := client.Do(r)
			if res != nil {
				defer func() {
					if err := res.Body.Close(); err != nil {
						t.Error(err)
					}
				}()
			}
			switch kind {
			case "redirect":
				if err != nil || res.StatusCode != 308 || res.Header.Get("Location") != s.URL+"/next" {
					t.Fatal(res, err)
				}
			case "delay":
				var timeout interface{ Timeout() bool }
				if !errors.As(err, &timeout) || !timeout.Timeout() {
					t.Fatal(err)
				}
			case "reset":
				if !errors.Is(err, io.EOF) {
					t.Fatal(err)
				}
			}
			if len(s.API.Requests()) != 1 {
				t.Fatal(s.API.Requests())
			}
		})
	}
}
func TestRedirectStatusAndOrigin(t *testing.T) {
	for _, code := range []int{301, 302, 307, 308} {
		c := fixture(t, "redirect_self")
		c.Resources[0].Switches.RedirectStatus = code
		s := Start(t, c, true)
		client := s.Client()
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		got, h, _ := request(t, client, "GET", s.URL+"/api/widgets", c.Credential.Header, c.Credential.Key)
		if got != code || h.Get("Location") != s.URL+"/api/widgets" {
			t.Fatal(got, h)
		}
	}
	c := fixture(t, "redirect_absolute_inside")
	other := Start(t, fixture(t, "plain"), false)
	c.Host = other.URL
	s := Start(t, c, false)
	client := s.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	code, h, _ := request(t, client, "GET", s.URL+"/api/widgets", c.Credential.Header, c.Credential.Key)
	if code != 302 || h.Get("Location") != other.URL+"/api/widgets" {
		t.Fatal(code, h)
	}
}
func TestPastEndStatus(t *testing.T) {
	c := fixture(t, "past_end_status")
	s := Start(t, c, false)
	for _, row := range []struct {
		path string
		code int
	}{{"?cursor=4", 200}, {"?cursor=6", 404}, {"?cursor=9", 404}, {"?cursor=-1", 400}} {
		code, _, _ := get(t, s, c, row.path)
		if code != row.code {
			t.Fatal(row, code)
		}
	}
}
func TestStrictIDs(t *testing.T) {
	c := fixture(t, "strict_ids")
	s := Start(t, c, false)
	for _, row := range []struct {
		path string
		code int
	}{{"/a", 200}, {"/unknown", 404}} {
		code, _, _ := get(t, s, c, row.path)
		if code != row.code {
			t.Fatal(row, code)
		}
	}
}
func TestAbsoluteLinks(t *testing.T) {
	c := fixture(t, "absolute_links")
	s := Start(t, c, true)
	_, _, b := get(t, s, c, "")
	v := object(t, b)
	if v["next"] != s.URL+"/api/widgets?cursor=2" {
		t.Fatal(v)
	}
	records, ok := v["records"].([]any)
	if !ok {
		t.Fatalf("records has type %T, want array", v["records"])
	}
	if len(records) != 2 {
		t.Fatal(v)
	}
	for i, id := range []string{"a", "b"} {
		record, ok := records[i].(map[string]any)
		if !ok {
			t.Fatalf("records[%d] has type %T, want object", i, records[i])
		}
		if record["self"] != s.URL+"/api/widgets/"+id {
			t.Fatal(records)
		}
	}
	_, _, b = get(t, s, c, "/a")
	if object(t, b)["self"] != s.URL+"/api/widgets/a" || object(t, b)["name"] != "Amber" {
		t.Fatal(string(b))
	}
	_, _, b = get(t, s, c, "?cursor=4")
	v = object(t, b)
	if _, ok := v["next"]; ok {
		t.Fatal(v)
	}
}
func TestGrow(t *testing.T) {
	c := fixture(t, "grow")
	s := Start(t, c, false)
	get(t, s, c, "/a") // item reads do not count.
	for _, want := range []int{0, 1, 1} {
		code, _, b := get(t, s, c, "?cursor=6")
		if code != 200 || listLen(t, object(t, b)["records"]) != want {
			t.Fatal(code, string(b), want)
		}
	}
	other := Start(t, c, false)
	_, _, b := get(t, other, c, "?cursor=6")
	if listLen(t, object(t, b)["records"]) != 0 {
		t.Fatal(string(b))
	}
}
func TestWrongKeyStatuses(t *testing.T) {
	for _, status := range []int{200, 204, 299, 400, 418, 500, 599} {
		c := fixture(t, "plain")
		c.Resources[0].Switches.WrongKeyStatus = status
		s := Start(t, c, false)
		code, _, b := request(t, s.Client(), "GET", s.URL+"/api/widgets", c.Credential.Header, "pql-synthetic-wrong")
		if status < 300 {
			if code != 200 || listLen(t, object(t, b)["records"]) != 2 {
				t.Fatal(code, string(b))
			}
		} else if code != status {
			t.Fatal(code, status)
		}
	}
}
func TestAbsentKeyStatus(t *testing.T) {
	c := fixture(t, "absent_key_status")
	s := Start(t, c, false)
	code, _, _ := request(t, s.Client(), "GET", s.URL+"/api/widgets", "", "")
	if code != 403 {
		t.Fatal(code)
	}
	code, _, _ = get(t, s, c, "")
	if code != 200 {
		t.Fatal(code)
	}
	for _, want := range []int{204, 418, 503} {
		c.Resources[0].Switches.AbsentKeyStatus = want
		other := Start(t, c, false)
		code, _, _ := request(t, other.Client(), "GET", other.URL+"/api/widgets", "", "")
		if code != want {
			t.Fatal(code, want)
		}
	}

}
func TestCredentialLocations(t *testing.T) {
	for _, location := range []string{"scheme", "cookie", "basic-user", "basic-secret"} {
		t.Run(location, func(t *testing.T) {
			c, err := Load("../../testdata/fake-api/" + location + ".json")
			if err != nil {
				t.Fatal(err)
			}
			key := "pql-synthetic-fixture-key"
			s := Start(t, c, false)
			for _, valid := range []bool{true, false} {
				r, err := http.NewRequest("GET", s.URL+"/api/widgets", nil)
				if err != nil {
					t.Fatal(err)
				}
				value := key
				if !valid {
					value = "pql-synthetic-wrong"
				}
				switch location {
				case "scheme":
					r.Header.Set("Authorization", "Bearer "+value)
				case "cookie":
					r.AddCookie(&http.Cookie{Name: "session", Value: value})
				case "basic-user":
					r.SetBasicAuth(value, "pql-synthetic-fixture")
				case "basic-secret":
					r.SetBasicAuth("pql-synthetic-fixture", value)
				}
				res, err := s.Client().Do(r)
				if err != nil {
					t.Fatal(err)
				}
				if err := res.Body.Close(); err != nil {
					t.Fatal(err)
				}
				want := 401
				if valid {
					want = 200
				}
				if res.StatusCode != want {
					t.Fatal(res.StatusCode, want)
				}
			}
			c.Credential.Key = "ordinary"
			c.Credential.Issued = nil
			if c.Credential.Basic != nil {
				c.Credential.Basic = &Basic{User: "ordinary", Secret: "ordinary"}
			}
			if _, err := New(c); err == nil {
				t.Fatal("non-synthetic credential accepted")
			}
		})
	}
}
func TestResponseHeaders(t *testing.T) {
	c := fixture(t, "response_headers")
	s := Start(t, c, false)
	for _, key := range []string{c.Credential.Key, "", "pql-synthetic-wrong"} {
		_, h, _ := request(t, s.Client(), "GET", s.URL+"/api/widgets", c.Credential.Header, key)
		if !reflect.DeepEqual(h.Values("Set-Cookie"), []string{"one=a", "two=b"}) {
			t.Fatal(h)
		}
		value := h.Get("X-Issued")
		if len(value) != 40 || !strings.HasPrefix(value, "gh"+"p_") {
			t.Fatal(h)
		}
		code, _, _ := request(t, s.Client(), "GET", s.URL+"/api/widgets", c.Credential.Header, value)
		if code != 401 {
			t.Fatal(code)
		}
	}
}
func TestContentEncoding(t *testing.T) {
	for _, mode := range []string{"gzip", "deflate", "br"} {
		t.Run(mode, func(t *testing.T) {
			c := fixture(t, mode)
			s := Start(t, c, false)
			client := s.Client()
			transport, ok := client.Transport.(*http.Transport)
			if !ok {
				t.Fatalf("client transport has type %T, want *http.Transport", client.Transport)
			}
			transport.DisableCompression = true
			code, h, b := get(t, s, c, "")
			if code != 200 || h.Get("Content-Encoding") != mode {
				t.Fatal(code, h)
			}
			if mode == "br" {
				want := []byte{11, 5, 128, '{', '"', 'o', 'k', '"', ':', 't', 'r', 'u', 'e', '}', 3}
				if !bytes.Equal(b, want) {
					t.Fatal(b)
				}
				return
			}
			var reader io.ReadCloser
			var err error
			if mode == "gzip" {
				reader, err = gzip.NewReader(bytes.NewReader(b))
			} else {
				reader, err = zlib.NewReader(bytes.NewReader(b))
			}
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := io.ReadAll(reader)
			if err != nil {
				t.Fatal(err)
			}
			if err := reader.Close(); err != nil {
				t.Fatal(err)
			}
			if listLen(t, object(t, decoded)["records"]) != 2 {
				t.Fatal(string(decoded))
			}
		})
	}
}
func TestRawBody(t *testing.T) {
	c := fixture(t, "raw_body")
	s := Start(t, c, false)
	code, _, b := get(t, s, c, "")
	if code != 200 || !bytes.Equal(b, []byte{0, 255, 'n', 'o', 't', '-', 'j', 's', 'o', 'n'}) {
		t.Fatal(code, b)
	}
}
func TestLimitParam(t *testing.T) {
	c := fixture(t, "limit_param")
	s := Start(t, c, false)
	for _, row := range []struct {
		path string
		n    int
	}{{"?limit=1", 1}, {"?limit=999999999", 6}, {"?limit=3&cursor=4", 2}, {"?other=1", 2}} {
		_, _, b := get(t, s, c, row.path)
		if listLen(t, object(t, b)["records"]) != row.n {
			t.Fatal(row, string(b))
		}
	}
}
func TestDataFixtures(t *testing.T) {
	for _, name := range []string{"deleted", "small", "empty-field", "awkward", "eight", "large", "jwt", "short-random", "long-random"} {
		t.Run(name, func(t *testing.T) {
			c, err := Load("../../testdata/fake-api/" + name + ".json")
			if err != nil {
				t.Fatal(err)
			}
			s := Start(t, c, false)
			code, _, b := get(t, s, c, "")
			if code != 200 {
				t.Fatal(code)
			}
			v := object(t, b)
			records, ok := v["records"].([]any)
			if !ok {
				t.Fatalf("records has type %T, want array", v["records"])
			}
			if len(records) == 0 {
				t.Fatal(v)
			}
			switch name {
			case "deleted":
				record, ok := records[0].(map[string]any)
				if !ok {
					t.Fatalf("records[0] has type %T, want object", records[0])
				}
				if record["deleted"] != true {
					t.Fatal(v)
				}
			case "small":
				if len(c.Resources[0].Records) != 2 {
					t.Fatal(v)
				}
			case "empty-field":
				for _, r := range c.Resources[0].Records {
					if r["name"] != "" {
						t.Fatal(r)
					}
				}
			case "awkward":
				if len(records) < 2 {
					t.Fatalf("got %d records, want at least 2", len(records))
				}
				first, ok := records[0].(map[string]any)
				if !ok {
					t.Fatalf("records[0] has type %T, want object", records[0])
				}
				second, ok := records[1].(map[string]any)
				if !ok {
					t.Fatalf("records[1] has type %T, want object", records[1])
				}
				if first["name"] != "--option" || second["name"] != "a\x00b" {
					t.Fatal(v)
				}
			case "eight":
				if len(c.Resources[0].Records) != 8 {
					t.Fatal(v)
				}
			case "large":
				if len(b) <= 1<<20 {
					t.Fatal(len(b))
				}
			case "jwt":
				if !strings.HasPrefix(c.Credential.Key, "pql-synthetic-") {
					t.Fatal("missing synthetic prefix")
				}
				parts := strings.Split(strings.TrimPrefix(c.Credential.Key, "pql-synthetic-"), ".")
				if len(parts) != 3 || len(parts[2]) != 43 {
					t.Fatal("jwt shape")
				}
				if parts[0] != "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9" || parts[1] != "eyJzdWIiOiJmaXh0dXJlIn0" {
					t.Fatal("jwt header or claims")
				}
				for _, ch := range parts[2] {
					if !(ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '-' || ch == '_') {
						t.Fatal("jwt signature alphabet")
					}
				}
				for _, p := range parts {
					if _, err := base64.RawURLEncoding.DecodeString(p); err != nil {
						t.Fatal(err)
					}
				}
			case "short-random":
				if c.Credential.Key != "pql-synthetic-zz" {
					t.Fatal("short tail")
				}
			}
		})
	}
	c := fixture(t, "plain")
	s := Start(t, c, false)
	code, _, b := request(t, s.Client(), "GET", s.URL+"/api/gadgets", c.Credential.Header, c.Credential.Key)
	if code != 200 || listLen(t, object(t, b)["records"]) != 1 {
		t.Fatal(code, string(b))
	}
}

func TestIssuedKeyShape(t *testing.T) {
	c, err := Load("../../testdata/fake-api/jwt.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(c); err != nil {
		t.Fatal(err)
	}
	c.Credential.Issued.Shape = "jwt"
	if _, err := New(c); err == nil || err.Error() != "only synthetic jwt or hex16 may be configured as issued key" {
		t.Fatalf("response jwt accepted as issued key: %v", err)
	}
}

func TestPaddingDistribution(t *testing.T) {
	c := fixture(t, "plain")
	c.Resources[0].Records = []map[string]any{{"id": "a"}, {"id": "b"}, {"id": "c"}}
	c.Resources[0].PageSize = 2
	c.Resources[0].Switches.PadBytes = 9
	s := Start(t, c, false)
	for _, row := range []struct {
		path string
		pads []string
	}{
		{"", []string{"xxxxx", "xxxx"}},
		{"?cursor=2", []string{"xxxxxxxxx"}},
		{"?cursor=3", nil},
	} {
		code, _, b := get(t, s, c, row.path)
		if code != 200 {
			t.Fatal(code)
		}
		v := object(t, b)
		records, ok := v["records"].([]any)
		if !ok {
			t.Fatalf("records has type %T, want array", v["records"])
		}
		if len(records) != len(row.pads) {
			t.Fatal(string(b))
		}
		for i, record := range records {
			record, ok := record.(map[string]any)
			if !ok {
				t.Fatalf("records[%d] has type %T, want object", i, records[i])
			}
			if record["pad"] != row.pads[i] {
				t.Fatal(string(b))
			}
		}
	}
	if _, exists := c.Resources[0].Records[0]["pad"]; exists {
		t.Fatal("input mutated")
	}
}

func TestFaultSkip(t *testing.T) {
	for _, status := range []int{401, 503, 308} {
		c := fixture(t, "plain")
		fault := Fault{Match: Match{PathSuffix: "/widgets"}, Skip: 2, FirstN: 2, Status: status, RetryAfter: "3"}
		if status == 308 {
			fault.Status = 0
			fault.Redirect = "/api/widgets/a"
			fault.RedirectStatus = 308
		}
		c.Resources[0].Switches.FaultWhen = []Fault{fault}
		s := Start(t, c, false)
		client := s.Client()
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		// Neither failed authentication nor unmatched item requests consume skip.
		request(t, client, "GET", s.URL+"/api/widgets", "", "")
		request(t, client, "GET", s.URL+"/api/widgets/a", c.Credential.Header, c.Credential.Key)
		for i, want := range []int{200, 200, status, status, 200} {
			got, h, _ := request(t, client, "GET", s.URL+"/api/widgets", c.Credential.Header, c.Credential.Key)
			if got != want {
				t.Fatalf("status %d request %d: %d want %d", status, i, got, want)
			}
			if got == 503 && h.Get("Retry-After") != "3" {
				t.Fatal(h)
			}
			if got == 308 && h.Get("Location") != "/api/widgets/a" {
				t.Fatal(h)
			}
		}
		c.Resources[0].Switches.FaultWhen[0].Skip = -1
		if _, err := New(c); err == nil {
			t.Fatal("negative skip accepted")
		}
	}
	c := fixture(t, "plain")
	c.Resources[0].Switches.FaultWhen = []Fault{{Skip: 1, FirstN: 1, Status: 503}, {Skip: 1, FirstN: 1, Status: 401}}
	s := Start(t, c, false)
	for _, want := range []int{200, 503, 401, 200} {
		got, _, _ := get(t, s, c, "")
		if got != want {
			t.Fatalf("per-rule count: %d want %d", got, want)
		}
	}
}

func TestNoPrefixFixture(t *testing.T) {
	c, err := Load("../../testdata/fake-api/noprefix.json")
	if err != nil {
		t.Fatal(err)
	}
	s := Start(t, c, false)
	code, _, _ := get(t, s, c, "")
	if code != 200 || c.Credential.Key != "plainsyntheticvalueforidentity" {
		t.Fatalf("fixture status %d", code)
	}
	c.Credential.Key = "ordinary"
	if _, err := New(c); err == nil {
		t.Fatal("arbitrary non-synthetic value accepted")
	}
}
