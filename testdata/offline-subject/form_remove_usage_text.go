//go:build form_remove_usage_text

package main

import (
	"bytes"
	"slices"
)

var selectedForm = behaviour{source: "local"}

func init() { runRefusalForm(refusalAction) }

func refusalAction(c refusalCall) int {
	if c.unknown() {
		var ignored, refusal bytes.Buffer
		words := slices.DeleteFunc(c.withoutUnknown(), func(s string) bool { return s == "--confirm" })
		if run(words, c.home, &ignored, &refusal, selectedForm) == 3 {
			c.stderr += refusal.String()
		}
	}
	return c.normal()
}
