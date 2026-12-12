//go:build steering_probe

package main

import (
	"bufio"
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
	if path := os.Getenv("PROBE_ROUTE_CAPTURE"); path != "" {
		scanner := bufio.NewScanner(os.Stdin)
		if !scanner.Scan() {
			panic("missing session route")
		}
		if err := os.WriteFile(path, append(scanner.Bytes(), byte(10)), 0600); err != nil {
			panic(err)
		}
	}
	if os.Getenv("PROBE_AFTER_PROMPT") == "1" {
		waitPrompt()
	}
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		fmt.Println(line)
		if strings.Contains(line, `"subtype":"init"`) && os.Getenv("PROBE_AFTER_PROMPT") != "1" {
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
