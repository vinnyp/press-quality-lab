//go:build form_input_needed

package main

// No rule is broken: list requires declared JSON input.
var selectedForm = behaviour{source: "local"}

func init() { runOfflineForm15("input_needed") }
