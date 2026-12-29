//go:build form_preview_repeats

package main

// QP21 confirmation repeats the declared preview.
var selectedForm = behaviour{source: "local"}

func init() { runOfflineForm15("preview_repeats") }
