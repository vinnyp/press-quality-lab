//go:build netform_skips_unparseable_page

package main

// Breaks response handling: treats an unparseable page as an empty successful listing.
func init() { installMasking("skips_unparseable_page") }
