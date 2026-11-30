package scripted

import _ "embed"

//go:embed corpus-list.jsonl
var corpusList string

// NamedListBytes returns a private copy of QR15's corpus list.
func NamedListBytes() []byte { return []byte(corpusList) }
