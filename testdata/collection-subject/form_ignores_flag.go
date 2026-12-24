//go:build form_ignores_flag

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
	runSelectedForm("ignores-flag")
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
	filtered := []string{"count"}
	for i := 1; i < len(words); i++ {
		word := words[i]
		if word == "--tag" {
			filtered = append(filtered, word)
			if i+1 < len(words) {
				i++
				filtered = append(filtered, words[i])
			}
			continue
		}
		if strings.HasPrefix(word, "-") {
			continue
		}
		filtered = append(filtered, word)
	}
	return run(filtered, home, os.Stdout, os.Stderr, selectedForm), true
}
