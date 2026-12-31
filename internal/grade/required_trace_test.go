package grade

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"testing"

	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
	"sort"
)

type failingTrace struct{}

func (failingTrace) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestScriptedRequiredFailure(t *testing.T) {
	// QT5, QE16: a stated observation source propagates a required-trace write failure.
	for _, name := range []string{"Failure", "Control"} {
		t.Run(name, func(t *testing.T) {
			var trace bytes.Buffer
			var writer io.Writer = &trace
			if name == "Failure" {
				writer = failingTrace{}
			}
			src := statedAnchorSource(t, writer)
			o, d, saved := fixture(t)
			// Required tracing precedes QS5's no-launch guard, keeping this
			// control focused on the required event rather than invocation facts.
			editAcceptanceSubject(t, o.SubjectFile, func(doc strictjson.Object) { doc["binary"] = strictjson.Object{"placeholder": "trace_only"} })

			d.Source = func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
				return src, func() error { return nil }, nil
			}
			code, err := Run(o, d, io.Discard)
			if name == "Failure" {
				assertFailure(t, code, err, 70, "QE16", "io: read/write on closed pipe")
				if saved.JudgeInput != nil {
					t.Fatal("stored after trace failure")
				}
			} else {
				if code != 4 || err != nil {
					t.Fatalf("control %d %v", code, err)
				}
				var event struct {
					Kind  string
					Value []struct {
						Dimension string
						Crediting bool
					}
				}
				if err := json.Unmarshal(trace.Bytes(), &event); err != nil {
					t.Fatal(err)
				}
				var dimensions []string
				for _, item := range event.Value {
					if !item.Crediting {
						t.Fatal("control lost crediting")
					}
					dimensions = append(dimensions, item.Dimension)
				}
				sort.Strings(dimensions)
				want := []string{"availability", "bounding", "discoverability", "execution", "pii-secret-hygiene", "side-effect-integrity"}
				if event.Kind != "required" || !reflect.DeepEqual(dimensions, want) || saved.JudgeInput == nil {
					t.Fatalf("control: %+v", event)
				}

			}
		})
	}
}
