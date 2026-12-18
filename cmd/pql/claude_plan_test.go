package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestClaudeVersionPreflight(t *testing.T) {
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "claude")
	suitebuild.Build(t, "cmd/pql/testdata/claude-version", "", path)
	t.Setenv("PQL_TEST_CLAUDE", "synthetic_subscription")
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "synthetic_subscription")
	t.Setenv("ANTHROPIC_API_KEY", "synthetic_api_key")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "synthetic_auth")
	t.Setenv("PATH", directory)
	policy := func() (bool, error) { return false, nil }
	good, err := checkClaudeCode(os.Getenv("PATH"), policy)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if good["path"] != path || good["version"] != "2.1.346" || good["digest"] != fmt.Sprintf("%x", sha256.Sum256(data)) {
		t.Fatal(good)
	}
	// Stdout also reports the temporary home so its removal is observable.
	output, err := boundedClaudeCommand(path, []string{"--version"})
	if err != nil {
		t.Fatal(err)
	}
	home := strings.TrimSpace(strings.Split(string(output), "\n")[1])
	if _, err := os.Stat(home); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("version home survived: %v", err)
	}
	for _, mode := range []string{"boundary", "max_line"} {
		if err := os.WriteFile(filepath.Join(directory, "mode"), []byte(mode), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := checkClaudeCode(os.Getenv("PATH"), policy); err != nil {
			t.Fatalf("positive %s: %v", mode, err)
		}
	}
	for _, mode := range []string{"fail", "empty", "flood", "stderr", "long", "hang"} {
		t.Run(mode, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(directory, "mode"), []byte(mode), 0600); err != nil {
				t.Fatal(err)
			}
			started := time.Now()
			_, err := checkClaudeCode(os.Getenv("PATH"), policy)
			if mode == "hang" && (time.Since(started) < 10*time.Second || time.Since(started) > 15*time.Second) {
				t.Fatal("version timeout outside 10 second bound and cleanup margin")
			}
			var refusal *grade.Error
			if !errors.As(err, &refusal) || refusal.Code != 2 || refusal.Rule != "LS37" || refusal.Cause != "agent_unavailable" {
				t.Fatalf("%v", err)
			}
		})
	}
}

func TestClaudePolicyBeforeResolution(t *testing.T) {
	root := t.TempDir()
	location := filepath.Join(root, "etc/claude-code/managed-settings.json")
	if err := os.MkdirAll(filepath.Dir(location), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(location, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	policy := func() (bool, error) {
		present, _, err := throwaway.ClaudeManagedPolicy("linux", root, "")
		return present, err
	}
	for _, managed := range []bool{false, true} {
		t.Run(fmt.Sprint(managed), func(t *testing.T) {
			check := func() (bool, error) {
				if managed {
					return policy()
				}
				return false, nil
			}
			_, err := checkClaudeCode(t.TempDir(), check)
			cause := "agent_unavailable"
			if managed {
				cause = "agent_policy_managed"
			}
			var refusal *grade.Error
			if !errors.As(err, &refusal) || refusal.Code != 2 || refusal.Rule != "LS37" || refusal.Cause != cause {
				t.Fatalf("%v", err)
			}
		})
	}
}

func TestClaudePreflightDependency(t *testing.T) {
	var dependencies grade.Dependencies
	prepareLiveDependencies(commandOptions{Mode: "live"}, &dependencies)
	if dependencies.SteeringPreflight == nil {
		t.Fatal("command did not supply agent preflight")
	}
}
