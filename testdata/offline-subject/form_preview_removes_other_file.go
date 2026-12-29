//go:build form_preview_removes_other_file

package main

// No rule is broken: confirmation removes a seeded file despite unchanged read-back.
var selectedForm = behaviour{source: "local"}

func init() { runOfflineForm15("preview_removes_other_file") }
