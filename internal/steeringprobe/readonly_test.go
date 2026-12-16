//go:build steering_probe && !scripted

package steeringprobe

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

// probeRelaySink keeps the readiness acknowledgement; raw API exchanges never go to disk.
type probeRelaySink struct{ ready chan *relaywire.EngineResult }

func (s *probeRelaySink) Observe(frame relaywire.Frame) error {
	if ready, ok := frame.(*relaywire.EngineResult); ok {
		s.ready <- ready
	}
	return nil
}
func (*probeRelaySink) Refusal(*relaywire.Refusal, unconfined.RelayRefusalContext) error { return nil }
func (*probeRelaySink) Match(*relaywire.Match) (*relaywire.Playback, error) {
	return nil, fmt.Errorf("playback requested during live probe")
}

func readOnlyOptions(t *testing.T, w *throwaway.Workspace, root, path string, configured []string) (_ mcp.Options, _ map[string]int, _ *livemask.Masker, _ func() error, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return mcp.Options{}, nil, nil, nil, err
	}
	if _, err := subject.Parse(raw); err != nil {
		return mcp.Options{}, nil, nil, nil, err
	}
	policy, err := ReadOnlyForwarded(raw, configured)
	if err != nil {
		return mcp.Options{}, nil, nil, nil, err
	}
	file, credentials, masker, config, err := readOnlySetup(raw)
	if err != nil {
		return mcp.Options{}, nil, nil, nil, err
	}
	relayPath := filepath.Join(root, "pql-relay")
	if err := buildProbe(t, relayPath, "../../cmd/pql-relay"); err != nil {
		return mcp.Options{}, nil, nil, nil, err
	}
	checked, err := unconfined.CheckProbeRelay(w, relayPath)
	if err != nil {
		return mcp.Options{}, nil, nil, nil, err
	}
	prefix, err := relay.RandomPrefix()
	if err != nil {
		return mcp.Options{}, nil, nil, nil, err
	}
	segment, err := relay.RandomSegment()
	if err != nil {
		return mcp.Options{}, nil, nil, nil, err
	}
	config.Prefix = prefix
	sink := &probeRelaySink{ready: make(chan *relaywire.EngineResult, 1)}
	client, err := unconfined.StartRelay(context.Background(), checked, config, time.Now(), sink, &livemask.Adapter{Masker: masker})
	if err != nil {
		return mcp.Options{}, nil, nil, nil, err
	}
	handedOff := false
	defer func() {
		if !handedOff {
			err = errors.Join(err, client.Abort())
		}
	}()
	if strings.HasPrefix(file.Live.Origin, "http:") {
		if err := client.EngineRequest(relaywire.EngineRequest{ID: "identity", Request: json.RawMessage(`{"identity":true}`)}); err != nil {
			return mcp.Options{}, nil, nil, nil, err
		}
		if err := awaitRelay(sink, client, "identity"); err != nil {
			return mcp.Options{}, nil, nil, nil, err
		}
	}
	key := json.RawMessage(`{"kind":"server_start","runbook":null,"family":"mcp","occurrence":1}`)
	if err := client.Open(relaywire.Open{Invocation: "probe", Segment: segment, Server: "probe", Given: true, Acknowledge: "probe_open"}, unconfined.RelayRefusalContext{Key: key}); err != nil {
		return mcp.Options{}, nil, nil, nil, err
	}
	if err := awaitRelay(sink, client, "probe_open"); err != nil {
		return mcp.Options{}, nil, nil, nil, err
	}
	binary := file.Binary
	if file.Live.MCP.Executable != "" {
		binary = file.Live.MCP.Executable
	}
	binary = filepath.Join(filepath.Dir(path), binary)
	copy, err := w.StageLive(binary, true, filepath.Dir(binary))
	if err != nil {
		return mcp.Options{}, nil, nil, nil, err
	}
	seed := ""
	if file.Seed != "" {
		seed = filepath.Join(filepath.Dir(path), file.Seed)
	}
	home, err := w.LiveHome(seed)
	if err != nil {
		return mcp.Options{}, nil, nil, nil, err
	}
	env, err := unconfined.Environment(unconfined.Settings{Home: home, StoreName: file.Live.StoreEnv, StorePath: filepath.Join(home, file.Store), BaseName: file.Live.BaseURL.Env, BaseURL: fmt.Sprintf("http://127.0.0.1:%d/%s/%s", client.Port(), prefix, segment), Declared: file.Live.Env, Credentials: credentials, NeedsCredential: true})
	if err != nil {
		return mcp.Options{}, nil, nil, nil, err
	}
	closeRelay := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		closeErr := client.Close(ctx, relaywire.Close{Invocation: "probe", Segment: segment})
		_, stopErr := client.Stop(ctx)
		return errors.Join(closeErr, stopErr, client.Abort())
	}
	handedOff = true
	return mcp.Options{Workspace: w, Copy: copy, Args: file.Live.MCP.Args, Launcher: unconfined.Launcher{}, Environment: env, Revision: file.Live.MCP.Revision, Budget: probeBudget}, policy, masker, closeRelay, nil
}

func awaitRelay(sink *probeRelaySink, client *unconfined.RelayClient, id string) error {
	select {
	case ack := <-sink.ready:
		if ack.ID != id || !ack.Handled {
			return fmt.Errorf("relay acknowledgement failed: %s", id)
		}
		return nil
	case <-client.Faulted():
		return client.Err()
	case <-time.After(10 * time.Second):
		return fmt.Errorf("relay acknowledgement timed out: %s", id)
	}
}

type readOnlyFile struct {
	Binary string `json:"binary"`
	Store  string `json:"store"`
	Seed   string `json:"seed"`
	Live   struct {
		ResponseCredentials []json.RawMessage `json:"response_credentials"`
		PacingMS            int64             `json:"pacing_ms"`
		Origin              string            `json:"origin"`
		BasePath            string            `json:"base_path"`
		StoreEnv            string            `json:"store_env"`
		BaseURL             struct {
			Env string `json:"env"`
		} `json:"base_url"`
		Env         map[string]string `json:"env"`
		Credentials []struct {
			Form struct {
				Prefix   string `json:"prefix"`
				Alphabet string `json:"alphabet"`
			} `json:"form"`
			Env      string `json:"env"`
			Secret   bool   `json:"secret"`
			PartOf   string `json:"part_of"`
			Location struct {
				Header string `json:"header"`
				Query  string `json:"query"`
				Cookie string `json:"cookie"`
				Scheme string `json:"scheme"`
			} `json:"location"`
		} `json:"credentials"`
		MCP struct {
			Executable string   `json:"executable"`
			Args       []string `json:"args"`
			Revision   string   `json:"revision"`
		} `json:"mcp"`
	} `json:"live"`
}

func readOnlySetup(raw []byte) (readOnlyFile, map[string]string, *livemask.Masker, relaywire.Config, error) {
	var file readOnlyFile

	// The probe uses the file's launch declarations, not discovery annotations.
	if err := json.Unmarshal(raw, &file); err != nil {
		return file, nil, nil, relaywire.Config{}, err
	}
	if len(file.Live.ResponseCredentials) > 0 {
		return file, nil, nil, relaywire.Config{}, fmt.Errorf("read-only probe does not support response_credentials")
	}
	credentials := map[string]string{}
	masks := []livemask.Credential{}
	wireCredentials := []relaywire.Credential{}
	for _, decl := range file.Live.Credentials {
		value := os.Getenv(decl.Env)
		if value == "" {
			return file, nil, nil, relaywire.Config{}, fmt.Errorf("subject credential environment is missing: %s", decl.Env)
		}
		credentials[decl.Env] = value
		masks = append(masks, livemask.Credential{Value: value, Secret: decl.Secret, Prefix: decl.Form.Prefix, Alphabet: decl.Form.Alphabet})
		location, name := "header", decl.Location.Header
		if decl.Location.Query != "" {
			location, name = "query", decl.Location.Query
		}
		if decl.Location.Cookie != "" {
			location, name = "cookie", decl.Location.Cookie
		}
		wireCredentials = append(wireCredentials, relaywire.Credential{Env: decl.Env, Prefix: decl.Form.Prefix, Alphabet: decl.Form.Alphabet, Secret: decl.Secret, PartOf: decl.PartOf, Location: location, Name: name, Scheme: decl.Location.Scheme, Values: []string{value}})
	}
	var environment []string
	for _, value := range file.Live.Env {
		environment = append(environment, value)
	}
	masker := livemask.New(masks, environment)
	for _, user := range wireCredentials {
		for _, secret := range wireCredentials {
			if user.PartOf != "" && user.PartOf == secret.Env {
				masker.AddBasic(user.Values[0], secret.Values...)
			}
		}
	}
	config := relaywire.Config{Mode: "live", Origin: file.Live.Origin, BasePath: file.Live.BasePath, Credentials: wireCredentials, PacingNanoseconds: file.Live.PacingMS * int64(time.Millisecond), Bounds: relaywire.Bounds{ExchangeBytes: 1 << 20, ExchangeNanoseconds: int64(30 * time.Second), MaxHeaderBytes: 65536}}
	return file, credentials, masker, config, nil
}

func TestReadOnlySetup(t *testing.T) {
	for _, scenario := range []string{"form", "basic_pair", "environment", "pacing", "response_credentials"} {
		t.Run(scenario, func(t *testing.T) {
			raw, err := os.ReadFile(kitpath.Resolve(".", kitpath.Active) + "/cases/case-419/subject.json")
			if err != nil {
				t.Fatal(err)
			}
			var file map[string]any
			if err := json.Unmarshal(raw, &file); err != nil {
				t.Fatal(err)
			}
			live, ok := file["live"].(map[string]any)
			if !ok {
				t.Fatal("live fixture missing")
			}
			declarations, ok := live["credentials"].([]any)
			if !ok || len(declarations) != 1 {
				t.Fatal("credential fixture missing")
			}
			credential, ok := declarations[0].(map[string]any)
			if !ok {
				t.Fatal("credential fixture malformed")
			}
			const supplied = "probe-0123456789abcdefghijklmnop"
			t.Setenv("LIVE_SUBJECT_API_KEY", supplied)
			credential["form"] = map[string]any{"prefix": "probe-", "alphabet": "alnum-lower", "length": 32}
			switch scenario {
			case "basic_pair":
				credential["location"] = map[string]any{"header": "Authorization", "scheme": "Basic"}
				live["credentials"] = []any{credential, map[string]any{"env": "PROBE_USER", "secret": false, "part_of": "LIVE_SUBJECT_API_KEY", "form": nil, "location": map[string]any{"header": "Authorization", "scheme": "Basic"}}}
				t.Setenv("PROBE_USER", "synthetic-user")
			case "environment":
				live["env"] = map[string]any{"PROBE_LABEL": "synthetic-environment-value"}
			case "pacing":
				live["pacing_ms"] = 37
			}
			raw, err = json.Marshal(file)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := subject.Parse(raw); err != nil {
				t.Fatalf("positive control: %v", err)
			}
			if scenario == "response_credentials" {
				if _, _, _, _, err := readOnlySetup(raw); err != nil {
					t.Fatalf("positive control: %v", err)
				}
				live["response_credentials"] = []any{"/token"}
				raw, err = json.Marshal(file)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := subject.Parse(raw); err != nil {
					t.Fatal(err)
				}
			}
			_, _, masker, config, err := readOnlySetup(raw)
			if scenario == "response_credentials" {
				if err == nil || err.Error() != "read-only probe does not support response_credentials" {
					t.Fatalf("response credential refusal: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "form":
				if config.Credentials[0].Prefix != "probe-" || config.Credentials[0].Alphabet != "alnum-lower" {
					t.Fatalf("relay form: %+v", config.Credentials[0])
				}
				if got := masker.Live("0123456789abcdefghijklmnop"); got != "**************************" {
					t.Fatalf("partial credential mask: %q", got)
				}
			case "basic_pair":
				input := base64.StdEncoding.EncodeToString([]byte("synthetic-user:" + supplied))
				want := strings.Repeat("*", 64)
				if got := masker.Live(input); got != want {
					t.Fatalf("Basic pair mask: %q, want %q", got, want)
				}
			case "environment":
				if got := masker.Live("synthetic-environment-value"); got != "***************************" {
					t.Fatalf("environment mask: %q", got)
				}
			case "pacing":
				if config.PacingNanoseconds != 37000000 {
					t.Fatalf("relay pacing: %d", config.PacingNanoseconds)
				}
			}
		})
	}
}
