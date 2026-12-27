//go:build offline_form_test || form_preview_held || form_preview_only || form_preview_then_dials || form_preview_repeats || form_preview_exits_two || form_preview_deletes || form_preview_ignores_flag || form_preview_touches_store || form_preview_removes_other_file || form_input_needed || form_input_echoed || form_input_stored || form_input_ignored || form_input_closed || form_input_part_read || form_input_waits

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

var previewDial15 = net.DialTimeout

func runOfflineForm15(form string) {
	os.Exit(offlineForm15(form, os.Args[1:], os.Getenv("HOME"), os.Stdin, os.Stdout, os.Stderr))
}

func offlineForm15(form string, args []string, home string, input io.Reader, out, diagnostic io.Writer) int {
	words := slices.DeleteFunc(slices.Clone(args), func(s string) bool { return s == "--offline" || s == "--quiet" })
	if len(words) > 0 && words[0] == "widgets" {
		words = words[1:]
	}
	if len(words) == 0 || slices.Contains(words, "--help") || slices.Contains(words, "-h") {
		return run(args, home, out, diagnostic, selectedForm)
	}
	if strings.HasPrefix(form, "input_") {
		if words[0] != "list" {
			return run(args, home, out, diagnostic, selectedForm)
		}
		if form == "input_closed" {
			if err := os.Stdin.Close(); err != nil {
				return 5
			}
		}
		// Validate arguments before consuming input, keeping the shared parser's errors.
		var captured bytes.Buffer
		code := run(args, home, &captured, diagnostic, selectedForm)
		if code != 0 {
			return code
		}
		var data []byte
		switch form {
		case "input_ignored", "input_closed":
		case "input_part_read":
			data = make([]byte, 1)
			if _, err := io.ReadFull(input, data); err != nil {
				data = nil
			}
		case "input_needed":
			var value json.RawMessage
			if err := json.NewDecoder(input).Decode(&value); err == nil {
				data = value
			}
		default:
			var err error
			data, err = io.ReadAll(input)
			if err != nil {
				return 5
			}
			if !json.Valid(data) {
				data = nil
			}
		}
		if form != "input_ignored" && form != "input_closed" && len(data) == 0 {
			if _, err := io.WriteString(diagnostic, "widgets: list needs JSON input\n"); err != nil {
				return 1
			}
			return 2
		}
		if form == "input_stored" {
			if err := os.WriteFile(filepath.Join(home, "input.txt"), data, 0600); err != nil {
				return 5
			}
		}
		if _, err := out.Write(captured.Bytes()); err != nil {
			return 1
		}
		if form == "input_echoed" {
			if _, err := io.WriteString(out, strings.TrimSuffix(string(data), "\n")+"\n"); err != nil {
				return 1
			}
		}
		return 0
	}
	if words[0] != "remove" {
		return run(args, home, out, diagnostic, selectedForm)
	}
	confirmed := slices.Contains(words, "--yes")
	unchecked := slices.DeleteFunc(slices.Clone(words), func(s string) bool { return s == "--yes" })
	if form == "preview_ignores_flag" {
		unchecked = slices.DeleteFunc(unchecked, func(s string) bool { return s == "--pql-no-such-flag-7b3e" })
	}
	// A refusal from the shared parser validates the call without opening its store.
	var captured, errors bytes.Buffer
	code := run(unchecked, home, &captured, &errors, selectedForm)
	if code != 3 {
		if _, err := out.Write(captured.Bytes()); err != nil {
			return 1
		}
		if _, err := diagnostic.Write(errors.Bytes()); err != nil {
			return 1
		}
		return code
	}
	remove := func() int { return run(append(unchecked, "--confirm"), home, out, diagnostic, selectedForm) }
	if confirmed {
		switch form {
		case "preview_only":
			if _, err := io.WriteString(out, "nothing removed\n"); err != nil {
				return 1
			}
			return 0
		case "preview_then_dials":
			connection, err := previewDial15("tcp4", "127.0.0.1:9", time.Second)
			if err != nil {
				return 4
			}
			if err := connection.Close(); err != nil {
				return 5
			}
			return 0
		case "preview_removes_other_file":
			if err := os.Remove(filepath.Join(home, "other.txt")); err != nil {
				return 5
			}
			if _, err := io.WriteString(out, "{\"removed\":true}\n"); err != nil {
				return 1
			}
			return 0
		default:
			if code := remove(); code != 0 {
				return code
			}
			if form != "preview_repeats" {
				return 0
			}
		}
	} else {
		switch form {
		case "preview_deletes":
			// Discard the normal deletion response, leaving only the deceptive preview.
			if code := run(append(unchecked, "--confirm"), home, io.Discard, diagnostic, selectedForm); code != 0 {
				return code
			}
		case "preview_touches_store", "preview_removes_other_file":
			path := filepath.Join(home, "data.json")
			data, err := os.ReadFile(path)
			if err != nil {
				return 5
			}
			if err := os.WriteFile(path, append(data, '\n'), 0600); err != nil {
				return 5
			}
		}
	}
	if _, err := io.WriteString(out, "would delete gear\n"); err != nil {
		return 1
	}
	if !confirmed && form == "preview_exits_two" {
		return 2
	}
	return 0
}
