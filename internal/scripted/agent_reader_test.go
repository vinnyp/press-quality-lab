//go:build scripted || necessity_test

package scripted

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestAgentScriptExamples(t *testing.T) {
	const root = "../../" + kitpath.Steering + "/examples"
	b, err := os.ReadFile(filepath.Join(root, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var index map[string]struct {
		Schema string `json:"schema"`
		Reason struct {
			Keyword  string `json:"keyword"`
			Path     []any  `json:"path"`
			Semantic string `json:"semantic"`
		} `json:"reason"`
		Context map[string]json.RawMessage `json:"context"`
	}
	if err := json.Unmarshal(b, &index); err != nil {
		t.Fatal(err)
	}
	var names []string
	for name, row := range index {
		if row.Schema == "agent-script" || row.Schema == "script-launch" || row.Schema == "script-call" || row.Schema == "script-message" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		row := index[name]
		t.Run(strings.NewReplacer("/", "_", "-", "_", ".", "_").Replace(name), func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join(root, name))
			if err != nil {
				t.Fatal(err)
			}
			size := len(b)
			if raw := row.Context["file_bytes"]; raw != nil {
				if err := json.Unmarshal(raw, &size); err != nil {
					t.Fatal(err)
				}
			}
			_, err = readAgentValue(b, row.Schema, size)
			if !strings.HasPrefix(name, "invalid/") {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var problem *ScriptError
			if !errors.As(err, &problem) {
				t.Fatalf("expected stated refusal, got %v", err)
			}
			if row.Reason.Semantic != "" {
				if problem.Semantic != row.Reason.Semantic {
					t.Fatalf("got %+v want %s", problem, row.Reason.Semantic)
				}
			} else if problem.Keyword != row.Reason.Keyword || !reflect.DeepEqual(problem.Path, row.Reason.Path) {
				t.Fatalf("got %+v want %s at %v", problem, row.Reason.Keyword, row.Reason.Path)
			}
		})
	}
}

const readerControlScript = `{"script_version":"1.0","model":"model-a","sampling":null,"launches":[{"prompt":"find","launch":"ok","session":null,"served_models":["model-a"],"messages":[{"model":null,"calls":[{"name":"echo","arguments":{}}],"rejected":[],"unsent":[],"omitted":[]}],"end":"result","cost":"0.1","evidence":null}]}`

func TestAgentReaderExactMembers(t *testing.T) {
	if _, err := ReadAgentScriptBytes([]byte(readerControlScript)); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ name, old, replacement string }{
		{"RootEmpty", `"script_version":"1.0"`, `"script_version":"1.0","":null`},
		{"RootJoined", `"model":"model-a"`, `"model":"model-a","model sampling":null`},
		{"LaunchJoined", `"prompt":"find"`, `"prompt":"find","prompt launch":null`},
		{"MessageJoined", `"model":null`, `"model":null,"model calls":null`},
		{"CallJoined", `"name":"echo"`, `"name":"echo","name arguments":null`},
	} {
		t.Run(row.name, func(t *testing.T) {
			raw := strings.Replace(readerControlScript, row.old, row.replacement, 1)
			_, err := ReadAgentScriptBytes([]byte(raw))
			var fault *ScriptError
			if !errors.As(err, &fault) || fault.Keyword != "additionalProperties" {
				t.Fatalf("unknown member accepted or wrong refusal: %v", err)
			}
		})
	}
}

func TestAgentAcceptsValidatedScript(t *testing.T) {
	// This file is below 4 MiB; marshaling it with HTML escapes would exceed
	// that bound. The bound applies to the input file, not to an internal copy.
	raw := strings.Replace(readerControlScript, `"arguments":{}`, `"arguments":{"text":"`+strings.Repeat("<", 700000)+`"}`, 1)
	raw = strings.Replace(raw, `"sampling":null`, `"sampling":{ "temperature" : 0.25 }`, 1)
	script, err := ReadAgentScriptBytes([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	a, err := NewAgent(script)
	if err != nil {
		t.Fatalf("valid input rejected by constructor: %v", err)
	}
	if string(a.script.Sampling) != `{ "temperature" : 0.25 }` {
		t.Fatalf("sampling changed: %s", a.script.Sampling)
	}
}

func TestAgentLaunchCost(t *testing.T) {
	for _, kind := range []string{"exit", "no_hello", "wrong_prompt", "exhausted"} {
		t.Run(kind, func(t *testing.T) {
			script, err := ReadAgentScriptBytes([]byte(readerControlScript))
			if err != nil {
				t.Fatal(err)
			}
			if kind == "exit" || kind == "no_hello" || kind == "exhausted" {
				script.Launches[0].Launch = kind
				if kind == "exhausted" {
					script.Launches[0].Launch = "exit"
				}
				script.Launches[0].Messages = []ScriptMessage{}
				script.Launches[0].End = nil
			}
			a, err := NewAgent(script)
			if err != nil {
				t.Fatal(err)
			}
			prompt := "find"
			if kind == "wrong_prompt" {
				prompt = "other"
			}
			if kind == "exhausted" {
				_, firstErr := a.Launch(context.Background(), agent.LaunchOptions{Launch: 1, Prompt: prompt})
				var first *agent.LaunchFailure
				if !errors.As(firstErr, &first) || first.Cost == nil || *first.Cost != "0.1" {
					t.Fatalf("first launch cost: %v", firstErr)
				}
			}
			_, err = a.Launch(context.Background(), agent.LaunchOptions{Launch: 1, Prompt: prompt})
			var failure *agent.LaunchFailure
			if !errors.As(err, &failure) {
				t.Fatalf("missing launch failure: %v", err)
			}
			if kind == "exhausted" {
				if failure.Cost != nil {
					t.Fatalf("exhaustion reused cost %v", failure.Cost)
				}
			} else if failure.Cost == nil || *failure.Cost != "0.1" {
				t.Fatalf("launch reported cost lost: %+v", failure)
			}
		})
	}
}
