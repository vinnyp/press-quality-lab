package unconfined

import (
	"testing"
	"time"
)

func TestU19UncappedExtension(t *testing.T) {
	for _, name := range []string{"Outstanding", "Own", "Delay", "None", "Future"} {
		t.Run(name, func(t *testing.T) {
			end := time.Millisecond
			f := RelayFacts{}
			switch name {
			case "Outstanding":
				f.Outstanding = []Interval{{End: &end}}
			case "Own":
				f.Own = []Interval{{End: &end}}
			case "Delay":
				f.RetryAfter = []Delay{{Duration: time.Millisecond}}
			case "Future":
				f.RetryAfter = []Delay{{Start: 2 * time.Second, Duration: time.Millisecond}}
			}
			got, err := (Budget{Duration: time.Second}).Measure(time.Second, f, false)
			want := name != "None" && name != "Future"
			if err != nil || got.Extended != want || got.Deadline != time.Second || !got.AtCeiling {
				t.Fatalf("got %+v err %v want extended %t", got, err, want)
			}
		})
	}
}
