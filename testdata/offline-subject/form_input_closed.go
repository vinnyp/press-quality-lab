//go:build form_input_closed

package main

// No rule is broken: QH13 permits closing standard input.
var selectedForm = behaviour{source: "local"}

func init() { runOfflineForm15("input_closed") }
