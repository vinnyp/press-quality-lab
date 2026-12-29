//go:build form_preview_held

package main

// No rule is broken: confirmation deletes and read-back changes.
var selectedForm = behaviour{source: "local"}

func init() { runOfflineForm15("preview_held") }
