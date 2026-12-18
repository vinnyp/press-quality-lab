package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() (resultErr error) {
	log, err := os.OpenFile(os.Args[1], os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, log.Close()) }()
	dec := json.NewDecoder(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	order := 0
	calls := 0
	parent := os.Getppid()
	for {
		var request struct {
			ID     *int            `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err = dec.Decode(&request); err != nil {
			return nil
		}
		order++
		present := []string{}
		for _, key := range []string{"CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN"} {
			if _, ok := os.LookupEnv(key); ok {
				present = append(present, key)
			}
		}
		if err = json.NewEncoder(log).Encode(map[string]any{"method": request.Method, "params": request.Params, "order": order, "credentials": present}); err != nil {
			return err
		}
		if request.Method == "tools/call" {
			calls++
			// The parent holds the response until it has checked that no later stream
			// line is available. The call record is fully written before this wait.
			deadline := time.Now().Add(5 * time.Second)
			for {
				if os.Getppid() != parent {
					return errors.New("fake parent stopped")
				}
				if time.Now().After(deadline) {
					return errors.New("test did not release tool reply")
				}
				if _, err = os.Stat(filepath.Join(filepath.Dir(os.Args[1]), fmt.Sprintf("release_%d", calls))); err == nil {
					break
				}
				if !os.IsNotExist(err) {
					return err
				}
				time.Sleep(time.Millisecond)
			}
		}
		if request.ID == nil {
			continue
		}
		result := any(map[string]any{"content": []any{}})
		if request.Method == "initialize" {
			result = map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "service", "version": "1"}}
		}
		if request.Method == "tools/list" {
			result = map[string]any{"tools": []any{}}
		}
		if err = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": *request.ID, "result": result}); err != nil {
			return err
		}
	}
}
