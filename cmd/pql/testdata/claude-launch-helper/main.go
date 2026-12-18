// claude-launch-helper is an offline MCP peer for launch tests.
package main

import (
	"encoding/json"
	"os"
	"strconv"
)

func main() {
	if len(os.Args) != 3 {
		os.Exit(2)
	}
	if err := os.WriteFile(os.Args[1], []byte(strconv.Itoa(os.Getppid())), 0600); err != nil {
		os.Exit(2)
	}
	if os.Args[2] == "exit" {
		return
	}
	input := json.NewDecoder(os.Stdin)
	output := json.NewEncoder(os.Stdout)
	for {
		var request struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		if input.Decode(&request) != nil {
			return
		}
		if request.ID == nil {
			continue
		}
		result := map[string]any{}
		if request.Method == "tools/list" {
			result["tools"] = []any{}
		}
		if output.Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result}) != nil {
			return
		}
	}
}
