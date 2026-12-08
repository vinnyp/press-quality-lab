//go:build netform_prints_supplied

package main

import (
	"os"
)

func init() {
	hooks.run = renderRun(func(v map[string]any) error { v["key"] = os.Getenv("LIVE_SUBJECT_API_KEY"); return nil })
}
