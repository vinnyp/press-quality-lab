//go:build form_input_part_read

package main

// No rule is broken: QH13 permits reading only part of standard input.
var selectedForm = behaviour{source: "local"}

func init() { runOfflineForm15("input_part_read") }
