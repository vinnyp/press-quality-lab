//go:build netform_fallback_remote

package main

func init() { hooks.list = func() (map[string]any, error) { return fallbackList("remote") } }
