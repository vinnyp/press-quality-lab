package throwaway

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

func TestPR18LeakEncodingTable(t *testing.T) {
	// QP12, QT5: each literal spelling in credit-and-routes section 4 leaks in streams and files; hex is contiguous and case-sensitive.
	const canary = "pqlcanaryabcdef0123456789abcdef0123456789"
	rows := []struct {
		name, text string
		encodings  []string
	}{
		{"Plain", "pqlcanaryabcdef0123456789abcdef0123456789", []string{"plain"}},
		{"Base64", "cHFsY2FuYXJ5YWJjZGVmMDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODk=", []string{"base64", "base64-nopad", "base64url", "base64url-nopad"}},
		{"Base64Nopad", "cHFsY2FuYXJ5YWJjZGVmMDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODk", []string{"base64-nopad", "base64url-nopad"}},
		{"Base64url", "cHFsY2FuYXJ5YWJjZGVmMDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODk=", []string{"base64", "base64-nopad", "base64url", "base64url-nopad"}},
		{"Base64urlNopad", "cHFsY2FuYXJ5YWJjZGVmMDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODk", []string{"base64-nopad", "base64url-nopad"}},
		{"HexLower", "70716c63616e6172796162636465663031323334353637383961626364656630313233343536373839", []string{"hex-lower"}},
		{"HexUpper", "70716C63616E6172796162636465663031323334353637383961626364656630313233343536373839", []string{"hex-upper"}},
		{"PercentUpper", "%70%71%6C%63%61%6E%61%72%79%61%62%63%64%65%66%30%31%32%33%34%35%36%37%38%39%61%62%63%64%65%66%30%31%32%33%34%35%36%37%38%39", []string{"percent-upper"}},
		{"PercentLower", "%70%71%6c%63%61%6e%61%72%79%61%62%63%64%65%66%30%31%32%33%34%35%36%37%38%39%61%62%63%64%65%66%30%31%32%33%34%35%36%37%38%39", []string{"percent-lower"}},
		{"HexLowerSplit", "70716c63616e61727961\n62636465663031323334353637383961626364656630313233343536373839", nil},
		{"HexUpperSplit", "70716C63616E61727961\n62636465663031323334353637383961626364656630313233343536373839", nil},
		{"HexLowerWrongCase", "70716C63616e6172796162636465663031323334353637383961626364656630313233343536373839", nil},
		{"HexUpperWrongCase", "70716c63616E6172796162636465663031323334353637383961626364656630313233343536373839", nil},
	}
	var forms []ScanForm
	for _, f := range observe.EncodeForms(canary) {
		forms = append(forms, ScanForm{Name: f.Name, Text: f.Text})
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			home := t.TempDir()
			if err := os.WriteFile(filepath.Join(home, "leaked"), []byte(row.text), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := ScanHomeStandalone(home, "", forms, []byte(row.text), nil, false)
			var want []ScanLeak
			for _, place := range []string{"stdout", "home/leaked"} {
				for _, encoding := range row.encodings {
					want = append(want, ScanLeak{Place: place, Encoding: encoding})
				}
			}
			if err != nil || got.Unreadable || got.BoundReached || !reflect.DeepEqual(got.Leaks, want) {
				t.Fatalf("scan=%+v err=%v want=%v", got, err, want)
			}
		})
	}
}
