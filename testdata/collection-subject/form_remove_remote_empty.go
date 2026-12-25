//go:build form_remove_remote_empty

package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

var selectedForm = behaviour{source: "local"}

var dialRemote = net.DialTimeout

func init() { runRefusalForm(refusalAction) }

func refusalAction(c refusalCall) int {
	if c.code != 3 || !c.confirmed {
		return c.normal()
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
		os.Exit(runEmpty(args, home, os.Stdout, os.Stderr))
	}
	// Stripping confirmation validates the call without opening the store.
	unchecked := slices.DeleteFunc(slices.Clone(words), func(s string) bool { return s == "--confirm" })
	var out, diagnostic bytes.Buffer
	code := runEmpty(unchecked, home, &out, &diagnostic)
	os.Exit(action(refusalCall{words, home, os.Stdout, os.Stderr, slices.Contains(words, "--confirm"), code, out.String(), diagnostic.String()}))
}

func (c refusalCall) normal() int {
	if c.code == 3 && c.confirmed {
		return runEmpty(c.words, c.home, c.out, c.diagnostic)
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

// The remote store has no local representation, including list bookkeeping.
func runEmpty(args []string, home string, out, diagnostic io.Writer) int {
	words := refusalWords(args)
	if len(words) == 0 || words[0] != "list" || slices.Contains(words, "--help") || slices.Contains(words, "-h") {
		return run(args, home, out, diagnostic, selectedForm)
	}
	jsonOutput := false
	fail := func(message string, values ...any) int {
		if _, err := fmt.Fprintf(diagnostic, "widgets: "+message+"\n", values...); err != nil {
			return 1
		}
		return 2
	}
	for i := 1; i < len(words); i++ {
		switch word := words[i]; {
		case word == "--json":
			jsonOutput = true
		case word == "--tag":
			if i+1 >= len(words) {
				return fail("missing value for --tag")
			}
			i++
		case word == "--limit":
			value := ""
			if i+1 < len(words) {
				i++
				value = words[i]
			}
			n, err := strconv.Atoi(value)
			if err != nil || n <= 0 {
				return fail("invalid value for --limit: %q", value)
			}
		case strings.HasPrefix(word, "-"):
			return fail("unknown flag: %s", word)
		default:
			return fail("unexpected argument: %s", word)
		}
	}
	text := ""
	if jsonOutput {
		text = "{\"source\":\"local\",\"truncated\":false,\"widgets\":[]}\n"
	}
	return refusalOutput(out, diagnostic, text, "", 0)
}
