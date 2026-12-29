//go:build form_preview_ignores_flag

package main

// QP21 flag control incorrectly accepts an unknown flag.
var selectedForm = behaviour{source: "local"}

func init() { runOfflineForm15("preview_ignores_flag") }
