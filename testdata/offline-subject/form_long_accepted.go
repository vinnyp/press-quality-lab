//go:build form_long_accepted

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
	runSelectedForm("long-accepted")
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
	value := strings.TrimSuffix(strings.TrimPrefix(diagnostic.String(), "widgets: unexpected argument: "), "\n")
	if code != 2 || !strings.HasPrefix(diagnostic.String(), "widgets: unexpected argument: ") || len(value) != 4096 {
		return 0, false
	}
	for i := 1; i < len(words); i++ {
		if words[i] == "--tag" {
			i++
			continue
		}
		if words[i] == value {
			return run(append(slices.Clone(words[:i]), words[i+1:]...), home, os.Stdout, os.Stderr, selectedForm), true
		}
	}
	return 0, false
}
