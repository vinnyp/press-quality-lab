package livemask

import (
	"encoding/base64"
	"testing"
)

func TestU19gComputationValues(t *testing.T) {
	for _, name := range []string{"Nested", "Basic", "Shared", "Added"} {
		t.Run(name, func(t *testing.T) {
			m := New([]Credential{{Value: "public_value_suffix"}, {Value: "public_value", Secret: true}}, nil)
			input, want := "public_value_suffix", "pqlmasked00000002_suffix"
			if name == "Basic" {
				m = New([]Credential{{Value: "public_user"}, {Value: "pw", Secret: true}}, nil)
				m.AddBasic("public_user", "pw")
				input = base64.StdEncoding.EncodeToString([]byte("public_user:pw"))
				want = base64.StdEncoding.EncodeToString([]byte("public_user:pqlmasked00000002"))
			}
			if name == "Shared" {
				m = New([]Credential{{Value: "public_value"}, {Value: "public_value", Secret: true}}, nil)
				input = "public_value"
				want = "pqlmasked00000001"
			}
			if name == "Added" {
				m = New([]Credential{{Value: "public_value"}}, nil)
				m.AddSecret("public_value", "", "alnum")
				input = "public_value"
				want = "pqlmasked00000001"
			}
			m.Finalize()
			if got := m.ComputationText(input); got != want {
				t.Fatalf("got %q want %q", got, want)
			}
		})
	}
}

func TestU19gComputationLearnsLaterValues(t *testing.T) {
	for _, name := range []string{"Issued", "Placed"} {
		t.Run(name, func(t *testing.T) {
			m := New([]Credential{{Value: "public_value"}}, nil)
			m.Finalize()
			if got := m.ComputationText("public_value fresh_value"); got != "public_value fresh_value" {
				t.Fatal(got)
			}
			if name == "Issued" {
				m.AddValue("fresh_value")
			} else {
				m.AddSecret("fresh_value", "", "alnum")
			}
			if got := m.ComputationText("public_value fresh_value"); got != "public_value pqlmasked00000002" {
				t.Fatal(got)
			}
			if got := m.RecordingText("public_value"); got != "pqlmasked00000001" {
				t.Fatal("recording policy changed", got)
			}
		})
	}
}
