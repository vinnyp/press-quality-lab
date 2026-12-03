//go:build netform_echo_base_url

package main

import (
	"os"
)

func init() {
	hooks.run = renderRun(func(v map[string]any) error { v["base_url"] = os.Getenv("LIVE_SUBJECT_BASE_URL"); return nil })
}
