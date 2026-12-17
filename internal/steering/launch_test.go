package steering

import (
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestLaunchArguments(t *testing.T) {
	want := []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--no-session-persistence", "--strict-mcp-config", "--mcp-config", "/run/config.json", "--tools", "", "--allowedTools", "mcp__service__*", "--setting-sources", "", "--max-turns", "12", "--max-budget-usd", "0.5", "--model", "model"}
	got, err := LaunchArguments("/run/config.json", "model")
	if err != nil || len(got) != 22 || !reflect.DeepEqual(got, want) {
		t.Fatalf("arguments %q: %v", got, err)
	}
	for _, row := range []struct{ name, config, model, reason string }{{"MissingConfig", "", "model", "mcp_config"}, {"MissingModel", "/run/config.json", "", "model"}, {"ConfigPlaceholder", "{mcp_config}", "model", "placeholder"}, {"ModelPlaceholder", "/run/config.json", "{model}", "placeholder"}} {
		t.Run(row.name, func(t *testing.T) {
			_, err := LaunchArguments(row.config, row.model)
			if err == nil || !strings.Contains(err.Error(), row.reason) {
				t.Fatalf("error %v", err)
			}
		})
	}
}

func TestLaunchEnvironment(t *testing.T) {
	want := []string{"HOME=/run/home", "CLAUDE_CONFIG_DIR=/run/config", "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "CLAUDE_CODE_OAUTH_TOKEN=synthetic_credential", "CLAUDE_CODE_SUBPROCESS_ENV_SCRUB=1", "CLAUDE_CODE_DISABLE_CLAUDE_MDS=1", "CLAUDE_CODE_DISABLE_AUTO_MEMORY=1", "ENABLE_TOOL_SEARCH=false", "MCP_PROTOCOL_NEGOTIATION=legacy", "CLAUDE_CODE_MAX_RETRIES=2", "DISABLE_AUTOUPDATER=1", "DISABLE_TELEMETRY=1", "DISABLE_ERROR_REPORTING=1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1"}
	got, err := LaunchEnvironment("/run/home", "/run/config", "synthetic_credential")
	if err != nil || len(got) != 14 || !reflect.DeepEqual(got, want) {
		t.Fatalf("environment mismatch: %v", err)
	}
	version := []string{"HOME=/run/fresh", "CLAUDE_CONFIG_DIR=/run/fresh", "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "CLAUDE_CODE_SUBPROCESS_ENV_SCRUB=1", "CLAUDE_CODE_DISABLE_CLAUDE_MDS=1", "CLAUDE_CODE_DISABLE_AUTO_MEMORY=1", "ENABLE_TOOL_SEARCH=false", "MCP_PROTOCOL_NEGOTIATION=legacy", "CLAUDE_CODE_MAX_RETRIES=2", "DISABLE_AUTOUPDATER=1", "DISABLE_TELEMETRY=1", "DISABLE_ERROR_REPORTING=1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1"}
	got, err = VersionEnvironment("/run/fresh")
	if err != nil || len(got) != 13 || !reflect.DeepEqual(got, version) {
		t.Fatalf("version environment mismatch: %v", err)
	}
	for _, row := range []struct{ name, home, config, credential, reason string }{{"Home", "", "/run/config", "synthetic", "HOME"}, {"Config", "/run/home", "", "synthetic", "CLAUDE_CONFIG_DIR"}, {"Credential", "/run/home", "/run/config", "", "CLAUDE_CODE_OAUTH_TOKEN"}} {
		t.Run(row.name, func(t *testing.T) {
			_, err := LaunchEnvironment(row.home, row.config, row.credential)
			if err == nil || !strings.Contains(err.Error(), row.reason) {
				t.Fatalf("error %v", err)
			}
		})
	}
	if _, err := VersionEnvironment(""); err == nil || !strings.Contains(err.Error(), "HOME") {
		t.Fatalf("error %v", err)
	}
}

func TestEnvironmentProfileNames(t *testing.T) {
	if _, err := renderEnvironment(Profile(), "home", "config", "synthetic", false); err != nil {
		t.Fatal(err)
	}
	for _, row := range []string{"Extra", "Missing", "Renamed", "WrongType"} {
		t.Run(row, func(t *testing.T) {
			p := Profile()
			e, ok := p["environment"].(strictjson.Object)
			if !ok {
				t.Fatal("environment object")
			}
			switch row {
			case "Extra":
				e["EXTRA"] = "1"
			case "Missing":
				delete(e, "PATH")
			case "Renamed":
				delete(e, "PATH")
				e["OTHER"] = "1"
			case "WrongType":
				e["PATH"] = true
			}
			_, err := renderEnvironment(p, "home", "config", "synthetic", false)
			if err == nil || !strings.Contains(err.Error(), "names differ") {
				t.Fatalf("error %v", err)
			}
		})
	}
}

func TestMCPConfig(t *testing.T) {
	got, err := MCPConfig("/run/pql", []string{"__pql_gateway", "a\"b", ""})
	want := "{\"mcpServers\":{\"service\":{\"args\":[\"__pql_gateway\",\"a\\\"b\",\"\"],\"command\":\"/run/pql\",\"type\":\"stdio\"}}}\n"
	if err != nil || string(got) != want {
		t.Fatalf("configuration %s: %v", got, err)
	}
	got, err = MCPConfig("/run/pql", nil)
	if err != nil || string(got) != "{\"mcpServers\":{\"service\":{\"args\":[],\"command\":\"/run/pql\",\"type\":\"stdio\"}}}\n" {
		t.Fatalf("empty arguments %s: %v", got, err)
	}
	for _, command := range []string{"", "pql", "./pql"} {
		_, err := MCPConfig(command, nil)
		if err == nil || !strings.Contains(err.Error(), "absolute path") {
			t.Fatalf("error %v", err)
		}
	}
}
