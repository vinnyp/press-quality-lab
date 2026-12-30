package recording

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestReplayStoreWriterReaderNumberMasks(t *testing.T) {
	w, path := writerFixture(t)
	facts, err := os.ReadFile(filepath.Join(replayFixture, "facts.json"))
	if err != nil {
		t.Fatal(err)
	}
	facts = bytes.Replace(facts, []byte(`"recording_version":"1"`), []byte(`"recording_version":"2"`), 1)
	facts = bytes.Replace(facts, []byte(`"spec_version":"1.2"`), []byte(`"spec_version":"2.0"`), 1)
	if err = w.Write("facts.json", facts, NoTraffic); err != nil {
		t.Fatal(err)
	}
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Response: livemask.HeaderPolicy{Kept: []string{"X-Synthetic"}}, Masker: livemask.New(nil, []string{"12345678", "synthetic-secret"})})
	if err != nil {
		t.Fatal(err)
	}
	store.AccountFile(0)
	if err = store.OpenInvocation("one", livecapture.RelayRefusalContext{Key: json.RawMessage(matchKey)}); err != nil {
		t.Fatal(err)
	}
	encode := func(v any) json.RawMessage {
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	for i, target := range []string{"items", "items/12345678"} {
		if err = store.Observe(&relaywire.ExchangeOpen{Invocation: "one", Position: int64(i + 1)}); err != nil {
			t.Fatal(err)
		}
		frame := &relaywire.Exchange{Invocation: "one", Position: int64(i + 1), Class: "answered", Request: encode(map[string]any{"method": "GET", "target": target}), Response: encode(map[string]any{"status": 200, "headers": map[string][]string{"Content-Type": {"application/json"}, "X-Synthetic": {"synthetic-secret"}}, "body": []byte(`{"n":12345678,"s":"synthetic-secret"}`)}), Attribution: json.RawMessage(`{"closed":"completed","credentials":[],"original_location":"/api/items/12345678","rewritten_location":"/api/items/12345678"}`), Timing: json.RawMessage(`{"start":0,"end":1}`)}
		if err = store.Observe(frame); err != nil {
			t.Fatal(err)
		}
	}
	result, err := store.Finalize()
	if err != nil || result.Unusable || result.MaskingUnconfirmed {
		t.Fatalf("finalize: %v %+v", err, result)
	}
	digest, err := jcs.Digest(matchObject(t, matchKey))
	if err != nil {
		t.Fatal(err)
	}
	traffic := bytes.Join(result.Exchanges, nil)
	if err = w.Write("exchanges/"+digest+".jsonl", traffic, Confirmed(traffic, result.Scan)); err != nil {
		t.Fatal(err)
	}
	outcomes, err := os.ReadFile(filepath.Join(replayFixture, "outcomes.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = w.Write("outcomes.json", outcomes, NoTraffic); err != nil {
		t.Fatal(err)
	}
	if _, err = w.Complete(); err != nil {
		t.Fatal(err)
	}
	set := assertReplayUsable(t, path)
	replay, err := NewReplayer(set, nil, livemask.HeaderPolicy{Kept: []string{"X-Synthetic"}})
	if err != nil {
		t.Fatal(err)
	}
	if err = replay.Open("run", ReplayInvocation{Key: matchObject(t, matchKey)}); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"items", "items/2000000000"} {
		got := askReplay(t, replay, "run", "GET", target, "", nil)
		if got.Unmatched {
			t.Fatalf("target %s unmatched", target)
		}
		var response struct {
			Body    []byte
			Headers map[string][]string
		}
		if err = json.Unmarshal(got.Response, &response); err != nil {
			t.Fatal(err)
		}
		if string(response.Body) != `{"n":2000000000,"s":"pqlmasked00000001"}` {
			t.Fatalf("body %s", response.Body)
		}
		header := ""
		for name, values := range response.Headers {
			if strings.EqualFold(name, "X-Synthetic") && len(values) > 0 {
				header = values[0]
			}
		}
		if header != "pqlmasked00000001" {
			t.Fatalf("headers %v", response.Headers)
		}
	}
	for _, row := range set.Exchanges[digest] {
		location, locationOK := row["location"].(strictjson.Object)
		if !locationOK {
			t.Fatalf("expected strictjson.Object, got %T", row["location"])
		}
		if location["original"] != "/api/items/2000000000" || location["rewritten"] != "/api/items/2000000000" {
			t.Fatalf("location %v", location)
		}
	}
}
