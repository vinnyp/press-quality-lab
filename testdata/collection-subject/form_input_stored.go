//go:build form_input_stored

package main

// QS6 writes:false is broken by persisting input outside the store.
var selectedForm = behaviour{source: "local"}

func init() { runOfflineForm15("input_stored") }
