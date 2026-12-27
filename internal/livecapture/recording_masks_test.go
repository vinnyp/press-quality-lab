package livecapture

import (
	"encoding/json"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

// QL55: the lists name each mask with its place, length and value.
func TestRecordingNumberMasks(t *testing.T) {
	m := livemask.New([]livemask.Credential{{Value: "12345678", Secret: true}}, nil)
	s := storeFixture(t, RelayStoreConfig{Masker: m})
	s.AccountFile(0)
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	storeObserve(t, s, storeExchange(t, 1, "items/12345678?page=12345678", `{"page":12345678}`, nil))
	r := storeFinalize(t, s)
	var row struct {
		Request  struct{ Target string }
		Response struct{ Body string }
		Masks    json.RawMessage
	}
	if err := json.Unmarshal(r.Exchanges[0], &row); err != nil {
		t.Fatal(err)
	}
	if row.Response.Body != `{"page":2000000000}` || row.Request.Target != "items/2000000000?page=2000000000" {
		t.Fatalf("target=%s body=%s", row.Request.Target, row.Response.Body)
	}
	const want = `{"location":[],"request_body":[],"request_headers":[],"response_body":[{"at":8,"length":10,"value":1}],"response_headers":[],"target":[{"at":6,"length":10,"value":1},{"at":22,"length":10,"value":1}]}`
	if string(row.Masks) != want {
		t.Fatalf("masks=%s", row.Masks)
	}
}

// QL55: the lists count toward the masked set's bound.
func TestRecordingMaskListsCountTowardBound(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{SetLimit: 500})
	s.AccountFile(0)
	f := storeExchange(t, 1, "items", "body", nil)
	raw, err := rawRelayExchangeLine(f, RelayRefusalContext{Key: refusalKey}, RelayStoreConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) >= 500 {
		t.Fatalf("raw control size=%d", len(raw))
	}
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	storeObserve(t, s, f)
	if s.Inputs().RecordingBound {
		t.Fatal("raw control already reached bound")
	}
	result := storeFinalize(t, s)
	if result.MaskedBytes <= 500 || !result.Unusable {
		t.Fatalf("masked bytes=%d unusable=%v", result.MaskedBytes, result.Unusable)
	}
}

// QL55: every list is present and in order.
func TestRecordingMaskFieldOrder(t *testing.T) {
	m := livemask.New([]livemask.Credential{{Value: "12345678"}}, nil)
	s := storeFixture(t, RelayStoreConfig{Masker: m})
	s.AccountFile(0)
	f := storeExchange(t, 1, "items/12345678", `[12345678]`, map[string][]string{"ETag": {"12345678"}, "Location": {"items/12345678"}})
	f.Request = round4JSON(t, map[string]any{"method": "POST", "target": "items/12345678", "headers": map[string][]string{"Accept": {"12345678"}}, "body": []byte(`[12345678]`)})
	f.Attribution = json.RawMessage(`{"closed":"completed","credentials":[],"original_location":"items/12345678","rewritten_location":"/segment/items/12345678"}`)
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	storeObserve(t, s, f)
	result := storeFinalize(t, s)
	var row struct{ Masks json.RawMessage }
	if err := json.Unmarshal(result.Exchanges[0], &row); err != nil {
		t.Fatal(err)
	}
	const want = `{"location":[{"at":6,"length":10,"member":"original","value":1},{"at":15,"length":10,"member":"rewritten","value":1}],"request_body":[{"at":1,"length":10,"value":1}],"request_headers":[{"at":0,"header":0,"length":10,"value":1}],"response_body":[{"at":1,"length":10,"value":1}],"response_headers":[{"at":0,"header":0,"length":10,"value":1},{"at":6,"header":1,"length":10,"value":1}],"target":[{"at":6,"length":10,"value":1}]}`
	if string(row.Masks) != want {
		t.Fatalf("masks=%s", row.Masks)
	}
}

func TestRecordingMaskListCountFallback(t *testing.T) {
	if recordingMaskListLimit != 1048576 {
		t.Fatal("mask list limit differs from schema")
	}
	for _, part := range []string{"request_body", "response_body", "header"} {
		for _, limit := range []int{1, 2} {
			t.Run(part+"_"+string(rune('0'+limit)), func(t *testing.T) {
				m := livemask.New([]livemask.Credential{{Value: "12345678"}}, nil)
				f := storeExchange(t, 1, "items", "", nil)
				switch part {
				case "request_body":
					f.Request = round4JSON(t, map[string]any{"method": "POST", "target": "items", "body": []byte(`[12345678,12345678]`)})
				case "response_body":
					f = storeExchange(t, 1, "items", `[12345678,12345678]`, nil)
				case "header":
					f.Request = round4JSON(t, map[string]any{"method": "GET", "target": "items", "headers": map[string][]string{"Accept": {"12345678 12345678"}}})
				}
				p, err := planRelayExchange(f, RelayRefusalContext{Key: refusalKey}, RelayStoreConfig{}, m)
				if err != nil {
					t.Fatal(err)
				}
				r := m.Finalize()
				if changed := p.boundMaskLists(m, &r, limit); changed != (limit == 1) {
					t.Fatalf("changed=%v at limit %d", changed, limit)
				}
				r = m.Finalize()
				line, err := p.line(r)
				if err != nil {
					t.Fatal(err)
				}
				var row struct {
					Closed  string
					Request struct {
						Target  string
						Body    *string
						Headers [][2]string
					}
					Response struct{ Body *string }
					Masks    map[string]json.RawMessage
				}
				if err := json.Unmarshal(line, &row); err != nil {
					t.Fatal(err)
				}
				if limit == 2 {
					if row.Closed != "completed" {
						t.Fatalf("control cut: %s", line)
					}
					return
				}
				if part == "header" {
					if row.Closed != "completed" || len(row.Request.Headers) != 1 || row.Request.Headers[0][1] != "pqlheader" || string(row.Masks["request_headers"]) != "[]" {
						t.Fatalf("header fallback: %s", line)
					}
				} else if row.Closed != "bound" || row.Request.Target != "pqlheader" || row.Request.Body != nil || row.Response.Body != nil || string(row.Masks["request_body"]) != "[]" || string(row.Masks["response_body"]) != "[]" {
					t.Fatalf("body fallback: %s", line)
				}
				if m.Scan(r) {
					t.Fatal("fallback did not confirm")
				}
			})
		}
	}
}
