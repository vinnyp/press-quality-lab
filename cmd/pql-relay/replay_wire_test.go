package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

type replayNoTransport struct{}

func (replayNoTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("unexpected upstream")
}

func TestReplayResponseWire(t *testing.T) {
	key := strictjson.Object{"kind": "probe", "family": "bare", "probe": nil, "words": strictjson.Array{"list"}, "occurrence": strictjson.Number("1")}
	digest, err := jcs.Digest(key)
	if err != nil {
		t.Fatal(err)
	}
	row := func(target string, status string, states strictjson.Array) strictjson.Object {
		return strictjson.Object{"request": strictjson.Object{"method": "GET", "target": target, "body": nil}, "credentials": states, "class": "answered", "closed": "completed", "response": strictjson.Object{"status": strictjson.Number(status), "headers": strictjson.Array{}, "body": nil}}
	}
	first := row("items", "302", strictjson.Array{strictjson.Object{"env": "SYNTH", "state": "absent"}})
	first["location"] = strictjson.Object{"original": "https://upstream.invalid/v1/next"}
	response, ok := first["response"].(strictjson.Object)
	if !ok {
		t.Fatal("response")
	}
	response["headers"] = strictjson.Array{strictjson.Array{"Set-Cookie", "session=pqlmasked00000009; Path=/"}, strictjson.Array{"Content-Length", "99"}}
	second := row("next", "200", strictjson.Array{strictjson.Object{"env": "SYNTH", "state": "derived"}})
	replayer, err := recording.NewReplayer(&recording.ReplaySet{Exchanges: map[string][]strictjson.Object{digest: {first, second}}}, []recording.ReplayCredential{{Env: "SYNTH"}})
	if err != nil {
		t.Fatal(err)
	}
	if err = replayer.Open("one", recording.ReplayInvocation{Key: key}); err != nil {
		t.Fatal(err)
	}
	input, output := io.Pipe()
	s := &session{ctx: context.Background(), writer: relaywire.NewWriter(output, 8<<20), waiting: map[string]chan *relaywire.Playback{}}
	done := make(chan error, 1)
	go func() {
		reader := relaywire.NewReader(input, 8<<20)
		for {
			frame, err := reader.Read()
			if err == io.EOF {
				done <- nil
				return
			}
			if err != nil {
				done <- err
				return
			}
			if match, ok := frame.(*relaywire.Match); ok {
				play, err := replayer.Match(match)
				if err == nil {
					err = s.playback(play)
				}
				if err != nil {
					done <- err
					return
				}
			}
		}
	}()
	const prefix = "0123456789abcdef0123456789abcdef"
	const segment = "0123456789abcdef"
	h, err := relay.NewHandler(relay.Config{Mode: "replay", Origin: "https://upstream.invalid", BasePath: "/v1", Prefix: prefix, Address: "127.0.0.1:1234", ResponseHeaders: []string{"Set-Cookie"}, Credentials: []relay.Credential{{Env: "SYNTH", Location: "cookie", Name: "session", Secret: true, Values: []string{"supplied"}}}}, replayNoTransport{}, s, s)
	if err != nil {
		t.Fatal(err)
	}
	if err = h.Open(relay.Invocation{ID: "one", Segment: segment}); err != nil {
		t.Fatal(err)
	}
	for i, target := range []string{"items", "next"} {
		request := httptest.NewRequest("GET", "/"+prefix+"/"+segment+"/"+target, nil)
		request.Host = "127.0.0.1:1234"
		if i == 1 {
			request.Header.Set("Cookie", "session=pqlmasked00000009")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, request)
		if i == 0 {
			if w.Code != 302 || w.Header().Get("Location") != "http://127.0.0.1:1234/"+prefix+"/"+segment+"/next" {
				t.Fatalf("redirect %d %v", w.Code, w.Header())
			}
			if !strings.Contains(w.Header().Get("Set-Cookie"), "session=pqlmasked00000009") || len(w.Header().Values("Content-Length")) != 1 {
				t.Fatal(w.Header())
			}
		} else if w.Code != 200 {
			t.Fatalf("derived cookie status %d %s", w.Code, w.Body.String())
		}
	}
	if err = h.Stop(); err != nil {
		t.Error(err)
	}
	if err = output.Close(); err != nil {
		t.Error(err)
	}
	if err = <-done; err != nil {
		t.Error(err)
	}
	if err = input.Close(); err != nil {
		t.Error(err)
	}
}
