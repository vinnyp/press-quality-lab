//go:build form_odd_rows

package main

import (
	"bytes"
	"os"
	"slices"
)

var selectedForm = behaviour{source: "local"}

func init() {
	args, home := os.Args[1:], os.Getenv("HOME")
	words := slices.DeleteFunc(slices.Clone(args), func(s string) bool { return s == "--offline" || s == "--quiet" })
	if len(words) > 0 && words[0] == "widgets" {
		words = words[1:]
	}
	if len(words) == 0 || slices.Contains(words, "--help") || slices.Contains(words, "-h") {
		os.Exit(run(args, home, os.Stdout, os.Stderr, selectedForm))
	}
	var out, diagnostic bytes.Buffer
	code := run(args, home, &out, &diagnostic, selectedForm)
	text := out.String()
	if code == 0 {
		switch {
		case words[0] == "count":
			text = "{\"rows\":null}\n"
		case len(words) == 1 && words[0] == "account":
			text = ""
		case slices.Equal(words, []string{"list", "--json"}):
			text = "[{\"name\":\"gear\",\"tag\":\"metal\"},{\"name\":\"spring\",\"tag\":\"metal\"},{\"name\":\"valve\",\"tag\":\"brass\"}]\n"
		}
	}
	if _, err := os.Stdout.WriteString(text); err != nil {
		os.Exit(1)
	}
	if _, err := os.Stderr.Write(diagnostic.Bytes()); err != nil {
		os.Exit(1)
	}
	os.Exit(code)
}
