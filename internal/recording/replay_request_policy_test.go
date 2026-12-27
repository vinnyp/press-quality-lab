package recording

import (
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestReplayRequestPolicyNumberMasks(t *testing.T) {
	row := matchObject(t, `{"response":{"body":"2000000000 2000001009","body_encoding":"utf8"},"masks":{"response_body":[{"at":0,"length":10,"value":1},{"at":11,"length":10,"value":null}]}}`)
	r, err := NewReplayer(&ReplaySet{Facts: strictjson.Object{"recording_version": "2"}, Exchanges: map[string][]strictjson.Object{"seed": {row}}}, []ReplayCredential{{Placed: livemask.Credential{Value: "87654321"}}, {Placed: livemask.Credential{Value: "20000010"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		part      livemask.RequestPart
		raw, want string
	}{
		{livemask.RequestPath, "users/87654321/items", "users/2000000000/items"},
		{livemask.RequestQueryValue, "87654321", "2000000000"},
		{livemask.RequestBody, `{"id":87654321}`, `{"id":2000000000}`},
		{livemask.RequestBody, `{"id":"87654321"}`, `{"id":"2000000000"}`},
		{livemask.RequestPath, "users/2000001009/items", "users/2000001009/items"},
	} {
		if got := r.RequestTextPolicy().ReplayRequestText(livemask.RequestText{Raw: row.raw, Part: row.part}); got != row.want {
			t.Fatalf("%s got %s want %s", row.raw, got, row.want)
		}
	}
}
