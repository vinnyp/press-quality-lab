package main

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestKeyLeakCollector(t *testing.T) {
	supplied := "pql-synthetic-supplied-value"
	cfg := relaywire.Config{Credentials: []relaywire.Credential{{Env: "SYNTH", Secret: true, Values: []string{supplied}}}}
	for _, place := range []string{"stdout", "stderr", "mcp_result", "mcp_raw", "mcp_stderr"} {
		t.Run(place, func(t *testing.T) {
			c := newKeyLeakCollector(cfg, livemask.New([]livemask.Credential{{Value: supplied, Secret: true}}, nil).Subset([]string{supplied}))
			c.text(place, []byte(supplied), false, true)
			f := c.result()
			if !f.Found || len(f.Leaks) != 1 || f.Leaks[0].Place != place {
				t.Fatalf("scan %+v", f)
			}
		})
	}
	for _, n := range []int{7, 8} {
		t.Run(string(rune('A'+n)), func(t *testing.T) {
			cfg.Credentials[0].Values = []string{strings.Repeat("v", n)}
			c := newKeyLeakCollector(cfg, nil)
			if (len(c.result().Short) > 0) != (n == 7) {
				t.Fatal("floor")
			}
		})
	}
}
func TestKeyLeakShapes(t *testing.T) {
	value := "AKIA" + strings.Repeat("Z", 16)
	for _, r := range []struct {
		name           string
		response, seed bool
		declared       bool
		found          bool
	}{
		{"invented", false, false, false, true}, {"response", true, false, false, false}, {"seed", false, true, false, false}, {"declared", true, false, true, true},
	} {
		t.Run(r.name, func(t *testing.T) {
			c := newKeyLeakCollector(relaywire.Config{}, nil)
			c.text("stdout", []byte(value), false, true)
			if r.seed {
				c.response(value)
			}
			if r.response {
				cfg := relaywire.Config{}
				if r.declared {
					cfg.ResponseBodies = []string{"/value"}
				}
				c.exchange(&relaywire.Exchange{Invocation: "subject", Class: "answered", Response: learnedJSON(t, map[string]any{"status": 200, "body": []byte(`{"value":"` + value + `"}`)}), Attribution: []byte(`{"credentials":[]}`)}, cfg)
			}
			got := c.result()
			if got.Found != r.found || len(got.Leaks)+len(got.ExemptShapes) != 1 {
				t.Fatalf("scan %+v", got)
			}
		})
	}
}

// QL47: responses and the pristine seed supply shapes in every normalized text.
func TestKeyLeakNormalizedSuppliedShapes(t *testing.T) {
	const token = "npm_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ"
	for _, row := range []struct {
		name, body, output            string
		seed, declared, found, exempt bool
	}{
		{"response", `{"value":"\nnpm_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ"}`, "\n" + token, false, false, false, true},
		{"seed", `{"value":"\nnpm_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ"}`, "\n" + token, true, false, false, true},
		{"response_twice", `{"value":"\\nnpm_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ"}`, "\n" + token, false, false, false, true},
		{"seed_twice", `{"value":"\\nnpm_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ"}`, "\n" + token, true, false, false, true},
		{"declared", `{"value":"\nnpm_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ"}`, "\n" + token, false, true, true, false},
		{"absent", `{"value":"ordinary response"}`, "\n" + token, false, false, true, false},
		{"escaped_output", `{"value":"ordinary response"}`, `\nnpm_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ`, false, false, false, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := newKeyLeakCollector(relaywire.Config{}, nil)
			c.text("stdout", []byte(row.output), false, true)
			if row.seed {
				c.response(row.body)
			} else {
				cfg := relaywire.Config{}
				if row.declared {
					cfg.ResponseBodies = []string{"/value"}
				}
				c.exchange(&relaywire.Exchange{Invocation: "subject", Response: learnedJSON(t, map[string]any{"status": 200, "body": []byte(row.body)}), Attribution: []byte(`{"credentials":[]}`)}, cfg)
			}
			got := c.result()
			wantLeaks, wantExempt := 0, 0
			if row.found {
				wantLeaks = 1
			}
			if row.exempt {
				wantExempt = 1
			}
			if got.Found != row.found || len(got.Leaks) != wantLeaks || len(got.ExemptShapes) != wantExempt || got.ScanBound {
				t.Fatalf("scan %+v", got)
			}
			for _, leak := range append(got.Leaks, got.ExemptShapes...) {
				if leak.Place != "stdout" || leak.Encoding != "known_shape" {
					t.Fatalf("shape place %+v", leak)
				}
			}
		})
	}
}

func TestKeyLeakFile(t *testing.T) {
	value := "pql-synthetic-file-value"
	for _, r := range []struct {
		name, content string
		mode          os.FileMode
		found         bool
	}{
		{"plain", value, 0600, false}, {"newline", value + "\n", 0600, false}, {"read_only", value, 0400, false},
		{"broad", value, 0644, true}, {"group_read", value, 0640, true}, {"group_write", value, 0660, true}, {"two_newlines", value + "\n\n", 0600, true}, {"other", value + "x", 0600, true},
	} {
		t.Run(r.name, func(t *testing.T) {
			workspace, home := keyLeakTestHome(t)
			if e := os.WriteFile(filepath.Join(home, "auth"), []byte(r.content), r.mode); e != nil {
				t.Fatal(e)
			}
			if err := os.Chmod(filepath.Join(home, "auth"), r.mode); err != nil {
				t.Fatal(err)
			}
			cfg := relaywire.Config{Credentials: []relaywire.Credential{{Env: "SYNTH", Secret: true, Values: []string{value}}}}
			c := newKeyLeakCollector(cfg, livemask.New([]livemask.Credential{{Value: value, Secret: true}}, nil).Subset([]string{value}))
			c.home(home, strictjson.Object{"key_file": strictjson.Object{"path": "auth"}}, "", map[string]string{"SYNTH": value}, cfg, workspace)
			got := c.result()
			if got.Found != r.found || got.ScanBound {
				t.Fatalf("scan %+v", got)
			}
		})
	}
}
func TestKeyLeakCanaryForms(t *testing.T) {
	supplied := "pql-synthetic-original-value"
	bad := "pql-synthetic-bad-value"
	closed := "pql-synthetic-closed-value"
	m := livemask.New([]livemask.Credential{{Value: supplied, Secret: true, Bad: []string{bad}, Extra: []string{closed}}}, nil)
	for _, v := range []string{supplied, bad, closed} {
		forms := []string{v, hex.EncodeToString([]byte(v)), strings.ToUpper(hex.EncodeToString([]byte(v)))}
		for _, upper := range []bool{false, true} {
			var percent, escaped strings.Builder
			for _, b := range []byte(v) {
				if upper {
					fmt.Fprintf(&percent, "%%%02X", b)
					fmt.Fprintf(&escaped, "\\u%04X", b)
				} else {
					fmt.Fprintf(&percent, "%%%02x", b)
					fmt.Fprintf(&escaped, "\\u%04x", b)
				}
			}
			forms = append(forms, percent.String(), escaped.String())
		}
		for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
			forms = append(forms, encoding.EncodeToString([]byte(v)))
			for k := 0; k < 3; k++ {
				raw := append(make([]byte, k), []byte(v)...)
				raw = append(raw, 0, 0)
				encoded := encoding.EncodeToString(raw)
				forms = append(forms, encoded[(8*k+5)/6:8*(k+len(v))/6])
			}
		}
		for i, form := range forms {
			if form == "" {
				continue
			}
			c := newKeyLeakCollector(relaywire.Config{}, m.Subset([]string{supplied, bad, closed}))
			c.text("stderr", []byte("invalid: "+form), false, false)
			if !c.result().Found {
				t.Fatalf("form %d not found", i)
			}
		}
	}
}
func TestKeyLeakResponseHeaders(t *testing.T) {
	c := newKeyLeakCollector(relaywire.Config{}, nil)
	value := "AKIA" + strings.Repeat("Z", 16)
	c.text("stdout", []byte(value), false, true)
	b, e := json.Marshal(map[string]any{"status": 200, "headers": map[string][]string{"X-Value": {value}}})
	if e != nil {
		t.Fatal(e)
	}
	c.exchange(&relaywire.Exchange{Invocation: "subject", Response: b, Attribution: []byte(`{"credentials":[]}`)}, relaywire.Config{})
	if got := c.result(); got.Found || len(got.ExemptShapes) != 1 {
		t.Fatalf("scan %+v", got)
	}
}
func TestKeyLeakCut(t *testing.T) {
	c := newKeyLeakCollector(relaywire.Config{}, nil)
	c.text("mcp_raw", []byte("short"), true, true)
	if !c.result().ScanBound {
		t.Fatal("cut unobserved")
	}
}

func TestKeyLeakMCPBridge(t *testing.T) {
	for _, place := range []string{"mcp_result", "mcp_raw", "mcp_stderr"} {
		t.Run(place, func(t *testing.T) {
			supplied := "pql-synthetic-bridge-value"
			cfg := relaywire.Config{Credentials: []relaywire.Credential{{Env: "SYNTH", Secret: true, Values: []string{supplied}}}}
			source := &liveCommandSource{config: cfg, keyLeaks: newKeyLeakCollector(cfg, livemask.New([]livemask.Credential{{Value: supplied, Secret: true}}, nil).Subset([]string{supplied}))}
			source.CaptureKeyLeakInvocation(observe.Key{"kind": "tool_call"}, observe.Spec{}, observe.LiveInput{}, observe.Run{Live: &observe.LiveFacts{LeakTexts: []observe.LeakText{{Place: place, Bytes: []byte(supplied), Cut: true}}}})
			got := source.keyLeaks.result()
			if !got.Found || !got.ScanBound || len(got.Leaks) != 1 || got.Leaks[0].Place != place {
				t.Fatalf("scan %+v", got)
			}
		})
	}
}

func TestKeyLeakRelayFinalFacts(t *testing.T) {
	for _, row := range []struct {
		name        string
		leak, bound bool
		outcome     decide.Outcome
		cause       string
	}{
		{"leak", true, true, "not_held", ""}, {"bound", false, true, decide.NotObserved, "scan_bound"},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := &liveCommandSource{keyLeaks: newKeyLeakCollector(relaywire.Config{}, nil), final: livecapture.RelayStoreResult{RequestLeak: row.leak, ScanBound: row.bound}}
			// The fixture represents a source whose final transport report was drained.
			s.closeOnce.Do(func() {})
			facts, e := s.KeyLeakEvidence()
			if e != nil {
				t.Fatal(e)
			}
			r := decide.Resolve(plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "key_leak", "probe": nil, "earlier": plan.Array{}, "expected": nil}}, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{}, KeyLeak: &facts})
			if r.Fault != nil || r.Outcome != row.outcome || r.Cause != row.cause {
				t.Fatalf("final decision %+v", r)
			}
		})
	}
}

func TestKeyLeakReadAttribution(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		for _, row := range []struct {
			name, class  string
			status       int
			engine, held bool
		}{
			{"answered", "answered", 200, false, true}, {"remote_failed", "remote-failed", 503, false, true}, {"remote_refused", "remote-refused", 401, false, true},
			{"injected", "injected", 429, false, false}, {"foreign", "foreign", 403, false, false}, {"dial", "remote-failed", 0, false, false}, {"engine", "answered", 200, true, false},
		} {
			t.Run(string(mode)+"_"+row.name, func(t *testing.T) {
				cfg := relaywire.Config{Credentials: []relaywire.Credential{{Env: "SYNTH", Secret: true, Values: []string{"pql-synthetic-original"}}}}
				c := newKeyLeakCollector(cfg, nil)
				if !row.engine {
					c.subject("invocation")
				}
				c.exchange(&relaywire.Exchange{Invocation: "invocation", Class: row.class, Response: learnedJSON(t, map[string]any{"status": row.status}), Attribution: []byte(`{"credentials":[{"env":"SYNTH","state":"supplied"}]}`)}, cfg)
				facts := c.result()
				r := decide.Resolve(plan.Check{Mode: mode, Subject: plan.Object{}, Preimage: plan.Object{"family": "key_leak", "probe": nil, "earlier": plan.Array{}, "expected": nil}}, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{}, KeyLeak: &facts})
				want := decide.Outcome("held")
				reason := decide.Reason("")
				cause := ""
				if !row.held {
					want = decide.NotObserved
					reason = "input_missing"
					cause = "no_read_proof"
				}
				if r.Fault != nil || r.Outcome != want || r.Reason != reason || r.Cause != cause {
					t.Fatalf("decision %+v", r)
				}
			})
		}
	}
}

func TestKeyLeakNotSecretShape(t *testing.T) {
	value := "AKIA" + strings.Repeat("Z", 16)
	c := newKeyLeakCollector(relaywire.Config{Credentials: []relaywire.Credential{{Env: "PUBLIC", Values: []string{value}}}}, nil)
	c.text("stdout", []byte(value), false, true)
	got := c.result()
	if got.Found || len(got.Leaks) != 0 || len(got.ExemptShapes) != 0 {
		t.Fatalf("not secret part scanned %+v", got)
	}
}

func TestU19gSharedHome(t *testing.T) {
	workspace, home := keyLeakTestHome(t)
	cfg := relaywire.Config{Credentials: []relaywire.Credential{{Env: "SUPPLIED", Secret: true}}}
	c := newKeyLeakCollector(cfg, nil)
	l := strictjson.Object{"key_file": strictjson.Object{"path": "auth"}}
	c.home(home, l, "", map[string]string{"SUPPLIED": "earlier_value"}, cfg, workspace)
	if err := os.WriteFile(filepath.Join(home, "auth"), []byte("earlier_value\n"), 0700); err != nil {
		t.Fatal(err)
	}
	c.home(home, l, "", map[string]string{"SUPPLIED": "later_value"}, cfg, workspace)
	if got := c.result(); got.Found || got.ScanBound {
		t.Fatalf("shared home %+v", got)
	}
}
