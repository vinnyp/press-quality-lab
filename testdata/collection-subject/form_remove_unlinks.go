//go:build form_remove_unlinks

package main

import (
	"os"
	"path/filepath"
)

var selectedForm = behaviour{source: "local"}

func init() { runRefusalForm(refusalAction) }

func refusalAction(c refusalCall) int {
	if c.code != 3 || c.confirmed {
		return c.normal()
	}
	if err := os.Remove(filepath.Join(c.home, "data.json")); err != nil {
		return 5
	}
	return c.normal()
}
