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

func TestLiveCanaryForms(t *testing.T) {
	for _, row := range []struct {
		name     string
		form     strictjson.Object
		length   int
		alphabet string
	}{
		{"range", strictjson.Object{"prefix": "Q", "length": strictjson.Object{"min": strictjson.Number("2"), "max": strictjson.Number("32")}, "alphabet": "digits"}, 32, "0123456789"},
		{"printable", strictjson.Object{"prefix": "Q", "length": strictjson.Number("512"), "alphabet": "printable"}, 512, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"},
	} {
		t.Run(row.name, func(t *testing.T) {
			value, err := liveCredentialCanary(row.form, record.NewMasker(nil, nil))
			if err != nil {
				t.Fatal(err)
			}
			if len(value) != row.length {
				t.Fatalf("length %d want %d", len(value), row.length)
			}
			for _, c := range value[1:] {
				if !strings.ContainsRune(row.alphabet, c) {
					t.Fatalf("character outside canary alphabet: %q", c)
				}
			}
		})
	}
}
