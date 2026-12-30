//go:build necessity_test

package throwaway

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParityMasking(t *testing.T) {
	// QT5: parity replaces the exact canary in every section 4 encoding.
	canary := "pqlcanary0123456789abcdef0123456789abcdef"
	other := "pqlcanaryffffffffffffffffffffffffffffffff"
	zero := "pqlcanary00000000000000000000000000000000"
	encoders := []struct {
		name   string
		encode func(string) string
	}{
		{"Plain", func(s string) string { return s }},
		{"Base64", func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }},
		{"Base64NoPad", func(s string) string { return base64.RawStdEncoding.EncodeToString([]byte(s)) }},
		{"Base64URL", func(s string) string { return base64.URLEncoding.EncodeToString([]byte(s)) }},
		{"Base64URLNoPad", func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }},
		{"HexLower", func(s string) string { return hex.EncodeToString([]byte(s)) }},
		{"HexUpper", func(s string) string { return strings.ToUpper(hex.EncodeToString([]byte(s))) }},
		{"PercentUpper", func(s string) string {
			var b strings.Builder
			for _, c := range []byte(s) {
				fmt.Fprintf(&b, "%%%02X", c)
			}
			return b.String()
		}},
		{"PercentLower", func(s string) string {
			var b strings.Builder
			for _, c := range []byte(s) {
				fmt.Fprintf(&b, "%%%02x", c)
			}
			return b.String()
		}},
	}
	for _, row := range encoders {
		t.Run(row.name, func(t *testing.T) {
			input := []byte(row.encode(canary) + "|" + row.encode(other))
			masked, n, err := MaskParityBytes(input, canary)
			want := row.encode(zero) + "|" + row.encode(other)
			if err != nil || n != 1 || string(masked) != want {
				t.Fatalf("masked %q count %d err %v", masked, n, err)
			}
			if string(input) != row.encode(canary)+"|"+row.encode(other) {
				t.Fatal("input mutated")
			}
		})
	}
	if _, _, err := MaskParityBytes([]byte(zero), zero); err == nil || err.Error() != "parity canary must be nonzero QP10 text" {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", other + "x", "pqlcanaryGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGG"} {
		if _, _, err := MaskParityBytes(nil, invalid); err == nil || err.Error() != "parity canary must be nonzero QP10 text" {
			t.Fatal("invalid canary accepted")
		}
	}
}

func TestParityHomeDigest(t *testing.T) {
	// QT5: leak-file's debug.log hashes the zero canary and newline; source bytes remain raw.
	home := t.TempDir()
	canary := "pqlcanary0123456789abcdef0123456789abcdef"
	raw := []byte(canary + "\n")
	if err := os.WriteFile(filepath.Join(home, "debug.log"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	digests, counts, err := ParityHomeDigestsStandalone(home, canary)
	if err != nil || digests["debug.log"] != "fb7fa26d1ebec45ee334b14ac904776774390563783b91ee3eb050d40c0322f4" || counts["debug.log"] != 1 {
		t.Fatalf("digests %v counts %v err %v", digests, counts, err)
	}
	got, err := os.ReadFile(filepath.Join(home, "debug.log"))
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatal("raw file changed", err)
	}
}
