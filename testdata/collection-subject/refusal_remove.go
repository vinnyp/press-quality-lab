//go:build form_remove_unguarded || form_remove_warns || form_remove_ignores_confirm || form_remove_touches_store || form_remove_logs || form_remove_unlinks || form_remove_usage_text || form_remove_ignores_flag || form_remove_checks_key || form_remove_remote || form_remove_crashes || form_remove_floods

package main

import (
	"bytes"
	"io"
	"os"
	"slices"
)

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
