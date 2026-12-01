//go:build scripted

package scripted

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
	"testing"
)

func TestScriptedHostControls(t *testing.T) {
	// QT3, QT4: each variant's raw result comes from the host, independently.
	for _, variant := range []string{"", "subject", "computation"} {
		t.Run("Variant_"+variant, func(t *testing.T) {
			h := host11(t)
			if variant != "" {
				obj(h["variants"])[variant] = object{"applied": false, "sandbox_exec_exit": number("65")}
			}
			s, err := Read11(strictjson.Write(h), readFile(t, kit+"/examples/behaviour-01.json"), nil)
			if err != nil {
				t.Fatal(err)
			}
			got, err := s.Controls()
			if err != nil {
				t.Fatal(err)
			}
			want := observe.Controls{SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}, ConfinementApplied: true, SelfTestPassed: true, KnownFastWithin: true, ReadCalibrationMoved: true, StoreControlDetected: true, ReadControlKilled: true, PrivateCopyUnchanged: true}
			code := 65
			if variant == "subject" {
				want.SubjectVariant = observe.VariantResult{SandboxExecExit: &code}
			}
			if variant == "computation" {
				want.ComputationVariant = observe.VariantResult{SandboxExecExit: &code}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("controls %+v want %+v", got, want)
			}
		})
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
