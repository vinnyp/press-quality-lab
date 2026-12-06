package livecapture

import (
	"bytes"
	"encoding/json"
	"runtime"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestRefusalFloodMemory(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{LeakMasker: livemask.New([]livemask.Credential{{Value: "flood-secret"}}, nil)})
	frame := refusalFixture(t, "one", "GET", "/prefix/segment/", nil)
	var record map[string]json.RawMessage
	if err := json.Unmarshal(frame.Record, &record); err != nil {
		t.Fatal(err)
	}
	// 256 KiB bodies: 1,000 retained would hold 256 MiB, twice the limit below.
	body := bytes.Repeat([]byte("!"), 256<<10)
	copy(body, "flood-secret")
	record["request"] = round4JSON(t, map[string]any{"method": "GET", "target": "/prefix/segment/", "headers": map[string][]string{}, "body": body})
	frame.Record = round4JSON(t, record)
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range 2000 {
		storeObserve(t, s, frame)
		if len(s.pendingRefusals[frame].frame.Record) > 4096 {
			t.Fatalf("raw body retained on arrival: %d", len(s.pendingRefusals[frame].frame.Record))
		}
		if err := s.Refusal(frame, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
			t.Fatal(err)
		}
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	retained := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	t.Logf("retained heap after 2000 x 256 KiB refusals: %d bytes", retained)
	if retained >= 128<<20 {
		t.Fatalf("retained %d bytes", retained)
	}
	if len(s.refusals) != 1000 || s.refusalsNotKept != 1000 {
		t.Fatalf("kept %d dropped %d", len(s.refusals), s.refusalsNotKept)
	}
	for _, f := range s.refusals {
		if len(f.frame.Record) > 4096 {
			t.Fatalf("raw body retained: %d", len(f.frame.Record))
		}
	}
	r := storeFinalize(t, s)
	if !r.RequestLeak || r.RefusalsCount != 2000 || r.RefusalsNotKept != 1000 || len(r.Refusals) != 1000 {
		t.Fatalf("scan/counts: leak %v, %d/%d/%d", r.RequestLeak, r.RefusalsCount, r.RefusalsNotKept, len(r.Refusals))
	}
	var line struct {
		Request struct {
			BodyBytes int `json:"body_bytes"`
		}
	}
	if err := json.Unmarshal(r.Refusals[0], &line); err != nil {
		t.Fatal(err)
	}
	if line.Request.BodyBytes != 256<<10 {
		t.Fatalf("body byte count %d", line.Request.BodyBytes)
	}
	if s.observed != nil || s.exchanges != nil || s.refusals != nil {
		t.Fatal("Finalize retained raw fields")
	}
	runtime.KeepAlive(s)
}

func TestRecordingBoundDropsExchanges(t *testing.T) {
	m := livemask.New(nil, nil)
	s := storeFixture(t, RelayStoreConfig{Masker: m, LeakMasker: livemask.New([]livemask.Credential{{Value: "request-secret"}}, nil)})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	storeObserve(t, s, storeExchange(t, 1, "first", "response", nil))
	s.AccountFile(1 << 30)
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 2})
	f := storeExchange(t, 2, "request-secret", "response", nil)
	storeObserve(t, s, f)
	if len(s.exchanges) != 0 {
		t.Fatal("recording-bound store retained exchanges")
	}
	for _, frame := range s.observed {
		if _, ok := frame.(*relaywire.Exchange); ok {
			t.Fatal("observed retained recording copy")
		}
	}
	if !s.requestLeak {
		t.Fatal("request past recording bound was not scanned")
	}
	m.Collect(livemask.Text{Raw: "temporary recording text"})
	r := storeFinalize(t, s)
	if !r.RequestLeak || !r.Unusable || r.ExchangesCount != 2 {
		t.Fatal("lost scan or count at bound")
	}
	if s.observed != nil || s.exchanges != nil || s.refusals != nil || s.pendingRefusals != nil {
		t.Fatal("Finalize retained raw state")
	}
	if len(m.Finalize().Texts) != 0 {
		t.Fatal("masker retained recording texts")
	}
}

func TestRefusalBufferLimit(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{})
	frame := refusalFixture(t, "one", "GET", "/prefix/segment/", nil)
	for range 1100 {
		storeObserve(t, s, frame)
		if err := s.Refusal(frame, RelayRefusalContext{Key: refusalKey}); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.refusals) != 1000 || len(s.observed) != 1000 || s.refusalsNotKept != 100 {
		t.Fatalf("buffered refusals/frames %d/%d, dropped %d", len(s.refusals), len(s.observed), s.refusalsNotKept)
	}
	storeFinalize(t, s)
	if s.observed != nil || s.exchanges != nil || s.refusals != nil || s.pendingRefusals != nil {
		t.Fatal("Finalize retained raw state")
	}
}

func TestBoundPreservesRefusalArrival(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{})
	for _, position := range []int64{1, 2} {
		storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: position})
		storeObserve(t, s, storeExchange(t, position, "items", "response", nil))
	}
	for i, target := range []string{"first", "second"} {
		if i == 1 {
			s.AccountFile(1 << 30)
		}
		frame := refusalFixture(t, "one", "GET", "/prefix/segment/"+target, []string{"Authorization: credential-" + target})
		storeObserve(t, s, frame)
		if err := s.Refusal(frame, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
			t.Fatal(err)
		}
	}
	r := storeFinalize(t, s)
	if len(r.Refusals) != 2 || !bytes.Contains(r.Refusals[0], []byte(`"target":"first"`)) || !bytes.Contains(r.Refusals[0], []byte(`pqlmasked00000001`)) || !bytes.Contains(r.Refusals[1], []byte(`"target":"second"`)) || !bytes.Contains(r.Refusals[1], []byte(`pqlmasked00000002`)) {
		t.Fatalf("refusal order or ordinals: %s", r.Refusals)
	}
}

func TestFinalizeReleasesRaw(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	storeObserve(t, s, storeExchange(t, 1, "items", "response-body", nil))
	frame := refusalFixture(t, "one", "GET", "/prefix/segment/items", nil)
	storeObserve(t, s, frame)
	if err := s.Refusal(frame, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
		t.Fatal(err)
	}
	r := storeFinalize(t, s)
	if len(r.Exchanges) != 1 || len(r.Refusals) != 1 {
		t.Fatal("recording control did not keep its exchange and refusal")
	}
	if s.observed != nil || s.exchanges != nil || s.refusals != nil {
		t.Fatal("Finalize retained raw fields")
	}
	if len(s.config.Masker.Finalize().Texts) != 0 {
		t.Fatal("Finalize retained raw texts")
	}
}
