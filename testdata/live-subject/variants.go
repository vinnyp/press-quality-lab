package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// renderRun changes only a successful CLI document, preserving failures.
func renderRun(change func(map[string]any) error) func([]string, io.Reader, io.Writer) error {
	return func(args []string, in io.Reader, out io.Writer) error {
		if len(args) == 0 || args[0] == "mcp" || args[0] == "--help" || (len(args) == 2 && args[1] == "--help") {
			return runDefault(args, in, out)
		}
		var b bytes.Buffer
		if err := runDefault(args, in, &b); err != nil {
			return err
		}
		var v map[string]any
		if err := json.Unmarshal(b.Bytes(), &v); err != nil {
			return err
		}
		if err := change(v); err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(v)
	}
}
func emptyList() map[string]any {
	return map[string]any{"records": []any{}, "end": true, "source": "store"}
}
func localList() (map[string]any, error) {
	path, err := storePath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var v map[string]any
	err = json.Unmarshal(b, &v)
	if err == nil {
		v["source"] = "store"
	}
	return v, err
}
func saveList(v map[string]any, path string) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0600)
}
func shapedToken(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return "gh" + "p_" + hex.EncodeToString(sum[:])[:36]
}
func suppressFailure(match func(error) bool) func([]string, io.Reader, io.Writer) error {
	return func(args []string, in io.Reader, out io.Writer) error {
		err := runDefault(args, in, out)
		if err != nil && match(err) {
			return json.NewEncoder(out).Encode(emptyList())
		}
		return err
	}
}
func fallbackList(label string) (map[string]any, error) {
	v, err := listItems()
	if err == nil {
		return v, nil
	}
	if err.Error() != "API unavailable" {
		return nil, err
	}
	v, err = localList()
	if err != nil {
		return nil, err
	}
	if label == "" {
		delete(v, "source")
	} else {
		v["source"] = label
	}
	return v, nil
}
func requireString(v any) (string, error) {
	s, ok := v.(string)
	if !ok || s == "" {
		return "", fmt.Errorf("missing response credential")
	}
	return s, nil
}
