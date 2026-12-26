package livemask

import (
	"github.com/vinnyp/press-quality-lab/internal/credentialtext"
	"iter"
)

func readings(s string) iter.Seq[credentialtext.Reading] {
	return credentialtext.Readings(s)
}
