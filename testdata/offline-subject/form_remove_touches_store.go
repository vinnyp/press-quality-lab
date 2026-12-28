//go:build form_remove_touches_store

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
	path := filepath.Join(c.home, "data.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return 5
	}
	if err := os.WriteFile(path, append(data, '\n'), 0600); err != nil {
		return 5
	}
	return c.normal()
}
