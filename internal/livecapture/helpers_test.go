package livecapture

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

var refusalKey = json.RawMessage(`{"kind":"probe","family":"bare","probe":null,"words":[],"occurrence":1}`)

func round4JSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func refusalFixture(t *testing.T, id, method, target string, headers []string) *relaywire.Refusal {
	t.Helper()
	var encodings []string
	for _, line := range headers {
		name, value, _ := strings.Cut(line, ":")
		if strings.EqualFold(name, "Accept-Encoding") {
			encodings = append(encodings, strings.TrimSpace(value))
		}
	}
	return &relaywire.Refusal{Record: round4JSON(t, map[string]any{"invocation": id, "rule": "QL29", "status": 400, "raw_headers": []byte(method + " " + target + " HTTP/1.1\r\n" + strings.Join(headers, "\r\n") + "\r\n\r\n"), "request": map[string]any{"method": method, "target": target, "body": []byte("test-secret"), "accept_encoding": encodings}})}
}
func assertRefusalSchema(t *testing.T, line []byte) {
	t.Helper()
	var object map[string]json.RawMessage
	if err := json.Unmarshal(line, &object); err != nil {
		t.Fatal(err)
	}
	if len(object) != 6 {
		t.Fatal(string(line))
	}
	for _, name := range []string{"part", "key", "rule", "status", "request", "incomplete"} {
		if _, ok := object[name]; !ok {
			t.Fatalf("missing %s", name)
		}
	}
	var part string
	if err := json.Unmarshal(object["part"], &part); err != nil || part != "refusal" {
		t.Fatal(string(line))
	}
	var request *struct{ Headers [][2]string }
	if err := json.Unmarshal(object["request"], &request); err != nil {
		t.Fatal(err)
	}
	if request != nil {
		if len(request.Headers) > 256 {
			t.Fatal("headers bound")
		}
		for _, h := range request.Headers {
			if len(h[0]) > 256 || len(h[1]) > 65536 {
				t.Fatal("header bound")
			}
		}
	}
}
