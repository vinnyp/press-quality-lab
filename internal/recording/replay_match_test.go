package recording

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func matchObject(t *testing.T, s string) strictjson.Object {
	t.Helper()
	v, ok := replayJSON([]byte(s))
	if !ok {
		t.Fatal("fixture JSON")
	}
	o, ok := v.(strictjson.Object)
	if !ok {
		t.Fatal("fixture object")
	}
	return o
}

const matchKey = `{"kind":"probe","family":"byte_bound","probe":null,"words":["list"],"occurrence":1}`

func matcherFixture(t *testing.T, request string, states string, credentials []ReplayCredential, policy ReplayInvocation) *Replayer {
	t.Helper()
	key := matchObject(t, matchKey)
	policy.Key = key
	row := matchObject(t, `{"request":`+request+`,"credentials":`+states+`,"response":{"status":200,"headers":[],"body":"first","body_encoding":"utf8"},"class":"answered","closed":"completed"}`)
	second := matchObject(t, `{"request":`+request+`,"credentials":`+states+`,"response":{"status":201,"headers":[],"body":"second","body_encoding":"utf8"},"class":"answered","closed":"completed"}`)
	digest, err := jcs.Digest(key)
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewReplayer(&ReplaySet{Exchanges: map[string][]strictjson.Object{digest: {row, second}}}, credentials)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.Open("run", policy); err != nil {
		t.Fatal(err)
	}
	return r
}
func askReplay(t *testing.T, r *Replayer, invocation, method, target, body string, states []replayState) *relaywire.Playback {
	t.Helper()
	payload, err := json.Marshal(struct {
		Request     replayRequest `json:"request"`
		Credentials []replayState `json:"credentials"`
	}{replayRequest{method, target, []byte(body)}, states})
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Match(&relaywire.Match{ID: "match", Invocation: invocation, Request: payload})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
func TestReplayMatchingFields(t *testing.T) {
	const req = `{"method":"POST","target":"items?q=a%20b&z=2&z=1","body":"{\"a\":1,\"b\":2}","body_encoding":"utf8"}`
	for _, row := range []struct {
		name, invocation, method, target, body string
		unmatched                              bool
	}{
		{"canonical", "run", "POST", "items?z=1&q=a%20%62&z=2", `{ "b":2,"a":1.0 }`, false},
		{"invocation", "other", "POST", "items?q=a%20b&z=2&z=1", `{"a":1,"b":2}`, true},
		{"method", "run", "GET", "items?q=a%20b&z=2&z=1", `{"a":1,"b":2}`, true},
		{"raw path", "run", "POST", "%69tems?q=a%20b&z=2&z=1", `{"a":1,"b":2}`, true},
		{"plus", "run", "POST", "items?q=a+b&z=2&z=1", `{"a":1,"b":2}`, true},
		{"multiplicity", "run", "POST", "items?q=a%20b&z=1", `{"a":1,"b":2}`, true},
		{"body", "run", "POST", "items?q=a%20b&z=2&z=1", `{"a":9,"b":2}`, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			r := matcherFixture(t, req, `[]`, nil, ReplayInvocation{})
			got := askReplay(t, r, row.invocation, row.method, row.target, row.body, nil)
			if got.Unmatched != row.unmatched {
				t.Fatalf("unmatched=%v", got.Unmatched)
			}
		})
	}
}
func TestReplayNthAndKey(t *testing.T) {
	r := matcherFixture(t, `{"method":"GET","target":"items","body":null}`, `[]`, nil, ReplayInvocation{})
	for _, expected := range []string{"first", "second"} {
		out := askReplay(t, r, "run", "GET", "items", "", nil)
		var response struct{ Body []byte }
		if err := json.Unmarshal(out.Response, &response); err != nil {
			t.Fatal(err)
		}
		if string(response.Body) != expected {
			t.Fatalf("body=%s", response.Body)
		}
	}
	if !askReplay(t, r, "run", "GET", "items", "", nil).Unmatched {
		t.Fatal("reused exchange")
	}
	r.Close("run")
	key := matchObject(t, matchKey)
	key["occurrence"] = strictjson.Number("2")
	if err := r.Open("other", ReplayInvocation{Key: key}); err != nil {
		t.Fatal(err)
	}
	if !askReplay(t, r, "other", "GET", "items", "", nil).Unmatched {
		t.Fatal("ignored invocation key")
	}
}
func TestReplayCredentialStatesAndCanaries(t *testing.T) {
	creds := []ReplayCredential{{Env: "SYNTH", Query: "auth", Placed: livemask.Credential{Value: "ReplayCanaryValue", Bad: []string{"ReplayRejectedValue"}, Secret: true}}}
	for _, row := range []struct {
		state, recordedState, target, recordedTarget string
		unmatched                                    bool
	}{
		{"supplied", "supplied", "items/ReplayCanaryValue?auth=ReplayCanaryValue", "items/pqlmasked00000001?auth=pqlmasked00000001", false},
		{"supplied", "supplied", "items?auth=ReplayCanaryValue", "items?auth=pqlmasked00000009", false},
		{"canary_bad_key", "canary_bad_key", "items/ReplayRejectedValue?auth=ReplayRejectedValue", "items/pqlmasked00000002?auth=pqlmasked00000002", false},
		{"other", "supplied", "items?auth=foreign", "items?auth=pqlmasked00000001", true},
		{"absent", "supplied", "items", "items?auth=pqlmasked00000001", true},
		{"derived", "derived", "items?auth=pqlmasked00000003", "items?auth=pqlmasked00000003", false},
	} {
		t.Run(row.state, func(t *testing.T) {
			req := `{"method":"GET","target":"` + row.recordedTarget + `","body":null}`
			r := matcherFixture(t, req, `[{"env":"SYNTH","state":"`+row.recordedState+`"}]`, creds, ReplayInvocation{})
			got := askReplay(t, r, "run", "GET", row.target, "", []replayState{{"SYNTH", row.state}})
			if got.Unmatched != row.unmatched {
				t.Fatalf("unmatched=%v", got.Unmatched)
			}
		})
	}
}
func TestReplayVolatileAndPerGrade(t *testing.T) {
	policy := ReplayInvocation{Volatile: strictjson.Array{strictjson.Object{"path": strictjson.Number("1")}, strictjson.Object{"query": "clock"}, strictjson.Object{"body": "/rows/*/clock"}}, PerGrade: []string{"pql-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "pql-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}
	r := matcherFixture(t, `{"method":"POST","target":"items/old/pql-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb?clock=1&clock=2&q=ok","body":"{\"rows\":[{\"clock\":1,\"n\":2}]}","body_encoding":"utf8"}`, `[]`, nil, policy)
	if askReplay(t, r, "run", "POST", "items/new/pql-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa?clock=9&q=ok", `{"rows":[{"n":2,"clock":9}]}`, nil).Unmatched {
		t.Fatal("volatile mismatch")
	}
	if !askReplay(t, r, "run", "POST", "items/pql-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa?q=ok", `{"rows":[{"n":2}]}`, nil).Unmatched {
		t.Fatal("deleted segment")
	}
}
func TestReplayNonJCSBodies(t *testing.T) {
	for _, body := range []string{`{"a":1,"a":2}`, `1e9999`, "raw bytes"} {
		req := strictjson.Object{"method": "POST", "target": "items", "body": body, "body_encoding": "utf8"}
		r := matcherFixture(t, string(strictjson.Write(req)), `[]`, nil, ReplayInvocation{})
		if askReplay(t, r, "run", "POST", "items", body, nil).Unmatched {
			t.Fatalf("literal body %s", body)
		}
		if !askReplay(t, r, "run", "POST", "items", body+" ", nil).Unmatched {
			t.Fatalf("canonicalized non-JCS %s", body)
		}
	}
}
func TestReplayResponseShape(t *testing.T) {
	for _, row := range []struct {
		name, document             string
		status                     int
		body, class, closed, cause string
	}{
		{"canary 401", `{"class":"answered","closed":"completed","response":{"status":401,"headers":[["content-encoding","gzip"],["content-length","99"],["retry-after","1"],["x-unused","received-value"],["authorization","pqlmasked00000001"]],"body":"no","body_encoding":"utf8"}}`, 401, "no", "answered", "completed", ""},
		{"derived refusal", `{"class":"remote-refused","closed":"completed","credentials":[{"env":"SYNTH","state":"derived"}],"response":{"status":401,"headers":[],"body":null,"body_encoding":null}}`, 401, "", "remote-refused", "completed", "derived_credential_refused"},
		{"injected 429", `{"class":"injected","closed":"completed","response":{"status":429,"headers":[],"body":null,"body_encoding":null}}`, 429, "", "injected", "completed", ""},
		{"bound status", `{"class":"answered","closed":"bound","response":{"status":200,"headers":[],"body":null,"body_encoding":null}}`, 200, "", "answered", "bound", "exchange_bound"},
		{"bound no response", `{"class":"remote-failed","closed":"bound","response":null}`, 0, "", "remote-failed", "bound", "exchange_bound"},
		{"binary", `{"class":"answered","closed":"completed","response":{"status":200,"headers":[],"body":"/wA=","body_encoding":"base64"}}`, 200, "\xff\x00", "answered", "completed", ""},
		{"redirect", `{"class":"answered","closed":"completed","location":{"original":"/v1/next","rewritten":"http://old/segment/next"},"response":{"status":302,"headers":[["location","http://old/segment/next"]],"body":null,"body_encoding":null}}`, 302, "", "answered", "completed", ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			data, err := replayResponse(matchObject(t, row.document))
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Status               int
				Headers              map[string][]string
				Body                 []byte
				Class, Closed, Cause string
			}
			if err = json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if got.Status != row.status || string(got.Body) != row.body || got.Class != row.class || got.Closed != row.closed || got.Cause != row.cause {
				t.Fatalf("got %+v", got)
			}
			if row.name == "canary 401" {
				want := map[string][]string{"content-length": {"2"}, "retry-after": {"1"}, "x-unused": {"pqlheader"}, "authorization": {"pqlmasked00000001"}}
				if !reflect.DeepEqual(got.Headers, want) {
					t.Fatalf("headers=%v", got.Headers)
				}
			}
			if row.name == "redirect" && !reflect.DeepEqual(got.Headers["location"], []string{"/v1/next"}) {
				t.Fatal("recorded relay location escaped")
			}
		})
	}
}

func TestReplayInvocationKinds(t *testing.T) {
	for _, literal := range []string{
		`{"kind":"step","runbook":"book","step":"read","position":1,"words":["get"],"env":["SYNTH"]}`,
		`{"kind":"server_start","runbook":null,"family":"mcp","occurrence":1}`,
		`{"kind":"tool_call","start":{"kind":"server_start","runbook":null,"family":"mcp","occurrence":1},"tool":"read","arguments":{"n":1},"position":1}`,
		`{"kind":"enumeration","when":"before","page":1}`,
	} {
		key := matchObject(t, literal)
		digest, err := jcs.Digest(key)
		if err != nil {
			t.Fatal(err)
		}
		row := matchObject(t, `{"request":{"method":"GET","target":"items","body":null},"credentials":[],"response":{"status":200,"headers":[],"body":null},"class":"answered","closed":"completed"}`)
		replay, err := NewReplayer(&ReplaySet{Exchanges: map[string][]strictjson.Object{digest: {row}}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err = replay.Open("one", ReplayInvocation{Key: key, Volatile: strictjson.Array{strictjson.Object{"path": strictjson.Number("0")}}}); err != nil {
			t.Fatal(err)
		}
		if key["kind"] == "server_start" && !askReplay(t, replay, "one", "GET", "other", "", nil).Unmatched {
			t.Fatal("server inherited volatile policy")
		}
		if askReplay(t, replay, "one", "GET", "items", "", nil).Unmatched {
			t.Fatalf("key failed %s", literal)
		}
	}
}
func TestReplayChangedCredentialDeclaration(t *testing.T) {
	creds := []ReplayCredential{{Env: "NEW"}}
	r := matcherFixture(t, `{"method":"GET","target":"items","body":null}`, `[{"env":"OLD","state":"supplied"}]`, creds, ReplayInvocation{})
	if askReplay(t, r, "run", "GET", "items", "", []replayState{{"NEW", "absent"}}).Unmatched {
		t.Fatal("removed env not ignored or missing env not absent")
	}
}
func TestReplayOpaqueAndMalformedQuery(t *testing.T) {
	for _, row := range []struct {
		recorded, actual string
		unmatched        bool
	}{
		{"items?q=bad%QZ", "items?q=bad%QZ", false},
		{"items?q=a;b", "items?q=a&b", true},
		{"items?q=a%2bb", "items?q=a+b", false},
		{"items?q=%61&z=%QZ", "items?q=a&z=%QZ", false},
		{"items?%61=%QZ", "items?a=%QZ", true},
	} {
		request := strictjson.Object{"method": "GET", "target": row.recorded, "body": nil}
		r := matcherFixture(t, string(strictjson.Write(request)), `[]`, nil, ReplayInvocation{})
		if got := askReplay(t, r, "run", "GET", row.actual, "", nil); got.Unmatched != row.unmatched {
			t.Fatalf("query %s vs %s unmatched=%v", row.recorded, row.actual, got.Unmatched)
		}
	}
}
func TestReplayBodyCanaryAndPerGradeOrder(t *testing.T) {
	credentials := []ReplayCredential{{Env: "SYNTH", Placed: livemask.Credential{Value: "CanaryValue"}}}
	policy := ReplayInvocation{PerGrade: []string{"pql-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "pql-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}
	request := `{"method":"POST","target":"items","body":"{\"credential\":\"pqlmasked00000001\",\"grade\":\"pql-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\"}","body_encoding":"utf8"}`
	r := matcherFixture(t, request, `[]`, credentials, policy)
	if askReplay(t, r, "run", "POST", "items", `{ "grade":"pql-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "credential":"CanaryValue" }`, nil).Unmatched {
		t.Fatal("body replacement order")
	}
}
func TestReplayDeclaredResponseHeaders(t *testing.T) {
	row := matchObject(t, `{"class":"answered","closed":"completed","response":{"status":200,"headers":[["x-kept","kept-value"],["x-issued","pqlmasked00000003"],["x-location","pqlmasked00000004"],["x-other","ordinary"]],"body":null}}`)
	raw, err := replayResponse(row, livemask.HeaderPolicy{Kept: []string{"X-Kept"}, ResponseCredentials: []string{"X-Issued"}, Declared: []string{"X-Location"}})
	if err != nil {
		t.Fatal(err)
	}
	var got struct{ Headers map[string][]string }
	if err = json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"x-kept": {"kept-value"}, "x-issued": {"pqlmasked00000003"}, "x-location": {"pqlmasked00000004"}, "x-other": {"pqlheader"}, "content-length": {"0"}}
	if !reflect.DeepEqual(got.Headers, want) {
		t.Fatalf("headers=%v", got.Headers)
	}
}

func TestReplayMaskedMethod(t *testing.T) {
	r := matcherFixture(t, `{"method":"PQLMASKED","target":"items","body":null}`, `[]`, nil, ReplayInvocation{})
	if !askReplay(t, r, "run", "PQLMASKED", "items", "", nil).Unmatched {
		t.Fatal("masked method matched")
	}
}
