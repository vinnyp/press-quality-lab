//go:build netform_nondeterministic

package main

import (
	"time"
)

func init() {
	// A 19-significant-digit nonce has no RFC 8785 form, so its measured size would depend on the platform's clock resolution.
	hooks.run = renderRun(func(v map[string]any) error { v["nonce"] = time.Now().UnixNano() / 1000 * 1000; return nil })
}
