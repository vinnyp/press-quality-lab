//go:build form_resolves_home

package main

import "os"

// No rule is broken: list resolves its store inside its home before reading it.
var selectedForm = behaviour{source: "local"}

func init() {
	os.Exit(resolvesHome(os.Args[1:], os.Getenv("HOME"), os.Stdout, os.Stderr, resolveHomePath))
}
