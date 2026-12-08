package main

import (
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"net"
	"net/url"
	"testing"
)

func TestErrorPathCredentialValues(t *testing.T) {
	for _, mode := range []string{"live", "replay"} {
		t.Run(mode, func(t *testing.T) {
			config := relaywire.Config{Mode: mode, Credentials: []relaywire.Credential{{Env: "SUPPLIED", Secret: true, Values: []string{"original"}, ClosedValue: "closed", BadValues: []string{"bad"}}, {Env: "PART", Values: []string{"part"}}}}
			for _, arm := range []string{"canary_bad_key", "closed_port"} {
				t.Run(arm, func(t *testing.T) {
					input := observe.LiveInput{Credentials: "canary", Stimulus: arm}
					got := liveCredentialValues(config, input)
					want := "bad"
					if arm == "closed_port" {
						want = "closed"
					}
					if got["SUPPLIED"] != want || got["PART"] != "part" {
						t.Fatalf("values %v", got)
					}
					if !liveNeedsCredential(observe.Key{}, observe.Spec{NeedsCredential: true}, input) {
						t.Fatal("canary not placed")
					}
				})
			}
		})
	}
}

func TestErrorPathClosedPort(t *testing.T) {
	base, err := closedPortBase("/api/v2", "segment")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Path != "/api/v2/segment" {
		t.Fatalf("base %q", base)
	}
	connection, err := net.Dial("tcp", u.Host)
	if err == nil {
		if e := connection.Close(); e != nil {
			t.Error(e)
		}
		t.Fatal("port remained open")
	}
}

func TestErrorPathConfigCanaries(t *testing.T) {
	p := grade.Planned{Subject: subject.File{"live": strictjson.Object{"credentials": strictjson.Array{configCredential("SUPPLIED", "header", "X-Supplied")}}}, LiveBindings: map[string]string{"SUPPLIED": "syntheticPlacedCredentialValue123"}, Plan: plan.Plan{Checks: []plan.Check{{Keys: []plan.Object{plan.ProbeKey("error_path", "canary_bad_key", plan.Array{"read"}, 1)}}}}}
	stream := record.NewMasker(nil, nil)
	config, _, err := buildLiveConfig(commandOptions{}, p, stream)
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Credentials) != 1 {
		t.Fatal("credential missing")
	}
	c := config.Credentials[0]
	if len(c.BadValues) != 1 || c.ClosedValue == "" || c.ClosedValue == c.Values[0] || c.ClosedValue == c.BadValues[0] {
		t.Fatal("canaries absent or not distinct")
	}
	if stream.Mask(c.ClosedValue) == c.ClosedValue {
		t.Fatal("closed canary unmasked")
	}
}

func TestErrorPathCanaryObservation(t *testing.T) {
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: livemask.New(nil, nil), DisableSetBound: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.OpenInvocation("one", livecapture.RelayRefusalContext{Key: []byte(`{"kind":"probe","family":"error_path","probe":"canary_bad_key","words":["read"],"occurrence":1}`)}); err != nil {
		t.Fatal(err)
	}
	source := &liveCommandSource{store: store, exchanges: map[string][]observe.Exchange{}}
	frame := &relaywire.Exchange{Invocation: "one", Canary: true, Position: 1, Class: "injected", Request: learnedJSON(t, map[string]any{"method": "GET", "target": "items", "body": []byte{}}), Response: learnedJSON(t, map[string]any{"status": 401, "body": []byte("pql: injected error")}), Attribution: []byte(`{"closed":"completed","credentials":[{"env":"SUPPLIED","state":"absent"}]}`), Timing: []byte(`{"start":1,"end":2}`)}
	if err = source.Observe(frame); err != nil {
		t.Fatal(err)
	}
	if len(source.exchanges["one"]) != 1 || !source.exchanges["one"][0].Canary {
		t.Fatal("canary presence lost")
	}
}
