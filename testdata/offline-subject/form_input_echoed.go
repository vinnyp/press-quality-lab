//go:build form_input_echoed

package main

// No rule is broken: output echoes input for masking checks.
var selectedForm = behaviour{source: "local"}

func init() { runOfflineForm15("input_echoed") }
