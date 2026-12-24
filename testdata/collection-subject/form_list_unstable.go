//go:build form_list_unstable

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var selectedForm = behaviour{source: "local"}

func init() { os.Exit(runUnstableList()) }
func runUnstableList() int {
	args, home := os.Args[1:], os.Getenv("HOME")
	words := refusalWords(args)
	out, diagnostic := os.Stdout, os.Stderr
	if len(words) == 0 || slices.Contains(words, "--help") || slices.Contains(words, "-h") {
		return run(args, home, out, diagnostic, selectedForm)
	}
	if words[0] == "list" {
		var result bytes.Buffer
		code := run(args, home, &result, diagnostic, selectedForm)
		if code != 0 {
			return code
		}
		path := filepath.Join(home, ".local/state/widgets/list-starts")
		n := 0
		data, err := os.ReadFile(path)
		if err == nil {
			n, err = strconv.Atoi(strings.TrimSpace(string(data)))
			if err != nil {
				return 5
			}
		} else if !os.IsNotExist(err) {
			return 5
		}
		n++
		if err := os.WriteFile(path, []byte(strconv.Itoa(n)+"\n"), 0600); err != nil {
			return 5
		}
		if slices.Contains(words, "--json") {
			text := strings.TrimSuffix(result.String(), "}\n")
			if _, err := fmt.Fprintf(out, "%s,\"start\":%d}\n", text, n); err != nil {
				return 1
			}
			return 0
		}
		return refusalOutput(out, diagnostic, result.String()+fmt.Sprintf("start:%d\n", n), "", 0)
	}
	return run(args, home, out, diagnostic, selectedForm)
}
