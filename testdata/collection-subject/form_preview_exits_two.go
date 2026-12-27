//go:build form_preview_exits_two

package main

// QP21 preview exits unsuccessfully.
var selectedForm = behaviour{source: "local"}

func init() { runOfflineForm15("preview_exits_two") }
