//go:build netform_never_remote

package main

func init() { hooks.list = func() (map[string]any, error) { return emptyList(), nil } }
