//go:build netform_nondeterministic

package main

import (
	"time"
)

func init() {
	hooks.run = renderRun(func(v map[string]any) error { v["nonce"] = time.Now().UnixNano(); return nil })
}
