//go:build netform_missing_source

package main

func init() { hooks.run = renderRun(func(v map[string]any) error { delete(v, "source"); return nil }) }
