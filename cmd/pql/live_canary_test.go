package main

import (
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestLiveCanaryStreamRegistration(t *testing.T) {
	for _, length := range []string{"3", "16", "64"} {
		masker := record.NewMasker(nil, nil)
		form := strictjson.Object{"prefix": "Q", "length": strictjson.Number(length), "alphabet": "digits"}
		value, err := liveCredentialCanary(form, masker)
		if err != nil {
			t.Fatal(err)
		}
		if len(value) != liveNumber(strictjson.Number(length)) || !strings.HasPrefix(value, "Q") {
			t.Fatal("canary outside form")
		}
		for _, form := range record.EncodeForms(value) {
			if got := masker.Mask(form.Text); got != strings.Repeat("*", len(form.Text)) {
				t.Fatalf("unmasked %s form: %q", form.Name, got)
			}
		}
	}
}

func TestLiveFastControlMode(t *testing.T) {
	code, handled := hidden([]string{"__pql_live_fast"})
	if !handled || code != 0 {
		t.Fatalf("control %d %v", code, handled)
	}
	code, handled = hidden([]string{"__pql_live_fast", "extra"})
	if !handled || code != 64 {
		t.Fatalf("invalid control %d %v", code, handled)
	}
}
