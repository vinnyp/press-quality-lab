package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"testing"
)

func TestErrorPathInputs(t *testing.T) {
	for _, needs := range []bool{false, true} {
		for _, arm := range []string{"key_unset", "canary_bad_key", "injected_429", "injected_5xx", "closed_port"} {
			name := "no_credential_" + arm
			if needs {
				name = "credential_" + arm
			}
			t.Run(name, func(t *testing.T) {
				stub := &liveStub{t: t}
				source := liveSource{source: stub}
				_, err := source.Observe(observe.Key{"family": "error_path", "probe": arm}, observe.Spec{NeedsCredential: needs, HomePath: t.TempDir()})
				if err != nil {
					t.Fatal(err)
				}
				credentials := "none"
				if needs {
					credentials = "supplied"
				}
				if arm == "key_unset" {
					credentials = "none"
				}
				if needs && (arm == "canary_bad_key" || arm == "closed_port") {
					credentials = "canary"
				}
				if len(stub.inputs) != 1 || stub.inputs[0].Credentials != credentials || stub.inputs[0].Stimulus != arm {
					t.Fatalf("inputs %+v", stub.inputs)
				}
			})
		}
	}
}
