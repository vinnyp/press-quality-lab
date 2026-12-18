// claude-helper-env tests a helper's refusal of a declared credential name.
package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"time"
)

func main() {
	path := ""
	for i, arg := range os.Args {
		if arg == "--mcp-config" && i+1 < len(os.Args) {
			path = os.Args[i+1]
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		os.Exit(2)
	}
	var config struct {
		Servers map[string]struct {
			Command string
			Args    []string
		} `json:"mcpServers"`
	}
	if json.Unmarshal(raw, &config) != nil {
		os.Exit(2)
	}
	service := config.Servers["service"]
	child := exec.Command(service.Command, service.Args...)
	child.Env = []string{"SYNTHETIC_DECLARED_CLAUDE=synthetic-helper-value"}
	output, err := child.CombinedOutput()
	code := 0
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			code = exit.ExitCode()
		} else {
			os.Exit(2)
		}
	}
	if json.NewEncoder(os.Stdout).Encode(struct {
		Args       []string
		Code       int
		Diagnostic string
	}{service.Args, code, string(output)}) != nil {
		os.Exit(2)
	}
	time.Sleep(30 * time.Second)
}
