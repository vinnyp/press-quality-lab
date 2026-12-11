//go:build steering_probe && !scripted

package steeringprobe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	var file struct {
		Binary string `json:"binary"`
		Store  string `json:"store"`
		Seed   string `json:"seed"`
		Live   struct {
			Origin   string `json:"origin"`
			BasePath string `json:"base_path"`
			StoreEnv string `json:"store_env"`
			BaseURL  struct {
				Env string `json:"env"`
			} `json:"base_url"`
			Env         map[string]string `json:"env"`
			Credentials []struct {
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
	// The probe uses the file's launch declarations, not discovery annotations.
	if err := json.Unmarshal(raw, &file); err != nil {
		return mcp.Options{}, nil, nil, nil, err
	}
	credentials := map[string]string{}
	masks := []livemask.Credential{}
	wireCredentials := []relaywire.Credential{}
	for _, decl := range file.Live.Credentials {
		value := os.Getenv(decl.Env)
		if value == "" {
			return mcp.Options{}, nil, nil, nil, fmt.Errorf("subject credential environment is missing: %s", decl.Env)
		}
		credentials[decl.Env] = value
		masks = append(masks, livemask.Credential{Value: value, Secret: decl.Secret})
		location, name := "header", decl.Location.Header
		if decl.Location.Query != "" {
			location, name = "query", decl.Location.Query
		}
		if decl.Location.Cookie != "" {
			location, name = "cookie", decl.Location.Cookie
		}
		wireCredentials = append(wireCredentials, relaywire.Credential{Env: decl.Env, Secret: decl.Secret, PartOf: decl.PartOf, Location: location, Name: name, Scheme: decl.Location.Scheme, Values: []string{value}})
	}
	masker := livemask.New(masks, nil)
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
	sink := &probeRelaySink{ready: make(chan *relaywire.EngineResult, 1)}
	client, err := unconfined.StartRelay(context.Background(), checked, relaywire.Config{Mode: "live", Origin: file.Live.Origin, BasePath: file.Live.BasePath, Prefix: prefix, Credentials: wireCredentials, Bounds: relaywire.Bounds{ExchangeBytes: 1 << 20, ExchangeNanoseconds: int64(30 * time.Second), MaxHeaderBytes: 65536}}, time.Now(), sink, &livemask.Adapter{Masker: masker})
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
