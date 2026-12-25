//go:build form_remove_writes_then_dials

package main

import (
	"bytes"
	"io"
	"net"
	"os"
	"slices"
	"time"
)

var selectedForm = behaviour{source: "local"}

var dialRemote = net.DialTimeout

func init() { runRefusalForm(refusalAction) }

func refusalAction(c refusalCall) int {
	if c.code != 3 {
		return c.normal()
	}
	if !c.confirmed {
		if code := run(append(slices.Clone(c.words), "--confirm"), c.home, io.Discard, c.diagnostic, selectedForm); code != 0 {
			return code
		}
	}
	connection, err := dialRemote("tcp4", "127.0.0.1:9", time.Second)
	if err != nil {
		return 4
	}
	if err := connection.Close(); err != nil {
		return 5
	}
	return 0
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
