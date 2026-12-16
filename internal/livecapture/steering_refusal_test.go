package livecapture

import (
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestSteeringRefusalRequiresTransientStore(t *testing.T) {
	for _, row := range []struct {
		name             string
		noSet, transient bool
	}{
		{"recording", false, false},
		{"conformance without recording", true, false},
		{"steering transient", true, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			transient := row.transient
			store := storeFixture(t, RelayStoreConfig{DisableSetBound: row.noSet, SteeringTransient: transient})
			// A normal conformance refusal is accepted in either store.
			control := &relaywire.Refusal{Record: []byte(`{"rule":"QL34","invocation":"one","status":409,"request":{"method":"GET","target":"/prefix/segment/widgets","headers":{},"body":""}}`)}
			storeObserve(t, store, control)
			context := RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}
			if err := store.Refusal(control, context); err != nil {
				t.Fatal(err)
			}
			frame := &relaywire.Refusal{Record: []byte(strings.ReplaceAll(string(control.Record), "QL34", "LS25"))}
			storeObserve(t, store, frame)
			err := store.Refusal(frame, context)
			if !transient {
				if err == nil || err.Error() != "invalid refusal rule" {
					t.Fatalf("recording accepted steering refusal: %v", err)
				}
				result := storeFinalize(t, store)
				if result.RefusalsCount != 1 || len(result.Refusals) != 1 || strings.Contains(string(result.Refusals[0]), "LS25") {
					t.Fatalf("recording published steering refusal: %+v", result)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			result := storeFinalize(t, store)
			if result.RefusalsCount != 2 || len(result.Refusals) != 2 || !strings.Contains(string(result.Refusals[1]), `"rule":"LS25"`) {
				t.Fatalf("transient refusal lost: %+v", result)
			}
		})
	}
}
