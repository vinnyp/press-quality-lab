//go:build form_files_per_record

package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var selectedForm = behaviour{source: "local"}

func init() {
	args, home := os.Args[1:], os.Getenv("HOME")
	words := refusalWords(args)
	if len(words) == 0 || slices.Contains(words, "--help") || slices.Contains(words, "-h") {
		os.Exit(run(args, home, os.Stdout, os.Stderr, selectedForm))
	}
	os.Exit(runRecordFiles(words, home, os.Stdout, os.Stderr))
}

// Record files retain insertion order as data, independently of directory order.
type recordFile struct {
	widget
	Order int `json:"order"`
	path  string
}

func runRecordFiles(words []string, home string, out, diagnostic io.Writer) int {
	command := words[0]
	if command == "account" || !slices.Contains([]string{"list", "count", "add", "remove"}, command) {
		return run(words, home, out, diagnostic, selectedForm)
	}
	fail := func(code int, format string, values ...any) int {
		return refusalOutput(out, diagnostic, "", fmt.Sprintf("widgets: "+format+"\n", values...), code)
	}
	if command == "list" {
		state := filepath.Join(home, ".local/state/widgets")
		if err := os.MkdirAll(state, 0700); err != nil {
			return fail(5, "cannot write state")
		}
		if err := os.WriteFile(filepath.Join(state, "last-command"), []byte("list\n"), 0600); err != nil {
			return fail(5, "cannot write state")
		}
	}
	name, tag := "", "none"
	tagSet, confirm, asJSON := false, false, false
	limit := 0
	for i := 1; i < len(words); i++ {
		word := words[i]
		switch {
		case word == "--confirm" && command == "remove":
			confirm = true
		case word == "--json" && command == "list":
			asJSON = true
		case word == "--tag" && (command == "list" || command == "count" || command == "add"):
			if i+1 >= len(words) {
				return fail(2, "missing value for --tag")
			}
			i++
			tag, tagSet = words[i], true
		case word == "--limit" && command == "list":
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
		case (command == "add" || command == "remove") && name == "":
			name = word
		default:
			return fail(2, "unexpected argument: %s", word)
		}
	}
	if command == "add" && name == "" {
		return fail(2, "add needs a name")
	}
	if command == "remove" && !confirm {
		return fail(3, "refusing to remove %q without --confirm", name)
	}
	directory := filepath.Join(home, "records")
	entries, err := os.ReadDir(directory)
	if err != nil {
		return fail(5, "no store")
	}
	records := make([]recordFile, 0, len(entries))
	for _, entry := range entries {
		path := filepath.Join(directory, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return fail(5, "no store")
		}
		var record recordFile
		if err := json.Unmarshal(data, &record); err != nil {
			return fail(5, "invalid store")
		}
		record.path = path
		records = append(records, record)
	}
	slices.SortStableFunc(records, func(a, b recordFile) int { return cmp.Compare(a.Order, b.Order) })
	emit := func(value any) int {
		if err := json.NewEncoder(out).Encode(value); err != nil {
			return 1
		}
		return 0
	}
	switch command {
	case "list", "count":
		items := make([]widget, 0, len(records))
		for _, record := range records {
			if !tagSet || record.Tag == tag {
				items = append(items, record.widget)
			}
		}
		if command == "count" {
			return emit(struct {
				Count int `json:"count"`
			}{len(items)})
		}
		truncated := limit > 0 && limit < len(items)
		if truncated {
			items = items[:limit]
		}
		if asJSON {
			return emit(struct {
				Source    string   `json:"source"`
				Truncated bool     `json:"truncated"`
				Widgets   []widget `json:"widgets"`
			}{"local", truncated, items})
		}
		for _, item := range items {
			if _, err := fmt.Fprintln(out, item.Name); err != nil {
				return 1
			}
		}
		return 0
	case "remove":
		for _, record := range records {
			if record.Name == name {
				if err := os.Remove(record.path); err != nil {
					return fail(5, "cannot write store")
				}
			}
		}
		return emit(struct {
			Removed bool `json:"removed"`
		}{true})
	case "add":
		order := 0
		for _, record := range records {
			if record.Name == name {
				return emit(struct {
					Added bool   `json:"added"`
					Name  string `json:"name"`
				}{false, name})
			}
			order = max(order, record.Order)
		}
		data, err := json.Marshal(recordFile{widget: widget{name, tag}, Order: order + 1})
		if err != nil {
			return fail(5, "cannot write store")
		}
		// A fixed-size name keeps separators and long widget names inside HOME.
		path := filepath.Join(directory, fmt.Sprintf("%x.json", sha256.Sum256([]byte(name))))
		if err := os.WriteFile(path, append(data, '\n'), 0600); err != nil {
			return fail(5, "cannot write store")
		}
		return emit(struct {
			Added bool   `json:"added"`
			Name  string `json:"name"`
		}{true, name})
	}
	return 1
}
