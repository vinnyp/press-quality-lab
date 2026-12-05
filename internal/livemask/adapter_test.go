package livemask

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

var _ unconfined.RelayMasker = (*Adapter)(nil)

func TestAdapterFinalPass(t *testing.T) {
	m := New([]Credential{{Value: "key"}}, nil)
	a := &Adapter{Masker: m}
	raw := &relaywire.Exchange{Invocation: "id", Request: json.RawMessage(`{"target":"items?key","headers":{"Accept":["key"]},"body":"a2V5"}`), Response: json.RawMessage(`null`)}
	if got, err := a.Frame(raw); got != nil || !errors.As(err, new(FinalPassRequired)) {
		t.Fatalf("premature frame %v %v", got, err)
	}
	if _, err := a.Headers([]byte("Accept: key\r\n")); !errors.As(err, new(FinalPassRequired)) {
		t.Fatal(err)
	}
	if _, err := a.RecordedHeader("key"); !errors.As(err, new(FinalPassRequired)) {
		t.Fatal(err)
	}
	if got := string(a.Text([]byte("key"))); got != "***" {
		t.Fatal(got)
	}
	// Collecting and finalizing is explicit; the adapter does not learn tentative
	// ordinals as frames arrive.
	m.Collect(Text{Raw: "items?key"})
	m.CollectHeader(Header{"Accept", "key"}, HeaderPolicy{})
	m.Collect(Text{Raw: "key"})
	m.Finalize()
	got, err := a.Frame(raw)
	if err != nil {
		t.Fatal(err)
	}
	f, ok := got.(*relaywire.Exchange)
	if !ok {
		t.Fatalf("frame type %T", got)
	}
	if string(f.Request) != `{"body":"cHFsbWFza2VkMDAwMDAwMDE=","headers":{"Accept":["pqlmasked00000001"]},"target":"items?pqlmasked00000001"}` {
		t.Fatal(string(f.Request))
	}
	if string(raw.Request) != `{"target":"items?key","headers":{"Accept":["key"]},"body":"a2V5"}` {
		t.Fatal("mutated frame")
	}
	if got, err := a.Headers([]byte("Accept: key\r\nX-Other: discarded\r\n")); err != nil || string(got) != "Accept: pqlmasked00000001\r\nX-Other: pqlheader\r\n" {
		t.Fatalf("%q %v", got, err)
	}
	if got := a.Token("key"); got != "pqlmasked00000001" {
		t.Fatal(got)
	}
	if got, err := a.RecordedHeader("key"); err != nil || got != "pqlmasked00000001" {
		t.Fatal(got, err)
	}
	if got := a.Token("unknown"); got != "*******" {
		t.Fatal(got)
	}
	if a.Err() == nil {
		t.Fatal("unknown token not latched")
	}
	if _, err := a.Frame(raw); err == nil {
		t.Fatal("poisoned adapter emitted")
	}
}
func TestAdapterPendingToken(t *testing.T) {
	a := &Adapter{Masker: New(nil, nil)}
	if got := a.Token("unknown"); got != "*******" {
		t.Fatal(got)
	}
	if !errors.As(a.Err(), new(FinalPassRequired)) {
		t.Fatal(a.Err())
	}
}
func TestCollectMessageAndParts(t *testing.T) {
	m := New([]Credential{{Value: "ab"}}, nil)
	request, err := m.CollectMessage(Message{Target: "items?x=%61b&x=ab&safe=yes", Headers: []Header{{"Accept", "later"}}, Body: []byte("later")}, HeaderPolicy{}, []string{"x"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := m.CollectMessage(Message{Headers: []Header{{"X-Issued", "later"}}, Body: []byte(`{"sessions":[{"token":"a\u0062"},{"token": 123}],"echo":123}`)}, HeaderPolicy{Response: true, ResponseCredentials: []string{"X-Issued"}}, nil, []string{"/sessions/*/token"})
	if err != nil {
		t.Fatal(err)
	}
	out := m.Finalize()
	if out.Texts[request.Target] != "items?x=pqlmasked00000001&x=pqlmasked00000001&safe=yes" {
		t.Fatal(out.Texts)
	}
	if out.Texts[request.Headers[0][1]] != "pqlmasked00000002" || out.Texts[request.Body] != "pqlmasked00000002" {
		t.Fatal(out.Texts)
	}
	if out.Texts[response.Body] != `{"sessions":[{"token":"pqlmasked00000001"},{"token": "pqlmasked00000003"}],"echo":pqlmasked00000003}` {
		t.Fatal(out.Texts[response.Body])
	}
	spans, err := ResponseLocationSpans(`{"a/b":{"~k":false}}`, []string{"/a~1b/~0k"})
	if err != nil || !reflect.DeepEqual(spans, []Location{{Start: 13, End: 18, Value: "false", JSON: true}}) {
		t.Fatal(spans, err)
	}
	if got, err := ResponseLocationSpans(`{} {}`, []string{""}); err != nil || len(got) != 0 {
		t.Fatal("non-JSON body must name no part", got, err)
	}
}
func TestPlaceholderAndKeptOrder(t *testing.T) {
	m := New([]Credential{{Value: "pql"}}, nil)
	m.CollectHeader(Header{"X-Other", "value"}, HeaderPolicy{})
	out := m.Finalize()
	if out.Texts[1] != "pqlheader" || m.Scan(out) {
		t.Fatal(out)
	}
	m = New(nil, nil)
	m.CollectHeader(Header{"Set-Cookie", "sid=issued; note=other"}, HeaderPolicy{Response: true})
	m.AddValue("other")
	if got := m.Finalize().Texts[1]; got != "sid=pqlmasked00000001; note=pqlmasked00000002" {
		t.Fatal(got)
	}
}
