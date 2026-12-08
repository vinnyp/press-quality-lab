package recording

import (
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplayExactInteger(t *testing.T) {
	for _, row := range []struct {
		name, text string
		want       int64
		valid      bool
	}{
		{"exponent", "5e2", 500, true}, {"decimal", "200.0", 200, true}, {"fraction", "1.5", 0, false}, {"overflow", "9223372036854775808", 0, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, ok := replayInteger(strictjson.Number(row.text))
			if ok != row.valid || ok && got != row.want {
				t.Fatalf("got %d %v", got, ok)
			}
		})
	}
}
func TestReplayBodyDepth(t *testing.T) {
	for _, depth := range []int{512, 513} {
		body := strings.Repeat("[", depth) + "0" + strings.Repeat("]", depth)
		_, ok := replayJSON([]byte(body))
		if ok != (depth == 512) {
			t.Fatalf("depth %d accepted %v", depth, ok)
		}
	}
}

func TestReplayDepthBomb(t *testing.T) {
	body := strings.Repeat("[", 4<<20) + strings.Repeat("]", 4<<20)
	if _, ok := replayJSON([]byte(body)); ok {
		t.Fatal("depth bomb parsed")
	}
	r, err := NewReplayer(&ReplaySet{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	signature := r.normalize(replayRequest{Method: "POST", Target: "items", Body: []byte(body)}, nil, ReplayInvocation{}, true)
	if signature.Body != body {
		t.Fatal("depth bomb was not compared by bytes")
	}
	// At the matching boundary, deep bodies stay bytewise, including whitespace.
	for _, depth := range []int{512, 513} {
		body := strings.Repeat("[", depth) + "0" + strings.Repeat("]", depth)
		req := strictjson.Object{"method": "POST", "target": "items", "body": body, "body_encoding": "utf8"}
		r := matcherFixture(t, string(strictjson.Write(req)), `[]`, nil, ReplayInvocation{})
		got := askReplay(t, r, "run", "POST", "items", " "+body, nil)
		if got.Unmatched != (depth > 512) {
			t.Fatalf("depth %d unmatched %v", depth, got.Unmatched)
		}
	}
}
func TestReplayWriterRoundTrip(t *testing.T) {
	w, path := writerFixture(t)
	root := copyReplayFixture(t)
	for _, name := range []string{"facts.json"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if err = w.Write(name, data, NoTraffic); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, "exchanges"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := "exchanges/" + entry.Name()
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if err = w.Write(name, data, Confirmed(data, func() bool { return false })); err != nil {
			t.Fatal(err)
		}
	}
	outcomes, err := os.ReadFile(filepath.Join(root, "outcomes.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = w.Write("outcomes.json", outcomes, NoTraffic); err != nil {
		t.Fatal(err)
	}
	digest, err := w.Complete()
	if err != nil {
		t.Fatal(err)
	}
	set := assertReplayUsable(t, path)
	if set.Digest != digest || len(set.Exchanges) == 0 {
		t.Fatalf("set %+v", set)
	}
}

func TestRecordingRegexpCache(t *testing.T) {
	a, err := recordingRegexp("^[A-Z]{1,16}$")
	if err != nil {
		t.Fatal(err)
	}
	b, err := recordingRegexp("^[A-Z]{1,16}$")
	if err != nil || a != b {
		t.Fatal("compiled pattern was not reused")
	}
	if _, err = recordingRegexp("["); err == nil {
		t.Fatal("invalid pattern accepted")
	}
}
func TestReplayExponentStatus(t *testing.T) {
	for _, row := range []struct{ name, class, status, want string }{
		{"valid", "remote-failed", "5e2", ""},
		{"contradictory", "answered", "5e2", "exchange class or body contradicts itself"},
		{"fractional", "answered", "200.5", "recording schema:"},
	} {
		t.Run(row.name, func(t *testing.T) {
			root := copyReplayFixture(t)
			name := replayExchangeFile(t, root)
			editReplayJSON(t, root, name, func(d map[string]any) {
				d["class"] = row.class
				response, ok := d["response"].(map[string]any)
				if !ok {
					t.Fatal("response")
				}
				response["status"] = json.Number(row.status)
			})
			completeReplayFixture(t, root)
			set, err := ReadReplay(root, replayOrigin, "/api")
			if err != nil {
				t.Fatal(err)
			}
			if row.want == "" {
				if set.Unusable != "" {
					t.Fatal(set.Unusable)
				}
			} else if !strings.HasPrefix(set.Unusable, row.want) {
				t.Fatalf("unusable %q", set.Unusable)
			}
		})
	}
}
func TestReplayLongExponentJSON(t *testing.T) {
	for _, text := range []string{"0e99999999", "2e00000002"} {
		value, ok := replayJSON([]byte(text))
		if !ok {
			t.Fatalf("valid JSON refused: %s", text)
		}
		schema := strictjson.Object{"type": "integer", "minimum": strictjson.Number("0"), "maximum": strictjson.Number("599")}
		if !recordingSchema(schema, schema, value) {
			t.Fatalf("valid integer refused: %s", text)
		}
	}
	schema := strictjson.Object{"type": "integer", "maximum": strictjson.Number("599")}
	if recordingSchema(schema, schema, strictjson.Number("1e99999999")) {
		t.Fatal("maximum ignored")
	}
}
func TestRecordingNumberComparison(t *testing.T) {
	for _, row := range []struct {
		a, b string
		want int
	}{
		{"0e99999999", "0", 0}, {"2e00000002", "200.0", 0}, {"1e99999999", "599", 1}, {"1e-99999999", "0", 1}, {"-1e99999999", "-599", -1}, {"-1", "0", -1}, {"1.01", "1.001", 1}, {"10.01", "10.1", -1}, {"-10.01", "-10.1", 1},
	} {
		if got := compareRecordingNumbers(strictjson.Number(row.a), strictjson.Number(row.b)); got != row.want {
			t.Fatalf("%s versus %s got %d", row.a, row.b, got)
		}
	}
}
