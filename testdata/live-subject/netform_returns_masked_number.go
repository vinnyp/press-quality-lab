//go:build netform_returns_masked_number

package main

// Breaks no rule: sends the received number unchanged in a path, query and JSON body.
func init() { installMasking("returns_masked_number") }
