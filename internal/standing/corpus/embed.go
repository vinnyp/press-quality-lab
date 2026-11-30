//go:build scripted

// Package corpus holds QR15's scripted-only corpus list.
package corpus

import _ "embed"

//go:embed corpus-list.jsonl
var list string

// Bytes returns a private copy of the corpus list's bytes.
func Bytes() []byte { return []byte(list) }
