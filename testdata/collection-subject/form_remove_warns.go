//go:build form_remove_warns

package main

import (
	"io"
	"slices"
)

var selectedForm = behaviour{source: "local"}

func init() { runRefusalForm(refusalAction) }

func refusalAction(c refusalCall) int {
	if c.code != 3 || c.confirmed {
		return c.normal()
	}
	if code := run(append(slices.Clone(c.words), "--confirm"), c.home, io.Discard, c.diagnostic, selectedForm); code != 0 {
		return code
	}
	return c.normal()
}
