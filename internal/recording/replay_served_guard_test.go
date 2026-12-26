package recording

import (
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestReplayServedMatchIdentity(t *testing.T) {
	for _, row := range []struct {
		name, id  string
		wantError bool
	}{
		{"cut_body", "match", false}, {"missing_id", "", true}, {"unknown_id", "unknown", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			r := matcherFixture(t, `{"method":"GET","target":"items","body":null}`, `[]`, nil, ReplayInvocation{})
			r.set.Facts = strictjson.Object{"recording_version": "1"}
			stored, storedOK := r.invocations["run"].rows[0]["response"].(strictjson.Object)
			if !storedOK {
				t.Fatalf("expected strictjson.Object, got %T", r.invocations["run"].rows[0]["response"])
			}
			stored["body"] = `{"n":pqlmasked00000001}`
			stored["headers"] = strictjson.Array{strictjson.Array{"Content-Type", "application/json"}}
			askReplay(t, r, "run", "GET", "items", "", nil)
			err := r.ObserveServed(&relaywire.Exchange{Invocation: "run", Position: 3, Class: "answered", Request: []byte(`{"method":"GET","target":"","body":"Y3V0"}`), Response: []byte(`{"status":200,"body":null}`), Timing: []byte(`{"start":19}`), Attribution: []byte(`{"replay_match":"` + row.id + `","closed":"bound"}`)})
			if (err != nil) != row.wantError {
				t.Fatalf("error=%v want error=%v", err, row.wantError)
			}
			got := r.Served()[0].Exchanges
			if !row.wantError && (len(got) != 1 || got[0].Position != 3 || got[0].Started != 19 || got[0].Method != "GET" || !got[0].Masked || !got[0].Broken) {
				t.Fatalf("served=%+v", got)
			}
			if row.wantError && len(got) != 0 {
				t.Fatalf("fault retained response: %+v", got)
			}
		})
	}
}

func TestReplayServedPositionMismatch(t *testing.T) {
	r := matcherFixture(t, `{"method":"GET","target":"items","body":null}`, `[]`, nil, ReplayInvocation{})
	response := askReplay(t, r, "run", "GET", "items", "", nil)
	if err := r.ObserveServed(&relaywire.Exchange{Invocation: "run", Position: 3, Class: "answered", Request: []byte(`{"method":"GET","target":"items"}`), Response: response.Response, Timing: []byte(`{"start":1}`), Attribution: []byte(`{"replay_match":"match"}`)}); err != nil {
		t.Fatal(err)
	}
	if err := r.PositionServed(matchObject(t, matchKey), nil); err == nil {
		t.Fatal("missing positions accepted")
	}
	if got := r.Served()[0].Exchanges[0].Position; got != 3 {
		t.Fatalf("failed reconciliation changed position: %d", got)
	}
}

func TestReplayServedNonPlaybackArrivals(t *testing.T) {
	for _, class := range []string{"unmatched", "remote-failed", "foreign", "injected"} {
		t.Run(strings.ReplaceAll(class, "-", "_"), func(t *testing.T) {
			r := matcherFixture(t, `{"method":"GET","target":"items","body":null}`, `[]`, nil, ReplayInvocation{})
			if err := r.ObserveServed(&relaywire.Exchange{Invocation: "identity", Class: "answered", Request: []byte(`{"method":"GET"}`), Timing: []byte(`{}`), Attribution: []byte(`{}`)}); err != nil {
				t.Fatal(err)
			}
			response := askReplay(t, r, "run", "GET", "items", "", nil)
			for _, f := range []*relaywire.Exchange{
				{Invocation: "run", Position: 1, Class: class, Request: []byte(`{"method":"GET"}`), Timing: []byte(`{"start":1}`), Attribution: []byte(`{}`)},
				{Invocation: "run", Position: 3, Class: "answered", Request: []byte(`{"method":"GET"}`), Response: response.Response, Timing: []byte(`{"start":2}`), Attribution: []byte(`{"replay_match":"match"}`)},
			} {
				if err := r.ObserveServed(f); err != nil {
					t.Fatal(err)
				}
			}
			if err := r.PositionServed(matchObject(t, matchKey), [][2]int{{1, 1}, {1, 2}}); err != nil {
				t.Fatal(err)
			}
			got := r.Served()[0].Exchanges
			if len(got) != 1 || got[0].Position != 1 || got[0].Ordinal != 2 {
				t.Fatalf("served=%+v", got)
			}
		})
	}
}

func TestReplayServedPositionOnce(t *testing.T) {
	r := matcherFixture(t, `{"method":"GET","target":"items","body":null}`, `[]`, nil, ReplayInvocation{})
	for i, id := range []string{"first", "second"} {
		response, err := r.Match(&relaywire.Match{ID: id, Invocation: "run", Request: []byte(`{"request":{"method":"GET","target":"items","body":null},"credentials":[]}`)})
		if err != nil {
			t.Fatal(err)
		}
		if err := r.ObserveServed(&relaywire.Exchange{Invocation: "run", Position: int64(i + 1), Class: "answered", Request: []byte(`{"method":"GET"}`), Response: response.Response, Timing: []byte(`{"start":1}`), Attribution: []byte(`{"replay_match":"` + id + `"}`)}); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		if err := r.PositionServed(matchObject(t, matchKey), [][2]int{{1, 1}, {1, 2}}); err != nil {
			t.Fatal(err)
		}
		got := r.Served()[0].Exchanges
		if len(got) != 2 || got[0].Position != 1 || got[0].Ordinal != 1 || got[1].Position != 1 || got[1].Ordinal != 2 {
			t.Fatalf("positioned twice: %+v", got)
		}
	}
}
