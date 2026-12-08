package relay

import (
	"net/http/httptest"
	"testing"
)

func TestDeclaredLocationsDecodeOnce(t *testing.T) {
	for _, row := range []struct{ kind, raw, value string }{
		{"query", "ignored=1;key=synthetic%2Bvalue", "synthetic+value"},
		{"query", "key=synthetic+value", "synthetic+value"},
		{"query", "key=synthetic%252Bvalue", "synthetic%2Bvalue"},
		{"cookie", `key="synthetic%2Bvalue"`, "synthetic+value"},
		{"cookie", "key=synthetic+value", "synthetic+value"},
		{"cookie", "key=synthetic%252Bvalue", "synthetic%2Bvalue"},
	} {
		t.Run(row.kind+row.raw, func(t *testing.T) {
			h := &Handler{cfg: Config{Credentials: []Credential{{Env: "KEY", Secret: true, Location: row.kind, Name: "key", Values: []string{row.value}}}}}
			request := httptest.NewRequest("GET", "http://example.invalid/", nil)
			if row.kind == "query" {
				request.URL.RawQuery = row.raw
				request.RequestURI = "/?" + row.raw
			} else {
				request.Header.Set("Cookie", row.raw)
			}
			states, class := h.credentials(request, nil, Invocation{Given: true})
			if len(states) != 1 || states[0].State != "supplied" || !class.Supplied || class.Foreign {
				t.Fatalf("states=%+v class=%+v", states, class)
			}
		})
	}
}
