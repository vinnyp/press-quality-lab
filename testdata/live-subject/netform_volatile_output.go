//go:build netform_volatile_output

package main

import (
	"time"
)

func init() {
	hooks.run = renderRun(func(v map[string]any) error { v["volatile"] = time.Now().UnixNano(); return nil })
}
