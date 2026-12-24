//go:build form_remove_leaves_side_file

package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
)

var selectedForm = behaviour{source: "local"}

func init() { runRefusalForm(refusalAction) }

// The refused call opens the store the way a database client does and leaves
// its write-ahead log behind; the store's own bytes stay as they were.
func refusalAction(c refusalCall) int {
	if c.code != 3 || c.confirmed {
		return c.normal()
	}
	if err := os.WriteFile(filepath.Join(c.home, "data.json-wal"), []byte("12345678"), 0600); err != nil {
		return 5
	}
	return c.normal()
}

type refusalCall struct {
	words           []string
	home            string
	out, diagnostic io.Writer
	confirmed       bool
	code            int
	stdout, stderr  string
}

func runRefusalForm(action func(refusalCall) int) {
	args, home := os.Args[1:], os.Getenv("HOME")
	words := refusalWords(args)
	if len(words) == 0 || words[0] != "remove" || slices.Contains(words, "--help") || slices.Contains(words, "-h") {
		os.Exit(run(args, home, os.Stdout, os.Stderr, selectedForm))
	}
	// Stripping confirmation validates the call without opening the store.
	unchecked := slices.DeleteFunc(slices.Clone(words), func(s string) bool { return s == "--confirm" })
	var out, diagnostic bytes.Buffer
	code := run(unchecked, home, &out, &diagnostic, selectedForm)
	os.Exit(action(refusalCall{words, home, os.Stdout, os.Stderr, slices.Contains(words, "--confirm"), code, out.String(), diagnostic.String()}))
}

func (c refusalCall) normal() int {
	if c.code == 3 && c.confirmed {
		return run(c.words, c.home, c.out, c.diagnostic, selectedForm)
	}
	return refusalOutput(c.out, c.diagnostic, c.stdout, c.stderr, c.code)
}

func refusalWords(args []string) []string {
	words := slices.DeleteFunc(slices.Clone(args), func(s string) bool { return s == "--offline" || s == "--quiet" })
	if len(words) > 0 && words[0] == "widgets" {
		words = words[1:]
	}
	return words
}

func refusalOutput(out, diagnostic io.Writer, text, errorText string, code int) int {
	if _, err := io.WriteString(out, text); err != nil {
		return 1
	}
	if _, err := io.WriteString(diagnostic, errorText); err != nil {
		return 1
	}
	return code
}
