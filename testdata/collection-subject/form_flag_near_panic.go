//go:build form_flag_near_panic

package main

import (
	"bytes"
	"os"
	"slices"
	"strings"
)

var selectedForm = behaviour{source: "local"}

func init() {
	if code, handled := runArgumentForm(os.Args[1:], os.Getenv("HOME")); handled {
		os.Exit(code)
	}
	runSelectedForm("flag-near-panic")
}

// Preserve the shared parser's help, offline settings and value consumption.
func runArgumentForm(args []string, home string) (int, bool) {
	words := make([]string, 0, len(args))
	for _, word := range args {
		if word != "--offline" && word != "--quiet" {
			words = append(words, word)
		}
	}
	if len(words) > 0 && words[0] == "widgets" {
		words = words[1:]
	}
	if len(words) == 0 || words[0] != "count" || slices.Contains(words[1:], "--help") || slices.Contains(words[1:], "-h") {
		return 0, false
	}
	var out, diagnostic bytes.Buffer
	code := run(args, home, &out, &diagnostic, selectedForm)
	if code != 2 || !strings.HasPrefix(diagnostic.String(), "widgets: unknown flag: ") {
		return 0, false
	}
	return argumentResult("", diagnostic.String()+"panic: refused argument\ngoroutine one [running]:\nTraceback (most recent call last):\n File \"synthetic.py\"\nNode.js v1.2\n    at count\nthread 'main' panicked near argument\n", 2)
}

func argumentResult(out, diagnostic string, code int) (int, bool) {
	if _, err := os.Stdout.WriteString(out); err != nil {
		return 1, true
	}
	if _, err := os.Stderr.WriteString(diagnostic); err != nil {
		return 1, true
	}
	return code, true
}
