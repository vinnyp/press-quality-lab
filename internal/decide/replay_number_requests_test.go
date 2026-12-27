package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestReplayNumberRequestAssertions(t *testing.T) {
	r := numberAssertionPolicy{Masker: livemask.Replay([]livemask.Credential{{Value: "87654321"}, {Value: "20000010"}})}
	if got := r.ReplayRequestText(livemask.RequestText{Raw: "users/2000001009/items", Part: livemask.RequestPath}); got != "users/2000001009/items" {
		t.Fatalf("number mask changed: %s", got)
	}
	for _, site := range []string{"path", "query", "number", "string", "protected", "pathWhole", "queryWhole", "stringWhole", "exponent", "expectedPath"} {
		t.Run(site, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			policy := r
			expected := object(array(object(object(ch.Preimage["expected"])["literal"])["requests"])[0])
			actual := &e.Invocations[0].Run.Live.Exchanges[0]
			switch site {
			case "path":
				expected["path"] = "users/2000000000/items"
				actual.Path = "users/87654321/items"
			case "query":
				expected["query"] = plan.Array{plan.Array{"id", "2000000000"}}
				actual.Query = [][2]string{{"id", "87654321"}}
			case "number":
				expected["body"] = plan.Object{"id": strictjson.Number("2000000000")}
				actual.RequestBody = []byte(`{"id":87654321}`)
			case "string":
				expected["body"] = plan.Object{"id": "2000000000"}
				actual.RequestBody = []byte(`{"id":"87654321"}`)
			case "pathWhole":
				policy = numberAssertionPolicy{Masker: livemask.Replay([]livemask.Credential{{Value: "token"}})}
				expected["path"] = "users/2000000000/items"
				actual.Path = "users/token/items"
			case "queryWhole":
				policy = numberAssertionPolicy{Masker: livemask.Replay([]livemask.Credential{{Value: "a+b&c"}})}
				expected["query"] = plan.Array{plan.Array{"id", "2000000000"}}
				actual.Query = [][2]string{{"id", "a+b&c"}}
			case "stringWhole":
				policy = numberAssertionPolicy{Masker: livemask.Replay([]livemask.Credential{{Value: "token"}})}
				expected["body"] = plan.Object{"id": "2000000000"}
				actual.RequestBody = []byte(`{"id":"token"}`)
			case "exponent":
				policy = numberAssertionPolicy{Masker: livemask.Replay([]livemask.Credential{{Value: "87654321"}})}
				expected["body"] = plan.Object{"id": strictjson.Number("2000000000")}
				actual.RequestBody = []byte(`{"id":8.7654321e7}`)
			case "expectedPath":
				policy = numberAssertionPolicy{Masker: livemask.Replay([]livemask.Credential{{Value: "token"}})}
				expected["path"] = "users/token/items"
				actual.Path = "users/2000000000/items"
			case "protected":
				expected["path"] = "users/2000001009/items"
				actual.Path = "users/2000001009/items"
			}
			e.Invocations[0].Run.Live.RequestMasker = policy
			ch.Mode = plan.ReplayMode
			if got := Resolve(ch, observe.Controls{}, e); got.Outcome != "held" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestReplayNumberLinkSequence(t *testing.T) {
	ch, e := authoredRequestFixture()
	ch.Mode = plan.ReplayMode
	object(object(ch.Preimage["expected"])["literal"])["paging"] = plan.Object{"kind": "link", "part": "/next", "param": nil}
	first := e.Invocations[0].Run.Live.Exchanges[0]
	first.ResponseBody = []byte(`{"id":1,"next":"/api/users/2000000000/items?page=2"}`)
	second := first
	second.Position = 2
	second.Path = "users/87654321/items"
	second.Query = [][2]string{{"page", "2"}}
	second.ResponseBody = []byte(`{"id":2}`)
	replay := numberAssertionPolicy{Masker: livemask.Replay([]livemask.Credential{{Value: "87654321"}})}
	e.Invocations[0].Run.Live.RequestMasker = replay
	e.Invocations[0].Run.Live.Exchanges = []observe.Exchange{first, second}
	if got := Resolve(ch, observe.Controls{}, e); got.Outcome != "held" {
		t.Fatalf("got %+v", got)
	}
}

// The decision package consumes a contextual policy without importing transport
// or recording packages. The recording package tests its policy construction.
type numberAssertionPolicy struct{ *livemask.Masker }

func (p numberAssertionPolicy) ReplayRequestText(text livemask.RequestText) string {
	return p.ReplayRecordingRequestText(text, map[int]string{1: "2000000000"}, map[string]bool{"2000000000": true, "2000001009": true})
}
