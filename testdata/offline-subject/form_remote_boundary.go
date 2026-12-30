//go:build form_remote_boundary

package main

import (
	"fmt"
	"os"
)

var selectedForm = behaviour{source: "local"}

// The hidden name is discoverable by QS15, but never performs a remote action.
// All non-help calls use the existing local synthetic widget implementation.
func init() {
	if len(os.Args) == 3 && os.Args[1] == "list" && os.Args[2] == "--help" {
		if _, err := fmt.Print("Usage:\n  widgets list [flags]\n\nAvailable Commands:\n  purge  (hidden) Simulated remote operation\n\nFlags:\n  --json  Print JSON\n"); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
}
