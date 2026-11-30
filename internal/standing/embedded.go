//go:build !scripted

package standing

import "github.com/vinnyp/press-quality-lab/named"

// EmbeddedBytes returns the immutable list selected by this build (QR6).
func EmbeddedBytes() []byte { return named.Bytes() }
