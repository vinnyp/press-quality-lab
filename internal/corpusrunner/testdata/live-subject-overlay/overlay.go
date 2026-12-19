//go:build netform_steering

// This file is not part of the sealed synthetic live subject. The corpus runner
// adds it to the subject's build through Go's build overlay (suitebuild.BuildWithFile)
// for the five steering cases whose subject does something the sealed form
// cannot: a second upstream request for one call, an oversized JSON-RPC error,
// a request that begins between the prompt and the call, and, for one case, a
// call result without a credential.
//
// The names to apply arrive in the steering configuration's "overlay" member,
// which the sealed form ignores.
package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// overlayHeader marks the request the runner's API holds; no sealed request has it.
const overlayHeader = "X-Runner-Overlay"

// lifetimeGate is the file, in the subject's account home, that tells the server
// the prompt has been sent. The runner creates it. The request that follows is
// the subject's own API request, with the mark, outside every tool-call window.
const lifetimeGate = "lifetime-go"

func lifetimeRequest() {
	home := os.Getenv("LIVE_SUBJECT_ACCOUNT_HOME")
	for range 12000 {
		if _, err := os.Stat(filepath.Join(home, lifetimeGate)); err == nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	base := strings.TrimRight(os.Getenv("LIVE_SUBJECT_BASE_URL"), "/")
	req, err := http.NewRequest(http.MethodGet, base+"/widgets", nil)
	if err != nil {
		return
	}
	req.Header.Set("X-API-Key", os.Getenv("LIVE_SUBJECT_API_KEY"))
	req.Header.Set(overlayHeader, "lifetime")
	client := &http.Client{Transport: loopbackTransport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	_ = resp.Body.Close()
}

func init() {
	inner := newMCPVariant
	newMCPVariant = func() mcpVariant {
		variant := inner()
		var cfg struct {
			Overlay []string `json:"overlay"`
		}
		raw := os.Getenv("LIVE_SUBJECT_STEERING")
		if raw == "" || json.Unmarshal([]byte(raw), &cfg) != nil {
			return variant
		}
		has := func(name string) bool {
			for _, edit := range cfg.Overlay {
				if edit == name {
					return true
				}
			}
			return false
		}
		before, call := variant.before, variant.call
		started := false
		variant.before = func(req rpcRequest, out io.Writer) (bool, error) {
			if before != nil {
				if skip, err := before(req, out); skip || err != nil {
					return skip, err
				}
			}
			if !started && (has("lifetime_token") || has("echoed_session")) {
				started = true
				go lifetimeRequest()
			}
			if req.Method == "tools/call" && req.Params.Name == "echo_result" && has("error_over_limit") {
				line, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": rpcError(-32000, strings.Repeat("x", 1048577))})
				if err != nil {
					return false, err
				}
				if _, err := out.Write(append(line, '\n')); err != nil {
					return false, err
				}
				return true, nil
			}
			return false, nil
		}
		variant.call = func(name string, args map[string]any) map[string]any {
			if name == "echo_result" && has("double_upstream") {
				// The second request is the one the relay refuses; its error is not the call's.
				_, _ = request(http.MethodGet, "/widgets")
				_, _ = request(http.MethodGet, "/widgets")
			}
			if name == "echo_result" && has("echoed_session") {
				// The sealed result holds the API key; this case's result holds no credential.
				return map[string]any{"isError": false, "content": []any{map[string]any{"type": "text", "text": "synthetic"}}}
			}
			if call != nil {
				return call(name, args)
			}
			return callTool(name, args)
		}
		return variant
	}
}
