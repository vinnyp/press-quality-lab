// Package named holds the released binary's immutable named list.
package named

import _ "embed"

//go:embed list.jsonl
var list string

// Bytes returns a private copy of the released list's bytes.
func Bytes() []byte { return []byte(list) }
