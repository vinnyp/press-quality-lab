//go:build scripted

package main

import (
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestScriptedSeamValidation(t *testing.T) {
	for _, row := range []struct {
		name, value string
		valid       bool
	}{{"exchange-bound", "4", true}, {"exchange-bound", "0", false}, {"tls-root", "pem", true}, {"tls-root", "", false}, {"tls-verify-fail", "true", true}, {"tls-verify-fail", "false", false}, {"relay-stop", "2", true}, {"relay-stop", "0", false}, {"origin-map", "x=y", true}, {"unknown", "x", false}} {
		t.Run(row.name+row.value, func(t *testing.T) {
			c := pipeConfig("http://127.0.0.1:1")
			b, err := json.Marshal(map[string]string{row.name: row.value})
			if err != nil {
				t.Fatal(err)
			}
			c.Seams = b
			err = checkSeams(c)
			if (err == nil) != row.valid {
				t.Fatal(err)
			}
			if row.name == "exchange-bound" && row.valid && c.Bounds.ExchangeBytes != 4 {
				t.Fatal(c.Bounds)
			}
			if row.name == "relay-stop" && row.valid && (!seamStop(c, 2) || seamStop(c, 1)) {
				t.Fatal("stop")
			}
		})
	}
}
func TestScriptedTransportSeams(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := io.WriteString(w, "ok"); err != nil {
			t.Error(err)
		}
	}))
	defer upstream.Close()
	// The pool is passed as PEM bytes, never loaded through a certificate variable.
	pemBytes := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: upstream.Certificate().Raw}))
	c := pipeConfig("https://127.0.0.1:1")
	seams := map[string]string{"tls-root": pemBytes, "origin-map": c.Origin + "=" + strings.TrimPrefix(upstream.URL, "https://")}
	set := func() {
		t.Helper()
		b, err := json.Marshal(seams)
		if err != nil {
			t.Fatal(err)
		}
		c.Seams = b
	}
	set()
	roots, err := seamRoots(c)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := relay.NewTransport(relay.Bounds{Dial: time.Second}, roots)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.CloseIdleConnections()
	mapped, err := configureTransport(c, tr)
	if err != nil {
		t.Fatal(err)
	}
	r, err := http.NewRequest("GET", c.Origin+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := mapped.RoundTrip(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	seams["tls-verify-fail"] = "true"
	set()
	_, err = configureTransport(c, tr)
	if err != nil {
		t.Fatal(err)
	}
	if err := tr.TLSClientConfig.VerifyConnection(tls.ConnectionState{}); err == nil {
		t.Fatal("verification seam")
	}
	seams["origin-map"] = c.Origin + "=192.0.2.1:443"
	set()
	if _, err := configureTransport(c, tr); err == nil || err.Error() != "origin map requires loopback" {
		t.Fatal(err)
	}
}

func TestRelayStopCountsSubjectInvocations(t *testing.T) {
	c := pipeConfig("https://example.invalid")
	c.Seams = json.RawMessage(`{"relay-stop":"1"}`)
	p := startPipe(t, c)
	p.allowedError = "relay stop seam"
	p.next(t)
	p.open(t, &relaywire.Open{Invocation: "enum", Segment: "0123456789abcdef", Engine: true})
	p.send(t, &relaywire.Close{Invocation: "enum", Segment: "0123456789abcdef"})
	if _, ok := p.next(t).(*relaywire.Closed); !ok {
		t.Fatal("engine enumeration counted")
	}
	p.open(t, &relaywire.Open{Invocation: "server", Segment: "1123456789abcdef", Server: "server"})
	p.send(t, &relaywire.Close{Invocation: "server", Segment: "1123456789abcdef"})
	if _, ok := p.next(t).(*relaywire.Closed); !ok {
		t.Fatal("server start counted")
	}
	p.send(t, &relaywire.Open{Invocation: "tool", Segment: "1123456789abcdef", Server: "server", Tool: true})
	select {
	case f, ok := <-p.frames:
		if ok {
			t.Fatalf("unexpected frame %T", f)
		}
	case <-time.After(time.Second):
		t.Fatal("stop seam did not fire")
	}
}

func TestRelayStopCountsSteeringCalls(t *testing.T) {
	c := pipeConfig("https://example.invalid")
	c.Seams = json.RawMessage(`{"relay-stop":"2"}`)
	p := startPipe(t, c)
	p.allowedError = "relay stop seam"
	p.next(t)
	p.open(t, &relaywire.Open{Invocation: "lifetime", Segment: "1123456789abcdef", Server: "lifetime", Lifetime: true})
	p.open(t, &relaywire.Open{Invocation: "first", Segment: "1123456789abcdef", Server: "lifetime", SteeringTool: true})
	p.send(t, &relaywire.Close{Invocation: "first", Segment: "1123456789abcdef"})
	if _, ok := p.next(t).(*relaywire.Closed); !ok {
		t.Fatal("first call did not close")
	}
	p.send(t, &relaywire.Open{Invocation: "second", Segment: "1123456789abcdef", Server: "lifetime", SteeringTool: true, Acknowledge: "second_ack"})
	if ack, ok := p.next(t).(*relaywire.EngineResult); !ok || ack.ID != "second_ack" || !ack.Handled {
		t.Fatal("triggering steering call was not acknowledged")
	}
	select {
	case f, ok := <-p.frames:
		if ok {
			t.Fatalf("unexpected frame after steering acknowledgement: %T", f)
		}
	case <-time.After(time.Second):
		t.Fatal("stop seam did not fire")
	}
}
