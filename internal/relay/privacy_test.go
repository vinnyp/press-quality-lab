package relay

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestCutScanFacts(t *testing.T) {
	for _, name := range []string{"wire", "decode", "exchange_encoding", "refusal_encoding"} {
		t.Run(name, func(t *testing.T) {
			h, s := fixture(t, answer)
			h.cfg.BodyLimit = 64
			body := []byte(strings.Repeat("x", 65))
			coding := "identity"
			if name == "decode" {
				var b bytes.Buffer
				z := gzip.NewWriter(&b)
				if _, err := z.Write(bytes.Repeat([]byte("x"), 128)); err != nil {
					t.Fatal(err)
				}
				if err := z.Close(); err != nil {
					t.Fatal(err)
				}
				body = b.Bytes()
				coding = "gzip"
			}
			if strings.HasSuffix(name, "encoding") {
				body = []byte("small")
				coding = "deflate"
			}
			path := targetPath()
			if name == "refusal_encoding" {
				path = "/unknown"
			}
			r := httptest.NewRequest("POST", path, bytes.NewReader(body))
			r.Host = h.cfg.Address
			r.Header.Set("Content-Encoding", coding)
			h.ServeHTTP(httptest.NewRecorder(), r)
			if name == "refusal_encoding" {
				if len(s.ref) != 1 {
					t.Fatal(s.ref)
				}
				b := s.ref[0]
				if !bytes.Contains(roundPrivacyJSON(t, b), []byte(`"masking_unconfirmed":true`)) {
					t.Fatal("refusal lost decode uncertainty")
				}
				return
			}
			if len(s.ex) != 1 {
				t.Fatal(s.ex)
			}
			e := s.ex[0]
			if name == "exchange_encoding" {
				if !bytes.Contains(roundPrivacyJSON(t, e), []byte(`"request_masking_unconfirmed":true`)) {
					t.Fatal("exchange lost request decode uncertainty")
				}
				if !e.MaskingUnconfirmed {
					t.Fatal("exchange lost decode uncertainty")
				}
			} else if !e.RequestTruncated || e.Closed != "bound" {
				t.Fatal("request cut not marked truncated")
			}
		})
	}
}
func roundPrivacyJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSchemaCutResponseOperations(t *testing.T) {
	h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
		a := okResponse(r)
		a.StatusCode = 302
		a.Header = http.Header{strings.Repeat("X", 257): {"bad"}, "Location": {"/v1/items"}, "Content-Length": {"99"}, "Connection": {"X-Hop"}, "X-Hop": {"drop"}, "X-Issued": {"issued-value"}}
		return a, nil
	})
	h.cfg.ResponseHeaders = []string{"X-Issued"}
	w := httptest.NewRecorder()
	writer := &privacyWriteObserver{ResponseWriter: w, before: func() {
		if s.intervals != 2 {
			t.Fatalf("interval still open at response write: %d", s.intervals)
		}
	}}
	req := httptest.NewRequest("GET", targetPath(), nil)
	req.Host = h.cfg.Address
	h.ServeHTTP(writer, req)
	if len(s.ex) != 1 {
		t.Fatal(s.ex)
	}
	e := s.ex[0]
	if !h.derived["issued-value"] || e.RewrittenLocation == "" || w.Header().Get("X-Hop") != "" || w.Header().Get("Connection") != "" || w.Header().Get("Content-Length") == "99" {
		t.Fatalf("cut bypassed response processing: headers %v exchange %+v learned %v", w.Header(), e, h.derived)
	}
	if s.intervals != 2 || e.End <= e.Start || s.intervalTimes[1] != e.End {
		t.Fatalf("interval not closed: %d %+v", s.intervals, e)
	}
}

func TestSchemaResponseNamesAndRawBound(t *testing.T) {
	if got := recordingResponseHeaders(http.Header{strings.Repeat("X", 257): {"v"}}); len(got) != 0 {
		t.Fatal("kept single overlong name")
	}
	headers := make(http.Header)
	for i := 0; i < 257; i++ {
		headers[fmt.Sprintf("X-%03d", i)] = []string{"v"}
	}
	headers[strings.Repeat("X", 257)] = []string{"v"}
	got := recordingResponseHeaders(headers)
	if len(got) != 256 {
		t.Fatalf("kept %d names", len(got))
	}
	for i := 0; i < 256; i++ {
		if got.Get(fmt.Sprintf("X-%03d", i)) != "v" {
			t.Fatalf("missing name X-%03d", i)
		}
	}
	if got.Get("X-256") != "" || got.Get(strings.Repeat("X", 257)) != "" {
		t.Fatal("kept excluded name")
	}
	for _, n := range []int{256, 257} {
		raw := []byte("GET / HTTP/1.1\r\n" + strings.Repeat("X", n) + ": v\r\n\r\n")
		if recordingHeadersFit(nil, raw) != (n == 256) {
			t.Fatalf("raw name bound %d", n)
		}
	}
}

func TestSchemaInvalidStatus(t *testing.T) {
	for _, status := range []int{99, 100, 599, 600} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
				a := okResponse(r)
				a.StatusCode = status
				return a, nil
			})
			request(h, targetPath())
			if len(s.ex) != 1 {
				t.Fatal(s.ex)
			}
			e := s.ex[0]
			if status == 99 || status == 600 {
				if e.Closed != "bound" || e.Cause != "exchange_bound" || e.Response != nil {
					t.Fatal(e)
				}
			} else if e.Closed != "completed" {
				t.Fatal(e)
			}
		})
	}
}

func TestSchemaRefusalTruncatedFact(t *testing.T) {
	h, s := fixture(t, answer)
	r := httptest.NewRequest("GET", targetPath(), nil)
	r.Host = h.cfg.Address
	r.Header.Set(strings.Repeat("X", 257), "v")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 431 || len(s.ref) != 1 || !s.ref[0].HeadersTruncated {
		t.Fatalf("431 lost truncation fact: status %d refusals %+v", w.Code, s.ref)
	}
}

func TestResponseRecordedHeaderNames(t *testing.T) {
	b := roundPrivacyJSON(t, &Response{Status: 200, Headers: http.Header{"X-Value": {"first", "second"}, "A-Value": {"a"}}})
	if !bytes.Contains(b, []byte(`"a-value":["a"],"x-value":["first","second"]`)) {
		t.Fatalf("recorded response names/order: %s", b)
	}
}

type privacyWriteObserver struct {
	http.ResponseWriter
	before func()
}

func (w *privacyWriteObserver) WriteHeader(status int) {
	w.before()
	w.ResponseWriter.WriteHeader(status)
}

func TestRecordedResponsePlaybackHeaderLookup(t *testing.T) {
	var r Response
	if err := json.Unmarshal([]byte(`{"status":302,"headers":{"location":["/v1/items"],"x-issued":["issued-value"]},"body":null,"body_bytes":0}`), &r); err != nil {
		t.Fatal(err)
	}
	if r.Headers.Get("Location") != "/v1/items" || r.Headers.Get("X-Issued") != "issued-value" {
		t.Fatalf("recorded lower-case headers lost HTTP lookups: %v", r.Headers)
	}
}
