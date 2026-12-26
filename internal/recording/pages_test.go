package recording

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func captureReplayRows(t *testing.T, site string) []strictjson.Object {
	t.Helper()
	m := livemask.New(nil, []string{"12345678", "23456789"})
	s, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: m})
	if err != nil {
		t.Fatal(err)
	}
	s.AccountFile(0)
	if err := s.OpenInvocation("one", livecapture.RelayRefusalContext{Key: json.RawMessage(matchKey)}); err != nil {
		t.Fatal(err)
	}
	encode := func(v any) json.RawMessage {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	observe := func(f relaywire.Frame) {
		if err := s.Observe(f); err != nil {
			t.Fatal(err)
		}
	}
	for i, number := range []string{"12345678", "23456789"} {
		target, body := "items?page="+number, ""
		if site == "path" {
			target = "items/" + number
		}
		if site == "body" {
			target = "items"
			body = `{"page":` + number + `}`
		}
		observe(&relaywire.ExchangeOpen{Invocation: "one", Position: int64(i + 1)})
		observe(&relaywire.Exchange{Invocation: "one", Position: int64(i + 1), Class: "answered", Request: encode(map[string]any{"method": "POST", "target": target, "body": []byte(body)}), Response: encode(map[string]any{"status": 200, "body": []byte(`{"next":` + number + `,"page":` + fmt.Sprint(i+1) + `}`)}), Attribution: json.RawMessage(`{"closed":"completed","credentials":[]}`), Timing: json.RawMessage(`{"start":0,"end":1}`)})
	}
	result, err := s.Finalize()
	if err != nil || result.Unusable {
		t.Fatalf("capture: %v unusable=%v", err, result.Unusable)
	}
	rows := make([]strictjson.Object, 0, len(result.Exchanges))
	for _, line := range result.Exchanges {
		rows = append(rows, matchObject(t, string(line)))
	}
	return rows
}
func TestReplayMaskedPages(t *testing.T) {
	for _, site := range []string{"query", "path", "body"} {
		t.Run(site, func(t *testing.T) {
			rows := captureReplayRows(t, site)
			key := matchObject(t, matchKey)
			digest, err := jcs.Digest(key)
			if err != nil {
				t.Fatal(err)
			}
			fresh := func() *Replayer {
				r, err := NewReplayer(&ReplaySet{Facts: strictjson.Object{"recording_version": "2"}, Exchanges: map[string][]strictjson.Object{digest: rows}}, nil)
				if err != nil {
					t.Fatal(err)
				}
				if err := r.Open("run", ReplayInvocation{Key: key}); err != nil {
					t.Fatal(err)
				}
				return r
			}
			request := func(r *Replayer, number string) *relaywire.Playback {
				target, body := "items?page="+number, ""
				if site == "path" {
					target = "items/" + number
				}
				if site == "body" {
					target = "items"
					body = `{"page":` + number + `}`
				}
				return askReplay(t, r, "run", "POST", target, body, nil)
			}
			r := fresh()
			for i, mask := range []string{"2000000000", "2000001009"} {
				got := request(r, mask)
				if got.Unmatched {
					t.Fatalf("page %d unmatched", i+1)
				}
				var response struct{ Body []byte }
				if err := json.Unmarshal(got.Response, &response); err != nil {
					t.Fatal(err)
				}
				want := []string{`{"next":2000000000,"page":1}`, `{"next":2000001009,"page":2}`}[i]
				if string(response.Body) != want {
					t.Fatalf("body=%s want %s", response.Body, want)
				}
			}
			for _, neighbor := range []string{"1999999999", "2000000001", "2000001008", "2000001010"} {
				if !request(fresh(), neighbor).Unmatched {
					t.Fatalf("neighbor %s matched", neighbor)
				}
			}
		})
	}
}

func TestReplayReturnedValues(t *testing.T) {
	for _, test := range []struct{ name, raw, returned string }{
		{"item", "item-12345678", "item-2000000000"},
		{"longer", "9123456789", "2000001009"},
		{"string", "letters12345678suffix", "letters2000000000suffix"},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := livemask.New(nil, []string{"12345678"})
			m.Collect(livemask.Text{Raw: `{"n":12345678,"longer":9123456789}`, Body: true})
			m.Collect(livemask.Text{Raw: "items/" + test.raw, Target: true})
			result := m.Finalize()
			if result.Texts[1] != "items/"+test.returned {
				t.Fatalf("target=%s", result.Texts[1])
			}
			key := matchObject(t, matchKey)
			digest, err := jcs.Digest(key)
			if err != nil {
				t.Fatal(err)
			}
			row := matchObject(t, `{"request":{"method":"GET","target":"items","body":null},"credentials":[],"response":{"status":200,"headers":[],"body":"page","body_encoding":"utf8"},"class":"answered","closed":"completed","masks":{}}`)
			target, targetOK := row["request"].(strictjson.Object)
			if !targetOK {
				t.Fatalf("expected object, got %T", row["request"])
			}
			target["target"] = result.Texts[1]
			// The first response carries both real mask spans, with no placed ordinal.
			seed := matchObject(t, `{"response":{"body":"2000000000 2000001009"},"masks":{"response_body":[{"at":0,"length":10,"value":null},{"at":11,"length":10,"value":null}]}}`)
			r, err := NewReplayer(&ReplaySet{Facts: strictjson.Object{"recording_version": "2"}, Exchanges: map[string][]strictjson.Object{digest: {row}, "seed": {seed}}}, []ReplayCredential{{Env: "SYNTH", Placed: livemask.Credential{Value: "2"}}})
			if err != nil {
				t.Fatal(err)
			}
			if err := r.Open("run", ReplayInvocation{Key: key}); err != nil {
				t.Fatal(err)
			}
			if askReplay(t, r, "run", "GET", "items/"+test.returned, "", nil).Unmatched {
				t.Fatal("returned value did not match")
			}
		})
	}
}

// QL23, QL69: a short foreign value is masked only where it stands.
func TestReplayShortForeignValue(t *testing.T) {
	m := livemask.New(nil, nil)
	m.LimitLearned(4096, 256<<10)
	m.Collect(livemask.Text{Raw: `{"short":1234}`, Body: true, Locations: []livemask.Location{{Start: 9, End: 13, Value: "1234", JSON: true}}})
	m.Collect(livemask.Text{Raw: "items/1234", Target: true})
	result := m.Finalize()
	if result.Texts[0] != `{"short":2000000000}` || result.Texts[1] != "items/1234" {
		t.Fatalf("texts=%q", result.Texts)
	}
	for _, target := range []string{"items/1234", "items/2000000000"} {
		r := matcherFixture(t, `{"method":"GET","target":"items/1234","body":null}`, `[]`, nil, ReplayInvocation{})
		r.numberMasks = map[string]bool{"2000000000": true}
		r.numberOrdinals = map[int]string{}
		if got := askReplay(t, r, "run", "GET", target, "", nil).Unmatched; got != (target == "items/2000000000") {
			t.Fatalf("target=%s unmatched=%v", target, got)
		}
	}
}
