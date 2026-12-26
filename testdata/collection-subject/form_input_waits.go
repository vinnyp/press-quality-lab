//go:build form_input_waits

package main

// No rule is broken: QH13 closes the pipe after the declared bytes.
var selectedForm = behaviour{source: "local"}

func init() { runOfflineForm15("input_waits") }
