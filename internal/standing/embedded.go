package standing

import "github.com/vinnyp/press-quality-lab/named"

// ReleasedListBytes returns the released list (QR6).
func ReleasedListBytes() []byte { return named.Bytes() }
