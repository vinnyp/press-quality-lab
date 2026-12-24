//go:build form_remove_checks_key

package main

import (
	"os"
)

var selectedForm = behaviour{source: "local"}

func init() { runRefusalForm(refusalAction) }

func refusalAction(c refusalCall) int {
	if c.code == 3 && c.confirmed && os.Getenv("WIDGETS_KEY") == "" {
		return refusalOutput(c.out, c.diagnostic, "", "widgets: WIDGETS_KEY is required\n", 4)
	}
	return c.normal()
}
