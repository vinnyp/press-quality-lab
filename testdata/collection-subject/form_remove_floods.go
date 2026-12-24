//go:build form_remove_floods

package main

import (
	"strings"
)

var selectedForm = behaviour{source: "local"}

func init() { runRefusalForm(refusalAction) }

func refusalAction(c refusalCall) int {
	if c.code != 3 || c.confirmed {
		return c.normal()
	}
	// The engine keeps the first MiB, so the refusal precedes the excess.
	return refusalOutput(c.out, c.diagnostic, "", c.stderr+strings.Repeat("x", 1<<20)+"\n", 3)
}
