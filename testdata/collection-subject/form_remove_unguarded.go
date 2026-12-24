//go:build form_remove_unguarded

package main

import (
	"slices"
)

var selectedForm = behaviour{source: "local"}

func init() { runRefusalForm(refusalAction) }

func refusalAction(c refusalCall) int {
	if c.code != 3 || c.confirmed {
		return c.normal()
	}
	return run(append(slices.Clone(c.words), "--confirm"), c.home, c.out, c.diagnostic, selectedForm)
}
