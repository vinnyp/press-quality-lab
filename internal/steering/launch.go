package steering

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// LaunchArguments fills the two per-launch values in LS16's sealed profile.
func LaunchArguments(mcpConfig, model string) ([]string, error) {
	for _, v := range []struct{ name, value string }{{"mcp_config", mcpConfig}, {"model", model}} {
		if v.value == "" {
			return nil, fmt.Errorf("missing %s", v.name)
		}
	}
	a, ok := Profile()["arguments"].(strictjson.Array)
	if !ok {
		return nil, fmt.Errorf("profile arguments is not an array")
	}
	out := make([]string, 0, len(a))
	for _, value := range a {
		s, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("profile argument is not a string")
		}
		switch s {
		case "{mcp_config}":
			s = mcpConfig
		case "{model}":
			s = model
		}
		if strings.Contains(s, "{mcp_config}") || strings.Contains(s, "{model}") {
			return nil, fmt.Errorf("unreplaced argument placeholder")
		}
		out = append(out, s)
	}
	return out, nil
}

var launchEnvironmentNames = []string{"HOME", "CLAUDE_CONFIG_DIR", "PATH", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_CODE_SUBPROCESS_ENV_SCRUB", "CLAUDE_CODE_DISABLE_CLAUDE_MDS", "CLAUDE_CODE_DISABLE_AUTO_MEMORY", "ENABLE_TOOL_SEARCH", "MCP_PROTOCOL_NEGOTIATION", "CLAUDE_CODE_MAX_RETRIES", "DISABLE_AUTOUPDATER", "DISABLE_TELEMETRY", "DISABLE_ERROR_REPORTING", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC"}

// LaunchEnvironment constructs LS17's closed environment without inherited values.
func LaunchEnvironment(home, config, credential string) ([]string, error) {
	return renderEnvironment(Profile(), home, config, credential, false)
}

// VersionEnvironment uses one fresh directory and no credential, as LS15 requires.
func VersionEnvironment(directory string) ([]string, error) {
	return renderEnvironment(Profile(), directory, directory, "", true)
}

func renderEnvironment(profile strictjson.Object, home, config, credential string, version bool) ([]string, error) {
	values, ok := profile["environment"].(strictjson.Object)
	if !ok || len(values) != len(launchEnvironmentNames) {
		return nil, fmt.Errorf("profile environment names differ")
	}
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, name := range launchEnvironmentNames {
		value, ok := values[name].(string)
		if !ok || seen[name] {
			return nil, fmt.Errorf("profile environment names differ at %s", name)
		}
		seen[name] = true
		if version && name == "CLAUDE_CODE_OAUTH_TOKEN" {
			continue
		}
		switch value {
		case "{home}":
			value = home
		case "{config}":
			value = config
		case "{credential}":
			value = credential
		}
		if value == "" {
			return nil, fmt.Errorf("missing %s", name)
		}
		out = append(out, name+"="+value)
	}
	return out, nil
}

// MCPConfig renders LS16's one-server configuration, without an env member.
func MCPConfig(command string, arguments []string) ([]byte, error) {
	if command == "" || !filepath.IsAbs(command) {
		return nil, fmt.Errorf("command must be an absolute path")
	}
	args := strictjson.Array{}
	for _, a := range arguments {
		args = append(args, a)
	}
	return strictjson.Write(strictjson.Object{"mcpServers": strictjson.Object{"service": strictjson.Object{"type": "stdio", "command": command, "args": args}}}), nil
}
