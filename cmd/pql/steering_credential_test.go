package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"net"
	"testing"
)

func TestSteeringRelayClaudeCredential(t *testing.T) {
	const value = "synthetic-Claude-credential"
	matcher := livemask.New([]livemask.Credential{{Value: value, Secret: true}}, nil)
	for _, row := range []struct {
		name              string
		request, response json.RawMessage
		want              bool
	}{
		{"clean", json.RawMessage(`{"headers":{"X-Test":["clean"]},"body":""}`), nil, false},
		{"request_header", json.RawMessage(`{"headers":{"X-Test":["synthetic-Claude-credential"]},"body":""}`), nil, true},
		{"response_header", nil, json.RawMessage(`{"headers":{"X-Test":["synthetic-Claude-credential"]},"body":""}`), true},
		{"escaped_header", nil, json.RawMessage(`{"headers":{"X-Test":["synthetic\u002dClaude-credential"]},"body":""}`), true},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := steeringExchangeCredential([]relaywire.Exchange{{Request: row.request, Response: row.response}}, matcher.ContainsCredential)
			if err != nil || got != row.want {
				t.Fatalf("Claude credential scan = %v, %v; want %v", got, err, row.want)
			}
		})
	}
	body, err := json.Marshal(struct{ Body []byte }{[]byte("prefix " + base64.StdEncoding.EncodeToString([]byte(value)) + " suffix")})
	if err != nil {
		t.Fatal(err)
	}
	for _, request := range []bool{false, true} {
		x := relaywire.Exchange{Response: body}
		if request {
			x.Request, x.Response = body, nil
		}
		got, err := steeringExchangeCredential([]relaywire.Exchange{x}, matcher.ContainsCredential)
		if err != nil || !got {
			t.Fatalf("decoded body credential scan = %v, %v; request=%v", got, err, request)
		}
	}
}

func TestSteeringRelayNumericCredential(t *testing.T) {
	matcher := livemask.New([]livemask.Credential{{Value: "200", Secret: true}}, nil)
	for _, row := range []struct {
		name     string
		response json.RawMessage
		want     bool
	}{
		{"different_status", json.RawMessage(`{"status":204,"headers":{},"body":""}`), false},
		{"credential_in_status", json.RawMessage(`{"status":200,"headers":{},"body":""}`), true},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := steeringExchangeCredential([]relaywire.Exchange{{Response: row.response}}, matcher.ContainsCredential)
			if err != nil || got != row.want {
				t.Fatalf("numeric exchange credential = %v, %v; want %v", got, err, row.want)
			}
		})
	}
}

func TestSteeringRefusedCredentialScan(t *testing.T) {
	for _, row := range []struct {
		name, record string
		want         bool
	}{
		{"clean", `{"request":{"body":"","headers":{"X-Test":["clean"]}}}`, false},
		{"escaped_header", `{"request":{"body":"","headers":{"X-Test":["synthetic\u002dClaude-credential"]}}}`, true},
		{"body", `{"request":{"body":"c3ludGhldGljLUNsYXVkZS1jcmVkZW50aWFs"}}`, true},
		{"raw_headers", `{"raw_headers":"c3ludGhldGljLUNsYXVkZS1jcmVkZW50aWFs","request":{}}`, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			seen, err := steeringReportCredential(nil, []relaywire.Refusal{{Record: json.RawMessage(row.record)}}, func(s string) bool { return s == "synthetic-Claude-credential" })
			if err != nil || seen != row.want {
				t.Fatalf("refused request scan=%v error=%v want=%v", seen, err, row.want)
			}
		})
	}
}
func TestSteeringScanEngineFault(t *testing.T) {
	_, err := steeringReportCredential([]relaywire.Exchange{{Request: json.RawMessage(`{"body":false}`)}}, nil, func(string) bool { return false })
	var engine *steeringEngineFault
	if !errors.As(err, &engine) {
		t.Fatalf("undecodable exchange is not an engine fault: %v", err)
	}
}
func TestSteeringCloseKeepsRealError(t *testing.T) {
	fault := errors.New("listener close failed")
	for _, row := range []struct {
		name string
		err  error
		want bool
	}{
		{"closed", fmt.Errorf("connection: %w", net.ErrClosed), false},
		{"real", fault, true},
		{"joined", errors.Join(fault, net.ErrClosed), true},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := steeringCloseErrors(row.err, net.ErrClosed)
			if errors.Is(got, fault) != row.want || errors.Is(got, net.ErrClosed) {
				t.Fatalf("close filtering = %v; keep real=%v", got, row.want)
			}
		})
	}
}

func TestSteeringScanFaultSurvivesRelayCleanup(t *testing.T) {
	relayFault := errors.New("synthetic relay fault")
	_, scanErr := steeringReportCredential([]relaywire.Exchange{{Request: json.RawMessage(`{"body":false}`)}}, nil, func(string) bool { return false })
	err := steeringRelayCloseError(errors.Join(scanErr, relayFault), relayFault)
	var engine *steeringEngineFault
	if !errors.As(err, &engine) || !errors.Is(err, scanErr) || errors.Is(err, relayFault) {
		t.Fatalf("relay cleanup consumed engine scan fault: %v", err)
	}
}
