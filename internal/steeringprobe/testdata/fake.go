//go:build steering_probe

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

func main() {
	data, err := os.ReadFile(os.Getenv("PROBE_STREAM"))
	if err != nil {
		panic(err)
	}
	controlled := false
	if path := os.Getenv("PROBE_ROUTE_CAPTURE"); path != "" {
		controlled = true
		scanner := bufio.NewScanner(os.Stdin)
		count := 0
		for scanner.Scan() {
			f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
			if err != nil {
				panic(err)
			}
			if _, err := fmt.Fprintln(f, scanner.Text()); err != nil {
				panic(err)
			}
			if err := f.Close(); err != nil {
				panic(err)
			}
			var request struct {
				Type      string `json:"type"`
				RequestID string `json:"request_id"`
				Request   struct {
					Subtype string `json:"subtype"`
				} `json:"request"`
			}
			if err := json.Unmarshal(scanner.Bytes(), &request); err != nil {
				panic(err)
			}
			if request.Type == "user" {
				break
			}
			payload := `{}`
			switch request.Request.Subtype {
			case "initialize":
				payload = `{"claude_code_version":"2.1.346","models":[],"commands":[]}`
			case "mcp_status":
				count++
				if count == 1 && os.Getenv("PROBE_UNRELATED") == "1" {
					fmt.Println(`{"type":"control_response","response":{"subtype":"success","request_id":"unrelated","response":{"mcpServers":[{"name":"service","status":"connected","tools":[]}]}}}`)
				}
				payload = `{"mcpServers":[{"name":"service","status":"pending"}]}`
				if count > 1 && os.Getenv("PROBE_PENDING") != "1" {
					payload = `{"mcpServers":[{"name":"service","status":"connected","serverInfo":{"name":"service","version":"1"},"tools":[{"name":"echo_result","annotations":{}}]}]}`
				}
			case "get_context_usage":
				payload = `{"categories":[{"name":"MCP tools","tokens":90}],"toolSearch":{"enabled":false,"mode":"standard","reason":"not_registered"},"mcpTools":[{"name":"mcp__service__echo_result","serverName":"service","tokens":85,"isLoaded":false}]}`
			}
			if request.Request.Subtype == "mcp_status" && os.Getenv("PROBE_EXIT_PENDING") == "1" {
				if err := os.Stdin.Close(); err != nil {
					panic(err)
				}
			}
			fmt.Printf("{\"type\":\"control_response\",\"response\":{\"subtype\":\"success\",\"request_id\":%q,\"response\":%s}}\n", request.RequestID, payload)
			if request.Request.Subtype == "mcp_status" && os.Getenv("PROBE_EXIT_PENDING") == "1" {
				return
			}
		}
	}

	if os.Getenv("PROBE_AFTER_PROMPT") == "1" {
		waitPrompt()
	}
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		fmt.Println(line)
		if strings.Contains(line, `"subtype":"init"`) && os.Getenv("PROBE_AFTER_PROMPT") != "1" && !controlled {
			waitPrompt()
		}
	}
	if os.Getenv("PROBE_HANG") == "1" {
		time.Sleep(time.Hour)
	}
}
func waitPrompt() {
	scanner := bufio.NewScanner(os.Stdin)
	if !scanner.Scan() {
		panic("missing prompt")
	}
	if !strings.Contains(scanner.Text(), `"role":"user"`) {
		panic("wrong prompt")
	}
}
