//go:build form_preview_touches_store

package main

// No rule is broken: database bytes change without changing the data.
var selectedForm = behaviour{source: "local"}

func init() { runOfflineForm15("preview_touches_store") }
