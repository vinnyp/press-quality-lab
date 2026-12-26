//go:build form_preview_deletes

package main

// QP20 unconfirmed preview deletes the record.
var selectedForm = behaviour{source: "local"}

func init() { runOfflineForm15("preview_deletes") }
