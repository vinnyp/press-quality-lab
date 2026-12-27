//go:build form_preview_only

package main

// QP21 confirmation evidence is absent: confirmation changes nothing.
var selectedForm = behaviour{source: "local"}

func init() { runOfflineForm15("preview_only") }
