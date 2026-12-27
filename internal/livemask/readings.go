package livemask

import (
	"github.com/vinnyp/press-quality-lab/internal/credentialtext"
	"iter"
)

func readings(s string) iter.Seq[credentialtext.Reading] {
	return credentialtext.Readings(s)
}

// plainReadings stops before line-end removal or JSON escape resolution.
func plainReadings(s string) iter.Seq[credentialtext.Reading] {
	return func(yield func(credentialtext.Reading) bool) {
		for reading := range credentialtext.Readings(s) {
			if reading.Mode != 0 && reading.Mode != 1 {
				return
			}
			if !yield(reading) || reading.Mode == 1 {
				return
			}
		}
	}
}
