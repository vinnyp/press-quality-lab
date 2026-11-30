//go:build scripted

package scripted

import (
	"encoding/json"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
	"testing"
)

func TestScriptedHostControls(t *testing.T) {
	// QT3: both scripted variants apply; other controls come from the supplied host.
	for _, passed := range []bool{false, true} {
		h := decode(t, []byte(passing))
		if !passed {
			h["confinement"] = object{"applied": false, "sandbox_exec_exit": number("65")}
			h["self_test"] = "failed"
			h["known_fast"] = "over"
			h["read_calibration"] = "not_moved"
			h["store_control"] = "not_detected"
			h["read_control"] = "not_killed"
			h["private_copy"] = "changed"
		}
		s, err := Read(strictjson.Write(h), readFile(t, kit+"/examples/behaviour-01.json"), nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.Controls()
		want := observe.Controls{SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}, ConfinementApplied: passed, SelfTestPassed: passed, KnownFastWithin: passed, ReadCalibrationMoved: passed, StoreControlDetected: passed, ReadControlKilled: passed, PrivateCopyUnchanged: passed}
		if !passed {
			exit := 65
			want.SandboxExecExit = &exit
			want.SandboxExecExitExact = json.Number("65")
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("controls %+v want %+v", got, want)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestOverrideRequiresConfinementKill(t *testing.T) {
	// QT4: an override must name a first confined run killed by confinement.
	for _, row := range []struct {
		name   string
		end    object
		detail string
	}{
		{"Confinement", object{"kind": "signal", "signal": "SIGKILL", "by": "confinement"}, ""},
		{"Budget", object{"kind": "signal", "signal": "SIGKILL", "by": "budget"}, "override does not name confinement SIGKILL"},
		{"Exit", object{"kind": "exit", "code": number("0")}, "override does not name confinement SIGKILL"},
	} {
		t.Run(row.name, func(t *testing.T) {
			b := decode(t, readFile(t, kit+"/examples/behaviour-01.json"))
			inv := obj(arr(b["invocations"])[0])
			for _, v := range arr(inv["confined"]) {
				obj(v)["end"] = row.end
			}
			h := decode(t, []byte(passing))
			h["kill_attribution"] = array{object{"invocation": inv["key"], "by": "memory"}}
			_, err := Read(strictjson.Write(h), strictjson.Write(b), nil)
			if row.detail == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var fault *Error
			if !errors.As(err, &fault) || fault.Code != 2 || fault.Rule != "QT4" || fault.Detail != row.detail {
				t.Fatalf("wrong refusal %v", err)
			}
		})
	}
}
