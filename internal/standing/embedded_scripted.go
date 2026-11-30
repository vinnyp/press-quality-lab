//go:build scripted

package standing

import "github.com/vinnyp/press-quality-lab/internal/standing/corpus"

// EmbeddedBytes returns the immutable corpus list selected by this build (QR15).
func EmbeddedBytes() []byte { return corpus.Bytes() }
