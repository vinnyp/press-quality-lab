//go:build scripted

package grade

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"os"
	"testing"

	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
	"sort"
)

type failingTrace struct{}

func (failingTrace) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestScriptedRequiredFailure(t *testing.T) {
	// QT5, QE16: a real scripted source propagates a required-trace write failure.
	recording, err := os.ReadFile("../../" + kitpath.Collection10 + "/examples/behaviour-01.json")
	if err != nil {
		t.Fatal(err)
	}
	host := []byte(`{"system":{"kind":"macos","os_version":"X-test.1","os_build":"synthetic","arch":"arm64","binary_commit":"unknown"},"variants":{"subject":{"applied":true,"sandbox_exec_exit":null},"computation":{"applied":true,"sandbox_exec_exit":null}},"confinement":{"applied":true,"sandbox_exec_exit":null},"self_test":"failed","known_fast":"within","read_calibration":"moved","store_control":"detected","read_control":"killed","private_copy":"unchanged","kill_attribution":[]}`)
	for _, name := range []string{"Failure", "Control"} {
		t.Run(name, func(t *testing.T) {
			var trace bytes.Buffer
			var writer io.Writer = &trace
			if name == "Failure" {
				writer = failingTrace{}
			}
			src, err := scripted.Read(host, recording, writer)
			if err != nil {
				t.Fatal(err)
			}
			o, d, saved := fixture(t)
			// Required tracing precedes QS5's no-launch guard. The retired
			// confinement self-test can no longer keep this trace-only control
			// from asking the minimal recording for unrelated invocations.
			editAcceptanceSubject(t, o.SubjectFile, func(doc strictjson.Object) { doc["binary"] = strictjson.Object{"placeholder": "trace_only"} })

			o.Scripted = true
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
