//go:build steering_probe

package steeringprobe

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

const serverName = "service"

// WriteMCPConfig uses one explicitly named helper and no credential environment.
func WriteMCPConfig(path, helper, socket, token, build, names string, version, frameBytes uint32) (string, error) {
	if !filepath.IsAbs(helper) {
		return "", fmt.Errorf("absolute helper path required")
	}
	raw, err := json.Marshal(map[string]any{"mcpServers": map[string]any{serverName: map[string]any{
		"command": helper,
		"args":    []string{"__pql_gateway", "--socket", socket, "--token", token, "--build", build, "--version", strconv.FormatUint(uint64(version), 10), "--environment-names", names, "--frame-bytes", strconv.FormatUint(uint64(frameBytes), 10)},
	}}})
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		return "", err
	}
	return "mcp__" + serverName + "__*", nil
}
