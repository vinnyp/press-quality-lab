//go:build form_remove_logs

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
	if err := os.WriteFile(filepath.Join(c.home, "remove.log"), []byte("refused\n"), 0600); err != nil {
		return 5
	}
	return c.normal()
}
