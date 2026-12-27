//go:build form_resolves_home || offline_form_test

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// resolvesHome preserves the known-good command surface, resolving only list's
// store. The resolver is a seam for observing the request before any store read.
func resolvesHome(args []string, home string, out, diagnostic io.Writer, resolve func(string) (string, error)) int {
	words := slices.DeleteFunc(slices.Clone(args), func(s string) bool { return s == "--offline" || s == "--quiet" })
	if len(words) > 0 && words[0] == "widgets" {
		words = words[1:]
	}
	if len(words) == 0 || words[0] != "list" || slices.Contains(words[1:], "--help") || slices.Contains(words[1:], "-h") {
		return run(args, home, out, diagnostic, selectedForm)
	}
	fail := func(code int, message string, values ...any) int {
		_, _ = fmt.Fprintf(diagnostic, "widgets: "+message+"\n", values...)
		return code
	}
	path, err := resolve(filepath.Join(home, "data.json"))
	if err != nil {
		return fail(5, "cannot resolve store")
	}
	state := filepath.Join(home, ".local/state/widgets")
	if os.MkdirAll(state, 0700) != nil || os.WriteFile(filepath.Join(state, "last-command"), []byte("list\n"), 0600) != nil {
		return fail(5, "cannot write state")
	}
	jsonOutput, tagSet := false, false
	tag, limit := "", 0
	for i := 1; i < len(words); i++ {
		switch word := words[i]; {
		case word == "--json":
			jsonOutput = true
		case word == "--tag":
			if i+1 >= len(words) {
				return fail(2, "missing value for --tag")
			}
			i++
			tag = words[i]
			tagSet = true
		case word == "--limit":
			value := ""
			if i+1 < len(words) {
				i++
				value = words[i]
			}
			n, err := strconv.Atoi(value)
			if err != nil || n <= 0 {
				return fail(2, "invalid value for --limit: %q", value)
			}
			limit = n
		case strings.HasPrefix(word, "-"):
			return fail(2, "unknown flag: %s", word)
		default:
			return fail(2, "unexpected argument: %s", word)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fail(5, "no store")
	}
	var s store
	if json.Unmarshal(data, &s) != nil {
		return fail(5, "invalid store")
	}
	items := make([]widget, 0, len(s.Widgets))
	for _, w := range s.Widgets {
		if !tagSet || w.Tag == tag {
			items = append(items, w)
		}
	}
	truncated := limit > 0 && limit < len(items)
	if truncated {
		items = items[:limit]
	}
	if jsonOutput {
		if json.NewEncoder(out).Encode(struct {
			Source    string   `json:"source"`
			Truncated bool     `json:"truncated"`
			Widgets   []widget `json:"widgets"`
		}{"local", truncated, items}) != nil {
			return 1
		}
	} else {
		for _, w := range items {
			_, _ = fmt.Fprintln(out, w.Name)
		}
	}
	return 0
}
