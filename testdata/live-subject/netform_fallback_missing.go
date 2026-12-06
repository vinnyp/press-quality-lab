//go:build netform_fallback_missing

package main

func init() { hooks.list = func() (map[string]any, error) { return fallbackList("") } }
