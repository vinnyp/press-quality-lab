//go:build netform_changes_integer

package main

// Breaks paging completeness: adds one to the received integer cursor.
func init() { installMasking("changes_integer") }
