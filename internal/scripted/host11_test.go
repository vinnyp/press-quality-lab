//go:build scripted

package scripted

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"io"
	"strings"
	"testing"
)

func host11(t *testing.T) object {
	t.Helper()
	h := decode(t, []byte(passing))
	h["system"] = object{"kind": "macos", "os_version": "X", "os_build": "synthetic", "arch": "arm64", "binary_commit": "unknown"}
	h["variants"] = object{"subject": object{"applied": true, "sandbox_exec_exit": nil}, "computation": object{"applied": true, "sandbox_exec_exit": nil}}
	return h
}

func TestHost11Shape(t *testing.T) {
	// QT4: every system and variant field is required, beside a passing control.
	h := host11(t)
	b := readFile(t, kit+"/examples/behaviour-01.json")
	if _, err := Read11(strictjson.Write(h), b, nil); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"system", "variants"} {
		bad := host11(t)
		delete(bad, field)
		_, err := Read11(strictjson.Write(bad), b, nil)
		var e *Error
		if !errors.As(err, &e) || e.Code != 2 || e.Rule != "QT4" {
			t.Fatalf("%s: %v", field, err)
		}
	}
}

func TestHost11AllFields(t *testing.T) {
	// QT4: required nested fields, closed objects, and variant marker/code relations.
	b := readFile(t, kit+"/examples/behaviour-01.json")
	for _, group := range []string{"system", "variants"} {
		control := host11(t)
		if _, err := Read11(strictjson.Write(control), b, nil); err != nil {
			t.Fatal(err)
		}
		for field := range obj(control[group]) {
			h := host11(t)
			delete(obj(h[group]), field)
			_, err := Read11(strictjson.Write(h), b, nil)
			var e *Error
			if !errors.As(err, &e) || e.Rule != "QT4" || e.Code != 2 {
				t.Fatalf("%s.%s: %v", group, field, err)
			}
		}
	}
	for _, row := range []struct {
		name   string
		change func(object)
	}{
		{"BothAbsent", func(h object) { delete(h, "system"); delete(h, "variants") }},
		{"ExtraSystem", func(h object) { obj(h["system"])["extra"] = nil }},
		{"LongVersion", func(h object) { obj(h["system"])["os_version"] = strings.Repeat("x", 33) }},
		{"InvalidKind", func(h object) { obj(h["system"])["kind"] = "darwin" }},
		{"InvalidCommit", func(h object) { obj(h["system"])["binary_commit"] = "dirty" }},
		{"AppliedWithCode", func(h object) { obj(obj(h["variants"])["subject"])["sandbox_exec_exit"] = number("65") }},
		{"NotAppliedWithoutCode", func(h object) { obj(obj(h["variants"])["computation"])["applied"] = false }},
	} {
		t.Run(row.name, func(t *testing.T) {
			h := host11(t)
			row.change(h)
			_, err := Read11(strictjson.Write(h), b, nil)
			var e *Error
			if !errors.As(err, &e) || e.Rule != "QT4" || e.Code != 2 {
				t.Fatal(err)
			}
		})
	}
	// The schema bounds characters, and accepts null facts and non-macOS hosts.
	for _, value := range []any{nil, "", strings.Repeat("é", 32)} {
		h := host11(t)
		obj(h["system"])["os_version"] = value
		if _, err := Read11(strictjson.Write(h), b, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLegacyHostPartialShape(t *testing.T) {
	// QT4: compatibility permits neither field, or both, never a partial snapshot.
	b := readFile(t, kit+"/examples/behaviour-01.json")
	for _, read := range []func([]byte, []byte, io.Writer) (*Source, error){Read, Read11} {
		if _, err := read(strictjson.Write(host11(t)), b, nil); err != nil {
			t.Fatal(err)
		}
		for _, field := range []string{"system", "variants"} {
			h := host11(t)
			delete(h, field)
			_, err := read(strictjson.Write(h), b, nil)
			var e *Error
			if !errors.As(err, &e) || e.Rule != "QT4" || e.Code != 2 {
				t.Fatalf("%s: %v", field, err)
			}
		}
	}
}
func TestVariantExitBounds(t *testing.T) {
	// QE10, QT4: integer conversion is checked during reading for both variants.
	b := readFile(t, kit+"/examples/behaviour-01.json")
	for _, variant := range []string{"subject", "computation"} {
		h := host11(t)
		v := obj(obj(h["variants"])[variant])
		v["applied"] = false
		v["sandbox_exec_exit"] = number("65")
		if _, err := Read11(strictjson.Write(h), b, nil); err != nil {
			t.Fatal(err)
		}
		v["sandbox_exec_exit"] = number("999999999999999999999")
		_, err := Read11(strictjson.Write(h), b, nil)
		var e *Error
		if !errors.As(err, &e) || e.Rule != "QE10" || e.Code != 70 {
			t.Fatalf("%s: %v", variant, err)
		}
	}
}
