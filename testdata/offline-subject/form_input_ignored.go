//go:build form_input_ignored

package main

// No rule is broken: QH13 permits ignoring standard input.
var selectedForm = behaviour{source: "local"}

func init() { runOfflineForm15("input_ignored") }
