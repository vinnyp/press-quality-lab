//go:build netform_no_api

package main

func init() { hooks.list = func() (map[string]any, error) { return emptyList(), nil } }
