package livemask

import (
	"fmt"
	"sync"
	"testing"
)

func TestU16aSubsetCannotMask(t *testing.T) {
	supplied := "placedabcdefgh1234"
	parent := New([]Credential{{Value: supplied, Secret: true}}, nil)
	subset := parent.Subset([]string{supplied})
	refused := false
	func() {
		defer func() { refused = recover() != nil }()
		for i := 0; i < 64; i++ {
			subset.Live(fmt.Sprintf("AKIA%016d", i))
		}
	}()
	if !refused {
		t.Error("subset accepted a masking operation")
	}
	if !subset.ScanValuesOutsideText(supplied, nil) {
		t.Error("placed value disappeared")
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Go(func() {
			for j := 0; j < 64; j++ {
				parent.Live(fmt.Sprintf("AKIA%016d", j))
				if !subset.ScanValuesOutsideText(supplied, nil) {
					t.Error("concurrent placed value disappeared")
				}
			}
		})
	}
	wg.Wait()
	if subset.matcher != nil || len(subset.values) != 0 {
		t.Error("subset owns masking state")
	}
}
