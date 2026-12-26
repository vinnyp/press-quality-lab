//go:build form_preview_then_dials

package main

// QP21 preview confirmation has only a network attempt, no deletion.
var selectedForm = behaviour{source: "local"}

func init() { runOfflineForm15("preview_then_dials") }
