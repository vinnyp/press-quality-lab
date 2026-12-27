package recording

import (
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestReplayBodyMasks(t *testing.T) {
	for _, r := range []struct {
		name, body, content string
		masked, broken      bool
	}{
		{"repeated_member_broken", `{"n":0,"n":pqlmasked000000af}`, "application/json", true, true},
		{"repeated_member_quoted", `{"n":0,"n":"pqlmasked000000af"}`, "application/json", true, false},
		{"invalid_utf8_broken", "{\"s\":\"\x80\",\"n\":pqlmasked000000af}", "application/json", true, true},
		{"invalid_utf8_quoted", "{\"s\":\"\xff\",\"n\":\"pqlmasked000000af\"}", "application/json", true, false},
		{"lone_surrogate_broken", `{"s":"\uD800","n":pqlmasked000000af}`, "application/json", true, true},
		{"lone_surrogate_quoted", `{"s":"\uDFFF","n":"pqlmasked000000af"}`, "application/json", true, false},
		{"broken_number", `{"n":pqlmasked000000af}`, "application/json", true, true},
		{"quoted", `{"n":"pqlmasked000000af"}`, "application/json", true, false},
		{"broken_before", `{"n":pqlmasked000000af,}`, "application/json", true, false},
		{"lines", "{\"n\":pqlmasked000000af}\n{}", "application/json", true, false},
		{"other_type", `{"n":pqlmasked000000af}`, "text/plain", true, false},
		{"suffix_and_parameters", `{"n":pqlmasked000000af}`, " Application/Problem+JSON ; charset=utf-8", true, true},
		{"uppercase_hex", `{"n":pqlmasked000000AF}`, "application/json", false, false},
		{"encoded", `{"n":cHFsbWFza2VkMDAwMDAwYWY=}`, "application/json", true, true},
		{"hex", `{"n":70716c6d61736b65643030303030306166}`, "application/json", true, true},
		{"normalized", "{\"n\":pql\x1b[31mmasked0000\n00af}", "application/json", true, true},
		{"escape_cut", `{"n":"\pqlmasked000000af"}`, "application/json", true, false},
		{"member_cut", `{pqlmasked000000af:1}`, "application/json", true, false},
	} {
		t.Run(r.name, func(t *testing.T) {
			row := strictjson.Object{"response": strictjson.Object{"body": r.body, "headers": strictjson.Array{strictjson.Array{"Content-Type", r.content}}}}
			masked, broken := ReplayBodyMasks("1", row)
			if masked != r.masked || broken != r.broken {
				t.Fatalf("masked=%v broken=%v want %v %v", masked, broken, r.masked, r.broken)
			}
		})
	}
}

func TestReplayBodyMasksProvenance(t *testing.T) {
	for _, r := range []struct {
		name string
		row  strictjson.Object
		want bool
	}{
		{"text_is_not_provenance", strictjson.Object{"response": strictjson.Object{"body": "pqlmasked00000001"}, "masks": strictjson.Object{"response_body": strictjson.Array{}}}, false},
		{"number_span", strictjson.Object{"response": strictjson.Object{"body": "2000000000"}, "masks": strictjson.Object{"response_body": strictjson.Array{strictjson.Object{"at": strictjson.Number("0"), "length": strictjson.Number("10"), "value": strictjson.Number("1")}}}}, true},
		{"header_only", strictjson.Object{"response": strictjson.Object{"body": "{}"}, "masks": strictjson.Object{"response_body": strictjson.Array{}, "response_headers": strictjson.Array{strictjson.Object{"at": strictjson.Number("0")}}}}, false},
	} {
		t.Run(r.name, func(t *testing.T) {
			masked, broken := ReplayBodyMasks("2", r.row)
			if masked != r.want || broken {
				t.Fatalf("got=%v %v", masked, broken)
			}
		})
	}
}

func TestReplayBodyMasksFirstContentType(t *testing.T) {
	row := strictjson.Object{"response": strictjson.Object{"body": "pqlmasked00000001", "headers": strictjson.Array{strictjson.Array{"CONTENT-TYPE", "text/plain"}, strictjson.Array{"Content-Type", "application/json"}}}}
	masked, broken := ReplayBodyMasks("1", row)
	if !masked || broken {
		t.Fatalf("first Content-Type: masked=%v broken=%v", masked, broken)
	}
}

func TestReplayBodyMaskForms(t *testing.T) {
	for _, form := range []struct{ name, text string }{
		{"plain", "pqlmasked000000af"},
		{"base64_padded", "cHFsbWFza2VkMDAwMDAwYWY="},
		{"base64_unpadded", "cHFsbWFza2VkMDAwMDAwYWY"},
		{"hex_lower", "70716c6d61736b65643030303030306166"},
		{"hex_upper", "70716C6D61736B65643030303030306166"},
		{"percent_upper", "%70%71%6C%6D%61%73%6B%65%64%30%30%30%30%30%30%61%66"},
		{"percent_lower", "%70%71%6c%6d%61%73%6b%65%64%30%30%30%30%30%30%61%66"},
		{"unicode_lower", `\u0070\u0071\u006c\u006d\u0061\u0073\u006b\u0065\u0064\u0030\u0030\u0030\u0030\u0030\u0030\u0061\u0066`},
		{"unicode_upper", `\u0070\u0071\u006C\u006D\u0061\u0073\u006B\u0065\u0064\u0030\u0030\u0030\u0030\u0030\u0030\u0061\u0066`},
		{"base64_head", "cHFsbWFza2VkMDAwMDAwYW"},
		{"base64_offset_one", "BxbG1hc2tlZDAwMDAwMGFm"},
		{"base64_offset_two", "wcWxtYXNrZWQwMDAwMDBhZ"},
	} {
		t.Run(form.name, func(t *testing.T) {
			row := strictjson.Object{"response": strictjson.Object{"body": "[" + form.text + "]", "headers": strictjson.Array{strictjson.Array{"Content-Type", "application/json"}}}}
			masked, broken := ReplayBodyMasks("1", row)
			if !masked || !broken {
				t.Fatalf("form: masked=%v broken=%v", masked, broken)
			}
		})
	}
}

func TestReplayBodyMasksStoredBase64(t *testing.T) {
	row := strictjson.Object{"response": strictjson.Object{"body": "eyJuIjpwcWxtYXNrZWQwMDAwMDBhZn0=", "body_encoding": "base64", "headers": strictjson.Array{strictjson.Array{"Content-Type", "application/json"}}}}
	masked, broken := ReplayBodyMasks("1", row)
	if !masked || !broken {
		t.Fatalf("stored base64: masked=%v broken=%v", masked, broken)
	}
}

// QL69 counts containers: the scalar inside the arrays adds no level.
func TestReplayBodyMasksNesting(t *testing.T) {
	for _, row := range []struct {
		name   string
		depth  int
		broken bool
	}{
		{"at_limit", 10000, true},
		{"over_limit", 10001, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			body := strings.Repeat("[", row.depth) + "pqlmasked000000af" + strings.Repeat("]", row.depth)
			response := strictjson.Object{"body": body, "headers": strictjson.Array{strictjson.Array{"Content-Type", "application/json"}}}
			masked, broken := ReplayBodyMasks("1", strictjson.Object{"response": response})
			if !masked || broken != row.broken {
				t.Fatalf("masked=%v broken=%v want true %v", masked, broken, row.broken)
			}
		})
	}
}
