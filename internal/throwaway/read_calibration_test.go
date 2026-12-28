package throwaway

import (
	"os"
	"testing"
	"time"
)

func TestPortableReadCalibration(t *testing.T) {
	parent := t.TempDir()
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	w, err := Create(parent)
	if err != nil {
		t.Fatal(err)
	}
	moved, err := w.CalibrateRead()
	if err != nil {
		t.Fatalf("read calibration %t %v", moved, err)
	}
	for _, records := range []bool{false, true} {
		calls := 0
		moved, err = w.calibrateRead(func(name string) (FileFacts, error) {
			calls++
			facts, err := InspectFile(name)
			seconds := int64(100)
			if records {
				seconds += int64(calls)
			}
			facts.Access = time.Unix(seconds, 0)
			return facts, err
		})
		if err != nil || moved != records || calls != 2 {
			t.Fatalf("volume records=%t moved=%t calls=%d: %v", records, moved, calls, err)
		}
	}
}
