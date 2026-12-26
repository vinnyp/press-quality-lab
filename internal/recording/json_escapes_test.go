package recording

import (
	"encoding/json"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestJSONResolvedLiveThenReplay(t *testing.T) {
	const raw = `{"key":"synthetic\\u0026value"}`
	const masked = `{"key":"pqlmasked00000001"}`
	m := livemask.New([]livemask.Credential{{Value: "synthetic&value", Secret: true}}, nil)
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: m})
	if err != nil {
		t.Fatal(err)
	}
	key := json.RawMessage(matchKey)
	if err = store.OpenInvocation("one", livecapture.RelayRefusalContext{Key: key, TargetPrefix: "/prefix/segment"}); err != nil {
		t.Fatal(err)
	}
	request, err := json.Marshal(map[string]any{"method": "POST", "target": "items", "headers": map[string][]string{}, "body": []byte(raw)})
	if err != nil {
		t.Fatal(err)
	}
	response := json.RawMessage(`{"status":200,"headers":{},"body":"b2s=","body_bytes":2}`)
	frame := &relaywire.Exchange{Invocation: "one", Position: 1, Class: "answered", Request: request, Response: response, Attribution: json.RawMessage(`{"closed":"completed","credentials":[]}`), Timing: json.RawMessage(`{"start":1,"end":2}`)}
	if err = store.Observe(&relaywire.ExchangeOpen{Invocation: "one", Position: 1}); err != nil {
		t.Fatal(err)
	}
	if err = store.Observe(frame); err != nil {
		t.Fatal(err)
	}
	result, err := store.Finalize()
	if err != nil {
		t.Fatal(err)
	}
	if result.Unusable || len(result.Exchanges) != 1 {
		t.Fatalf("unusable=%v exchanges=%d", result.Unusable, len(result.Exchanges))
	}
	row := matchObject(t, string(result.Exchanges[0]))
	recorded, ok := row["request"].(strictjson.Object)
	if !ok || recorded["body"] != masked {
		t.Fatalf("recorded request: %v", recorded)
	}
	encoded, err := json.Marshal(recorded)
	// strictjson numbers are irrelevant to this request; its values are strings/arrays.
	if err != nil {
		t.Fatal(err)
	}
	replayer := matcherFixture(t, string(encoded), `[]`, []ReplayCredential{{Env: "SYNTHETIC_KEY", Placed: livemask.Credential{Value: "synthetic&value", Secret: true}}}, ReplayInvocation{})
	if got := askReplay(t, replayer, "run", "POST", "items", raw, nil); got.Unmatched {
		t.Fatalf("same escaped request did not replay: %s", encoded)
	}
}
