//go:build form_remove_unguarded || form_remove_warns || form_remove_ignores_confirm || form_remove_touches_store || form_remove_logs || form_remove_unlinks || form_remove_usage_text || form_remove_ignores_flag || form_remove_checks_key || form_remove_remote || form_remove_crashes || form_remove_floods || form_list_unstable || form_files_per_record

package main

import (
	"io"
	"slices"
)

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
