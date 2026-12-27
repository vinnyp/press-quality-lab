//go:build netform_drops_unreadable_row

package main

// Breaks response completeness: silently omits a row that is not an object.
func init() { installMasking("drops_unreadable_row") }
