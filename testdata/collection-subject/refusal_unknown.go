//go:build form_remove_usage_text || form_remove_ignores_flag

package main

import (
	"slices"
	"strings"
)

func (c refusalCall) unknown() bool {
	return c.code == 2 && strings.HasPrefix(c.stderr, "widgets: unknown flag: ")
}

func (c refusalCall) withoutUnknown() []string {
	return slices.DeleteFunc(slices.Clone(c.words), func(s string) bool { return strings.HasPrefix(s, "-") && s != "--confirm" })
}
